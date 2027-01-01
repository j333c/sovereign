package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"sovereign/internal/store"
)

func setupTestStorageEngine(t *testing.T) (*Engine, string, *store.DB) {
	t.Helper()
	tempDir := t.TempDir()
	dataDir := filepath.Join(tempDir, "data")
	dbPath := filepath.Join(dataDir, "state", "sovereign.db")

	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}

	diskOps := NewDefaultDiskOps(nil)
	diskOps.SetSafeMode(true)

	nasOps := NewDefaultNASOps(nil)
	nasOps.SetSafeMode(true)

	engine, err := NewEngine(EngineConfig{
		DataDir: dataDir,
		DB:      db,
		DiskOps: diskOps,
		NASOps:  nasOps,
	})
	if err != nil {
		t.Fatalf("failed to create storage engine: %v", err)
	}

	return engine, dataDir, db
}

func TestStorageEngine_DiskEnumeration(t *testing.T) {
	engine, _, _ := setupTestStorageEngine(t)
	defer engine.Close()

	defaultOps := engine.DiskOps().(*DefaultDiskOps)

	// Case 1: Mock disks present
	mockDisks := []DiskInfo{
		{
			Name:       "sda",
			Path:       "/dev/sda",
			Model:      "Samsung SSD 980 1TB",
			SizeBytes:  1000204886016,
			Type:       DiskTypeNVMe,
			Rotational: false,
			Mounted:    false,
			IsSystem:   false,
		},
		{
			Name:       "sdb",
			Path:       "/dev/sdb",
			Model:      "WDC WD40EFAX",
			SizeBytes:  4000787030016,
			Type:       DiskTypeSATA,
			Rotational: true,
			Mounted:    true,
			MountPoint: "/",
			IsSystem:   true, // System root disk!
		},
		{
			Name:       "sdc",
			Path:       "/dev/sdc",
			Model:      "Crucial MX500",
			SizeBytes:  500107862016,
			Type:       DiskTypeSATA,
			Rotational: false,
			Mounted:    true,
			MountPoint: "/mnt/backup",
			IsSystem:   false, // Mounted elsewhere
		},
	}
	defaultOps.SetMockDisks(mockDisks)

	ctx := context.Background()
	available, err := engine.ListAvailableDisks(ctx)
	if err != nil {
		t.Fatalf("ListAvailableDisks failed: %v", err)
	}

	// Only /dev/sda should be available (sdb is system root, sdc is mounted)
	if len(available) != 1 {
		t.Fatalf("expected 1 available disk, got %d", len(available))
	}
	if available[0].Path != "/dev/sda" {
		t.Errorf("expected available disk /dev/sda, got %s", available[0].Path)
	}

	// Case 2: No unmounted disks available returns empty slice
	defaultOps.SetMockDisks([]DiskInfo{mockDisks[1], mockDisks[2]})
	emptyDisks, err := engine.ListAvailableDisks(ctx)
	if err != nil {
		t.Fatalf("ListAvailableDisks failed: %v", err)
	}
	if len(emptyDisks) != 0 {
		t.Errorf("expected empty list, got %d disks", len(emptyDisks))
	}
}

func TestStorageEngine_InitializeStorage_SuccessAndProtection(t *testing.T) {
	engine, dataDir, db := setupTestStorageEngine(t)
	defer engine.Close()

	defaultOps := engine.DiskOps().(*DefaultDiskOps)
	defaultOps.SetMockDisks([]DiskInfo{
		{
			Name:     "nvme0n1",
			Path:     "/dev/nvme0n1",
			IsSystem: false,
			Mounted:  false,
		},
		{
			Name:       "sda",
			Path:       "/dev/sda",
			IsSystem:   true,
			Mounted:    true,
			MountPoint: "/",
		},
	})

	ctx := context.Background()

	// Boundary test: Empty device path
	_, err := engine.InitializeStorage(ctx, "")
	if err != ErrInvalidDevice {
		t.Errorf("expected ErrInvalidDevice, got %v", err)
	}

	// Boundary test: Non /dev path
	_, err = engine.InitializeStorage(ctx, "sda")
	if err != ErrInvalidDevice {
		t.Errorf("expected ErrInvalidDevice, got %v", err)
	}

	// Boundary test: Never format root or boot partitions
	_, err = engine.InitializeStorage(ctx, "/dev/sda")
	if err != ErrSystemDeviceProtected {
		t.Errorf("expected ErrSystemDeviceProtected, got %v", err)
	}

	// Success test: Format valid unmounted disk
	res, err := engine.InitializeStorage(ctx, "/dev/nvme0n1")
	if err != nil {
		t.Fatalf("InitializeStorage failed: %v", err)
	}

	if res.Status != "initialized" || res.Device != "/dev/nvme0n1" || res.MountPoint != dataDir {
		t.Errorf("unexpected initialize response: %+v", res)
	}

	// Verify unified layout exists
	for _, sub := range RequiredDataSubdirectories {
		p := filepath.Join(dataDir, sub)
		info, err := filepath.Glob(p)
		if err != nil || len(info) == 0 {
			t.Errorf("expected data subdirectory %q to exist", p)
		}
	}

	// Verify persistence in SQLite
	val, err := db.GetSetting(ctx, SettingsKeyLocalPool)
	if err != nil || val == "" {
		t.Errorf("expected local pool config in database, got: %q (err=%v)", val, err)
	}

	// Verify telemetry status
	status := engine.GetStorageStatus(ctx)
	if status.Status != StatusLevelOK || status.PoolType != PoolTypeLocal {
		t.Errorf("expected status ok/local, got status=%s poolType=%s", status.Status, status.PoolType)
	}
	if status.LocalPool == nil || status.LocalPool.Device != "/dev/nvme0n1" {
		t.Errorf("expected local pool /dev/nvme0n1 in status, got %+v", status.LocalPool)
	}
}

func TestStorageEngine_NASTestCredentials(t *testing.T) {
	engine, _, _ := setupTestStorageEngine(t)
	defer engine.Close()

	ctx := context.Background()
	defaultNASOps := engine.NASOps().(*DefaultNASOps)

	// Valid test credentials
	testRes, err := engine.TestNAS(ctx, NASTestRequest{
		Type:     "smb",
		Host:     "192.168.1.100",
		Share:    "media",
		Username: "validuser",
		Password: "validpassword",
	})
	if err != nil {
		t.Fatalf("expected test success, got error: %v", err)
	}
	if !testRes.Success {
		t.Errorf("expected test success = true, got %v", testRes.Success)
	}

	// Invalid type
	_, err = engine.TestNAS(ctx, NASTestRequest{
		Type:  "ftp",
		Host:  "192.168.1.100",
		Share: "media",
	})
	if err != ErrInvalidNASConfig {
		t.Errorf("expected ErrInvalidNASConfig, got %v", err)
	}

	// Unreachable host
	defaultNASOps.SetMockReachability(false)
	_, err = engine.TestNAS(ctx, NASTestRequest{
		Type:  "smb",
		Host:  "unreachable.nas.local",
		Share: "media",
	})
	if err != ErrNASUnreachable {
		t.Errorf("expected ErrNASUnreachable, got %v", err)
	}
	defaultNASOps.SetMockReachability(true)

	// Auth failure
	defaultNASOps.SetMockAuthSuccess(false)
	_, err = engine.TestNAS(ctx, NASTestRequest{
		Type:     "smb",
		Host:     "192.168.1.100",
		Share:    "media",
		Username: "baduser",
		Password: "badpass",
	})
	if err != ErrNASAuthFailed {
		t.Errorf("expected ErrNASAuthFailed, got %v", err)
	}
}

func TestStorageEngine_NASMount_PersistenceAndRedaction(t *testing.T) {
	engine, dataDir, db := setupTestStorageEngine(t)
	defer engine.Close()

	ctx := context.Background()

	mountRes, err := engine.MountNAS(ctx, NASMountRequest{
		Type:     "smb",
		Host:     "nas.local",
		Share:    "household_media",
		Username: "family",
		Password: "supersecretpassword",
	})
	if err != nil {
		t.Fatalf("MountNAS failed: %v", err)
	}

	if mountRes.Status != "mounted" || mountRes.Type != "smb" || mountRes.Host != "nas.local" {
		t.Errorf("unexpected mount response: %+v", mountRes)
	}

	expectedMountPoint := filepath.Join(dataDir, "media")
	if mountRes.MountPoint != expectedMountPoint {
		t.Errorf("expected mount point %q, got %q", expectedMountPoint, mountRes.MountPoint)
	}

	// Invariant test: Sensitive credentials in SQLite settings store
	savedCfg, err := LoadNASConfig(ctx, db)
	if err != nil || savedCfg == nil {
		t.Fatalf("failed to load saved NAS config from DB: %v", err)
	}
	if savedCfg.Password != "supersecretpassword" {
		t.Errorf("expected saved password in SQLite, got %q", savedCfg.Password)
	}

	// Invariant test: Password is NEVER returned in plaintext in GET /api/v1/storage/status
	status := engine.GetStorageStatus(ctx)
	if status.NAS == nil {
		t.Fatalf("expected NAS in status response, got nil")
	}
	if status.NAS.Password != "***" {
		t.Errorf("expected redacted password '***', got %q", status.NAS.Password)
	}
	if status.NAS.Status != NASStatusConnected {
		t.Errorf("expected NAS status 'connected', got %q", status.NAS.Status)
	}
	if status.Status != StatusLevelOK {
		t.Errorf("expected overall status 'ok', got %q", status.Status)
	}
}

func TestStorageEngine_NASDisconnection_AmberDegraded(t *testing.T) {
	engine, _, _ := setupTestStorageEngine(t)
	defer engine.Close()

	ctx := context.Background()
	defaultNASOps := engine.NASOps().(*DefaultNASOps)

	// Mount NAS
	_, err := engine.MountNAS(ctx, NASMountRequest{
		Type:     "nfs",
		Host:     "192.168.1.50",
		Share:    "/export/videos",
	})
	if err != nil {
		t.Fatalf("MountNAS failed: %v", err)
	}

	// Initial status is healthy connected
	initialStatus := engine.GetStorageStatus(ctx)
	if initialStatus.Status != StatusLevelOK || initialStatus.NAS.Status != NASStatusConnected {
		t.Fatalf("expected initial connected state, got: %+v", initialStatus)
	}

	// Simulate NAS network drop / unreachable
	defaultNASOps.SetMockReachability(false)

	// Run health probe
	probe := engine.Probe()
	degradedStatus := probe.ProbeOnce(ctx)

	// Invariant: Status must transition to degraded (Amber)
	if degradedStatus.Status != StatusLevelDegraded {
		t.Errorf("expected overall status 'degraded', got %q", degradedStatus.Status)
	}
	if degradedStatus.NAS.Status != NASStatusDegraded {
		t.Errorf("expected NAS status 'degraded', got %q", degradedStatus.NAS.Status)
	}
	// Invariant: Consumer-friendly copy ("Network storage temporarily unavailable")
	if degradedStatus.NAS.Message != ConsumerNASDegradedMsg {
		t.Errorf("expected consumer-friendly message %q, got %q", ConsumerNASDegradedMsg, degradedStatus.NAS.Message)
	}

	// Invariant: Automatically transitions back to connected (Green) when network recovers
	defaultNASOps.SetMockReachability(true)
	recoveredStatus := probe.ProbeOnce(ctx)
	if recoveredStatus.Status != StatusLevelOK {
		t.Errorf("expected recovered overall status 'ok', got %q", recoveredStatus.Status)
	}
	if recoveredStatus.NAS.Status != NASStatusConnected {
		t.Errorf("expected recovered NAS status 'connected', got %q", recoveredStatus.NAS.Status)
	}
}

func TestStorageEngine_PeriodicProbeLoop_NeverCrashes(t *testing.T) {
	engine, _, _ := setupTestStorageEngine(t)
	defer engine.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	defaultNASOps := engine.NASOps().(*DefaultNASOps)

	// Mount NAS
	_, err := engine.MountNAS(ctx, NASMountRequest{
		Type:  "smb",
		Host:  "flaky.nas.local",
		Share: "data",
	})
	if err != nil {
		t.Fatalf("MountNAS failed: %v", err)
	}

	// Fast ticker for test
	engine.Probe().SetInterval(20 * time.Millisecond)
	engine.StartProbing(ctx)

	// Toggle reachability back and forth rapidly to ensure no race conditions or deadlocks
	for i := 0; i < 5; i++ {
		defaultNASOps.SetMockReachability(false)
		time.Sleep(30 * time.Millisecond)
		defaultNASOps.SetMockReachability(true)
		time.Sleep(30 * time.Millisecond)
	}

	status := engine.GetStorageStatus(ctx)
	if status.NAS == nil {
		t.Errorf("expected active NAS status, got nil")
	}
}

func TestStorageEngine_InitialUnconfiguredStatus(t *testing.T) {
	engine, dataDir, _ := setupTestStorageEngine(t)
	defer engine.Close()

	ctx := context.Background()
	status := engine.GetStorageStatus(ctx)

	if status.Status != StatusLevelNotConfigured {
		t.Errorf("expected status %q, got %q", StatusLevelNotConfigured, status.Status)
	}
	if status.PoolType != PoolTypeNone {
		t.Errorf("expected pool_type %q, got %q", PoolTypeNone, status.PoolType)
	}
	if status.MountPoint != dataDir {
		t.Errorf("expected mount_point %q, got %q", dataDir, status.MountPoint)
	}
	if status.LocalPool != nil {
		t.Errorf("expected local_pool to be nil, got %+v", status.LocalPool)
	}
	if status.NAS == nil {
		t.Fatalf("expected NAS status object, got nil")
	}
	if status.NAS.Configured {
		t.Errorf("expected NAS configured = false")
	}
	if status.NAS.Status != NASStatusDisconnected {
		t.Errorf("expected NAS status %q, got %q", NASStatusDisconnected, status.NAS.Status)
	}
	if status.NAS.Message != "No network storage configured" {
		t.Errorf("expected message 'No network storage configured', got %q", status.NAS.Message)
	}
}

func TestStorageEngine_InitializeStorage_DeviceInUseRejection(t *testing.T) {
	engine, _, _ := setupTestStorageEngine(t)
	defer engine.Close()

	defaultOps := engine.DiskOps().(*DefaultDiskOps)
	defaultOps.SetMockDisks([]DiskInfo{
		{
			Name:       "sdb",
			Path:       "/dev/sdb",
			Mounted:    true,
			MountPoint: "/mnt/backup",
			IsSystem:   false, // Non-system device, but already mounted!
		},
	})

	ctx := context.Background()
	_, err := engine.InitializeStorage(ctx, "/dev/sdb")
	if err != ErrDeviceInUse {
		t.Fatalf("expected ErrDeviceInUse for mounted non-system device, got %v", err)
	}
}

func TestStorageEngine_MountNAS_ErrorHandling(t *testing.T) {
	engine, _, _ := setupTestStorageEngine(t)
	defer engine.Close()

	ctx := context.Background()
	defaultNASOps := engine.NASOps().(*DefaultNASOps)

	// Unreachable share
	defaultNASOps.SetMockReachability(false)
	_, err := engine.MountNAS(ctx, NASMountRequest{
		Type:  "smb",
		Host:  "unreachable.share",
		Share: "files",
	})
	if err != ErrNASUnreachable {
		t.Errorf("expected ErrNASUnreachable, got %v", err)
	}
	defaultNASOps.SetMockReachability(true)

	// Auth failure
	defaultNASOps.SetMockAuthSuccess(false)
	_, err = engine.MountNAS(ctx, NASMountRequest{
		Type:     "smb",
		Host:     "192.168.1.100",
		Share:    "files",
		Username: "baduser",
		Password: "badpass",
	})
	if err != ErrNASAuthFailed {
		t.Errorf("expected ErrNASAuthFailed, got %v", err)
	}
	defaultNASOps.SetMockAuthSuccess(true)

	// Path traversal attempt in target_path
	_, err = engine.MountNAS(ctx, NASMountRequest{
		Type:       "smb",
		Host:       "192.168.1.100",
		Share:      "files",
		TargetPath: "../../etc/shadow",
	})
	if err == nil {
		t.Fatalf("expected error for path traversal in target_path, got nil")
	}
}

func TestStorageEngine_PersistenceRestorationOnRestart(t *testing.T) {
	tempDir := t.TempDir()
	dataDir := filepath.Join(tempDir, "data")
	dbPath := filepath.Join(dataDir, "state", "sovereign.db")

	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}

	diskOps1 := NewDefaultDiskOps(nil)
	diskOps1.SetSafeMode(true)
	diskOps1.SetMockDisks([]DiskInfo{
		{Name: "nvme0n1", Path: "/dev/nvme0n1", Mounted: false, IsSystem: false},
	})
	nasOps1 := NewDefaultNASOps(nil)
	nasOps1.SetSafeMode(true)

	engine1, err := NewEngine(EngineConfig{
		DataDir: dataDir,
		DB:      db,
		DiskOps: diskOps1,
		NASOps:  nasOps1,
	})
	if err != nil {
		t.Fatalf("failed to create engine1: %v", err)
	}

	ctx := context.Background()

	// 1. Initialize local storage pool
	_, err = engine1.InitializeStorage(ctx, "/dev/nvme0n1")
	if err != nil {
		t.Fatalf("InitializeStorage failed: %v", err)
	}

	// 2. Mount NAS share
	_, err = engine1.MountNAS(ctx, NASMountRequest{
		Type:     "smb",
		Host:     "nas.home.arpa",
		Share:    "library",
		Username: "admin",
		Password: "vault_password",
	})
	if err != nil {
		t.Fatalf("MountNAS failed: %v", err)
	}

	// 3. Close engine 1 (simulating daemon shutdown)
	_ = engine1.Close()

	// 4. Create engine 2 with the same database and data directory (simulating daemon restart)
	diskOps2 := NewDefaultDiskOps(nil)
	diskOps2.SetSafeMode(true)
	nasOps2 := NewDefaultNASOps(nil)
	nasOps2.SetSafeMode(true)

	engine2, err := NewEngine(EngineConfig{
		DataDir: dataDir,
		DB:      db,
		DiskOps: diskOps2,
		NASOps:  nasOps2,
	})
	if err != nil {
		t.Fatalf("failed to create engine2: %v", err)
	}
	defer engine2.Close()

	// 5. Query status on restarted engine
	status := engine2.GetStorageStatus(ctx)

	if status.PoolType != PoolTypeHybrid {
		t.Errorf("expected hybrid pool type after restart, got %q", status.PoolType)
	}
	if status.Status != StatusLevelOK {
		t.Errorf("expected status ok after restart, got %q", status.Status)
	}
	if status.LocalPool == nil || status.LocalPool.Device != "/dev/nvme0n1" {
		t.Errorf("expected restored local pool /dev/nvme0n1, got %+v", status.LocalPool)
	}
	if status.NAS == nil || !status.NAS.Configured {
		t.Fatalf("expected restored NAS config, got %+v", status.NAS)
	}
	if status.NAS.Host != "nas.home.arpa" || status.NAS.Share != "library" {
		t.Errorf("expected restored NAS host and share, got %+v", status.NAS)
	}
	if status.NAS.Password != "***" {
		t.Errorf("expected redacted password '***', got %q", status.NAS.Password)
	}
}


func TestNASShareDiscoveryAndClassification(t *testing.T) {
	t.Run("safe mode ListShares returns sample shares", func(t *testing.T) {
		ops := NewDefaultNASOps(nil)
		ops.SetSafeMode(true)
		shares, err := ops.ListShares(context.Background(), NASListSharesRequest{
			Type: NASTypeSMB,
			Host: "192.168.1.50",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(shares) == 0 {
			t.Fatalf("expected sample shares in safe mode")
		}
	})

	t.Run("SMB and NFS share parsing and normalization", func(t *testing.T) {
		if got := normalizeSMBShare("storage.crins", "//storage.crins/daten/"); got != "daten" {
			t.Errorf("expected 'daten', got %q", got)
		}
		if got := normalizeSMBShare("storage.crins", `\media\`); got != "media" {
			t.Errorf("expected 'media', got %q", got)
		}
		smbOut := "Sharename|Type|Comment\nDisk|daten|Main Data\nDisk|IPC$|Hidden\nDisk|media|Movies\nPrinter|PR1|Print\n"
		smbShares := parseSMBShares(smbOut)
		if len(smbShares) != 2 || smbShares[0].Name != "daten" || smbShares[1].Name != "media" {
			t.Errorf("unexpected SMB shares: %+v", smbShares)
		}
		nfsOut := "/srv/media 192.168.0.0/24\n/srv/docs *\n"
		nfsShares := parseNFSExports(nfsOut)
		if len(nfsShares) != 2 || nfsShares[0].Name != "/srv/media" || nfsShares[1].Name != "/srv/docs" {
			t.Errorf("unexpected NFS shares: %+v", nfsShares)
		}
	})

	t.Run("SMB and mount error classification", func(t *testing.T) {
		if err := classifySMBOutput("session setup failed: NT_STATUS_LOGON_FAILURE"); !errors.Is(err, ErrNASAuthFailed) {
			t.Errorf("expected ErrNASAuthFailed, got %v", err)
		}
		if err := classifySMBOutput("tree connect failed: NT_STATUS_BAD_NETWORK_NAME"); !errors.Is(err, ErrNASShareNotFound) {
			t.Errorf("expected ErrNASShareNotFound, got %v", err)
		}
		if err := classifyMountOutput("mount: permission denied (are you root?)"); !errors.Is(err, ErrNASPermissionDenied) {
			t.Errorf("expected ErrNASPermissionDenied, got %v", err)
		}
		if err := classifyMountOutput("mount error(13): Permission denied"); !errors.Is(err, ErrNASAuthFailed) {
			t.Errorf("expected ErrNASAuthFailed for mount error(13), got %v", err)
		}
		if err := classifyMountOutput("mount error(2): No such file or directory"); !errors.Is(err, ErrNASShareNotFound) {
			t.Errorf("expected ErrNASShareNotFound, got %v", err)
		}
	})

	t.Run("subfolder sanitization and path combination", func(t *testing.T) {
		if _, err := sanitizeSubfolder("../secret"); !errors.Is(err, ErrInvalidNASConfig) {
			t.Errorf("expected ErrInvalidNASConfig for traversal, got %v", err)
		}
		gotSMB, err := combineShareAndSubfolder(NASTypeSMB, "storage.crins", "Daten", `\Media\Filme\`)
		if err != nil || gotSMB != "Daten/Media/Filme" {
			t.Errorf("expected 'Daten/Media/Filme', got %q (err=%v)", gotSMB, err)
		}
		gotNFS, err := combineShareAndSubfolder(NASTypeNFS, "nas.local", "/srv/export/", "movies")
		if err != nil || gotNFS != "/srv/export/movies" {
			t.Errorf("expected '/srv/export/movies', got %q (err=%v)", gotNFS, err)
		}
	})
}
