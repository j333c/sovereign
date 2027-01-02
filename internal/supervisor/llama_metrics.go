package supervisor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ProbeLlamaRuntimeMetrics reads live RAM and VRAM usage for the running sovereign-llama
// container strictly from the GPU device selected for llama (never blindly reading card0).
// Returns (0, 0) when sovereign-llama is stopped or unavailable.
func ProbeLlamaRuntimeMetrics(ctx context.Context, engine RuntimeEngine, provisioner *LlamaProvisioner, store SettingGetter) (ramBytes int64, vramBytes int64) {
	if engine == nil {
		return 0, 0
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	info, err := engine.InspectContainer(probeCtx, ServiceLlama)
	if err != nil || info == nil || !info.Running {
		return 0, 0
	}

	if sp, ok := engine.(ContainerStatsProvider); ok {
		if mem, mErr := sp.ContainerMemoryUsage(probeCtx, ServiceLlama); mErr == nil && mem > 0 {
			ramBytes = mem
		}
	}

	hwOpts := HardwareProbeOptions{
		DevRoot:   "/dev",
		SysfsRoot: "/sys",
		ProcRoot:  "/proc",
	}
	if provisioner != nil {
		provisioner.mu.RLock()
		hwOpts = provisioner.hwOpts
		if store == nil {
			store = provisioner.settingStore
		}
		provisioner.mu.RUnlock()
	}

	hw, isGPU := DetectLlamaHardware(hwOpts)
	if store != nil {
		if override, sErr := store.GetSetting(probeCtx, "gpu_llama_device"); sErr == nil && override != "" {
			overridden := applyGPUOverride(override, hwOpts, hw)
			hw = overridden
			isGPU = overridden.Type != HWAccelNone && len(overridden.Devices) > 0
		}
	}
	if !isGPU {
		return ramBytes, 0
	}

	// 1. DRM sysfs mem_info_vram_used strictly for the selected render node (AMD dGPU/iGPU, etc.)
	if hw.VaapiDevice != "" {
		vramBytes = readDRMNodeVRAMUsed(hwOpts.SysfsRoot, hw.VaapiDevice)
	}

	// 2. NVIDIA nvidia-smi fallback when running on CUDA
	if vramBytes == 0 && hw.Type == HWAccelNVENC {
		vramBytes = readNvidiaSMIVRAMUsed(probeCtx)
	}

	// 3. Container /proc/1/fdinfo/* fallback (Intel Arc xe, Intel i915, AMD without sysfs)
	if vramBytes == 0 {
		if ex, ok := engine.(ContainerExecutor); ok {
			if stdout, _, exErr := ex.ExecInContainer(probeCtx, ServiceLlama, []string{"sh", "-c", "cat /proc/1/fdinfo/* 2>/dev/null"}); exErr == nil && stdout != "" {
				vramBytes = ParseDRMFDInfoVRAM(stdout)
			}
		}
	}

	return ramBytes, vramBytes
}

// readDRMNodeVRAMUsed reads /sys/class/drm/<renderNode>/device/mem_info_vram_used
// strictly matching the selected render node (e.g. renderD129).
func readDRMNodeVRAMUsed(sysfsRoot, renderDevPath string) int64 {
	if renderDevPath == "" {
		return 0
	}
	if sysfsRoot == "" {
		sysfsRoot = "/sys"
	}
	nodeName := filepath.Base(renderDevPath)
	p := filepath.Join(sysfsRoot, "class", "drm", nodeName, "device", "mem_info_vram_used")
	raw, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func readNvidiaSMIVRAMUsed(ctx context.Context) int64 {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return 0
	}
	out, err := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=memory.used", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return 0
	}
	mib, err := strconv.ParseInt(strings.TrimSpace(lines[0]), 10, 64)
	if err != nil || mib < 0 {
		return 0
	}
	return mib * 1024 * 1024
}

// ParseDRMFDInfoVRAM parses concatenated Linux DRM fdinfo text and returns the
// total resident VRAM bytes for the process, deduplicating shared drm-client-id entries.
// Supports Intel xe (`drm-resident-vram*`), Intel i915 (`drm-resident-local*`), and
// AMD (`drm-resident-vram`) keys with KiB, MiB, GiB, or raw byte units.
func ParseDRMFDInfoVRAM(raw string) int64 {
	// Track max resident VRAM per (drm-client-id, key) to avoid double-counting dup()'d FDs.
	// Parse each fd block separately so field order inside fdinfo never matters.
	type regionKey struct {
		clientID string
		key      string
	}
	regions := make(map[regionKey]int64)

	flushBlock := func(fdIdx int, block []string) {
		if len(block) == 0 {
			return
		}
		clientID := "fd-" + strconv.Itoa(fdIdx)
		for _, line := range block {
			if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "drm-client-id" {
				if cid := strings.TrimSpace(v); cid != "" {
					clientID = cid
				}
				break
			}
		}
		for _, line := range block {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			key := strings.TrimSpace(k)
			if !strings.HasPrefix(key, "drm-resident-vram") && !strings.HasPrefix(key, "drm-resident-local") {
				continue
			}
			bytesVal := parseDRMSizeBytes(strings.TrimSpace(v))
			if bytesVal <= 0 {
				continue
			}
			rk := regionKey{clientID: clientID, key: key}
			if bytesVal > regions[rk] {
				regions[rk] = bytesVal
			}
		}
	}

	var block []string
	fdIdx := 0
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "pos:") {
			flushBlock(fdIdx, block)
			fdIdx++
			block = block[:0]
			continue
		}
		block = append(block, line)
	}
	flushBlock(fdIdx, block)

	var total int64
	for _, b := range regions {
		total += b
	}
	return total
}

func parseDRMSizeBytes(val string) int64 {
	fields := strings.Fields(val)
	if len(fields) == 0 {
		return 0
	}
	num, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || num < 0 {
		return 0
	}
	if len(fields) == 1 {
		return num
	}
	switch strings.ToLower(fields[1]) {
	case "b", "bytes":
		return num
	case "kib", "kb":
		return num * 1024
	case "mib", "mb":
		return num * 1024 * 1024
	case "gib", "gb":
		return num * 1024 * 1024 * 1024
	default:
		return num
	}
}
