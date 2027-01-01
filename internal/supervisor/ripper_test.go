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
