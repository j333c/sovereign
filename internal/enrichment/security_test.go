package enrichment

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"sovereign/internal/netutil"
)

func TestHTTPMetadataClient_OptInDisabledSkipsExternalRequests(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		MusicBrainzBaseURL:           srv.URL,
		CoverArtBaseURL:              srv.URL,
		HTTPClient:                   srv.Client(),
		ExternalMusicMetadataEnabled: false,
	})

	if _, err := client.FetchMusicMetadata(context.Background(), "Kind of Blue", ""); !errors.Is(err, ErrExternalMetadataDisabled) {
		t.Fatalf("expected ErrExternalMetadataDisabled from FetchMusicMetadata, got %v", err)
	}
	if _, err := client.DownloadArtwork(context.Background(), srv.URL+"/front.jpg"); !errors.Is(err, ErrExternalMetadataDisabled) {
		t.Fatalf("expected ErrExternalMetadataDisabled from DownloadArtwork, got %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("expected 0 outbound requests when opt-in disabled, got %d", got)
	}
}

func TestHTTPMetadataClient_BlocksSSRFAndRedirect(t *testing.T) {
	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:                   "test-key",
		ExternalMusicMetadataEnabled: true,
		Backoff: &BackoffConfig{
			MaxRetries: 0,
		},
	})

	targets := []string{
		"http://127.0.0.1:8080/poster.jpg",
		"http://169.254.169.254/latest/meta-data/",
		"http://192.168.1.50:8123/local.jpg",
	}

	for _, target := range targets {
		_, err := client.DownloadArtwork(context.Background(), target)
		if !errors.Is(err, netutil.ErrSSRFBlocked) {
			t.Errorf("expected ErrSSRFBlocked for %s, got %v", target, err)
		}
	}

	// Verify HTTP redirects to blocked destinations are rejected at dial time before HTTP traffic is sent.
	origTransport := client.httpClient.Transport
	redirectClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "public.example.test" {
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": []string{"http://169.254.169.254/latest/meta-data/"}},
					Body:       http.NoBody,
					Request:    req,
				}, nil
			}
			return origTransport.RoundTrip(req)
		}),
	}
	client.httpClient = redirectClient

	_, err := client.DownloadArtwork(context.Background(), "http://public.example.test/cover.jpg")
	if err == nil || (!errors.Is(err, netutil.ErrSSRFBlocked) && !strings.Contains(err.Error(), "SSRF guard")) {
		t.Fatalf("expected redirect to 169.254.169.254 to be blocked by SSRF guard, got %v", err)
	}
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
