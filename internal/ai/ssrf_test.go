package ai

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sovereign/internal/netutil"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestModelDownloader_BlocksSSRFAndRedirect(t *testing.T) {
	mgr := NewModelManager(ModelManagerConfig{
		ModelsDir: t.TempDir(),
	})

	targets := []string{
		"http://127.0.0.1:8080/model.gguf",
		"http://169.254.169.254/latest/meta-data/",
		"http://192.168.1.50:8080/model.gguf",
	}

	for _, target := range targets {
		_, err := mgr.probeContentLength(context.Background(), target)
		if !errors.Is(err, netutil.ErrSSRFBlocked) {
			t.Errorf("expected ErrSSRFBlocked for %s, got %v", target, err)
		}
	}

	// Verify HTTP redirect from public host to 169.254.169.254 is blocked at dial time.
	safeTransport := mgr.httpClient.Transport
	mgr.httpClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "cdn.example.test" {
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": []string{"http://169.254.169.254/latest/meta-data/"}},
					Body:       http.NoBody,
					Request:    req,
				}, nil
			}
			return safeTransport.RoundTrip(req)
		}),
	}

	_, err := mgr.probeContentLength(context.Background(), "http://cdn.example.test/model.gguf")
	if err == nil || (!errors.Is(err, netutil.ErrSSRFBlocked) && !strings.Contains(err.Error(), "SSRF guard")) {
		t.Fatalf("expected redirect to 169.254.169.254 to be blocked at dial time, got %v", err)
	}
}

func TestModelDownloader_StartDownloadFailsFastOnSSRF(t *testing.T) {
	mgr := NewModelManager(ModelManagerConfig{
		ModelsDir: t.TempDir(),
	})

	prog, err := mgr.StartDownload(context.Background(), AIModelDownloadRequest{
		URL:      "http://127.0.0.1:8080/blocked-model.gguf",
		Filename: "blocked-model.gguf",
	})
	if !errors.Is(err, netutil.ErrSSRFBlocked) {
		t.Fatalf("expected StartDownload to return ErrSSRFBlocked, got %v", err)
	}
	if prog != nil {
		t.Fatalf("expected nil progress when SSRF blocks download, got %+v", prog)
	}
	if downloads := mgr.ListDownloads(); len(downloads) != 0 {
		t.Fatalf("expected no background download job created, found %d", len(downloads))
	}
}

func TestModelManager_NoFabricatedMetricsOrLogs(t *testing.T) {
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "test.gguf")
	// Minimal valid GGUF magic header
	if err := os.WriteFile(modelPath, []byte{'G', 'G', 'U', 'F', 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 0644); err != nil {
		t.Fatal(err)
	}

	mgr := NewModelManager(ModelManagerConfig{ModelsDir: dir})
	// Check initial log recorder before any real operations occur.
	initialLogs, err := mgr.GetScrubbedLogs(context.Background())
	if err != nil {
		t.Fatalf("GetScrubbedLogs failed: %v", err)
	}
	if len(initialLogs) != 0 {
		t.Errorf("expected empty initial log recorder without synthetic startup rows, got %d entries", len(initialLogs))
	}

	_ = mgr.SetActiveModel(context.Background(), "test.gguf")

	modelsResp, err := mgr.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}
	for _, m := range modelsResp.Models {
		if m.RAMUsageBytes != 0 || m.VRAMUsageBytes != 0 || m.TokensPerSec != 0 {
			t.Errorf("expected zero-state unmeasured metrics for model %s, got RAM=%d VRAM=%d TPS=%f", m.Filename, m.RAMUsageBytes, m.VRAMUsageBytes, m.TokensPerSec)
		}
	}

	settings, err := mgr.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("GetSettings failed: %v", err)
	}
	if settings.RAMUsageBytes != 0 || settings.VRAMUsageBytes != 0 || settings.TokensPerSec != 0 {
		t.Errorf("expected zero-state unmeasured metrics in AISettings, got RAM=%d VRAM=%d TPS=%f", settings.RAMUsageBytes, settings.VRAMUsageBytes, settings.TokensPerSec)
	}
}
