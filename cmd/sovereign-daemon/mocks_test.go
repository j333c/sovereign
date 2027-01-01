package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"sovereign/internal/enrichment"
	"sovereign/internal/hardware"
	"sovereign/internal/optical"
	"sovereign/internal/supervisor"
	"sovereign/internal/transcode"
)

func mockContainerName(name string) string {
	if len(name) >= 10 && name[:10] == "sovereign-" {
		return name
	}
	return "sovereign-" + name
}

type mockRuntimeEngine struct {
	mu                 sync.RWMutex
	images             map[string]bool
	containers         map[string]*supervisor.ContainerInfo
	pullFailures       map[string]error
	probeHealthMap     map[string]bool
	pulledHistory      []string
	startedHistory     []supervisor.ContainerSpec
	stoppedHistory     []string
	restartedHistory   []string
	OnPullImage        func(ctx context.Context, image string, progressCb func(percent float64, status string)) error
	OnStartContainer   func(ctx context.Context, spec supervisor.ContainerSpec) error
	OnStopContainer    func(ctx context.Context, name string) error
	OnRestartContainer func(ctx context.Context, name string) error
	OnProbeHealth      func(ctx context.Context, name string) (bool, error)
}

func newMockRuntimeEngine() *mockRuntimeEngine {
	return &mockRuntimeEngine{
		images:         make(map[string]bool),
		containers:     make(map[string]*supervisor.ContainerInfo),
		pullFailures:   make(map[string]error),
		probeHealthMap: make(map[string]bool),
	}
}

func (m *mockRuntimeEngine) SetImagePresent(image string, present bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.images[image] = present
}

func (m *mockRuntimeEngine) SetPullFailure(image string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err == nil {
		delete(m.pullFailures, image)
	} else {
		m.pullFailures[image] = err
	}
}

func (m *mockRuntimeEngine) SetContainerHealth(name string, healthy bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.probeHealthMap[name] = healthy
}

func (m *mockRuntimeEngine) PullImage(ctx context.Context, image string, progressCb func(percent float64, status string)) error {
	if m.OnPullImage != nil {
		return m.OnPullImage(ctx, image, progressCb)
	}
	m.mu.Lock()
	if err, exists := m.pullFailures[image]; exists && err != nil {
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	steps := []struct {
		percent float64
		status  string
	}{
		{10.0, "Waiting to pull image"},
		{35.0, "Downloading layers"},
		{70.0, "Extracting layers"},
		{100.0, "Image pull complete"},
	}
	for _, step := range steps {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			if progressCb != nil {
				progressCb(step.percent, step.status)
			}
		}
	}
	m.mu.Lock()
	m.images[image] = true
	m.pulledHistory = append(m.pulledHistory, image)
	m.mu.Unlock()
	return nil
}

func (m *mockRuntimeEngine) IsImagePresent(ctx context.Context, image string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.images[image], nil
}

func (m *mockRuntimeEngine) StartContainer(ctx context.Context, spec supervisor.ContainerSpec) error {
	if m.OnStartContainer != nil {
		return m.OnStartContainer(ctx, spec)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cName := mockContainerName(spec.Name)
	info := &supervisor.ContainerInfo{
		ID:      "mock-" + cName,
		Name:    cName,
		Image:   spec.Image,
		Running: true,
		Status:  "running",
		Spec:    spec,
	}
	m.containers[spec.Name] = info
	m.containers[cName] = info
	m.probeHealthMap[spec.Name] = true
	m.probeHealthMap[cName] = true
	m.startedHistory = append(m.startedHistory, spec)
	return nil
}

func (m *mockRuntimeEngine) StopContainer(ctx context.Context, name string) error {
	if m.OnStopContainer != nil {
		return m.OnStopContainer(ctx, name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cName := mockContainerName(name)
	if info, exists := m.containers[name]; exists {
		info.Running = false
		info.Status = "stopped"
	}
	if info, exists := m.containers[cName]; exists {
		info.Running = false
		info.Status = "stopped"
	}
	m.stoppedHistory = append(m.stoppedHistory, name)
	return nil
}

func (m *mockRuntimeEngine) RestartContainer(ctx context.Context, name string) error {
	if m.OnRestartContainer != nil {
		return m.OnRestartContainer(ctx, name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cName := mockContainerName(name)
	if info, exists := m.containers[name]; exists {
		info.Running = true
		info.Status = "running"
	}
	if info, exists := m.containers[cName]; exists {
		info.Running = true
		info.Status = "running"
	}
	m.probeHealthMap[name] = true
	m.probeHealthMap[cName] = true
	m.restartedHistory = append(m.restartedHistory, name)
	return nil
}

func (m *mockRuntimeEngine) InspectContainer(ctx context.Context, name string) (*supervisor.ContainerInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if info, exists := m.containers[name]; exists {
		return info, nil
	}
	if info, exists := m.containers[mockContainerName(name)]; exists {
		return info, nil
	}
	return nil, fmt.Errorf("container not found: %s", name)
}

func (m *mockRuntimeEngine) ProbeHealth(ctx context.Context, name string) (bool, error) {
	if m.OnProbeHealth != nil {
		return m.OnProbeHealth(ctx, name)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	info, exists := m.containers[name]
	if !exists {
		info, exists = m.containers[mockContainerName(name)]
	}
	if !exists || !info.Running {
		return false, nil
	}
	if healthy, exists := m.probeHealthMap[name]; exists {
		return healthy, nil
	}
	if healthy, exists := m.probeHealthMap[mockContainerName(name)]; exists {
		return healthy, nil
	}
	return true, nil
}

func (m *mockRuntimeEngine) GetPulledHistory() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	res := make([]string, len(m.pulledHistory))
	copy(res, m.pulledHistory)
	return res
}

func (m *mockRuntimeEngine) GetStartedHistory() []supervisor.ContainerSpec {
	m.mu.RLock()
	defer m.mu.RUnlock()
	res := make([]supervisor.ContainerSpec, len(m.startedHistory))
	copy(res, m.startedHistory)
	return res
}

type mockHardwareCollector struct {
	Snapshot *hardware.TelemetrySnapshot
	Err      error
}

func (m *mockHardwareCollector) CollectSnapshot(ctx context.Context) (*hardware.TelemetrySnapshot, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	if m.Snapshot != nil {
		return m.Snapshot, nil
	}
	return &hardware.TelemetrySnapshot{
		CPUUsagePercent:    12.4,
		MemoryUsedBytes:    3221225472,
		MemoryTotalBytes:   8589934592,
		TemperatureCelsius: 38.5,
	}, nil
}

type mockOpticalDriver struct {
	mu          sync.RWMutex
	status      optical.DriveStatus
	ejectCount  int
	closeCount  int
	ripFailures int
	ripErr      error
	ripDelay    time.Duration
	onRip       func(ctx context.Context, disc optical.DiscInfo, destDir string, progressCb func(percent float64)) error
	onEject     func(ctx context.Context) error
}

func newMockOpticalDriver() *mockOpticalDriver {
	return &mockOpticalDriver{
		status: optical.DriveStatus{
			DevicePath: "/dev/sr0",
			DriveReady: true,
			TrayOpen:   false,
			Disc:       optical.DiscInfo{Inserted: false, DiscType: optical.DiscTypeNone},
		},
	}
}

func (m *mockOpticalDriver) GetDriveStatus(ctx context.Context) (optical.DriveStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status, nil
}

func (m *mockOpticalDriver) SetDriveStatus(st optical.DriveStatus) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status = st
}

func (m *mockOpticalDriver) InsertDisc(disc optical.DiscInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	disc.Inserted = true
	m.status.Disc = disc
	m.status.TrayOpen = false
	m.status.DriveReady = true
}

func (m *mockOpticalDriver) RemoveDisc() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Disc = optical.DiscInfo{Inserted: false, DiscType: optical.DiscTypeNone}
}

func (m *mockOpticalDriver) Eject(ctx context.Context) error {
	m.mu.Lock()
	m.ejectCount++
	m.status.TrayOpen = true
	m.status.Disc = optical.DiscInfo{Inserted: false, DiscType: optical.DiscTypeNone}
	onEject := m.onEject
	m.mu.Unlock()
	if onEject != nil {
		return onEject(ctx)
	}
	return nil
}

func (m *mockOpticalDriver) CloseTray(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeCount++
	m.status.TrayOpen = false
	return nil
}

func (m *mockOpticalDriver) EjectCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.ejectCount
}

func (m *mockOpticalDriver) SetRipFailures(count int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ripFailures = count
	m.ripErr = err
}

func (m *mockOpticalDriver) SetRipDelay(delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ripDelay = delay
}

func (m *mockOpticalDriver) SetOnRip(fn func(ctx context.Context, disc optical.DiscInfo, destDir string, progressCb func(percent float64)) error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onRip = fn
}

func (m *mockOpticalDriver) SetOnEject(fn func(ctx context.Context) error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onEject = fn
}

func (m *mockOpticalDriver) RipDisc(ctx context.Context, disc optical.DiscInfo, destDir string, progressCb func(percent float64)) error {
	m.mu.Lock()
	if m.ripFailures > 0 {
		m.ripFailures--
		err := m.ripErr
		if err == nil {
			err = errors.New("read scratch error at sector 1024")
		}
		m.mu.Unlock()
		return err
	}
	customRip := m.onRip
	delay := m.ripDelay
	m.mu.Unlock()
	if customRip != nil {
		return customRip(ctx, disc, destDir, progressCb)
	}
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}
	steps := 5
	for i := 1; i <= steps; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if delay > 0 {
			time.Sleep(delay / time.Duration(steps))
		}
		if progressCb != nil {
			progressCb(float64(i) * 100.0 / float64(steps))
		}
	}
	fileName := "disc.iso"
	if disc.DiscType == optical.DiscTypeCD {
		fileName = "track01.cdda"
	}
	return os.WriteFile(filepath.Join(destDir, fileName), []byte("MOCK RIP"), 0644)
}

type mockMetadataClient struct {
	mu          sync.Mutex
	MockMovie   *enrichment.MovieMetadata
	MockTV      *enrichment.TVMetadata
	MockMusic   *enrichment.MusicMetadata
	MockArtwork []byte
	MovieErr    error
	TVErr       error
	MusicErr    error
	ArtworkErr  error
	MovieFunc   func(ctx context.Context, query string, year int) (*enrichment.MovieMetadata, error)
	TVFunc      func(ctx context.Context, query string, season int) (*enrichment.TVMetadata, error)
	MusicFunc   func(ctx context.Context, query string, tocFingerprint string) (*enrichment.MusicMetadata, error)
	ArtworkFunc func(ctx context.Context, artworkURL string) ([]byte, error)
	Calls       []string
}

func newMockMetadataClient() *mockMetadataClient {
	return &mockMetadataClient{Calls: make([]string, 0)}
}

func (m *mockMetadataClient) recordCall(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Calls = append(m.Calls, name)
}

func (m *mockMetadataClient) FetchMovieMetadata(ctx context.Context, query string, year int) (*enrichment.MovieMetadata, error) {
	m.recordCall(fmt.Sprintf("FetchMovieMetadata:%s:%d", query, year))
	if m.MovieFunc != nil {
		return m.MovieFunc(ctx, query, year)
	}
	if m.MovieErr != nil {
		return nil, m.MovieErr
	}
	if m.MockMovie != nil {
		c := *m.MockMovie
		return &c, nil
	}
	return nil, enrichment.ErrMetadataNotFound
}

func (m *mockMetadataClient) FetchTVMetadata(ctx context.Context, query string, season int) (*enrichment.TVMetadata, error) {
	m.recordCall(fmt.Sprintf("FetchTVMetadata:%s:%d", query, season))
	if m.TVFunc != nil {
		return m.TVFunc(ctx, query, season)
	}
	if m.TVErr != nil {
		return nil, m.TVErr
	}
	if m.MockTV != nil {
		c := *m.MockTV
		return &c, nil
	}
	return nil, enrichment.ErrMetadataNotFound
}

func (m *mockMetadataClient) FetchMusicMetadata(ctx context.Context, query string, tocFingerprint string) (*enrichment.MusicMetadata, error) {
	m.recordCall(fmt.Sprintf("FetchMusicMetadata:%s:%s", query, tocFingerprint))
	if m.MusicFunc != nil {
		return m.MusicFunc(ctx, query, tocFingerprint)
	}
	if m.MusicErr != nil {
		return nil, m.MusicErr
	}
	if m.MockMusic != nil {
		c := *m.MockMusic
		return &c, nil
	}
	return nil, enrichment.ErrMetadataNotFound
}

func (m *mockMetadataClient) DownloadArtwork(ctx context.Context, artworkURL string) ([]byte, error) {
	m.recordCall(fmt.Sprintf("DownloadArtwork:%s", artworkURL))
	if m.ArtworkFunc != nil {
		return m.ArtworkFunc(ctx, artworkURL)
	}
	if m.ArtworkErr != nil {
		return nil, m.ArtworkErr
	}
	if m.MockArtwork != nil {
		b := make([]byte, len(m.MockArtwork))
		copy(b, m.MockArtwork)
		return b, nil
	}
	return []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0x01, 0xFF, 0xD9}, nil
}

type mockTranscoder struct {
	mu                   sync.RWMutex
	DetectedHW           transcode.HardwareCapability
	FailHardwareOnce     bool
	FailHardwareCount    int
	AlwaysFail           bool
	FailErr              error
	StepDelay            time.Duration
	TranscodeCalls       int
	LastOpts             *transcode.TranscodeOptions
	HardwareFailCallback func()
}

func newMockTranscoder() *mockTranscoder {
	return &mockTranscoder{DetectedHW: transcode.HardwareQSV}
}

func (m *mockTranscoder) DetectHardware(ctx context.Context) transcode.HardwareCapability {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.DetectedHW
}

func (m *mockTranscoder) Transcode(ctx context.Context, opts transcode.TranscodeOptions) (*transcode.TranscodeResult, error) {
	m.mu.Lock()
	m.TranscodeCalls++
	optsCopy := opts
	m.LastOpts = &optsCopy
	if m.AlwaysFail {
		err := m.FailErr
		if err == nil {
			err = errors.New("simulated fatal transcode error")
		}
		m.mu.Unlock()
		return nil, err
	}
	m.mu.Unlock()
	if _, err := os.Stat(opts.SourcePath); err != nil {
		return nil, transcode.ErrInvalidSourceFile
	}
	if err := os.MkdirAll(filepath.Dir(opts.TargetPath), 0755); err != nil {
		return nil, err
	}
	if opts.ProgressCb != nil {
		opts.ProgressCb(100.0)
	}
	if err := os.WriteFile(opts.TargetPath, []byte("MOCK_MP4"), 0644); err != nil {
		return nil, err
	}
	return &transcode.TranscodeResult{TargetPath: opts.TargetPath, EncoderUsed: string(m.DetectedHW)}, nil
}
