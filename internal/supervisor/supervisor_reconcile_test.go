package supervisor

import (
	"context"
	"strings"
	"sync"
	"testing"
)

type memStateStore struct {
	mu   sync.Mutex
	data map[string]string
}

func newMemStateStore() *memStateStore {
	return &memStateStore{data: make(map[string]string)}
}

func (m *memStateStore) GetSetting(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data[key], nil
}

func (m *memStateStore) SetSetting(_ context.Context, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = value
	return nil
}

type restartCountingEngine struct {
	*MockRuntimeEngine
	mu       sync.Mutex
	restarts map[string]int
}

func newRestartCountingEngine() *restartCountingEngine {
	return &restartCountingEngine{
		MockRuntimeEngine: NewMockRuntimeEngine(),
		restarts:          make(map[string]int),
	}
}

func (r *restartCountingEngine) RestartContainer(ctx context.Context, name string) error {
	r.mu.Lock()
	r.restarts[name]++
	r.mu.Unlock()
	return r.MockRuntimeEngine.RestartContainer(ctx, name)
}

func (r *restartCountingEngine) restartCount(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.restarts[name]
}

func TestReconcileServicesAndAutoStart(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	mock := NewMockRuntimeEngine()
	store := newMemStateStore()

	// Simulate Jellyfin already running on daemon restart (without prior saved autostart pref).
	if err := mock.StartContainer(ctx, ContainerSpec{Name: ServiceJellyfin, Image: ImageJellyfin}); err != nil {
		t.Fatalf("seed jellyfin: %v", err)
	}
	mock.SetImagePresent(ImageJellyfin, true)
	// Simulate Paperless stopped but user enabled autostart.
	_ = store.SetSetting(ctx, autoStartSettingKey(ServicePaperless), "true")
	mock.SetImagePresent(ImagePaperless, true)
	// Simulate Navidrome stopped with autostart disabled (must remain inactive).
	_ = store.SetSetting(ctx, autoStartSettingKey(ServiceNavidrome), "false")

	mgr := NewServiceManager(ServiceManagerConfig{
		DataDir:    tmpDir,
		Engine:     mock,
		StateStore: store,
	})
	defer mgr.Close()

	started := mgr.ReconcileServices(ctx)
	if started != 1 {
		t.Fatalf("expected 1 auto-started service (paperless), got %d", started)
	}

	jf, err := mgr.GetService(ctx, ServiceJellyfin)
	if err != nil {
		t.Fatalf("GetService(jellyfin): %v", err)
	}
	if jf.Status != StatusRunning || jf.Health != HealthHealthy || !jf.ImageDownloaded || !jf.AutoStart {
		t.Fatalf("expected running jellyfin to be adopted with auto_start=true, got %+v", jf)
	}
	if val, _ := store.GetSetting(ctx, autoStartSettingKey(ServiceJellyfin)); val != "true" {
		t.Fatalf("expected jellyfin auto_start to persist as true, got %q", val)
	}

	pl, err := mgr.GetService(ctx, ServicePaperless)
	if err != nil {
		t.Fatalf("GetService(paperless): %v", err)
	}
	if pl.Status != StatusRunning || !pl.AutoStart {
		t.Fatalf("expected paperless to auto-start, got %+v", pl)
	}

	nav, err := mgr.GetService(ctx, ServiceNavidrome)
	if err != nil {
		t.Fatalf("GetService(navidrome): %v", err)
	}
	if nav.Status != StatusInactive || nav.AutoStart {
		t.Fatalf("expected navidrome to remain inactive with auto_start=false, got %+v", nav)
	}
}

func TestSetServiceAutoStartBundleAlias(t *testing.T) {
	ctx := context.Background()
	mock := NewMockRuntimeEngine()
	store := newMemStateStore()

	mgr := NewServiceManager(ServiceManagerConfig{
		DataDir:    t.TempDir(),
		Engine:     mock,
		StateStore: store,
	})
	defer mgr.Close()

	if _, err := mgr.SetServiceAutoStart(ctx, "audio", true); err != nil {
		t.Fatalf("SetServiceAutoStart(audio, true): %v", err)
	}
	for _, id := range []string{ServiceNavidrome, ServiceAudiobookshelf} {
		st, err := mgr.GetService(ctx, id)
		if err != nil || !st.AutoStart {
			t.Fatalf("expected %s auto_start=true, got %+v err=%v", id, st, err)
		}
		if val, _ := store.GetSetting(ctx, autoStartSettingKey(id)); val != "true" {
			t.Fatalf("expected persisted %s=true, got %q", id, val)
		}
	}
}

func TestRestartServicesUsingMount(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	eng := newRestartCountingEngine()
	if err := eng.StartContainer(ctx, ContainerSpec{Name: ServiceJellyfin, Image: ImageJellyfin}); err != nil {
		t.Fatalf("seed jellyfin: %v", err)
	}
	if err := eng.StartContainer(ctx, ContainerSpec{Name: ServicePaperless, Image: ImagePaperless}); err != nil {
		t.Fatalf("seed paperless: %v", err)
	}

	mgr := NewServiceManager(ServiceManagerConfig{
		DataDir: tmpDir,
		Engine:  eng,
	})
	defer mgr.Close()

	// Statuses are intentionally still inactive to simulate startup ordering.
	mgr.RestartServicesUsingMount(ctx, tmpDir+"/media")

	if got := eng.restartCount(ServiceJellyfin); got != 1 {
		t.Fatalf("expected jellyfin (mounted under /media) to restart once, got %d", got)
	}
	if got := eng.restartCount(ServicePaperless); got != 0 {
		t.Fatalf("expected paperless (not under /media) not to restart, got %d", got)
	}
}

func TestReconcileServices_RecreatesPaperlessOnRoutingEnvDrift(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	mock := NewMockRuntimeEngine()

	// Seed an older paperless container missing GRANIAN_URL_PATH_PREFIX, PAPERLESS_ALLOWED_HOSTS,
	// and carrying an invalid PAPERLESS_URL with a /docs path (corsheaders.E014).
	if err := mock.StartContainer(ctx, ContainerSpec{
		Name:  ServicePaperless,
		Image: ImagePaperless,
		Env: map[string]string{
			"PAPERLESS_FORCE_SCRIPT_NAME": "/docs",
			"PAPERLESS_URL":               "http://sovereign-paperless:8000/docs",
		},
	}); err != nil {
		t.Fatalf("seed paperless: %v", err)
	}
	mock.SetImagePresent(ImagePaperless, true)

	mgr := NewServiceManager(ServiceManagerConfig{
		DataDir: tmpDir,
		Engine:  mock,
	})
	defer mgr.Close()

	mgr.ReconcileServices(ctx)

	info, err := mock.InspectContainer(ctx, ServicePaperless)
	if err != nil || info == nil {
		t.Fatalf("expected paperless container after reconcile, err=%v", err)
	}
	if strings.Contains(strings.TrimPrefix(info.Spec.Env["PAPERLESS_URL"], "http://"), "/") {
		t.Errorf("expected PAPERLESS_URL without path after reconcile, got %q", info.Spec.Env["PAPERLESS_URL"])
	}
	if info.Spec.Env["GRANIAN_URL_PATH_PREFIX"] != "/docs" {
		t.Errorf("expected GRANIAN_URL_PATH_PREFIX=/docs after reconcile, got %q", info.Spec.Env["GRANIAN_URL_PATH_PREFIX"])
	}
	if info.Spec.Env["PAPERLESS_ALLOWED_HOSTS"] != "*" {
		t.Errorf("expected PAPERLESS_ALLOWED_HOSTS=* after reconcile, got %q", info.Spec.Env["PAPERLESS_ALLOWED_HOSTS"])
	}
	if info.Spec.Env["PAPERLESS_STATIC_URL"] != "/docs/static/" {
		t.Errorf("expected PAPERLESS_STATIC_URL=/docs/static/ after reconcile, got %q", info.Spec.Env["PAPERLESS_STATIC_URL"])
	}
	if info.Spec.Env["PAPERLESS_SECRET_KEY"] == "" {
		t.Errorf("expected PAPERLESS_SECRET_KEY after reconcile, got empty string")
	}
	if info.Spec.Env["PAPERLESS_DBENGINE"] != "sqlite" {
		t.Errorf("expected PAPERLESS_DBENGINE=sqlite after reconcile, got %q", info.Spec.Env["PAPERLESS_DBENGINE"])
	}
}

type healthStatusEngine struct {
	*MockRuntimeEngine
	mu           sync.Mutex
	healthStatus string
}

func (h *healthStatusEngine) InspectContainer(ctx context.Context, name string) (*ContainerInfo, error) {
	info, err := h.MockRuntimeEngine.InspectContainer(ctx, name)
	if err != nil || info == nil {
		return info, err
	}
	h.mu.Lock()
	hs := h.healthStatus
	h.mu.Unlock()
	info.HealthStatus = hs
	return info, nil
}

func (h *healthStatusEngine) setHealthStatus(hs string) {
	h.mu.Lock()
	h.healthStatus = hs
	h.mu.Unlock()
}

func TestPaperless_StartupHealthTransition(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	eng := &healthStatusEngine{
		MockRuntimeEngine: NewMockRuntimeEngine(),
		healthStatus:      "starting",
	}
	eng.SetImagePresent(ImagePaperless, true)

	mgr := NewServiceManager(ServiceManagerConfig{
		DataDir: tmpDir,
		Engine:  eng,
	})
	defer mgr.Close()

	// 1. ActivateService must leave status as "starting" while Docker HEALTHCHECK is "starting".
	st, err := mgr.ActivateService(ctx, ServicePaperless)
	if err != nil {
		t.Fatalf("ActivateService(paperless): %v", err)
	}
	if st.Status != StatusStarting || st.Health != HealthUnknown {
		t.Fatalf("expected paperless status=starting/unknown while Docker health is starting, got %s/%s", st.Status, st.Health)
	}

	// 2. Watchdog probe while still "starting" keeps status=starting (no premature green or failure).
	mgr.probeActiveServices(ctx)
	cur, _ := mgr.GetService(ctx, ServicePaperless)
	if cur.Status != StatusStarting {
		t.Fatalf("expected paperless to remain starting during boot, got %s/%s", cur.Status, cur.Health)
	}

	// 3. Once Docker HEALTHCHECK reports "healthy", watchdog transitions dashboard status to running/healthy.
	eng.setHealthStatus("healthy")
	mgr.probeActiveServices(ctx)
	cur, _ = mgr.GetService(ctx, ServicePaperless)
	if cur.Status != StatusRunning || cur.Health != HealthHealthy {
		t.Fatalf("expected paperless to transition to running/healthy once Docker health is healthy, got %s/%s", cur.Status, cur.Health)
	}
}
