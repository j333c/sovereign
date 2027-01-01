package enrichment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHTTPMetadataClient_FetchMovieMetadata(t *testing.T) {
	// Test 1: No API key returns ErrNoAPIKey
	clientNoKey := NewHTTPMetadataClient(HTTPMetadataConfig{})
	_, err := clientNoKey.FetchMovieMetadata(context.Background(), "Inception", 2010)
	if !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("expected ErrNoAPIKey, got %v", err)
	}

	// Test 2: Successful TMDb query with genre mapping
	tmdbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKey := r.URL.Query().Get("api_key")
		if apiKey != "test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		query := r.URL.Query().Get("query")
		if query != "Inception" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		resp := map[string]any{
			"page": 1,
			"results": []map[string]any{
				{
					"title":         "Inception",
					"release_date":  "2010-07-16",
					"overview":      "A thief who steals corporate secrets...",
					"poster_path":   "/qmDpIHrmpJINaRKAfWQfftjCdyi.jpg",
					"genre_ids":     []int{28, 878}, // Action, Science Fiction
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer tmdbServer.Close()

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:  "test-key",
		TMDbBaseURL: tmdbServer.URL,
		HTTPClient:  tmdbServer.Client(),
	})

	meta, err := client.FetchMovieMetadata(context.Background(), "Inception", 2010)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if meta.Title != "Inception" {
		t.Errorf("expected title 'Inception', got %q", meta.Title)
	}
	if meta.Year != 2010 {
		t.Errorf("expected year 2010, got %d", meta.Year)
	}
	if len(meta.Genres) != 2 || meta.Genres[0] != "Action" || meta.Genres[1] != "Science Fiction" {
		t.Errorf("expected genres [Action, Science Fiction], got %v", meta.Genres)
	}
	expectedPoster := "https://image.tmdb.org/t/p/w500/qmDpIHrmpJINaRKAfWQfftjCdyi.jpg"
	if meta.PosterURL != expectedPoster {
		t.Errorf("expected poster URL %q, got %q", expectedPoster, meta.PosterURL)
	}

	// Test 3: Not found
	emptyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []any{},
		})
	}))
	defer emptyServer.Close()

	emptyClient := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:  "test-key",
		TMDbBaseURL: emptyServer.URL,
		HTTPClient:  emptyServer.Client(),
	})

	_, err = emptyClient.FetchMovieMetadata(context.Background(), "Nonexistent Movie", 0)
	if !errors.Is(err, ErrMetadataNotFound) {
		t.Fatalf("expected ErrMetadataNotFound, got %v", err)
	}
}

func TestHTTPMetadataClient_FetchTVMetadata(t *testing.T) {
	// Test 1: No API key
	clientNoKey := NewHTTPMetadataClient(HTTPMetadataConfig{})
	_, err := clientNoKey.FetchTVMetadata(context.Background(), "Breaking Bad", 1)
	if !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("expected ErrNoAPIKey, got %v", err)
	}

	// Test 2: Successful TV query with Sci-Fi / Drama genre
	tmdbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"results": []map[string]any{
				{
					"name":           "Stranger Things",
					"first_air_date": "2016-07-15",
					"overview":       "When a young boy vanishes...",
					"poster_path":    "/49WJfeN0moxb9IPfGn8AIqMGskD.jpg",
					"genre_ids":      []int{18, 10765}, // Drama, Sci-Fi & Fantasy
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer tmdbServer.Close()

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:  "test-key",
		TMDbBaseURL: tmdbServer.URL,
		HTTPClient:  tmdbServer.Client(),
	})

	tvMeta, err := client.FetchTVMetadata(context.Background(), "Stranger Things", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if tvMeta.Title != "Stranger Things" {
		t.Errorf("expected title 'Stranger Things', got %q", tvMeta.Title)
	}
	if tvMeta.Season != 1 {
		t.Errorf("expected season 1, got %d", tvMeta.Season)
	}
	if len(tvMeta.Genres) != 2 || tvMeta.Genres[0] != "Drama" || tvMeta.Genres[1] != "Sci-Fi & Fantasy" {
		t.Errorf("expected [Drama, Sci-Fi & Fantasy], got %v", tvMeta.Genres)
	}
}

func TestHTTPMetadataClient_FetchMusicMetadata(t *testing.T) {
	mbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/release" || r.URL.Path == "/release/" {
			// Search releases
			resp := map[string]any{
				"releases": []map[string]any{
					{
						"id":     "mb-rel-12345",
						"title":  "Dark Side of the Moon",
						"date":   "1973-03-01",
						"artist-credit": []map[string]any{
							{"name": "Pink Floyd"},
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		if r.URL.Path == "/release/mb-rel-12345" {
			// Release recordings detail
			resp := map[string]any{
				"id": "mb-rel-12345",
				"media": []map[string]any{
					{
						"tracks": []map[string]any{
							{"position": 1, "number": "1", "title": "Speak to Me"},
							{"position": 2, "number": "2", "title": "Breathe"},
							{"position": 3, "number": "3", "title": "On the Run"},
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		http.NotFound(w, r)
	}))
	defer mbServer.Close()

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		MusicBrainzBaseURL:           mbServer.URL,
		CoverArtBaseURL:              "http://coverart.test",
		HTTPClient:                   mbServer.Client(),
		ExternalMusicMetadataEnabled: true,
	})

	meta, err := client.FetchMusicMetadata(context.Background(), "Dark Side of the Moon", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if meta.Artist != "Pink Floyd" {
		t.Errorf("expected artist 'Pink Floyd', got %q", meta.Artist)
	}
	if meta.Album != "Dark Side of the Moon" {
		t.Errorf("expected album 'Dark Side of the Moon', got %q", meta.Album)
	}
	if meta.Year != 1973 {
		t.Errorf("expected year 1973, got %d", meta.Year)
	}
	if len(meta.Tracks) != 3 {
		t.Fatalf("expected 3 tracks, got %d", len(meta.Tracks))
	}
	if meta.Tracks[0].Number != 1 || meta.Tracks[0].Title != "Speak to Me" {
		t.Errorf("unexpected track 0: %+v", meta.Tracks[0])
	}
	if meta.Tracks[1].Number != 2 || meta.Tracks[1].Title != "Breathe" {
		t.Errorf("unexpected track 1: %+v", meta.Tracks[1])
	}
	if meta.CoverURL != "http://coverart.test/mb-rel-12345/front" {
		t.Errorf("unexpected cover URL: %q", meta.CoverURL)
	}
}

func TestHTTPMetadataClient_MusicBrainzRateLimitContextCancel(t *testing.T) {
	mbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"releases": []any{},
		})
	}))
	defer mbServer.Close()

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		MusicBrainzBaseURL:           mbServer.URL,
		HTTPClient:                   mbServer.Client(),
		ExternalMusicMetadataEnabled: true,
	})

	// First request succeeds and sets lastMBReq
	_, _ = client.FetchMusicMetadata(context.Background(), "First Call", "")

	// Second request immediately with an already canceled context should abort cleanly
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := client.FetchMusicMetadata(cancelCtx, "Second Call", "")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestClient_RateLimit_Backoff(t *testing.T) {
	t.Run("HTTP 429 retries with backoff and succeeds when server recovers", func(t *testing.T) {
		var reqCount int
		var mu sync.Mutex

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			reqCount++
			current := reqCount
			mu.Unlock()

			// Fail first 2 attempts with HTTP 429 Too Many Requests
			if current <= 2 {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"status_code": 25, "status_message": "Your request count (#) is over the allowed limit of (40)."}`))
				return
			}

			// 3rd attempt succeeds
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{
						"title":        "Gladiator",
						"release_date": "2000-05-01",
						"overview":     "A former Roman General...",
						"genre_ids":    []int{28},
					},
				},
			})
		}))
		defer server.Close()

		client := NewHTTPMetadataClient(HTTPMetadataConfig{
			TMDbAPIKey:  "test-api-key",
			TMDbBaseURL: server.URL,
		HTTPClient:  server.Client(),
		})

		// Use short backoff delays for testing
		client.SetBackoff(BackoffConfig{
			BaseDelay:  5 * time.Millisecond,
			Factor:     2,
			MaxRetries: 3,
			Jitter:     1 * time.Millisecond,
		})

		meta, err := client.FetchMovieMetadata(context.Background(), "Gladiator", 2000)
		if err != nil {
			t.Fatalf("expected successful retry, got error: %v", err)
		}

		if meta.Title != "Gladiator" {
			t.Errorf("expected title 'Gladiator', got %q", meta.Title)
		}

		mu.Lock()
		count := reqCount
		mu.Unlock()

		if count != 3 {
			t.Errorf("expected 3 total requests (2 retried + 1 success), got %d", count)
		}
	})

	t.Run("HTTP 429 returns ErrRateLimited after max retries exhausted", func(t *testing.T) {
		var reqCount int
		var mu sync.Mutex

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			reqCount++
			mu.Unlock()

			// Always return 429
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error": "rate limited"}`))
		}))
		defer server.Close()

		client := NewHTTPMetadataClient(HTTPMetadataConfig{
			TMDbAPIKey:  "test-api-key",
			TMDbBaseURL: server.URL,
		HTTPClient:  server.Client(),
		})

		client.SetBackoff(BackoffConfig{
			BaseDelay:  5 * time.Millisecond,
			Factor:     2,
			MaxRetries: 3,
			Jitter:     1 * time.Millisecond,
		})

		_, err := client.FetchMovieMetadata(context.Background(), "Exhausted", 2020)
		if !errors.Is(err, ErrRateLimited) {
			t.Fatalf("expected ErrRateLimited, got: %v", err)
		}

		mu.Lock()
		count := reqCount
		mu.Unlock()

		// Initial + 3 retries = 4 requests
		if count != 4 {
			t.Errorf("expected 4 total attempts, got %d", count)
		}
	})

	t.Run("Transient connection reset retries and succeeds", func(t *testing.T) {
		var reqCount int
		var mu sync.Mutex

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			reqCount++
			count := reqCount
			mu.Unlock()

			if count <= 2 {
				// Simulate abrupt connection drop
				hj, ok := w.(http.Hijacker)
				if ok {
					conn, _, _ := hj.Hijack()
					_ = conn.Close()
					return
				}
				http.Error(w, "connection reset", http.StatusBadGateway)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{
						"title":        "The Matrix",
						"release_date": "1999-03-31",
					},
				},
			})
		}))
		defer server.Close()

		client := NewHTTPMetadataClient(HTTPMetadataConfig{
			TMDbAPIKey:  "test-api-key",
			TMDbBaseURL: server.URL,
		HTTPClient:  server.Client(),
		})

		client.SetBackoff(BackoffConfig{
			BaseDelay:  5 * time.Millisecond,
			Factor:     2,
			MaxRetries: 3,
			Jitter:     1 * time.Millisecond,
		})

		meta, err := client.FetchMovieMetadata(context.Background(), "The Matrix", 1999)
		if err != nil {
			t.Fatalf("expected successful retry after connection drop, got: %v", err)
		}
		if meta.Title != "The Matrix" {
			t.Errorf("expected 'The Matrix', got %q", meta.Title)
		}

		mu.Lock()
		finalCount := reqCount
		mu.Unlock()

		if finalCount != 3 {
			t.Errorf("expected 3 attempts (2 failed network drops + 1 success), got %d", finalCount)
		}
	})

	t.Run("EnrichmentEngine defers disc with cooldown upon rate limit", func(t *testing.T) {
		tmpDir := t.TempDir()
		stagingDir := filepath.Join(tmpDir, "media", "staging", "discs")
		_ = os.MkdirAll(stagingDir, 0755)

		// Create a mock staged disc folder
		discDir := filepath.Join(stagingDir, "rate_limited_movie")
		_ = os.MkdirAll(discDir, 0755)
		_ = os.WriteFile(filepath.Join(discDir, "disc.iso"), []byte("movie content"), 0644)

		mockClient := NewMockMetadataClient()
		mockClient.MovieErr = ErrRateLimited

		engine, err := NewEnrichmentEngine(EngineConfig{
			DataDir:    tmpDir,
			StagingDir: stagingDir,
			Client:     mockClient,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer engine.Close()

		// First Scan: attempts enrichment, hits ErrRateLimited, defers disc
		processed, err := engine.Scan(context.Background())
		if err != nil {
			t.Fatalf("Scan returned unexpected error: %v", err)
		}
		if processed != 0 {
			t.Errorf("expected 0 processed items when rate limited, got %d", processed)
		}

		// Verify disc is marked as deferred with cooldown
		if !engine.IsDiscDeferred(discDir) {
			t.Fatalf("expected disc %s to be deferred under cooldown", discDir)
		}

		deferred := engine.GetDeferredDiscs()
		cooldownUntil, ok := deferred[discDir]
		if !ok || time.Until(cooldownUntil) < 4*time.Minute {
			t.Errorf("expected cooldown ~5 minutes in future, got %v", cooldownUntil)
		}

		// Second Scan: should skip disc due to active cooldown without calling client
		initialCalls := len(mockClient.Calls)
		processed, err = engine.Scan(context.Background())
		if err != nil {
			t.Fatalf("second Scan failed: %v", err)
		}
		if processed != 0 {
			t.Errorf("expected 0 processed items on second scan, got %d", processed)
		}
		if len(mockClient.Calls) != initialCalls {
			t.Errorf("expected no additional client calls while deferred, calls went from %d to %d", initialCalls, len(mockClient.Calls))
		}
	})
}

func TestHTTPMetadataClient_RetryTelemetry_MetricsAndLogging(t *testing.T) {
	var reqCount int
	var mu sync.Mutex

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reqCount++
		current := reqCount
		mu.Unlock()

		if current <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"status_message": "Rate limit exceeded"}`))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]any{
				{
					"title":        "Interstellar",
					"release_date": "2014-11-07",
					"genre_ids":    []int{878},
				},
			},
		})
	}))
	defer server.Close()

	var logBuf bytes.Buffer
	testLogger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:  "secret-tmdb-key-12345",
		TMDbBaseURL: server.URL,
		HTTPClient:  server.Client(),
		Logger:      testLogger,
		Backoff: &BackoffConfig{
			BaseDelay:  2 * time.Millisecond,
			Factor:     2,
			MaxRetries: 3,
			Jitter:     1 * time.Millisecond,
		},
	})

	meta, err := client.FetchMovieMetadata(context.Background(), "Interstellar", 2014)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if meta.Title != "Interstellar" {
		t.Errorf("expected 'Interstellar', got %q", meta.Title)
	}

	// 1. Verify thread-safe telemetry metrics
	metrics := client.GetRetryMetrics()
	if metrics.TotalRetries != 2 {
		t.Errorf("expected 2 total retries, got %d", metrics.TotalRetries)
	}
	if metrics.RateLimitRetries != 2 {
		t.Errorf("expected 2 rate limit retries, got %d", metrics.RateLimitRetries)
	}
	if metrics.NetworkRetries != 0 {
		t.Errorf("expected 0 network retries, got %d", metrics.NetworkRetries)
	}
	if metrics.TotalBackoffDelay <= 0 {
		t.Errorf("expected positive total backoff delay, got %v", metrics.TotalBackoffDelay)
	}
	if metrics.LastBackoffDelay <= 0 {
		t.Errorf("expected positive last backoff delay, got %v", metrics.LastBackoffDelay)
	}
	if metrics.LastRetryTimestamp.IsZero() {
		t.Errorf("expected non-zero last retry timestamp")
	}

	// 2. Verify structured debug logs
	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "metadata api retry backoff") {
		t.Errorf("expected debug log with message 'metadata api retry backoff', got:\n%s", logOutput)
	}
	if !strings.Contains(logOutput, `"reason":"rate_limit"`) {
		t.Errorf("expected debug log reason 'rate_limit', got:\n%s", logOutput)
	}
	if !strings.Contains(logOutput, `"status_code":429`) {
		t.Errorf("expected debug log status_code 429, got:\n%s", logOutput)
	}
	if !strings.Contains(logOutput, "api_key=REDACTED") {
		t.Errorf("expected api_key to be redacted in URL attribute, got:\n%s", logOutput)
	}
	if strings.Contains(logOutput, "secret-tmdb-key-12345") {
		t.Errorf("raw API key leaked into log output! Content:\n%s", logOutput)
	}
	if !strings.Contains(logOutput, `"jitter_offset":`) {
		t.Errorf("expected jitter_offset in log attributes, got:\n%s", logOutput)
	}

	// 3. Test ResetRetryMetrics
	client.ResetRetryMetrics()
	cleared := client.GetRetryMetrics()
	if cleared.TotalRetries != 0 || cleared.RateLimitRetries != 0 || cleared.TotalBackoffDelay != 0 {
		t.Errorf("expected cleared metrics after ResetRetryMetrics, got %+v", cleared)
	}
}

func TestHTTPMetadataClient_NetworkRetryTelemetry(t *testing.T) {
	var reqCount int
	var mu sync.Mutex

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reqCount++
		current := reqCount
		mu.Unlock()

		if current == 1 {
			hj, ok := w.(http.Hijacker)
			if ok {
				conn, _, _ := hj.Hijack()
				_ = conn.Close()
				return
			}
			http.Error(w, "connection reset", http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]any{
				{
					"title":        "Dune",
					"release_date": "2021-10-22",
				},
			},
		})
	}))
	defer server.Close()

	var logBuf bytes.Buffer
	testLogger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:  "tmdb-key",
		TMDbBaseURL: server.URL,
		HTTPClient:  server.Client(),
		Logger:      testLogger,
		Backoff: &BackoffConfig{
			BaseDelay:  2 * time.Millisecond,
			Factor:     2,
			MaxRetries: 3,
			Jitter:     1 * time.Millisecond,
		},
	})

	meta, err := client.FetchMovieMetadata(context.Background(), "Dune", 2021)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if meta.Title != "Dune" {
		t.Errorf("expected 'Dune', got %q", meta.Title)
	}

	metrics := client.GetRetryMetrics()
	if metrics.TotalRetries != 1 {
		t.Errorf("expected 1 total retry, got %d", metrics.TotalRetries)
	}
	if metrics.NetworkRetries != 1 {
		t.Errorf("expected 1 network retry, got %d", metrics.NetworkRetries)
	}
	if metrics.RateLimitRetries != 0 {
		t.Errorf("expected 0 rate limit retries, got %d", metrics.RateLimitRetries)
	}

	logOutput := logBuf.String()
	if !strings.Contains(logOutput, `"reason":"network_error"`) {
		t.Errorf("expected reason 'network_error' in log output, got:\n%s", logOutput)
	}
	if !strings.Contains(logOutput, `"error":`) {
		t.Errorf("expected error attribute in log output, got:\n%s", logOutput)
	}
	if strings.Contains(logOutput, "secret-key") {
		t.Errorf("secret leaked in network error log! output:\n%s", logOutput)
	}
}

func TestHTTPMetadataClient_SensitiveURLRedactionInNetworkErrorLogs(t *testing.T) {
	// Point to an invalid port where connection is instantly refused
	var logBuf bytes.Buffer
	testLogger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:  "super-secret-tmdb-token-9999",
		TMDbBaseURL: "http://127.0.0.1:54321", // unreachable port
		HTTPClient:  &http.Client{Timeout: 2 * time.Second},
		Logger:      testLogger,
		Backoff: &BackoffConfig{
			BaseDelay:  1 * time.Millisecond,
			Factor:     2,
			MaxRetries: 1,
			Jitter:     0,
		},
	})

	_, err := client.FetchMovieMetadata(context.Background(), "Unreachable", 2024)
	if err == nil {
		t.Fatalf("expected error from unreachable server, got nil")
	}

	logOutput := logBuf.String()
	if strings.Contains(logOutput, "super-secret-tmdb-token-9999") {
		t.Errorf("API key leaked in debug log output:\n%s", logOutput)
	}
	if !strings.Contains(logOutput, "api_key=REDACTED") {
		t.Errorf("expected api_key=REDACTED in sanitized error log, got:\n%s", logOutput)
	}
}

func TestHTTPMetadataClient_ContextCancellationDuringBackoff(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey:  "test-key",
		TMDbBaseURL: server.URL,
		HTTPClient:  server.Client(),
		Backoff: &BackoffConfig{
			BaseDelay:  500 * time.Millisecond, // long delay
			Factor:     2,
			MaxRetries: 3,
			Jitter:     0,
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := client.FetchMovieMetadata(ctx, "TimeoutTest", 2022)
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context deadline exceeded/canceled, got %v", err)
	}

	// Telemetry should NOT have committed retries because the retry sleep was canceled
	metrics := client.GetRetryMetrics()
	if metrics.TotalRetries != 0 {
		t.Errorf("expected 0 recorded retries on canceled backoff, got %d", metrics.TotalRetries)
	}
}

func TestHTTPMetadataClient_ConcurrentAccess(t *testing.T) {
	client := NewHTTPMetadataClient(HTTPMetadataConfig{
		TMDbAPIKey: "key",
	})

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				client.recordRetryTelemetry("rate_limit", time.Duration(j)*time.Millisecond, 100*time.Microsecond)
				_ = client.GetRetryMetrics()
				if j%10 == 0 {
					client.SetLogger(slog.Default())
					client.SetBackoff(DefaultBackoffConfig())
				}
				if j%25 == 0 {
					client.ResetRetryMetrics()
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestEnrichmentEngine_GetRetryMetrics(t *testing.T) {
	mockClient := NewMockMetadataClient()
	engine, err := NewEnrichmentEngine(EngineConfig{
		DataDir: t.TempDir(),
		Client:  mockClient,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	// MockMetadataClient does not implement RetryMetricsProvider
	_, ok := engine.GetRetryMetrics()
	if ok {
		t.Errorf("expected ok=false for mock client without RetryMetricsProvider")
	}

	// Real HTTPMetadataClient implements RetryMetricsProvider
	httpClient := NewHTTPMetadataClient(HTTPMetadataConfig{})
	engineHTTP, err := NewEnrichmentEngine(EngineConfig{
		DataDir: t.TempDir(),
		Client:  httpClient,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer engineHTTP.Close()

	metrics, ok := engineHTTP.GetRetryMetrics()
	if !ok {
		t.Errorf("expected ok=true for HTTPMetadataClient")
	}
	if metrics.TotalRetries != 0 {
		t.Errorf("expected initial 0 retries, got %d", metrics.TotalRetries)
	}
}



