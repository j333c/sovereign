package supervisor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateGPUDeviceOverride(t *testing.T) {
	valid := []string{"", "auto", "AUTO", "/dev/dri/renderD128", "/dev/dri/renderD129", "/dev/nvidia0"}
	for _, v := range valid {
		if !ValidateGPUDeviceOverride(v) {
			t.Errorf("expected %q to be valid", v)
		}
	}
	invalid := []string{"/dev/sda", "/dev/dri/renderD128; rm -rf /", "../renderD128", "nvidia0", "/etc/passwd"}
	for _, v := range invalid {
		if ValidateGPUDeviceOverride(v) {
			t.Errorf("expected %q to be invalid", v)
		}
	}
}

func TestProbeSystemHardware_DualGPUAndOverrides(t *testing.T) {
	tmp := t.TempDir()
	devRoot := filepath.Join(tmp, "dev")
	sysfsRoot := filepath.Join(tmp, "sys")
	procRoot := filepath.Join(tmp, "proc")
	_ = os.MkdirAll(filepath.Join(devRoot, "dri"), 0755)
	_ = os.MkdirAll(procRoot, 0755)
	_ = os.WriteFile(filepath.Join(procRoot, "meminfo"), []byte("MemTotal:       32768000 kB\n"), 0644)

	// Simulate reversed order: renderD128 = dGPU (Intel Arc), renderD129 = iGPU (AMD Vega)
	dgpuPCI := filepath.Join(sysfsRoot, "devices", "pci0000:00", "0000:00:01.1", "0000:01:00.0", "0000:02:01.0", "0000:03:00.0")
	igpuPCI := filepath.Join(sysfsRoot, "devices", "pci0000:00", "0000:00:08.1", "0000:0c:00.0")
	_ = os.MkdirAll(dgpuPCI, 0755)
	_ = os.MkdirAll(igpuPCI, 0755)
	_ = os.WriteFile(filepath.Join(dgpuPCI, "vendor"), []byte("0x8086\n"), 0644)
	_ = os.WriteFile(filepath.Join(dgpuPCI, "boot_vga"), []byte("0\n"), 0644)
	_ = os.WriteFile(filepath.Join(igpuPCI, "vendor"), []byte("0x1002\n"), 0644)
	_ = os.WriteFile(filepath.Join(igpuPCI, "boot_vga"), []byte("1\n"), 0644)

	drmClass := filepath.Join(sysfsRoot, "class", "drm")
	_ = os.MkdirAll(filepath.Join(drmClass, "renderD128"), 0755)
	_ = os.MkdirAll(filepath.Join(drmClass, "renderD129"), 0755)
	_ = os.Symlink(dgpuPCI, filepath.Join(drmClass, "renderD128", "device"))
	_ = os.Symlink(igpuPCI, filepath.Join(drmClass, "renderD129", "device"))

	report := ProbeSystemHardware(HardwareProbeOptions{DevRoot: devRoot, SysfsRoot: sysfsRoot, ProcRoot: procRoot}, nil)
	if !report.IsHybrid || report.GPUMode != "hybrid" {
		t.Fatalf("expected hybrid GPU mode, got hybrid=%v mode=%q", report.IsHybrid, report.GPUMode)
	}
	if report.MemTotalBytes != 32768000*1024 {
		t.Errorf("unexpected mem total: %d", report.MemTotalBytes)
	}
	if report.Assignments.Jellyfin != "/dev/dri/renderD129" {
		t.Errorf("expected jellyfin pinned to iGPU renderD129, got %q", report.Assignments.Jellyfin)
	}
	if report.Assignments.Llama != "/dev/dri/renderD128" {
		t.Errorf("expected llama pinned to dGPU renderD128, got %q", report.Assignments.Llama)
	}

	// Explicit override swaps jellyfin to renderD128
	overridden := ProbeSystemHardware(
		HardwareProbeOptions{DevRoot: devRoot, SysfsRoot: sysfsRoot, ProcRoot: procRoot},
		map[string]string{"gpu_jellyfin_device": "/dev/dri/renderD128"},
	)
	if overridden.Assignments.Jellyfin != "/dev/dri/renderD128" {
		t.Errorf("expected override renderD128, got %q", overridden.Assignments.Jellyfin)
	}

	// applyGPUOverride uses exact valid device, and falls back gracefully if device disappears.
	fallback := HardwareDetectResult{Type: HWAccelVAAPI, Devices: []string{"/dev/dri/renderD129:/dev/dri/renderD129"}, VaapiDevice: "/dev/dri/renderD129"}
	opts := HardwareProbeOptions{DevRoot: devRoot, SysfsRoot: sysfsRoot, ProcRoot: procRoot}
	gotOverride := applyGPUOverride("/dev/dri/renderD128", opts, fallback)
	if gotOverride.Type != HWAccelQSV || gotOverride.VaapiDevice != "/dev/dri/renderD128" {
		t.Errorf("expected QSV renderD128 override, got %+v", gotOverride)
	}
	gotMissing := applyGPUOverride("/dev/dri/renderD199", opts, fallback)
	if gotMissing.VaapiDevice != "/dev/dri/renderD129" {
		t.Errorf("expected fallback renderD129 when override device missing, got %+v", gotMissing)
	}
	gotAuto := applyGPUOverride("auto", opts, fallback)
	if gotAuto.VaapiDevice != "/dev/dri/renderD129" {
		t.Errorf("expected fallback renderD129 for auto, got %+v", gotAuto)
	}
}
