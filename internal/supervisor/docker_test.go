package supervisor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestDockerEngine_StartContainerSetsNoNewPrivileges(t *testing.T) {
	var capturedCreateBody []byte

	engine := &DockerEngine{
		socketPath: "/nonexistent/docker.sock",
		client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/json"):
					return &http.Response{
						StatusCode: http.StatusNotFound,
						Body:       io.NopCloser(strings.NewReader(`{"message":"No such container"}`)),
						Header:     make(http.Header),
					}, nil
				case req.Method == http.MethodPost && req.URL.Path == "/containers/create":
					body, err := io.ReadAll(req.Body)
					if err != nil {
						t.Fatalf("failed reading create body: %v", err)
					}
					capturedCreateBody = body
					return &http.Response{
						StatusCode: http.StatusCreated,
						Body:       io.NopCloser(strings.NewReader(`{"Id":"abc123"}`)),
						Header:     make(http.Header),
					}, nil
				case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/start"):
					return &http.Response{
						StatusCode: http.StatusNoContent,
						Body:       io.NopCloser(strings.NewReader("")),
						Header:     make(http.Header),
					}, nil
				default:
					t.Fatalf("unexpected docker request: %s %s", req.Method, req.URL.String())
					return nil, nil
				}
			}),
		},
	}

	err := engine.StartContainer(context.Background(), ContainerSpec{
		Name:             "jellyfin",
		Image:            ImageJellyfin,
		MemoryLimitBytes: 512 * 1024 * 1024,
		Networks:         []string{"sovereign-control"},
	})
	if err != nil {
		t.Fatalf("StartContainer returned error: %v", err)
	}

	var payload struct {
		HostConfig struct {
			SecurityOpt []string `json:"SecurityOpt"`
		} `json:"HostConfig"`
	}
	if err := json.Unmarshal(capturedCreateBody, &payload); err != nil {
		t.Fatalf("failed to unmarshal create payload: %v", err)
	}

	found := false
	for _, opt := range payload.HostConfig.SecurityOpt {
		if opt == "no-new-privileges:true" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected HostConfig.SecurityOpt to include no-new-privileges:true, got %v", payload.HostConfig.SecurityOpt)
	}
}

func TestServiceManager_NilEngineReturnsUnavailable(t *testing.T) {
	mgr := NewServiceManager(ServiceManagerConfig{
		DataDir: t.TempDir(),
	})
	if err := mgr.Engine().StartContainer(context.Background(), ContainerSpec{Name: "jellyfin", Image: ImageJellyfin}); err != ErrDockerUnavailable {
		t.Fatalf("expected ErrDockerUnavailable when Engine is nil, got %v", err)
	}
	if present, err := mgr.Engine().IsImagePresent(context.Background(), ImageJellyfin); present || err != ErrDockerUnavailable {
		t.Fatalf("expected (false, ErrDockerUnavailable), got (%v, %v)", present, err)
	}
}

