package supervisor

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"sovereign/internal/fsutil"
)

// Hardware acceleration types for Jellyfin
const (
	HWAccelNone  = "none"
	HWAccelQSV   = "qsv"
	HWAccelVAAPI = "vaapi"
	HWAccelNVENC = "nvenc"
)

// HardwareProbeOptions specifies root paths for inspecting hardware devices.
type HardwareProbeOptions struct {
	DevRoot   string // Defaults to "/dev"
	SysfsRoot string // Defaults to "/sys"
	ProcRoot  string // Defaults to "/proc"
}

// HardwareDetectResult describes detected hardware acceleration capabilities.
type HardwareDetectResult struct {
	Type         string   `json:"type"`                   // HWAccelNone, HWAccelQSV, HWAccelVAAPI, HWAccelNVENC
	Devices      []string `json:"devices,omitempty"`      // e.g. ["/dev/dri:/dev/dri"] or ["/dev/nvidia0:/dev/nvidia0", ...]
	VaapiDevice  string   `json:"vaapi_device,omitempty"` // e.g. "/dev/dri/renderD128"
	IsHybrid     bool     `json:"is_hybrid,omitempty"`
	CPUOptimized bool     `json:"cpu_optimized,omitempty"`
}

// JellyfinProvisionResult contains provisioning parameters for starting Jellyfin.
type JellyfinProvisionResult struct {
	HWAccel  HardwareDetectResult
	Devices  []string
	UDPPorts map[int]int
}

// JellyfinProvisioner prepares storage paths, direct-play configuration, hardware acceleration,
// and handles library refresh dispatches for the Jellyfin video streaming container.
type JellyfinProvisioner struct {
	dataDir      string
	logger       *slog.Logger
	hwOpts       HardwareProbeOptions
	httpClient   *http.Client
	baseURL      string
	settingStore SettingGetter
	RefreshFunc  func(ctx context.Context) error
}

// SetSettingStore sets or updates the settings store for optional GPU device overrides.
func (p *JellyfinProvisioner) SetSettingStore(s SettingGetter) {
	p.settingStore = s
}

// NewJellyfinProvisioner initializes a new provisioner for Jellyfin.
func NewJellyfinProvisioner(dataDir string, logger *slog.Logger, hwOpts HardwareProbeOptions) *JellyfinProvisioner {
	if dataDir == "" {
		dataDir = "/data"
	}
	if logger == nil {
		logger = slog.Default()
	}
	if hwOpts.DevRoot == "" {
		hwOpts.DevRoot = "/dev"
	}
	if hwOpts.SysfsRoot == "" {
		hwOpts.SysfsRoot = "/sys"
	}
	if hwOpts.ProcRoot == "" {
		hwOpts.ProcRoot = "/proc"
	}

	baseURL := os.Getenv("SOVEREIGN_JELLYFIN_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8096"
	}

	return &JellyfinProvisioner{
		dataDir:    dataDir,
		logger:     logger,
		hwOpts:     hwOpts,
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

// SetBaseURL overrides the Jellyfin HTTP base URL (used for refresh webhook dispatch).
func (p *JellyfinProvisioner) SetBaseURL(url string) {
	p.baseURL = strings.TrimRight(url, "/")
}

// SetHTTPClient overrides the HTTP client.
func (p *JellyfinProvisioner) SetHTTPClient(client *http.Client) {
	p.httpClient = client
}

// IsHybridGPU returns true if both discrete NVIDIA GPU and integrated DRI render devices are detected.
func IsHybridGPU(opts HardwareProbeOptions) bool {
	if opts.DevRoot == "" {
		opts.DevRoot = "/dev"
	}
	if opts.SysfsRoot == "" {
		opts.SysfsRoot = "/sys"
	}
	if opts.ProcRoot == "" {
		opts.ProcRoot = "/proc"
	}

	nvidia0 := filepath.Join(opts.DevRoot, "nvidia0")
	nvidiactl := filepath.Join(opts.DevRoot, "nvidiactl")
	nvidiaProc := filepath.Join(opts.ProcRoot, "driver/nvidia/version")
	nvidiaProcDir := filepath.Join(opts.ProcRoot, "driver/nvidia")

	nvidiaFound := false
	if _, err := os.Stat(nvidia0); err == nil {
		nvidiaFound = true
	} else if _, err := os.Stat(nvidiactl); err == nil {
		nvidiaFound = true
	} else if _, err := os.Stat(nvidiaProc); err == nil {
		nvidiaFound = true
	} else if fi, err := os.Stat(nvidiaProcDir); err == nil && fi.IsDir() {
		nvidiaFound = true
	}

	renderPath := filepath.Join(opts.DevRoot, "dri", "renderD128")
	driFound := false
	if _, err := os.Stat(renderPath); err == nil {
		driFound = true
	} else if len(discoverDRMRenderNodes(opts.DevRoot, opts.SysfsRoot)) > 0 {
		driFound = true
	}

	if !nvidiaFound || !driFound {
		return false
	}

	// If DRM vendor of renderD128 is 10de (Nvidia DRM), then renderD128 is not an integrated GPU
	drmVendor := probeDRMVendor(opts.SysfsRoot)
	if strings.Contains(drmVendor, "10de") {
		return false
	}

	return true
}

// DetectHardwareAcceleration inspects host devices to detect Intel QSV, AMD VAAPI, or Nvidia NVENC.
// In hybrid GPU mode (both dGPU and iGPU present), pins Jellyfin to iGPU (QSV/VAAPI).
// On CPU-only systems without acceleration, sets CPUOptimized to true.
func DetectHardwareAcceleration(opts HardwareProbeOptions) HardwareDetectResult {
	if opts.DevRoot == "" {
		opts.DevRoot = "/dev"
	}
	if opts.SysfsRoot == "" {
		opts.SysfsRoot = "/sys"
	}
	if opts.ProcRoot == "" {
		opts.ProcRoot = "/proc"
	}

	drmVendor := probeDRMVendor(opts.SysfsRoot)

	// In hybrid GPU mode, automatically pin video transcoding to the iGPU (QSV/VAAPI)
	if IsHybridGPU(opts) {
		renderPath := filepath.Join(opts.DevRoot, "dri", "renderD128")
		cardPath := filepath.Join(opts.DevRoot, "dri", "card0")
		driDevices := []string{fmt.Sprintf("%s:%s", renderPath, renderPath)}
		if _, err := os.Stat(cardPath); err == nil {
			driDevices = append(driDevices, fmt.Sprintf("%s:%s", cardPath, cardPath))
		}
		sort.Strings(driDevices)

		accelType := HWAccelVAAPI
		if strings.Contains(drmVendor, "8086") {
			accelType = HWAccelQSV
		}

		return HardwareDetectResult{
			Type:        accelType,
			Devices:     driDevices,
			VaapiDevice: renderPath,
			IsHybrid:    true,
		}
	}

	// 1. Check for Nvidia GPU presence first (via /proc/driver/nvidia, /dev/nvidia*, or DRM vendor 10de)
	nvidia0 := filepath.Join(opts.DevRoot, "nvidia0")
	nvidiactl := filepath.Join(opts.DevRoot, "nvidiactl")
	nvidiaProc := filepath.Join(opts.ProcRoot, "driver/nvidia/version")
	nvidiaProcDir := filepath.Join(opts.ProcRoot, "driver/nvidia")

	nvidiaFound := false
	if _, err := os.Stat(nvidia0); err == nil {
		nvidiaFound = true
	} else if _, err := os.Stat(nvidiactl); err == nil {
		nvidiaFound = true
	} else if _, err := os.Stat(nvidiaProc); err == nil {
		nvidiaFound = true
	} else if fi, err := os.Stat(nvidiaProcDir); err == nil && fi.IsDir() {
		nvidiaFound = true
	} else if strings.Contains(drmVendor, "10de") {
		nvidiaFound = true
	}

	if nvidiaFound {
		var nvidiaDevices []string
		candidates := []string{"nvidia0", "nvidiactl", "nvidia-uvm", "nvidia-modeset"}
		for _, c := range candidates {
			devPath := filepath.Join(opts.DevRoot, c)
			if _, err := os.Stat(devPath); err == nil {
				nvidiaDevices = append(nvidiaDevices, fmt.Sprintf("%s:%s", devPath, devPath))
			}
		}
		if len(nvidiaDevices) == 0 {
			nvidiaDevices = []string{"/dev/nvidia0:/dev/nvidia0"}
		}
		sort.Strings(nvidiaDevices)

		return HardwareDetectResult{
			Type:        HWAccelNVENC,
			Devices:     nvidiaDevices,
			VaapiDevice: "",
		}
	}

	// 2. Probe for DRI render nodes via both /dev/dri and /sys/class/drm (sysfs is visible inside containers).
	driPath := filepath.Join(opts.DevRoot, "dri")
	renderPath := filepath.Join(driPath, "renderD128")
	cardPath := filepath.Join(driPath, "card0")

	var driDevices []string
	vaapiDev := ""
	effectiveVendor := drmVendor

	if nodes := discoverDRMRenderNodes(opts.DevRoot, opts.SysfsRoot); len(nodes) > 0 {
		igpu, _ := splitIGPUAndDGPU(nodes)
		chosen := igpu
		driDevices = append(driDevices, fmt.Sprintf("/dev/dri/%s:/dev/dri/%s", chosen.Name, chosen.Name))
		vaapiDev = "/dev/dri/" + chosen.Name
		if chosen.Vendor != "" {
			effectiveVendor = chosen.Vendor
		}
	} else if _, err := os.Stat(renderPath); err == nil {
		driDevices = append(driDevices, "/dev/dri/renderD128:/dev/dri/renderD128")
		vaapiDev = "/dev/dri/renderD128"
	}
	if _, err := os.Stat(cardPath); err == nil {
		driDevices = append(driDevices, "/dev/dri/card0:/dev/dri/card0")
		if vaapiDev == "" {
			vaapiDev = "/dev/dri/card0"
		}
	}

	// If specific DRI device nodes were found and vendor is not Nvidia
	if len(driDevices) > 0 {
		accelType := HWAccelVAAPI
		if strings.Contains(effectiveVendor, "8086") {
			accelType = HWAccelQSV
		} else if strings.Contains(effectiveVendor, "1002") {
			accelType = HWAccelVAAPI
		}

		return HardwareDetectResult{
			Type:        accelType,
			Devices:     driDevices,
			VaapiDevice: vaapiDev,
			IsHybrid:    len(discoverDRMRenderNodes(opts.DevRoot, opts.SysfsRoot)) > 1,
		}
	}

	// 3. No acceleration devices detected (or /dev/dri empty without render nodes)
	return HardwareDetectResult{
		Type:         HWAccelNone,
		Devices:      nil,
		VaapiDevice:  "",
		CPUOptimized: true,
	}
}

type drmRenderNode struct {
	Name      string
	Vendor    string
	PCIDepth  int
	BootVGA   bool
	VRAMBytes int64
}

func countPCISegments(resolvedPath string) int {
	depth := 0
	for _, seg := range strings.Split(resolvedPath, string(filepath.Separator)) {
		// Match PCI BDF domain:bus:slot.func (e.g. 0000:03:00.0)
		if len(seg) == 12 && seg[4] == ':' && seg[7] == ':' && seg[10] == '.' {
			depth++
		}
	}
	return depth
}

// isMoreDiscrete reports whether candidate a is more likely a discrete GPU than b.
// Works generically regardless of whether the dGPU is assigned renderD128 or renderD129.
func isMoreDiscrete(a, b drmRenderNode) bool {
	if a.PCIDepth != b.PCIDepth {
		return a.PCIDepth > b.PCIDepth
	}
	if a.VRAMBytes != b.VRAMBytes {
		return a.VRAMBytes > b.VRAMBytes
	}
	if a.BootVGA != b.BootVGA {
		return !a.BootVGA && b.BootVGA
	}
	return a.Name > b.Name
}

// splitIGPUAndDGPU separates integrated and discrete DRM render nodes generically on any host.
func splitIGPUAndDGPU(nodes []drmRenderNode) (igpu, dgpu drmRenderNode) {
	if len(nodes) == 1 {
		return nodes[0], nodes[0]
	}
	igpu = nodes[0]
	dgpu = nodes[0]
	for _, n := range nodes[1:] {
		if isMoreDiscrete(n, dgpu) {
			dgpu = n
		}
		if isMoreDiscrete(igpu, n) {
			igpu = n
		}
	}
	return igpu, dgpu
}

// discoverDRMRenderNodes finds renderD* nodes from /dev/dri and /sys/class/drm along with
// PCI vendor, topology depth, boot_vga, and VRAM so detection works identically inside containers
// and regardless of renderD numbering order.
func discoverDRMRenderNodes(devRoot, sysfsRoot string) []drmRenderNode {
	seen := make(map[string]bool)
	if entries, err := os.ReadDir(filepath.Join(devRoot, "dri")); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "renderD") {
				seen[e.Name()] = true
			}
		}
	}
	if entries, err := os.ReadDir(filepath.Join(sysfsRoot, "class", "drm")); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "renderD") {
				seen[e.Name()] = true
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	nodes := make([]drmRenderNode, 0, len(names))
	for _, name := range names {
		devDir := filepath.Join(sysfsRoot, "class", "drm", name, "device")
		node := drmRenderNode{Name: name}
		if raw, err := os.ReadFile(filepath.Join(devDir, "vendor")); err == nil {
			node.Vendor = strings.ToLower(strings.TrimSpace(string(raw)))
		}
		if resolved, err := filepath.EvalSymlinks(devDir); err == nil {
			node.PCIDepth = countPCISegments(resolved)
		}
		if raw, err := os.ReadFile(filepath.Join(devDir, "boot_vga")); err == nil {
			node.BootVGA = strings.TrimSpace(string(raw)) == "1"
		}
		if raw, err := os.ReadFile(filepath.Join(devDir, "mem_info_vram_total")); err == nil {
			var v int64
			if _, sErr := fmt.Sscanf(strings.TrimSpace(string(raw)), "%d", &v); sErr == nil && v > 0 {
				node.VRAMBytes = v
			}
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func probeDRMVendor(sysfsRoot string) string {
	vendorPaths := []string{
		filepath.Join(sysfsRoot, "class/drm/renderD128/device/vendor"),
		filepath.Join(sysfsRoot, "class/drm/card0/device/vendor"),
	}

	for _, p := range vendorPaths {
		if data, err := os.ReadFile(p); err == nil {
			return strings.ToLower(strings.TrimSpace(string(data)))
		}
	}
	return ""
}

// Provision prepares library paths, direct-play XML configs, and hardware devices.
func (p *JellyfinProvisioner) Provision(ctx context.Context) (*JellyfinProvisionResult, error) {
	// 1. Ensure required library paths exist with 0755 permissions
	// Never delete or alter existing media files.
	moviesPath := filepath.Join(p.dataDir, "media", "movies")
	tvPath := filepath.Join(p.dataDir, "media", "tv")
	configPath := filepath.Join(p.dataDir, "state", "services", "jellyfin", "config")
	xmlConfigPath := filepath.Join(configPath, "config")
	cachePath := filepath.Join(p.dataDir, "state", "services", "jellyfin", "cache")

	for _, dir := range []string{moviesPath, tvPath, configPath, xmlConfigPath, cachePath} {
		if err := fsutil.MkdirAllSafe(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	// 2. Hardware acceleration detection (with optional update-proof user GPU override)
	hw := DetectHardwareAcceleration(p.hwOpts)
	if p.settingStore != nil {
		if override, sErr := p.settingStore.GetSetting(ctx, "gpu_jellyfin_device"); sErr == nil && override != "" {
			hw = applyGPUOverride(override, p.hwOpts, hw)
		}
	}
	p.logger.Info("detected hardware acceleration for jellyfin", "type", hw.Type, "devices", hw.Devices)

	// 3. Ensure direct-play and system XML configurations exist in Jellyfin's /config/config directory
	// without overwriting existing files.
	systemXMLPath := filepath.Join(xmlConfigPath, "system.xml")
	if _, err := os.Stat(systemXMLPath); os.IsNotExist(err) {
		if err := writeAtomicXML(systemXMLPath, generateSystemXML()); err != nil {
			return nil, fmt.Errorf("failed to write system.xml: %w", err)
		}
		p.logger.Info("generated default direct-play system.xml configuration")
	} else {
		p.logger.Debug("existing system.xml found; preserving configuration")
	}

	encodingXMLPath := filepath.Join(xmlConfigPath, "encoding.xml")
	if _, err := os.Stat(encodingXMLPath); os.IsNotExist(err) {
		encodingContent := generateEncodingXML(hw.Type, hw.VaapiDevice)
		if err := writeAtomicXML(encodingXMLPath, encodingContent); err != nil {
			return nil, fmt.Errorf("failed to write encoding.xml: %w", err)
		}
		p.logger.Info("generated direct-play prioritized encoding.xml configuration", "hwaccel", hw.Type)
	} else {
		p.logger.Debug("existing encoding.xml found; preserving configuration")
	}

	networkXMLPath := filepath.Join(xmlConfigPath, "network.xml")
	if _, err := os.Stat(networkXMLPath); os.IsNotExist(err) {
		if err := writeAtomicXML(networkXMLPath, generateNetworkXML()); err != nil {
			return nil, fmt.Errorf("failed to write network.xml: %w", err)
		}
		p.logger.Info("generated LAN reverse-proxy network.xml configuration")
	} else {
		p.logger.Debug("existing network.xml found; preserving configuration")
	}

	udpPorts := map[int]int{
		7359: 7359, // Jellyfin Native Auto-Discovery
		1900: 1900, // DLNA Discovery
	}

	return &JellyfinProvisionResult{
		HWAccel:  hw,
		Devices:  hw.Devices,
		UDPPorts: udpPorts,
	}, nil
}

// TriggerLibraryRefresh dispatches an HTTP request to Jellyfin's /Library/Refresh endpoint.
func (p *JellyfinProvisioner) TriggerLibraryRefresh(ctx context.Context) error {
	if p.RefreshFunc != nil {
		return p.RefreshFunc(ctx)
	}

	if p.httpClient == nil {
		p.httpClient = &http.Client{Timeout: 5 * time.Second}
	}

	baseURL := p.baseURL
	if baseURL == "" {
		baseURL = os.Getenv("SOVEREIGN_JELLYFIN_URL")
		if baseURL == "" {
			baseURL = "http://127.0.0.1:8096"
		}
	}
	baseURL = strings.TrimRight(baseURL, "/")

	refreshURL := fmt.Sprintf("%s/Library/Refresh", baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, refreshURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create refresh request: %w", err)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to dispatch jellyfin library refresh: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("jellyfin library refresh responded with status %d", resp.StatusCode)
	}

	p.logger.Info("jellyfin library refresh dispatched successfully", "url", refreshURL)
	return nil
}

func generateSystemXML() []byte {
	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n")
	buf.WriteString("<ServerConfiguration xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\" xmlns:xsd=\"http://www.w3.org/2001/XMLSchema\">\n")
	buf.WriteString("  <ServerName>Sovereign</ServerName>\n")
	buf.WriteString("  <EnableUPnP>false</EnableUPnP>\n")
	buf.WriteString("  <EnableRemoteAccess>false</EnableRemoteAccess>\n")
	buf.WriteString("  <Port>8096</Port>\n")
	buf.WriteString("  <PublicPort>8096</PublicPort>\n")
	buf.WriteString("  <IsStartupWizardCompleted>false</IsStartupWizardCompleted>\n")
	buf.WriteString("</ServerConfiguration>\n")
	return buf.Bytes()
}

func generateNetworkXML() []byte {
	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n")
	buf.WriteString("<NetworkConfiguration xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\" xmlns:xsd=\"http://www.w3.org/2001/XMLSchema\">\n")
	buf.WriteString("  <BaseUrl></BaseUrl>\n")
	buf.WriteString("  <EnableHttps>false</EnableHttps>\n")
	buf.WriteString("  <RequireHttps>false</RequireHttps>\n")
	buf.WriteString("  <EnableUPnP>false</EnableUPnP>\n")
	buf.WriteString("  <EnableRemoteAccess>false</EnableRemoteAccess>\n")
	buf.WriteString("  <InternalHttpPort>8096</InternalHttpPort>\n")
	buf.WriteString("  <PublicHttpPort>8096</PublicHttpPort>\n")
	buf.WriteString("  <LocalNetworkSubnets>\n")
	buf.WriteString("    <string>127.0.0.0/8</string>\n")
	buf.WriteString("    <string>10.0.0.0/8</string>\n")
	buf.WriteString("    <string>172.16.0.0/12</string>\n")
	buf.WriteString("    <string>192.168.0.0/16</string>\n")
	buf.WriteString("  </LocalNetworkSubnets>\n")
	buf.WriteString("  <KnownProxies>\n")
	buf.WriteString("    <string>127.0.0.1</string>\n")
	buf.WriteString("    <string>10.0.0.0/8</string>\n")
	buf.WriteString("    <string>172.16.0.0/12</string>\n")
	buf.WriteString("  </KnownProxies>\n")
	buf.WriteString("</NetworkConfiguration>\n")
	return buf.Bytes()
}

func generateEncodingXML(hwType, vaapiDevice string) []byte {
	if hwType == "" {
		hwType = HWAccelNone
	}

	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n")
	buf.WriteString("<EncodingOptions xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\" xmlns:xsd=\"http://www.w3.org/2001/XMLSchema\">\n")
	buf.WriteString("  <EncodingThreadCount>-1</EncodingThreadCount>\n")
	buf.WriteString("  <TranscodingTempPath>/cache</TranscodingTempPath>\n")
	buf.WriteString("  <EnableAudioVbr>true</EnableAudioVbr>\n")
	buf.WriteString("  <EnableDirectPlay>true</EnableDirectPlay>\n")
	buf.WriteString("  <EnableDirectStream>true</EnableDirectStream>\n")
	buf.WriteString("  <EnableHardwareEncoding>true</EnableHardwareEncoding>\n")
	buf.WriteString(fmt.Sprintf("  <HardwareAccelerationType>%s</HardwareAccelerationType>\n", hwType))
	if vaapiDevice != "" {
		buf.WriteString(fmt.Sprintf("  <VaapiDevice>%s</VaapiDevice>\n", vaapiDevice))
	} else {
		buf.WriteString("  <VaapiDevice></VaapiDevice>\n")
	}
	buf.WriteString("</EncodingOptions>\n")
	return buf.Bytes()
}

func writeAtomicXML(destPath string, content []byte) error {
	return fsutil.AtomicWriteFile(destPath, content, 0644)
}
