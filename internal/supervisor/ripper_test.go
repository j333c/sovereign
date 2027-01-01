package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRipperProvisionerDetectsDevicesAndBYOLib(t *testing.T) {
	dataDir := t.TempDir()
	devDir := t.TempDir()

	// Create fake optical device nodes and ignore unrelated devices.
	for _, name := range []string{"sr0", "sg0", "sda", "null"} {
		if err := os.WriteFile(filepath.Join(devDir, name), nil, 0600); err != nil {
			t.Fatalf("create fake device %s: %v", name, err)
		}
	}

	p := &RipperProvisioner{
		dataDir: dataDir,
		devRoot: devDir,
		logger:  NewRipperProvisioner(dataDir, nil).logger,
	}

	res, err := p.Provision(context.Background())
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if res.HasBYOLib {
		t.Fatalf("expected HasBYOLib=false when lib dir is empty")
	}
	if len(res.Devices) != 2 {
		t.Fatalf("expected 2 optical devices (sg0, sr0), got %v", res.Devices)
	}
	if !strings.Contains(res.Devices[0], "sg0") || !strings.Contains(res.Devices[1], "sr0") {
		t.Fatalf("unexpected devices list: %v", res.Devices)
	}
	if res.Env["LD_LIBRARY_PATH"] != "/opt/ripper/lib" {
		t.Fatalf("expected LD_LIBRARY_PATH=/opt/ripper/lib, got %q", res.Env["LD_LIBRARY_PATH"])
	}

	// Simulate user-supplied local libdvdcss placed outside the repository.
	byoPath := filepath.Join(dataDir, "state", "services", "ripper", "lib", "libdvdcss.so.2")
	if err := os.WriteFile(byoPath, nil, 0644); err != nil {
		t.Fatalf("write fake byo lib: %v", err)
	}
	res2, err := p.Provision(context.Background())
	if err != nil {
		t.Fatalf("Provision with BYO lib: %v", err)
	}
	if !res2.HasBYOLib || res2.Env["SOVEREIGN_BYO_CSS"] != "true" {
		t.Fatalf("expected HasBYOLib=true when user library present, got %+v", res2)
	}
}

func TestRequiredEnvMismatch(t *testing.T) {
	if !requiredEnvMismatch(map[string]string{}, map[string]string{"ND_BASEURL": "/music"}) {
		t.Fatalf("expected mismatch when ND_BASEURL missing")
	}
	if requiredEnvMismatch(map[string]string{"ND_BASEURL": "/music"}, map[string]string{"ND_BASEURL": "/music"}) {
		t.Fatalf("expected match when ND_BASEURL matches")
	}
	if requiredEnvMismatch(map[string]string{"OTHER": "a"}, map[string]string{"OTHER": "b"}) {
		t.Fatalf("expected non-required env key not to force recreate")
	}
}

func TestDetectOpticalDevicesFromSysfs(t *testing.T) {
	devDir := t.TempDir() // Empty /dev simulates daemon container without host /dev mount.
	sysDir := t.TempDir()
	for _, rel := range []string{"class/block/sr0", "class/block/nvme0n1", "class/scsi_generic/sg0"} {
		full := filepath.Join(sysDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, nil, 0600); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
	got := detectOpticalDevices(devDir, sysDir)
	if len(got) != 2 || got[0] != "/dev/sg0:/dev/sg0:rwm" || got[1] != "/dev/sr0:/dev/sr0:rwm" {
		t.Fatalf("expected [/dev/sg0:/dev/sg0:rwm /dev/sr0:/dev/sr0:rwm], got %v", got)
	}
	if !requiredDevicesMissing(nil, got) {
		t.Fatalf("expected missing devices to trigger recreate")
	}
	if requiredDevicesMissing(got, got) {
		t.Fatalf("expected matching devices not to trigger recreate")
	}
}

func TestDualDRMSysfsDetectionPinsIGPUToJellyfinAndDGPUToLlama(t *testing.T) {
	devDir := t.TempDir() // Empty /dev simulates container without host /dev mount.
	sysDir := t.TempDir()
	for node, vendor := range map[string]string{
		"renderD128": "0x1002\n", // AMD Vega iGPU
		"renderD129": "0x8086\n", // Intel Arc A770 dGPU
	} {
		dir := filepath.Join(sysDir, "class", "drm", node, "device")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte(vendor), 0644); err != nil {
			t.Fatalf("write vendor %s: %v", node, err)
		}
	}

	opts := HardwareProbeOptions{DevRoot: devDir, SysfsRoot: sysDir, ProcRoot: t.TempDir()}
	jfHW := DetectHardwareAcceleration(opts)
	if jfHW.VaapiDevice != "/dev/dri/renderD128" || jfHW.Type != HWAccelVAAPI || !jfHW.IsHybrid {
		t.Fatalf("expected Jellyfin pinned to AMD iGPU renderD128 (VAAPI, hybrid), got %+v", jfHW)
	}
	llamaHW, isGPU := DetectLlamaHardware(opts)
	if !isGPU || llamaHW.VaapiDevice != "/dev/dri/renderD129" || !llamaHW.IsHybrid {
		t.Fatalf("expected Llama pinned to Intel Arc dGPU renderD129 (hybrid), got %+v isGPU=%v", llamaHW, isGPU)
	}
}

func TestSplitIGPUAndDGPU_ReversedRenderOrder(t *testing.T) {
	// Even when the discrete GPU gets renderD128 and the iGPU gets renderD129,
	// topology depth & boot_vga must still assign iGPU -> Jellyfin and dGPU -> Llama/transcode.
	nodes := []drmRenderNode{
		{Name: "renderD128", Vendor: "0x8086", PCIDepth: 4, BootVGA: false}, // dGPU behind PCIe switch
		{Name: "renderD129", Vendor: "0x1002", PCIDepth: 2, BootVGA: true},  // APU iGPU
	}
	igpu, dgpu := splitIGPUAndDGPU(nodes)
	if igpu.Name != "renderD129" {
		t.Fatalf("expected iGPU=renderD129, got %+v", igpu)
	}
	if dgpu.Name != "renderD128" {
		t.Fatalf("expected dGPU=renderD128, got %+v", dgpu)
	}
}
