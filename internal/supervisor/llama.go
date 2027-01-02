package supervisor

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"sovereign/internal/ai"
	"sovereign/internal/fsutil"
)

// Official llama.cpp OCI images and canonical service ID.
const (
	ServiceLlama     = "llama"
	ImageLlama       = "ghcr.io/ggml-org/llama.cpp:server-b13880"
	ImageLlamaCUDA   = "ghcr.io/ggml-org/llama.cpp:server-cuda-b13880"
	ImageLlamaVulkan = "ghcr.io/ggml-org/llama.cpp:server-vulkan-b13880"

	MemLimitLlama       int64 = 8192 * 1024 * 1024  // 8192 MB (CPU-only)
	MemLimitLlamaGPU    int64 = 12288 * 1024 * 1024 // 12288 MB (headroom for GPU mmap/staging)
	MemReservationLlama int64 = 1024 * 1024 * 1024  // 1024 MB

	DefaultLlamaPort = 8080
)

// SelectLlamaImage picks the pinned llama.cpp server image matching the detected
// GPU backend so GPU-accelerated images are pulled on first install without requiring
// vendor toolkits (CUDA on NVIDIA; Vulkan on Intel Arc and AMD GPUs; CPU fallback otherwise).
func SelectLlamaImage(hw HardwareDetectResult, isGPU bool) string {
	if !isGPU {
		return ImageLlama
	}
	switch hw.Type {
	case HWAccelNVENC:
		return ImageLlamaCUDA
	case HWAccelQSV, HWAccelVAAPI:
		return ImageLlamaVulkan
	default:
		return ImageLlama
	}
}

// LlamaProvisionResult contains synthesis and runtime parameters for starting the llama-server spoke.
type LlamaProvisionResult struct {
	ContainerSpec ContainerSpec
	HWAccel       HardwareDetectResult
	Devices       []string
	Threads       int
	IsGPU         bool
	ModelPath     string
	InSafeStub    bool
	CPUOptimized  bool
}

// SettingGetter provides access to key-value configuration settings.
type SettingGetter interface {
	GetSetting(ctx context.Context, key string) (string, error)
}

// LlamaProvisionerOptions allows dependency injection for hardware and core detection during testing.
type LlamaProvisionerOptions struct {
	NumCPU       func() int
	DevRoot      string
	SysfsRoot    string
	ProcRoot     string
	ModelsDir    string
	SettingStore SettingGetter
}

// LlamaProvisioner manages hardware autodetection, thread capping, GGUF pre-flight verification,
// and safe container specification synthesis for the llama-server inference spoke.
type LlamaProvisioner struct {
	mu           sync.RWMutex
	dataDir      string
	modelsDir    string
	logger       *slog.Logger
	hwOpts       HardwareProbeOptions
	numCPU       func() int
	settingStore SettingGetter
}

// NewLlamaProvisioner constructs a new LlamaProvisioner.
func NewLlamaProvisioner(dataDir string, logger *slog.Logger, opts ...LlamaProvisionerOptions) *LlamaProvisioner {
	if dataDir == "" {
		dataDir = "/data"
	}
	if logger == nil {
		logger = slog.Default()
	}

	hwOpts := HardwareProbeOptions{
		DevRoot:   "/dev",
		SysfsRoot: "/sys",
		ProcRoot:  "/proc",
	}
	numCPUFn := runtime.NumCPU
	modelsDir := filepath.Join(dataDir, "models")

	var settingStore SettingGetter
	if len(opts) > 0 {
		o := opts[0]
		if o.DevRoot != "" {
			hwOpts.DevRoot = o.DevRoot
		}
		if o.SysfsRoot != "" {
			hwOpts.SysfsRoot = o.SysfsRoot
		}
		if o.ProcRoot != "" {
			hwOpts.ProcRoot = o.ProcRoot
		}
		if o.NumCPU != nil {
			numCPUFn = o.NumCPU
		}
		if o.ModelsDir != "" {
			modelsDir = o.ModelsDir
		}
		if o.SettingStore != nil {
			settingStore = o.SettingStore
		}
	}

	return &LlamaProvisioner{
		dataDir:      dataDir,
		modelsDir:    modelsDir,
		logger:       logger,
		hwOpts:       hwOpts,
		numCPU:       numCPUFn,
		settingStore: settingStore,
	}
}

// SetSettingStore sets or updates the settings store.
func (p *LlamaProvisioner) SetSettingStore(s SettingGetter) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.settingStore = s
}

// CalculateLlamaThreads caps CPU inference threads to max(1, physical_cores - 2)
// to prevent CPU inference from saturating cores and freezing household services.
func CalculateLlamaThreads(numCores int) int {
	if numCores <= 0 {
		numCores = runtime.NumCPU()
	}
	threads := numCores - 2
	if threads < 1 {
		threads = 1
	}
	return threads
}

// DetectLlamaHardware probes for NVIDIA CUDA (/dev/nvidia*) and Vulkan/DRI (/dev/dri/renderD128) devices.
// In hybrid GPU mode, pins Llama to dGPU (NVIDIA CUDA).
// On CPU-only hosts, sets CPUOptimized to true and returns isGPU = false.
func DetectLlamaHardware(opts HardwareProbeOptions) (HardwareDetectResult, bool) {
	if opts.DevRoot == "" {
		opts.DevRoot = "/dev"
	}
	if opts.SysfsRoot == "" {
		opts.SysfsRoot = "/sys"
	}
	if opts.ProcRoot == "" {
		opts.ProcRoot = "/proc"
	}

	// In hybrid mode, pin Llama to dGPU (NVIDIA CUDA)
	if IsHybridGPU(opts) {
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
			Type:     HWAccelNVENC,
			Devices:  nvidiaDevices,
			IsHybrid: true,
		}, true
	}

	// 1. Probe NVIDIA CUDA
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
			Type:    HWAccelNVENC,
			Devices: nvidiaDevices,
		}, true
	}

	// 2. Probe Vulkan / DRI character device nodes via both /dev/dri and /sys/class/drm.
	// On dual-DRM hosts, select the discrete GPU generically via PCI topology / VRAM / boot_vga.
	if nodes := discoverDRMRenderNodes(opts.DevRoot, opts.SysfsRoot); len(nodes) > 0 {
		_, dgpu := splitIGPUAndDGPU(nodes)
		isHybrid := len(nodes) > 1
		devPath := "/dev/dri/" + dgpu.Name
		// Pass only the selected discrete render node so Vulkan inside the container
		// binds strictly to the dGPU rather than accidentally targeting an iGPU via card0.
		driDevices := []string{fmt.Sprintf("%s:%s", devPath, devPath)}
		accelType := HWAccelVAAPI
		if strings.Contains(dgpu.Vendor, "8086") {
			accelType = HWAccelQSV
		}
		return HardwareDetectResult{
			Type:        accelType,
			Devices:     driDevices,
			VaapiDevice: devPath,
			IsHybrid:    isHybrid,
		}, true
	}

	// 3. CPU fallback
	return HardwareDetectResult{
		Type:         HWAccelNone,
		Devices:      nil,
		CPUOptimized: true,
	}, false
}

// ResolveActiveGGUFModel finds the active valid GGUF model in modelsDir (preferring active.gguf /
// default.gguf symlinks, then sorted *.gguf files), returning its resolved path and base filename.
// Returns empty strings with nil error when no valid GGUF model is present.
func ResolveActiveGGUFModel(modelsDir string) (string, string, error) {
	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		return "", "", fmt.Errorf("failed to read models directory %q: %w", modelsDir, err)
	}

	var candidateFiles []string
	var activeSymlink string

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".downloading") {
			continue
		}
		if name == "active.gguf" || name == "default.gguf" {
			activeSymlink = filepath.Join(modelsDir, name)
			break
		}
		if strings.HasSuffix(strings.ToLower(name), ".gguf") {
			candidateFiles = append(candidateFiles, filepath.Join(modelsDir, name))
		}
	}

	var targetModel string
	if activeSymlink != "" {
		if _, err := ai.ValidateGGUFHeader(activeSymlink); err == nil {
			targetModel = activeSymlink
		}
	}

	if targetModel == "" {
		sort.Strings(candidateFiles)
		for _, cand := range candidateFiles {
			if _, err := ai.ValidateGGUFHeader(cand); err == nil {
				targetModel = cand
				break
			}
		}
	}

	if targetModel == "" {
		return "", "", nil
	}

	resolvedModel, err := filepath.EvalSymlinks(targetModel)
	if err != nil {
		resolvedModel = targetModel
	}
	return resolvedModel, filepath.Base(resolvedModel), nil
}

// Provision inspects /data/models, verifies GGUF headers, probes hardware, and synthesizes ContainerSpec.
// If /data/models contains no valid GGUF model, returns InSafeStub: true without launching a container.
// If a model has a corrupted GGUF header, rejects it with ai.ErrInvalidGGUFMagic.
func (p *LlamaProvisioner) Provision(ctx context.Context) (*LlamaProvisionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	p.mu.RLock()
	modelsDir := p.modelsDir
	hwOpts := p.hwOpts
	cpuFn := p.numCPU
	p.mu.RUnlock()

	// 1. Ensure models directory exists with 0755 permissions
	if err := fsutil.MkdirAllSafe(modelsDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to ensure models directory %q: %w", modelsDir, err)
	}

	// 2. Probe hardware acceleration & calculate thread budget (with optional GPU override)
	hw, isGPU := DetectLlamaHardware(hwOpts)
	p.mu.RLock()
	store := p.settingStore
	p.mu.RUnlock()
	if store != nil {
		if override, sErr := store.GetSetting(ctx, "gpu_llama_device"); sErr == nil && override != "" {
			overridden := applyGPUOverride(override, hwOpts, hw)
			hw = overridden
			isGPU = overridden.Type != HWAccelNone && len(overridden.Devices) > 0
		}
	}
	threads := CalculateLlamaThreads(cpuFn())

	// 3. Scan models directory for candidate model files
	targetModel, modelFilename, err := ResolveActiveGGUFModel(modelsDir)
	if err != nil {
		return nil, err
	}

	if targetModel == "" {
		// No valid GGUF models provisioned in /data/models: enter Safe Stub Mode gracefully
		p.logger.Info("no valid GGUF models provisioned in /data/models; entering safe stub mode")
		return &LlamaProvisionResult{
			HWAccel:      hw,
			Devices:      hw.Devices,
			Threads:      threads,
			IsGPU:        isGPU,
			InSafeStub:   true,
			CPUOptimized: !isGPU,
		}, nil
	}

	containerModelPath := "/models/" + modelFilename

	// 5. Build standardized command line arguments
	// Always: -np 2 (parallel slots), -fa auto (FlashAttention)
	// ai_context_length represents the per-slot context window; llama-server splits
	// -c equally across -np slots, so multiply by parallelSlots (default: 8192/slot -> -c 16384).
	const parallelSlots = 2
	perSlotCtx := 8192
	gpuLayers := "99"
	if store != nil {
		if val, err := store.GetSetting(ctx, "ai_context_length"); err == nil && val != "" {
			if parsed, pErr := strconv.Atoi(strings.TrimSpace(val)); pErr == nil && parsed > 0 {
				perSlotCtx = parsed
			}
		}
		if val, err := store.GetSetting(ctx, "ai_gpu_layers"); err == nil && val != "" {
			gpuLayers = val
		}
	}
	totalCtx := perSlotCtx * parallelSlots
	if totalCtx > 262144 {
		totalCtx = 262144
	}
	ctxLength := strconv.Itoa(totalCtx)

	cmd := []string{
		"--host", "0.0.0.0",
		"--port", strconv.Itoa(DefaultLlamaPort),
		"-m", containerModelPath,
		"-c", ctxLength,
		"-np", strconv.Itoa(parallelSlots),
		"-fa", "auto",
	}

	env := map[string]string{
		"LLAMA_ARG_HOST":       "0.0.0.0",
		"LLAMA_ARG_PORT":       strconv.Itoa(DefaultLlamaPort),
		"LLAMA_ARG_MODEL":      containerModelPath,
		"LLAMA_ARG_CTX_SIZE":   ctxLength,
		"LLAMA_ARG_PARALLEL":   strconv.Itoa(parallelSlots),
		"LLAMA_ARG_FLASH_ATTN": "auto",
	}

	if isGPU {
		cmd = append(cmd, "-ngl", gpuLayers)
		env["LLAMA_ARG_N_GPU_LAYERS"] = gpuLayers
		if hw.Type == HWAccelNVENC {
			env["NVIDIA_VISIBLE_DEVICES"] = "all"
			env["NVIDIA_DRIVER_CAPABILITIES"] = "compute,utility"
		}
	} else {
		cmd = append(cmd, "-t", strconv.Itoa(threads))
		env["LLAMA_ARG_THREADS"] = strconv.Itoa(threads)
	}

	// 6. Synthesize ContainerSpec
	// Boundaries & Constraints:
	// - Isolated inside sovereign-ai bridge network
	// - Ports: nil (zero published host ports)
	// - Volumes: /data/models:/models:ro
	// - No docker.sock mount
	llamaImage := SelectLlamaImage(hw, isGPU)
	memLimit := MemLimitLlama
	if isGPU {
		memLimit = MemLimitLlamaGPU
	}

	containerSpec := ContainerSpec{
		Name:                   ServiceLlama,
		Image:                  llamaImage,
		MemoryLimitBytes:       memLimit,
		MemoryReservationBytes: MemReservationLlama,
		Ports:                  nil, // Strict zero host port publishing
		Devices:                hw.Devices,
		Volumes:                []string{fmt.Sprintf("%s:/models:ro", modelsDir)},
		Networks:               []string{"sovereign-ai"},
		Env:                    env,
		Command:                cmd,
	}

	return &LlamaProvisionResult{
		ContainerSpec: containerSpec,
		HWAccel:       hw,
		Devices:       hw.Devices,
		Threads:       threads,
		IsGPU:         isGPU,
		ModelPath:     targetModel,
		InSafeStub:    false,
		CPUOptimized:  !isGPU,
	}, nil
}
