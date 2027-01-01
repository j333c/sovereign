package optical

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// DiscType classifies the optical media type.
type DiscType string

const (
	DiscTypeNone    DiscType = "none"
	DiscTypeCD      DiscType = "cd"
	DiscTypeDVD     DiscType = "dvd"
	DiscTypeBluray  DiscType = "bluray"
	DiscTypeUnknown DiscType = "unknown"
)

// DiscInfo contains metadata regarding an inserted optical disc.
type DiscInfo struct {
	Inserted  bool     `json:"inserted"`
	DiscType  DiscType `json:"disc_type"`
	Label     string   `json:"label"`
	ID        string   `json:"id"`
	Encrypted bool     `json:"encrypted"`
	SizeBytes int64    `json:"size_bytes"`
}

// DriveStatus contains the current hardware status of the optical drive.
type DriveStatus struct {
	DevicePath string   `json:"device_path"`
	DriveReady bool     `json:"drive_ready"`
	TrayOpen   bool     `json:"tray_open"`
	Disc       DiscInfo `json:"disc"`
}

// OpticalDriver defines the hardware operations interface for optical drive management and disc reading.
type OpticalDriver interface {
	GetDriveStatus(ctx context.Context) (DriveStatus, error)
	Eject(ctx context.Context) error
	CloseTray(ctx context.Context) error
	RipDisc(ctx context.Context, disc DiscInfo, destDir string, progressCb func(percent float64)) error
}

// Driver is an alias for OpticalDriver.
type Driver = OpticalDriver

var srDeviceRegex = regexp.MustCompile(`^/dev/sr[0-9]+$`)

// LinuxOpticalDriver implements OpticalDriver using standard Linux block interfaces and safe CLI tools.
type LinuxOpticalDriver struct {
	devicePath string
	logger     *slog.Logger
	mu         sync.Mutex
	trayOpen   bool
}

// NewLinuxOpticalDriver creates a LinuxOpticalDriver for the specified device path (e.g. /dev/sr0).
func NewLinuxOpticalDriver(devicePath string, logger *slog.Logger) *LinuxOpticalDriver {
	if devicePath == "" {
		devicePath = "/dev/sr0"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &LinuxOpticalDriver{
		devicePath: devicePath,
		logger:     logger,
	}
}

// GetDriveStatus checks hardware optical drive availability and queries disc presence and metadata.
func (d *LinuxOpticalDriver) GetDriveStatus(ctx context.Context) (DriveStatus, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Boundary validation: verify device path is a standard optical block device.
	if !srDeviceRegex.MatchString(d.devicePath) {
		return DriveStatus{
			DevicePath: d.devicePath,
			DriveReady: false,
		}, fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}

	if _, err := os.Stat(d.devicePath); err != nil {
		// Drive hardware not attached or not accessible
		return DriveStatus{
			DevicePath: d.devicePath,
			DriveReady: false,
			TrayOpen:   d.trayOpen,
		}, nil
	}

	status := DriveStatus{
		DevicePath: d.devicePath,
		DriveReady: true,
		TrayOpen:   d.trayOpen,
	}

	const dvdMaxBytes int64 = 10 * 1024 * 1024 * 1024 // ~10 GiB separates dual-layer DVD-9 from BD-25

	devName := filepath.Base(d.devicePath)
	var discSizeBytes int64
	if rawSize, sErr := os.ReadFile(fmt.Sprintf("/sys/class/block/%s/size", devName)); sErr == nil {
		if sectors, pErr := strconv.ParseInt(strings.TrimSpace(string(rawSize)), 10, 64); pErr == nil && sectors > 0 {
			discSizeBytes = sectors * 512
		}
	}

	// Probe disc presence using blkid with boundary protection
	cmd := exec.CommandContext(ctx, "blkid", "-c", "/dev/null", "-o", "export", d.devicePath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// blkid returned non-zero. Check sysfs to see if an Audio CD (CD-DA with no filesystem) is present
		if discSizeBytes > 0 {
			disc := DiscInfo{
				Inserted:  true,
				DiscType:  DiscTypeCD,
				Label:     "Audio CD",
				ID:        fmt.Sprintf("cdda_%s", devName),
				SizeBytes: discSizeBytes,
			}
			d.trayOpen = false
			status.TrayOpen = false
			status.Disc = disc
			return status, nil
		}

		// No readable media or tray empty
		status.Disc = DiscInfo{
			Inserted: false,
			DiscType: DiscTypeNone,
		}
		return status, nil
	}

	disc := parseBlkidOutput(string(out))
	disc.SizeBytes = discSizeBytes
	if disc.DiscType == DiscTypeDVD && discSizeBytes > dvdMaxBytes {
		disc.DiscType = DiscTypeBluray
	}
	disc.Inserted = true
	d.trayOpen = false
	status.TrayOpen = false
	status.Disc = disc

	return status, nil
}

// parseBlkidOutput parses the exported key-value pairs from `blkid -o export`.
func parseBlkidOutput(output string) DiscInfo {
	disc := DiscInfo{
		DiscType: DiscTypeUnknown,
	}
	var fsType string

	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "LABEL=") {
			disc.Label = strings.TrimPrefix(line, "LABEL=")
		} else if strings.HasPrefix(line, "UUID=") {
			disc.ID = strings.TrimPrefix(line, "UUID=")
		} else if strings.HasPrefix(line, "TYPE=") {
			fsType = strings.ToLower(strings.TrimPrefix(line, "TYPE="))
		} else if strings.HasPrefix(line, "SEC_TYPE=") {
			if strings.Contains(strings.ToLower(line), "aacs") {
				disc.Encrypted = true
			}
		}
	}

	upperOutput := strings.ToUpper(output)
	if strings.Contains(upperOutput, "AACS") || strings.Contains(upperOutput, "ENCRYPTED=1") {
		disc.Encrypted = true
	}

	switch fsType {
	case "iso9660":
		disc.DiscType = DiscTypeDVD
	case "udf":
		// Most commercial movie DVDs use UDF; only classify as Blu-ray when explicit BD/AACS markers are present.
		hasBDMarker := strings.Contains(upperOutput, "AACS") ||
			strings.Contains(upperOutput, "BLURAY") ||
			strings.Contains(upperOutput, "BDMV") ||
			strings.Contains(upperOutput, "BD-ROM") ||
			strings.Contains(upperOutput, "_BD") ||
			strings.Contains(upperOutput, "ENCRYPTED=1")
		if hasBDMarker {
			disc.DiscType = DiscTypeBluray
			if strings.Contains(upperOutput, "AACS") || strings.Contains(upperOutput, "ENCRYPTED") || strings.Contains(upperOutput, "_BD") {
				disc.Encrypted = true
			}
		} else {
			disc.DiscType = DiscTypeDVD
		}
	default:
		if disc.Label != "" {
			disc.DiscType = DiscTypeDVD
		} else {
			disc.DiscType = DiscTypeCD
		}
	}

	if disc.ID == "" {
		if disc.Label != "" {
			disc.ID = strings.ToLower(strings.ReplaceAll(disc.Label, " ", "_"))
		} else if disc.DiscType == DiscTypeCD {
			disc.ID = "audio_cd"
		}
	}

	return disc
}

// Eject sends the hardware eject signal to the optical drive.
func (d *LinuxOpticalDriver) Eject(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if !srDeviceRegex.MatchString(d.devicePath) {
		return fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}

	d.logger.Info("ejecting optical drive tray", "device", d.devicePath)
	cmd := exec.CommandContext(ctx, "eject", d.devicePath)
	if out, err := cmd.CombinedOutput(); err != nil {
		d.logger.Warn("eject command returned error", "device", d.devicePath, "error", err, "output", string(out))
		return fmt.Errorf("eject failed: %w", err)
	}
	d.trayOpen = true
	return nil
}

// CloseTray attempts to close the hardware optical drive tray.
func (d *LinuxOpticalDriver) CloseTray(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if !srDeviceRegex.MatchString(d.devicePath) {
		return fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}

	d.logger.Info("closing optical drive tray", "device", d.devicePath)
	cmd := exec.CommandContext(ctx, "eject", "-t", d.devicePath)
	if out, err := cmd.CombinedOutput(); err != nil {
		d.logger.Warn("eject -t command returned error", "device", d.devicePath, "error", err, "output", string(out))
		return fmt.Errorf("close tray failed: %w", err)
	}
	d.trayOpen = false
	return nil
}

// RipDisc performs reading from the physical optical device to the staging directory.
func (d *LinuxOpticalDriver) RipDisc(ctx context.Context, disc DiscInfo, destDir string, progressCb func(percent float64)) error {
	if !srDeviceRegex.MatchString(d.devicePath) {
		return fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("failed to create staging directory: %w", err)
	}

	destFile := filepath.Join(destDir, "disc.iso")
	if disc.DiscType == DiscTypeCD {
		destFile = filepath.Join(destDir, "track01.cdda")
	}
	d.logger.Info("starting optical disc rip to staging", "device", d.devicePath, "dest", destFile)

	// Stream read with bounded buffer and cancellation support
	in, err := os.Open(d.devicePath)
	if err != nil {
		return fmt.Errorf("failed to open optical device for reading: %w", err)
	}
	defer in.Close()

	out, err := os.OpenFile(destFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("failed to open staging destination file: %w", err)
	}
	defer out.Close()

	buf := make([]byte, 1024*1024) // 1MB buffer
	var totalRead int64

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, rErr := in.Read(buf)
		if n > 0 {
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				return fmt.Errorf("write error during disc ripping: %w", wErr)
			}
			totalRead += int64(n)
			if disc.SizeBytes > 0 && progressCb != nil {
				pct := float64(totalRead) / float64(disc.SizeBytes) * 100.0
				if pct > 100.0 {
					pct = 100.0
				}
				progressCb(pct)
			}
		}
		if rErr != nil {
			if errors.Is(rErr, os.ErrClosed) || rErr.Error() == "EOF" {
				break
			}
			return fmt.Errorf("read error from optical device: %w", rErr)
		}
	}

	if progressCb != nil {
		progressCb(100.0)
	}
	return nil
}
