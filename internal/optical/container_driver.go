package optical

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ContainerExecFunc executes a command inside the isolated sovereign-ripper spoke container.
type ContainerExecFunc func(ctx context.Context, cmd []string) (stdout, stderr string, err error)

// BYOLibReporter can be implemented by an OpticalDriver to report whether a user-supplied
// local decryption library (e.g., libdvdcss.so.2) is present inside the ripper mount.
type BYOLibReporter interface {
	HasBYOLib() bool
}

var safeMediaNameRegex = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func sanitizeOutputName(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, " ", "_")
	s = safeMediaNameRegex.ReplaceAllString(s, "_")
	s = strings.Trim(s, "._-")
	if s == "" {
		return "ripped_movie"
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// ContainerOpticalDriver delegates optical drive probing, ejecting, DVD backup, and lossless
// MKV remuxing to the isolated sovereign-ripper container so sovereign-daemon never touches
// host block devices or runs media parsers directly.
type ContainerOpticalDriver struct {
	devicePath string
	moviesDir  string
	execFn     ContainerExecFunc
	logger     *slog.Logger
	fallback   OpticalDriver

	mu           sync.RWMutex
	trayOpen     bool
	byoLibActive bool
}

// NewContainerOpticalDriver constructs a ContainerOpticalDriver with an optional fallback
// driver (used only if container execution is unavailable in local dev/unit tests).
func NewContainerOpticalDriver(devicePath, dataDir string, execFn ContainerExecFunc, logger *slog.Logger, fallback OpticalDriver) *ContainerOpticalDriver {
	if devicePath == "" {
		devicePath = "/dev/sr0"
	}
	if dataDir == "" {
		dataDir = "/data"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &ContainerOpticalDriver{
		devicePath: devicePath,
		moviesDir:  filepath.Join(dataDir, "media", "movies"),
		execFn:     execFn,
		logger:     logger,
		fallback:   fallback,
	}
}

// HasBYOLib reports whether a user-supplied local libdvdcss library was detected on the last probe.
func (d *ContainerOpticalDriver) HasBYOLib() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.byoLibActive
}

// GetDriveStatus probes /dev/sr0 and BYO library presence inside sovereign-ripper.
func (d *ContainerOpticalDriver) GetDriveStatus(ctx context.Context) (DriveStatus, error) {
	if d.execFn == nil {
		if d.fallback != nil {
			return d.fallback.GetDriveStatus(ctx)
		}
		return DriveStatus{DevicePath: d.devicePath, DriveReady: false}, nil
	}

	if !srDeviceRegex.MatchString(d.devicePath) {
		return DriveStatus{DevicePath: d.devicePath, DriveReady: false}, fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}

	devName := filepath.Base(d.devicePath)
	probeScript := `
if [ -e "$1" ]; then echo "READY"; fi
if ls /opt/ripper/lib/*libdvdcss* >/dev/null 2>&1; then echo "BYO_CSS"; fi
cat "/sys/class/block/$2/size" 2>/dev/null || echo "0"
`
	stdout, _, err := d.execFn(ctx, []string{"sh", "-c", probeScript, "sh", d.devicePath, devName})
	if err != nil {
		// Ripper add-on container is not running (expected when disabled/not installed).
		d.mu.Lock()
		d.byoLibActive = false
		d.mu.Unlock()
		return DriveStatus{DevicePath: d.devicePath, DriveReady: false}, nil
	}

	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	ready := false
	byo := false
	var sizeBytes int64
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		switch line {
		case "READY":
			ready = true
		case "BYO_CSS":
			byo = true
		default:
			if sectors, pErr := strconv.ParseInt(line, 10, 64); pErr == nil && sectors > 0 {
				sizeBytes = sectors * 512
			}
		}
	}

	d.mu.Lock()
	d.byoLibActive = byo
	trayOpen := d.trayOpen
	d.mu.Unlock()

	if !ready {
		return DriveStatus{DevicePath: d.devicePath, DriveReady: false, TrayOpen: trayOpen}, nil
	}

	status := DriveStatus{
		DevicePath: d.devicePath,
		DriveReady: true,
		TrayOpen:   trayOpen,
	}

	blkidOut, _, blkidErr := d.execFn(ctx, []string{"blkid", "-c", "/dev/null", "-o", "export", d.devicePath})
	if blkidErr != nil {
		// USB optical drives can report a placeholder sysfs size even when the tray is empty.
		// Verify actual media presence before classifying as an Audio CD (CD-DA has no filesystem).
		if _, _, medErr := d.execFn(ctx, []string{"blockdev", "--getsize64", d.devicePath}); medErr == nil && sizeBytes > 0 {
			d.mu.Lock()
			d.trayOpen = false
			d.mu.Unlock()
			status.TrayOpen = false
			status.Disc = DiscInfo{
				Inserted:  true,
				DiscType:  DiscTypeCD,
				Label:     "Audio CD",
				ID:        fmt.Sprintf("cdda_%s", devName),
				SizeBytes: sizeBytes,
			}
			return status, nil
		}
		status.Disc = DiscInfo{Inserted: false, DiscType: DiscTypeNone}
		return status, nil
	}

	const dvdMaxBytes int64 = 10 * 1024 * 1024 * 1024
	disc := parseBlkidOutput(blkidOut)
	disc.SizeBytes = sizeBytes
	if disc.DiscType == DiscTypeDVD && sizeBytes > dvdMaxBytes {
		disc.DiscType = DiscTypeBluray
	}
	disc.Inserted = true

	d.mu.Lock()
	d.trayOpen = false
	d.mu.Unlock()
	status.TrayOpen = false
	status.Disc = disc
	return status, nil
}

// Eject opens the optical drive tray inside sovereign-ripper.
func (d *ContainerOpticalDriver) Eject(ctx context.Context) error {
	if d.execFn == nil {
		if d.fallback != nil {
			return d.fallback.Eject(ctx)
		}
		return fmt.Errorf("optical ripper add-on is not running")
	}
	if !srDeviceRegex.MatchString(d.devicePath) {
		return fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}
	if _, stderr, err := d.execFn(ctx, []string{"eject", d.devicePath}); err != nil {
		d.logger.Warn("container eject failed", "device", d.devicePath, "stderr", strings.TrimSpace(stderr), "error", err)
		return fmt.Errorf("eject failed: %w", err)
	}
	d.mu.Lock()
	d.trayOpen = true
	d.mu.Unlock()
	return nil
}

// CloseTray closes the optical drive tray inside sovereign-ripper.
func (d *ContainerOpticalDriver) CloseTray(ctx context.Context) error {
	if d.execFn == nil {
		if d.fallback != nil {
			return d.fallback.CloseTray(ctx)
		}
		return fmt.Errorf("optical ripper add-on is not running")
	}
	if !srDeviceRegex.MatchString(d.devicePath) {
		return fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}
	if _, stderr, err := d.execFn(ctx, []string{"eject", "-t", d.devicePath}); err != nil {
		d.logger.Warn("container close tray failed", "device", d.devicePath, "stderr", strings.TrimSpace(stderr), "error", err)
		return fmt.Errorf("close tray failed: %w", err)
	}
	d.mu.Lock()
	d.trayOpen = false
	d.mu.Unlock()
	return nil
}

// RipDisc runs dvdbackup + lossless ffmpeg MKV remuxing inside sovereign-ripper for DVDs,
// writing the final playable file atomically into /data/media/movies/<label>.mkv.
func (d *ContainerOpticalDriver) RipDisc(ctx context.Context, disc DiscInfo, destDir string, progressCb func(percent float64)) error {
	if d.execFn == nil {
		if d.fallback != nil {
			return d.fallback.RipDisc(ctx, disc, destDir, progressCb)
		}
		return fmt.Errorf("optical ripper add-on is not running")
	}
	if !srDeviceRegex.MatchString(d.devicePath) {
		return fmt.Errorf("invalid optical block device path: %q", d.devicePath)
	}

	baseName := disc.Label
	if strings.TrimSpace(baseName) == "" {
		baseName = disc.ID
	}
	outName := sanitizeOutputName(baseName)

	if disc.DiscType == DiscTypeDVD {
		if progressCb != nil {
			progressCb(5)
		}
		targetMKV := filepath.Join(d.moviesDir, outName+".mkv")
		partMKV := filepath.Join(d.moviesDir, "."+outName+".part.mkv")

		// Stage with dvdbackup (uses BYO libdvdcss in /opt/ripper/lib if present), then remux main title VOBs to MKV.
		ripScript := `
set -eu
dev="$1"
stage="$2"
part="$3"
final="$4"
mkdir -p "$stage" "$(dirname "$final")"
rm -rf "$stage/disc"
LD_LIBRARY_PATH="/opt/ripper/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" dvdbackup -M -i "$dev" -o "$stage" -n disc
vts_dir="$stage/disc/VIDEO_TS"
[ -d "$vts_dir" ] || { echo "VIDEO_TS directory missing after dvdbackup" >&2; exit 2; }
# Select the title set with the largest total VOB size (excluding menu VTS_XX_0.VOB).
best_prefix=""
best_size=0
for f in "$vts_dir"/VTS_[0-9][0-9]_1.VOB; do
  [ -e "$f" ] || continue
  base="$(basename "$f")"
  prefix="${base%_1.VOB}"
  total=0
  for seg in "$vts_dir/${prefix}"_[1-9].VOB; do
    [ -e "$seg" ] || continue
    sz="$(wc -c < "$seg")"
    total=$((total + sz))
  done
  if [ "$total" -gt "$best_size" ]; then
    best_size="$total"
    best_prefix="$prefix"
  fi
done
[ -n "$best_prefix" ] || { echo "No main DVD title VOBs found" >&2; exit 3; }
concat_list=""
for seg in "$vts_dir/${best_prefix}"_[1-9].VOB; do
  [ -e "$seg" ] || continue
  if [ -z "$concat_list" ]; then
    concat_list="$seg"
  else
    concat_list="${concat_list}|${seg}"
  fi
done
ffmpeg -y -nostdin -loglevel error -i "concat:${concat_list}" -c copy -map 0 "$part"
[ -s "$part" ] || { echo "Remuxed MKV output is empty" >&2; exit 4; }
mv "$part" "$final"
rm -rf "$stage/disc"
`
		d.logger.Info("starting DVD backup and MKV remux in sovereign-ripper", "device", d.devicePath, "target", targetMKV)
		stopPoll := make(chan struct{})
		pollDone := make(chan struct{})
		if progressCb != nil && disc.SizeBytes > 0 {
			go func() {
				defer close(pollDone)
				const maxConsecutivePollFailures = 2
				failures := 0
				ticker := time.NewTicker(15 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-stopPoll:
						return
					case <-ctx.Done():
						return
					case <-ticker.C:
						pCtx, pCancel := context.WithTimeout(ctx, 10*time.Second)
						// Guard against stacked D-state `du` processes on slow/stalled CIFS shares
						// using a non-blocking lockfile + timeout inside the container.
						out, _, pErr := d.execFn(pCtx, []string{
							"sh", "-c",
							`flock -n /tmp/sovereign-rip-du.lock timeout 8 du -sb "$1/disc" 2>/dev/null | cut -f1 || true`,
							"sh", destDir,
						})
						pCancel()
						if pErr != nil {
							failures++
							if failures >= maxConsecutivePollFailures {
								d.logger.Warn("stopping DVD rip progress polling after consecutive timeouts (avoiding stalled filesystem probes)", "failures", failures)
								return
							}
							continue
						}
						failures = 0
						written, nErr := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
						if nErr != nil || written <= 0 {
							continue
						}
						pct := 5.0 + (float64(written)/float64(disc.SizeBytes))*85.0
						if pct > 92.0 {
							pct = 92.0
						}
						progressCb(pct)
					}
				}
			}()
		} else {
			close(pollDone)
		}

		_, stderr, err := d.execFn(ctx, []string{"sh", "-c", ripScript, "sh", d.devicePath, destDir, partMKV, targetMKV})
		close(stopPoll)
		select {
		case <-pollDone:
		case <-time.After(2 * time.Second):
		}
		if err != nil {
			d.logger.Error("container DVD rip failed", "stderr", strings.TrimSpace(stderr), "error", err)
			return fmt.Errorf("DVD rip failed: %w", err)
		}
		if progressCb != nil {
			progressCb(100)
		}
		d.logger.Info("DVD ripped and remuxed to Jellyfin movies directory", "target", targetMKV)
		return nil
	}

	// Non-DVD fallback: raw image / audio track capture inside sovereign-ripper.
	destFile := filepath.Join(destDir, "disc.iso")
	if disc.DiscType == DiscTypeCD {
		destFile = filepath.Join(destDir, "track01.cdda")
	}
	if progressCb != nil {
		progressCb(5)
	}
	rawScript := `set -eu; mkdir -p "$2"; dd if="$1" of="$3" bs=1M status=none`
	_, stderr, err := d.execFn(ctx, []string{"sh", "-c", rawScript, "sh", d.devicePath, destDir, destFile})
	if err != nil {
		d.logger.Error("container raw disc read failed", "stderr", strings.TrimSpace(stderr), "error", err)
		return fmt.Errorf("disc read failed: %w", err)
	}
	if progressCb != nil {
		progressCb(100)
	}
	return nil
}
