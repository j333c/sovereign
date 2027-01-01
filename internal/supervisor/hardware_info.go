package supervisor

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

var validGPUDevicePathRe = regexp.MustCompile(`^/dev/(dri/renderD[0-9]+|nvidia[0-9]+)$`)

// ValidateGPUDeviceOverride returns true if raw is empty, "auto", or a safe GPU device node path.
func ValidateGPUDeviceOverride(raw string) bool {
	v := strings.TrimSpace(raw)
	if v == "" || strings.EqualFold(v, "auto") {
		return true
	}
	return validGPUDevicePathRe.MatchString(v)
}

// GPUDeviceInfo describes a single discovered GPU accelerator node.
type GPUDeviceInfo struct {
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Vendor     string   `json:"vendor,omitempty"`
	VendorName string   `json:"vendor_name"`
	PCIAddress string   `json:"pci_address,omitempty"`
	PCIDepth   int      `json:"pci_depth"`
	BootVGA    bool     `json:"boot_vga"`
	VRAMBytes  int64    `json:"vram_bytes,omitempty"`
	Role       string   `json:"role"`       // "igpu", "dgpu", or "primary"
	AccelType  string   `json:"accel_type"` // "vaapi", "qsv", or "nvenc"
	AssignedTo []string `json:"assigned_to,omitempty"`
}

// GPUAssignments shows the effective device assignment per workload.
type GPUAssignments struct {
	Jellyfin  string `json:"jellyfin,omitempty"`
	Llama     string `json:"llama,omitempty"`
	Transcode string `json:"transcode,omitempty"`
}

// SystemHardwareReport exposes appliance runtime metadata, GPU topology, and assignments.
type SystemHardwareReport struct {
	Version        string          `json:"version"`
	OS             string          `json:"os"`
	Arch           string          `json:"arch"`
	CPUCores       int             `json:"cpu_cores"`
	MemTotalBytes  uint64          `json:"mem_total_bytes"`
	IsHybrid       bool            `json:"is_hybrid"`
	GPUMode        string          `json:"gpu_mode"` // "hybrid", "single", or "cpu"
	GPUs           []GPUDeviceInfo `json:"gpus"`
	Assignments    GPUAssignments  `json:"assignments"`
	OpticalDevices []string        `json:"optical_devices,omitempty"`
}

func vendorDisplayName(vendor string) string {
	switch strings.ToLower(strings.TrimSpace(vendor)) {
	case "0x8086", "8086":
		return "Intel"
	case "0x1002", "1002":
		return "AMD"
	case "0x10de", "10de":
		return "NVIDIA"
	default:
		return "Unknown"
	}
}

func accelTypeForVendor(vendor string) string {
	switch strings.ToLower(strings.TrimSpace(vendor)) {
	case "0x8086", "8086":
		return HWAccelQSV
	case "0x10de", "10de":
		return HWAccelNVENC
	default:
		return HWAccelVAAPI
	}
}

func extractPCIAddress(sysfsRoot, name string) string {
	devDir := filepath.Join(sysfsRoot, "class", "drm", name, "device")
	resolved, err := filepath.EvalSymlinks(devDir)
	if err != nil {
		return ""
	}
	base := filepath.Base(resolved)
	if len(base) == 12 && base[4] == ':' && base[7] == ':' && base[10] == '.' {
		return base
	}
	return ""
}

func readMemTotalBytes(procRoot string) uint64 {
	f, err := os.Open(filepath.Join(procRoot, "meminfo"))
	if err != nil {
		return 0
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if kb, pErr := strconv.ParseUint(fields[1], 10, 64); pErr == nil {
					return kb * 1024
				}
			}
			break
		}
	}
	return 0
}

func normalizeAssignment(override, fallback string, knownPaths map[string]bool) string {
	v := strings.TrimSpace(override)
	if v == "" || strings.EqualFold(v, "auto") {
		return fallback
	}
	if knownPaths[v] {
		return v
	}
	return fallback
}

// applyGPUOverride selects a user-configured GPU device if it is valid and currently present
// on the host; otherwise it falls back cleanly to automatic PCI-topology detection.
func applyGPUOverride(override string, opts HardwareProbeOptions, fallback HardwareDetectResult) HardwareDetectResult {
	v := strings.TrimSpace(override)
	if v == "" || strings.EqualFold(v, "auto") || !ValidateGPUDeviceOverride(v) {
		return fallback
	}
	if opts.DevRoot == "" {
		opts.DevRoot = "/dev"
	}
	if opts.SysfsRoot == "" {
		opts.SysfsRoot = "/sys"
	}
	nodes := discoverDRMRenderNodes(opts.DevRoot, opts.SysfsRoot)
	for _, n := range nodes {
		p := "/dev/dri/" + n.Name
		if p == v {
			return HardwareDetectResult{
				Type:        accelTypeForVendor(n.Vendor),
				Devices:     []string{p + ":" + p},
				VaapiDevice: p,
				IsHybrid:    len(nodes) > 1,
			}
		}
	}
	if v == "/dev/nvidia0" {
		if _, err := os.Stat(filepath.Join(opts.DevRoot, "nvidia0")); err == nil {
			var nvidiaDevices []string
			for _, c := range []string{"nvidia0", "nvidiactl", "nvidia-uvm", "nvidia-modeset"} {
				devPath := filepath.Join(opts.DevRoot, c)
				if _, sErr := os.Stat(devPath); sErr == nil {
					nvidiaDevices = append(nvidiaDevices, devPath+":"+devPath)
				}
			}
			return HardwareDetectResult{
				Type:     HWAccelNVENC,
				Devices:  nvidiaDevices,
				IsHybrid: len(nodes) > 0,
			}
		}
	}
	return fallback
}

// ProbeSystemHardware inspects host CPU, RAM, GPUs, optical drives, and workload GPU assignments.
func ProbeSystemHardware(opts HardwareProbeOptions, overrides map[string]string) SystemHardwareReport {
	if opts.DevRoot == "" {
		opts.DevRoot = "/dev"
	}
	if opts.SysfsRoot == "" {
		opts.SysfsRoot = "/sys"
	}
	if opts.ProcRoot == "" {
		opts.ProcRoot = "/proc"
	}

	report := SystemHardwareReport{
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		CPUCores:       runtime.NumCPU(),
		MemTotalBytes:  readMemTotalBytes(opts.ProcRoot),
		GPUMode:        "cpu",
		GPUs:           []GPUDeviceInfo{},
		OpticalDevices: detectOpticalDevices(opts.DevRoot, opts.SysfsRoot),
	}

	nodes := discoverDRMRenderNodes(opts.DevRoot, opts.SysfsRoot)
	var igpuNode, dgpuNode drmRenderNode
	if len(nodes) > 0 {
		igpuNode, dgpuNode = splitIGPUAndDGPU(nodes)
	}

	knownPaths := make(map[string]bool)
	for _, n := range nodes {
		p := "/dev/dri/" + n.Name
		knownPaths[p] = true
		role := "primary"
		if len(nodes) > 1 {
			if n.Name == dgpuNode.Name {
				role = "dgpu"
			} else if n.Name == igpuNode.Name {
				role = "igpu"
			}
		}
		report.GPUs = append(report.GPUs, GPUDeviceInfo{
			Name:       n.Name,
			Path:       p,
			Vendor:     n.Vendor,
			VendorName: vendorDisplayName(n.Vendor),
			PCIAddress: extractPCIAddress(opts.SysfsRoot, n.Name),
			PCIDepth:   n.PCIDepth,
			BootVGA:    n.BootVGA,
			VRAMBytes:  n.VRAMBytes,
			Role:       role,
			AccelType:  accelTypeForVendor(n.Vendor),
		})
	}

	// Include NVIDIA character device if present and not already represented
	nvidia0 := filepath.Join(opts.DevRoot, "nvidia0")
	if _, err := os.Stat(nvidia0); err == nil {
		knownPaths["/dev/nvidia0"] = true
		report.GPUs = append(report.GPUs, GPUDeviceInfo{
			Name:       "nvidia0",
			Path:       "/dev/nvidia0",
			Vendor:     "0x10de",
			VendorName: "NVIDIA",
			Role:       "dgpu",
			AccelType:  HWAccelNVENC,
		})
	}

	if len(report.GPUs) > 1 {
		report.IsHybrid = true
		report.GPUMode = "hybrid"
	} else if len(report.GPUs) == 1 {
		report.GPUMode = "single"
	}

	jfHW := DetectHardwareAcceleration(opts)
	llamaHW, _ := DetectLlamaHardware(opts)

	defaultJF := jfHW.VaapiDevice
	if defaultJF == "" && len(jfHW.Devices) > 0 {
		defaultJF = strings.SplitN(jfHW.Devices[0], ":", 2)[0]
	}
	defaultLlama := llamaHW.VaapiDevice
	if defaultLlama == "" && len(llamaHW.Devices) > 0 {
		defaultLlama = strings.SplitN(llamaHW.Devices[0], ":", 2)[0]
	}
	defaultTranscode := defaultLlama
	if defaultTranscode == "" {
		defaultTranscode = defaultJF
	}

	report.Assignments = GPUAssignments{
		Jellyfin:  normalizeAssignment(overrides["gpu_jellyfin_device"], defaultJF, knownPaths),
		Llama:     normalizeAssignment(overrides["gpu_llama_device"], defaultLlama, knownPaths),
		Transcode: normalizeAssignment(overrides["gpu_transcode_device"], defaultTranscode, knownPaths),
	}

	for i := range report.GPUs {
		var assigned []string
		if report.Assignments.Jellyfin == report.GPUs[i].Path {
			assigned = append(assigned, "jellyfin")
		}
		if report.Assignments.Llama == report.GPUs[i].Path {
			assigned = append(assigned, "llama")
		}
		if report.Assignments.Transcode == report.GPUs[i].Path {
			assigned = append(assigned, "transcode")
		}
		report.GPUs[i].AssignedTo = assigned
	}

	return report
}
