package supervisor

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sovereign/internal/fsutil"
)

// Optical ripper add-on spoke constants.
const (
	ServiceRipper        = "ripper"
	ImageRipper          = "sovereign-ripper:1.0.0-rc.20"
	MemLimitRipper       = int64(1024 * 1024 * 1024) // 1024 MiB
	MemReservationRipper = int64(256 * 1024 * 1024)  // 256 MiB
)

// RipperProvisionResult holds runtime configuration for the optional optical ripper spoke.
type RipperProvisionResult struct {
	ServiceID string
	Env       map[string]string
	Devices   []string
	HasBYOLib bool
}

// RipperProvisioner prepares directories, optional BYO decryption library path,
// and dynamic host optical device bindings for sovereign-ripper.
// Sovereign never bundles libdvdcss; users may optionally place local libraries
// inside /data/state/services/ripper/lib (mounted read-only at /opt/ripper/lib).
type RipperProvisioner struct {
	dataDir string
	devRoot string
	sysRoot string
	logger  *slog.Logger
}

// NewRipperProvisioner constructs a RipperProvisioner.
func NewRipperProvisioner(dataDir string, logger *slog.Logger) *RipperProvisioner {
	if dataDir == "" {
		dataDir = "/data"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &RipperProvisioner{
		dataDir: dataDir,
		devRoot: "/dev",
		sysRoot: "/sys",
		logger:  logger,
	}
}

// Provision ensures ripper staging/state directories exist and detects optical devices on the host.
func (p *RipperProvisioner) Provision(_ context.Context) (*RipperProvisionResult, error) {
	dirs := []string{
		filepath.Join(p.dataDir, "media", "staging", "discs"),
		filepath.Join(p.dataDir, "state", "services", "ripper", "lib"),
		filepath.Join(p.dataDir, "state", "keys"),
	}
	for _, dir := range dirs {
		if err := fsutil.MkdirAllSafe(dir, 0755); err != nil {
			p.logger.Error("failed to create ripper directory", "dir", dir, "error", err)
			return nil, fmt.Errorf("failed to create ripper directory %s: %w", dir, err)
		}
	}

	byoLibDir := filepath.Join(p.dataDir, "state", "services", "ripper", "lib")
	hasBYOLib := false
	if entries, err := os.ReadDir(byoLibDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.Contains(strings.ToLower(e.Name()), "libdvdcss") {
				hasBYOLib = true
				break
			}
		}
	}

	devices := detectOpticalDevices(p.devRoot, p.sysRoot)
	if len(devices) == 0 {
		p.logger.Info("no host optical devices detected for sovereign-ripper; starting without device passthrough")
	} else {
		p.logger.Info("detected host optical devices for sovereign-ripper", "devices", devices, "byo_lib", hasBYOLib)
	}

	return &RipperProvisionResult{
		ServiceID: ServiceRipper,
		Env: map[string]string{
			"LD_LIBRARY_PATH": "/opt/ripper/lib",
			"SOVEREIGN_BYO_CSS": fmt.Sprintf("%t", hasBYOLib),
		},
		Devices:   devices,
		HasBYOLib: hasBYOLib,
	}, nil
}

// detectOpticalDevices scans /dev and /sys/class/{block,scsi_generic} for sr* and sg* optical nodes.
// Scanning sysfs is essential inside sovereign-daemon because Docker exposes /sys even when host /dev is not mounted.
func detectOpticalDevices(devRoot, sysRoot string) []string {
	seen := make(map[string]bool)
	add := func(name string) {
		if (strings.HasPrefix(name, "sr") && len(name) > 2 && isDigits(name[2:])) ||
			(strings.HasPrefix(name, "sg") && len(name) > 2 && isDigits(name[2:])) {
			path := filepath.Join("/dev", name)
			seen[path+":"+path+":rwm"] = true
		}
	}

	if entries, err := os.ReadDir(devRoot); err == nil {
		for _, entry := range entries {
			add(entry.Name())
		}
	}
	if sysRoot != "" {
		for _, sub := range []string{
			filepath.Join(sysRoot, "class", "block"),
			filepath.Join(sysRoot, "class", "scsi_generic"),
		} {
			if entries, err := os.ReadDir(sub); err == nil {
				for _, entry := range entries {
					add(entry.Name())
				}
			}
		}
	}

	found := make([]string, 0, len(seen))
	for d := range seen {
		found = append(found, d)
	}
	sort.Strings(found)
	return found
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}
