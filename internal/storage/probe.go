package storage

import (
	"bufio"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"sovereign/internal/store"
)

// Storage overall status levels
const (
	StatusLevelOK            = "ok"
	StatusLevelDegraded      = "degraded"
	StatusLevelNotConfigured = "not_configured"
)

// Storage pool types
const (
	PoolTypeLocal  = "local"
	PoolTypeNAS    = "nas"
	PoolTypeHybrid = "hybrid"
	PoolTypeNone   = "none"
)

// MountedVolume describes an active filesystem mount relevant to Sovereign storage.
type MountedVolume struct {
	MountPoint     string `json:"mount_point"`
	Source         string `json:"source"`
	FSType         string `json:"fs_type"`
	IsNetwork      bool   `json:"is_network"`
	TotalBytes     uint64 `json:"total_bytes,omitempty"`
	AvailableBytes uint64 `json:"available_bytes,omitempty"`
	UsedBytes      uint64 `json:"used_bytes,omitempty"`
}

// StorageStatusResponse represents the complete storage telemetry and status payload.
type StorageStatusResponse struct {
	Status         string            `json:"status"` // "ok", "degraded", "not_configured"
	PoolType       string            `json:"pool_type"` // "local", "nas", "hybrid", "none"
	MountPoint     string            `json:"mount_point"`
	TotalBytes     uint64            `json:"total_bytes"`
	AvailableBytes uint64            `json:"available_bytes"`
	UsedBytes      uint64            `json:"used_bytes"`
	LocalPool      *StorageLocalPool `json:"local_pool,omitempty"`
	NAS            *StorageNASStatus `json:"nas,omitempty"`
	Mounts         []MountedVolume   `json:"mounts,omitempty"`
}

// StorageProbe monitors the health of storage pools and mounted network shares.
type StorageProbe struct {
	diskOps         DiskOps
	nasOps          NASOps
	db              *store.DB
	dataDir         string
	logger          *slog.Logger
	interval        time.Duration
	mu              sync.RWMutex
	currentStatus   StorageStatusResponse
	activeNASConfig *NASConfig
	activeLocalPool *StorageLocalPool
	stopCh          chan struct{}
	running         bool
}

// NewStorageProbe initializes the storage health probe.
func NewStorageProbe(dataDir string, db *store.DB, diskOps DiskOps, nasOps NASOps, logger *slog.Logger) *StorageProbe {
	if logger == nil {
		logger = slog.Default()
	}
	if diskOps == nil {
		diskOps = NewDefaultDiskOps(logger)
	}
	if nasOps == nil {
		nasOps = NewDefaultNASOps(logger)
	}

	sp := &StorageProbe{
		diskOps:  diskOps,
		nasOps:   nasOps,
		db:       db,
		dataDir:  dataDir,
		logger:   logger,
		interval: 5 * time.Second,
		stopCh:   make(chan struct{}),
		currentStatus: StorageStatusResponse{
			Status:     StatusLevelNotConfigured,
			PoolType:   PoolTypeNone,
			MountPoint: dataDir,
			NAS: &StorageNASStatus{
				Configured: false,
				Status:     NASStatusDisconnected,
				Message:    "No network storage configured",
			},
		},
	}

	return sp
}

// SetInterval configures the periodic probe interval (useful for tests).
func (p *StorageProbe) SetInterval(d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.interval = d
}

// SetActiveNASConfig sets the current active NAS configuration for probing.
func (p *StorageProbe) SetActiveNASConfig(cfg *NASConfig) {
	p.mu.Lock()
	p.activeNASConfig = cfg
	p.mu.Unlock()
}

// SetActiveLocalPool sets the current active local storage pool.
func (p *StorageProbe) SetActiveLocalPool(pool *StorageLocalPool) {
	p.mu.Lock()
	p.activeLocalPool = pool
	p.mu.Unlock()
}

// Start begins the periodic probing loop in a background goroutine.
func (p *StorageProbe) Start(ctx context.Context) {
	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return
	}
	p.running = true
	interval := p.interval
	stopCh := p.stopCh
	p.mu.Unlock()

	// Initial probe execution
	p.ProbeOnce(ctx)

	go func() {
		defer func() {
			p.mu.Lock()
			p.running = false
			p.mu.Unlock()
			if r := recover(); r != nil {
				p.logger.Error("recovered from storage probe panic", "panic", r)
			}
		}()

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-ticker.C:
				probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				p.ProbeOnce(probeCtx)
				cancel()
			}
		}
	}()
}

// Stop stops the background probe loop.
func (p *StorageProbe) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running {
		p.running = false
		close(p.stopCh)
		p.stopCh = make(chan struct{})
	}
}

// ProbeOnce runs a single storage and NAS reachability verification pass.
// Invariant: This method must never panic or crash the supervisor daemon.
func (p *StorageProbe) ProbeOnce(ctx context.Context) StorageStatusResponse {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("recovered from storage ProbeOnce panic", "panic", r)
		}
	}()

	p.mu.Lock()
	// Try loading NAS config from DB if not already set
	if p.activeNASConfig == nil && p.db != nil {
		if cfg, err := LoadNASConfig(ctx, p.db); err == nil && cfg != nil {
			p.activeNASConfig = cfg
		}
	}
	nasCfg := p.activeNASConfig
	localPool := p.activeLocalPool
	p.mu.Unlock()

	var nasStatus *StorageNASStatus
	nasDegraded := false

	if nasCfg != nil {
		nasStatus = &StorageNASStatus{
			Configured: true,
			Type:       nasCfg.Type,
			Host:       nasCfg.Host,
			Share:      nasCfg.Share,
			Username:   nasCfg.Username,
			MountPoint: nasCfg.MountPoint,
		}

		// Invariant: password never returned in plaintext, redacted as "***"
		if nasCfg.Password != "" {
			nasStatus.Password = "***"
		}

		// Perform network accessibility check outside lock
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := p.nasOps.CheckAccessibility(checkCtx, *nasCfg)
		cancel()

		p.mu.RLock()
		prevNASStatus := ""
		if p.currentStatus.NAS != nil {
			prevNASStatus = p.currentStatus.NAS.Status
		}
		p.mu.RUnlock()

		if err != nil {
			nasDegraded = true
			nasStatus.Status = NASStatusDegraded
			nasStatus.Message = ConsumerNASDegradedMsg
			if prevNASStatus != NASStatusDegraded {
				p.logger.Warn("network storage share temporarily disconnected, transitioning to degraded status",
					"host", nasCfg.Host,
					"share", nasCfg.Share,
					"error", err)
			}
		} else {
			if prevNASStatus == NASStatusDegraded {
				p.logger.Info("network storage share reconnected",
					"host", nasCfg.Host,
					"share", nasCfg.Share)
			}
			nasStatus.Status = NASStatusConnected
			nasStatus.Message = "Connected"
		}
	} else {
		nasStatus = &StorageNASStatus{
			Configured: false,
			Status:     NASStatusDisconnected,
			Message:    "No network storage configured",
		}
	}

	// Calculate overall pool type and status
	poolType := PoolTypeNone
	if localPool != nil && nasStatus.Configured {
		poolType = PoolTypeHybrid
	} else if localPool != nil {
		poolType = PoolTypeLocal
	} else if nasStatus.Configured {
		poolType = PoolTypeNAS
	}

	overallStatus := StatusLevelOK
	if poolType == PoolTypeNone {
		overallStatus = StatusLevelNotConfigured
	} else if nasDegraded {
		overallStatus = StatusLevelDegraded
	}

	// Fetch filesystem usage statistics for dataDir outside lock
	total, avail, used, err := p.diskOps.GetDiskUsage(p.dataDir)
	if err != nil {
		p.logger.Debug("unable to retrieve disk usage", "dir", p.dataDir, "error", err)
	}
	mounts := discoverMountedVolumes(p.dataDir, nasDegraded, p.diskOps)

	p.mu.Lock()
	p.currentStatus = StorageStatusResponse{
		Status:         overallStatus,
		PoolType:       poolType,
		MountPoint:     p.dataDir,
		TotalBytes:     total,
		AvailableBytes: avail,
		UsedBytes:      used,
		LocalPool:      localPool,
		NAS:            nasStatus,
		Mounts:         mounts,
	}
	res := p.currentStatus
	p.mu.Unlock()

	return res
}

func isNetworkFSType(fsType string) bool {
	switch strings.ToLower(strings.TrimSpace(fsType)) {
	case "cifs", "smb", "smb3", "nfs", "nfs4", "sshfs", "fuse.sshfs":
		return true
	default:
		return false
	}
}

func unescapeMountField(s string) string {
	r := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	return r.Replace(s)
}

func discoverMountedVolumes(dataDir string, nasDegraded bool, diskOps DiskOps) []MountedVolume {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()

	cleanData := filepath.Clean(dataDir)
	prefix := cleanData + string(filepath.Separator)
	byMount := make(map[string]MountedVolume)

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		src := unescapeMountField(fields[0])
		mp := filepath.Clean(unescapeMountField(fields[1]))
		fsType := fields[2]
		if mp != cleanData && !strings.HasPrefix(mp, prefix) && mp != "/" {
			continue
		}
		byMount[mp] = MountedVolume{
			MountPoint: mp,
			Source:     src,
			FSType:     fsType,
			IsNetwork:  isNetworkFSType(fsType),
		}
	}

	keys := make([]string, 0, len(byMount))
	for k := range byMount {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]MountedVolume, 0, len(keys))
	for _, k := range keys {
		mv := byMount[k]
		if diskOps != nil && !(mv.IsNetwork && nasDegraded) {
			if t, a, u, uErr := diskOps.GetDiskUsage(mv.MountPoint); uErr == nil {
				mv.TotalBytes = t
				mv.AvailableBytes = a
				mv.UsedBytes = u
			}
		}
		out = append(out, mv)
	}
	return out
}

// GetStatus returns the current storage telemetry snapshot.
func (p *StorageProbe) GetStatus() StorageStatusResponse {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.currentStatus
}
