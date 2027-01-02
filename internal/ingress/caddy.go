package ingress

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

var _ IngressManager = (*CaddyClient)(nil)

// CaddyClient communicates with the Caddy Admin API over a Unix domain socket
// (unix:///run/caddy/admin.sock) or HTTP URL to synchronize dynamic routes and check status.
type CaddyClient struct {
	adminURL    string
	adminListen string
	httpClient  *http.Client
	logger      *slog.Logger
}

// NewCaddyClient initializes a new Caddy Admin API client.
func NewCaddyClient(adminURL string, logger *slog.Logger) *CaddyClient {
	if adminURL == "" {
		adminURL = "http://caddy:2019"
	}
	if logger == nil {
		logger = slog.Default()
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
	}
	effectiveURL := strings.TrimRight(adminURL, "/")
	adminListen := "127.0.0.1:2019"

	if strings.HasPrefix(effectiveURL, "unix://") {
		sockPath := strings.TrimPrefix(effectiveURL, "unix://")
		adminListen = "unix/" + sockPath
		effectiveURL = "http://localhost"
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		client.Transport = &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", sockPath)
			},
		}
	}

	return &CaddyClient{
		adminURL:    effectiveURL,
		adminListen: adminListen,
		httpClient:  client,
		logger:      logger,
	}
}

// AdminURL returns the configured Caddy Admin API base URL.
func (c *CaddyClient) AdminURL() string {
	return c.adminURL
}

// BuildCaddyConfig constructs a Caddy JSON configuration payload
// supporting /api and /api/* proxying to sovereign-daemon:8080, subpath routing
// with prefix trimming for registered spokes, and fallback to sovereign-web:3000.
func (c *CaddyClient) BuildCaddyConfig(routes []RouteConfig) map[string]any {
	var caddyRoutes []map[string]any

	// 1. API route: reverse proxy /api and /api/* to sovereign-daemon:8080 preserving path
	caddyRoutes = append(caddyRoutes, map[string]any{
		"@id": "route-api",
		"match": []map[string]any{
			{"path": []string{"/api", "/api/*"}},
		},
		"handle": []map[string]any{
			{
				"handler": "reverse_proxy",
				"upstreams": []map[string]any{
					{"dial": "sovereign-daemon:8080"},
				},
				"headers": map[string]any{
					"request": map[string]any{
						"set": map[string][]string{
							"Host":               {"{http.request.host}"},
							"X-Real-IP":          {"{http.request.remote.host}"},
							"X-Forwarded-For":    {"{http.request.remote.host}"},
							"X-Forwarded-Proto":  {"{http.request.scheme}"},
							"X-Forwarded-Host":   {"{http.request.host}"},
							"X-Forwarded-Prefix": {"/api"},
						},
					},
				},
			},
		},
	})

	// 2. AI Inference API route: reverse proxy /v1 and /v1/* to sovereign-daemon:8080
	caddyRoutes = append(caddyRoutes, map[string]any{
		"@id": "route-v1",
		"match": []map[string]any{
			{"path": []string{"/v1", "/v1/*"}},
		},
		"handle": []map[string]any{
			{
				"handler": "reverse_proxy",
				"upstreams": []map[string]any{
					{"dial": "sovereign-daemon:8080"},
				},
				"headers": map[string]any{
					"request": map[string]any{
						"set": map[string][]string{
							"Host":               {"{http.request.host}"},
							"X-Real-IP":          {"{http.request.remote.host}"},
							"X-Forwarded-For":    {"{http.request.remote.host}"},
							"X-Forwarded-Proto":  {"{http.request.scheme}"},
							"X-Forwarded-Host":   {"{http.request.host}"},
							"X-Forwarded-Prefix": {"/v1"},
						},
					},
				},
			},
		},
	})

	// 3. Explicit /drop frontend entrypoint
	caddyRoutes = append(caddyRoutes, map[string]any{
		"@id": "route-drop",
		"match": []map[string]any{
			{"path": []string{"/drop", "/drop/*"}},
		},
		"handle": []map[string]any{
			{
				"handler": "reverse_proxy",
				"upstreams": []map[string]any{
					{"dial": "sovereign-web:3000"},
				},
				"headers": map[string]any{
					"request": map[string]any{
						"set": map[string][]string{
							"Host":              {"{http.request.host}"},
							"X-Real-IP":         {"{http.request.remote.host}"},
							"X-Forwarded-For":   {"{http.request.remote.host}"},
							"X-Forwarded-Proto": {"{http.request.scheme}"},
							"X-Forwarded-Host":  {"{http.request.host}"},
						},
					},
				},
			},
		},
	})

	// 4. Dynamic spoke routes: guard against empty subpaths, duplicates, and air-gapped llama (/v1)
	seenSubpaths := make(map[string]bool)
	for _, r := range routes {
		if r.Service == "" || r.Port == 0 {
			continue
		}
		if r.Service == "llama" || r.Service == "sovereign-llama" {
			continue
		}

		trimmed := strings.Trim(r.Subpath, "/")
		if trimmed == "" || trimmed == "v1" || trimmed == "api" || trimmed == "drop" {
			continue
		}

		cleanSubpath := "/" + trimmed
		if seenSubpaths[cleanSubpath] {
			continue
		}
		seenSubpaths[cleanSubpath] = true

		upstreamHost := r.Service
		if !strings.HasPrefix(upstreamHost, "sovereign-") && !strings.Contains(upstreamHost, ".") && upstreamHost != "localhost" {
			upstreamHost = "sovereign-" + upstreamHost
		}
		upstreamDial := fmt.Sprintf("%s:%d", upstreamHost, r.Port)

		matchPaths := []string{cleanSubpath, cleanSubpath + "/*"}
		if cleanSubpath == "/chat" {
			// Open WebUI is compiled with a root base path (/) and breaks under subpath prefix stripping.
			// Redirect /chat and /chat/* to the dedicated Caddy listener on :3001 (srv_3001).
			caddyRoutes = append(caddyRoutes, map[string]any{
				"@id": "route-chat-redirect",
				"match": []map[string]any{
					{"path": []string{"/chat", "/chat/*"}},
				},
				"handle": []map[string]any{
					{
						"handler":     "static_response",
						"status_code": 302,
						"headers": map[string][]string{
							"Location": {fmt.Sprintf("http://{http.request.host}:%d/", r.Port)},
						},
					},
				},
			})
			continue
		}
		if cleanSubpath == "/media" {
			// Redirect /media and /media/ directly to /media/web/ to bypass Jellyfin's relative 302 Location: web/.
			caddyRoutes = append(caddyRoutes, map[string]any{
				"@id": "route-media-redirect",
				"match": []map[string]any{
					{"path": []string{"/media", "/media/"}},
				},
				"handle": []map[string]any{
					{
						"handler":     "static_response",
						"status_code": 301,
						"headers": map[string][]string{
							"Location": {"/media/web/"},
						},
					},
				},
			})
			matchPaths = []string{"/media/*"}
		} else if cleanSubpath == "/music" || cleanSubpath == "/audiobooks" || cleanSubpath == "/docs" {
			// Redirect /<subpath> -> /<subpath>/ permanently so relative redirects and assets resolve inside the subpath.
			redirectID := fmt.Sprintf("route-%s-redirect", trimmed)
			caddyRoutes = append(caddyRoutes, map[string]any{
				"@id": redirectID,
				"match": []map[string]any{
					{"path": []string{cleanSubpath}},
				},
				"handle": []map[string]any{
					{
						"handler":     "static_response",
						"status_code": 301,
						"headers": map[string][]string{
							"Location": {cleanSubpath + "/"},
						},
					},
				},
			})
			matchPaths = []string{cleanSubpath + "/*"}
		}

		// Navidrome (ND_BASEURL=/music) and Paperless-ngx (PAPERLESS_FORCE_SCRIPT_NAME=/docs,
		// GRANIAN_URL_PATH_PREFIX=/docs) expect their subpath prefix intact.
		spokeHandles := make([]map[string]any, 0, 2)
		if cleanSubpath != "/music" && cleanSubpath != "/docs" {
			spokeHandles = append(spokeHandles, map[string]any{
				"handler":           "rewrite",
				"strip_path_prefix": cleanSubpath,
			})
		}
		spokeHandles = append(spokeHandles, map[string]any{
			"handler": "reverse_proxy",
			"upstreams": []map[string]any{
				{"dial": upstreamDial},
			},
			"headers": map[string]any{
				"request": map[string]any{
					"set": map[string][]string{
						"Host":               {"{http.request.host}"},
						"X-Real-IP":          {"{http.request.remote.host}"},
						"X-Forwarded-For":    {"{http.request.remote.host}"},
						"X-Forwarded-Proto":  {"{http.request.scheme}"},
						"X-Forwarded-Host":   {"{http.request.host}"},
						"X-Forwarded-Prefix": {cleanSubpath},
					},
				},
			},
		})

		caddyRoutes = append(caddyRoutes, map[string]any{
			"@id": fmt.Sprintf("route-spoke-%s", trimmed),
			"match": []map[string]any{
				{"path": matchPaths},
			},
			"handle": spokeHandles,
		})
	}

	// 5. Fallback route: reverse proxy / and all remaining paths to sovereign-web:3000
	caddyRoutes = append(caddyRoutes, map[string]any{
		"@id": "route-web",
		"handle": []map[string]any{
			{
				"handler": "reverse_proxy",
				"upstreams": []map[string]any{
					{"dial": "sovereign-web:3000"},
				},
				"headers": map[string]any{
					"request": map[string]any{
						"set": map[string][]string{
							"Host":              {"{http.request.host}"},
							"X-Real-IP":         {"{http.request.remote.host}"},
							"X-Forwarded-For":   {"{http.request.remote.host}"},
							"X-Forwarded-Proto": {"{http.request.scheme}"},
							"X-Forwarded-Host":  {"{http.request.host}"},
						},
					},
				},
			},
		},
	})

	tlsRoutes := []map[string]any{
		{
			"@id": "route-tls-hosts",
			"match": []map[string]any{
				{"host": []string{"sovereign.local", "localhost"}},
			},
			"handle": []map[string]any{
				{
					"handler": "subroute",
					"routes":  caddyRoutes,
				},
			},
			"terminal": true,
		},
	}

	servers := map[string]any{
		"srv0": map[string]any{
			"listen": []string{":80"},
			"automatic_https": map[string]any{
				"disable_redirects": true,
			},
			"routes": caddyRoutes,
		},
		"srv_tls": map[string]any{
			"listen": []string{":443"},
			"automatic_https": map[string]any{
				"disable_redirects": true,
			},
			"routes": tlsRoutes,
		},
	}

	// Add dedicated port reverse proxy servers for spokes (excluding internal/air-gapped ports)
	seenPorts := make(map[int]bool)
	for _, r := range routes {
		if r.Service == "" || r.Service == "llama" || r.Service == "sovereign-llama" {
			continue
		}
		if r.Port > 0 && r.Port != 80 && r.Port != 443 && r.Port != 2019 && r.Port != 8080 && !seenPorts[r.Port] {
			seenPorts[r.Port] = true
			serverID := fmt.Sprintf("srv_%d", r.Port)
			upstreamHost := r.Service
			if !strings.HasPrefix(upstreamHost, "sovereign-") && !strings.Contains(upstreamHost, ".") && upstreamHost != "localhost" {
				upstreamHost = "sovereign-" + upstreamHost
			}
			upstreamDial := fmt.Sprintf("%s:%d", upstreamHost, r.Port)
			servers[serverID] = map[string]any{
				"listen": []string{fmt.Sprintf(":%d", r.Port)},
				"routes": []map[string]any{
					{
						"@id": fmt.Sprintf("route-direct-%d", r.Port),
						"handle": []map[string]any{
							{
								"handler": "reverse_proxy",
								"upstreams": []map[string]any{
									{"dial": upstreamDial},
								},
								"headers": map[string]any{
									"request": map[string]any{
										"set": map[string][]string{
											"Host":              {"{http.request.hostport}"},
											"X-Real-IP":         {"{http.request.remote.host}"},
											"X-Forwarded-For":   {"{http.request.remote.host}"},
											"X-Forwarded-Proto": {"{http.request.scheme}"},
											"X-Forwarded-Host":  {"{http.request.hostport}"},
										},
									},
								},
							},
						},
					},
				},
			}
		}
	}

	adminListen := c.adminListen
	if adminListen == "" {
		adminListen = "127.0.0.1:2019"
	}
	adminCfg := map[string]any{
		"listen": adminListen,
	}
	if strings.HasPrefix(adminListen, "unix/") {
		adminCfg["origins"] = []string{"localhost", "127.0.0.1"}
	}

	return map[string]any{
		"admin": adminCfg,
		"apps": map[string]any{
			"http": map[string]any{
				"servers": servers,
			},
			"tls": map[string]any{
				"automation": map[string]any{
					"policies": []map[string]any{
						{
							"subjects": []string{"sovereign.local", "localhost"},
							"issuers": []map[string]any{
								{"module": "internal"},
							},
						},
					},
				},
			},
		},
	}
}

// SyncRoutes loads the generated Caddy JSON route table into Caddy via POST /load.
func (c *CaddyClient) SyncRoutes(ctx context.Context, routes []RouteConfig) error {
	payload := c.BuildCaddyConfig(routes)
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal caddy config: %w", err)
	}

	loadURL := c.adminURL + "/load"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loadURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create caddy /load request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.logger.Error("failed to communicate with caddy admin API", "error", err, "url", loadURL)
		return fmt.Errorf("caddy admin api unreachable at %s: %w", loadURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		c.logger.Error("caddy admin API rejected config", "status", resp.StatusCode, "response", string(body))
		return fmt.Errorf("caddy load rejected with status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	c.logger.Info("caddy route table synchronized successfully", "routes_count", len(routes))
	return nil
}

// GetStatus checks connectivity with Caddy Admin API via GET /config/.
func (c *CaddyClient) GetStatus(ctx context.Context) (map[string]any, error) {
	configURL := c.adminURL + "/config/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, configURL, nil)
	if err != nil {
		return map[string]any{
			"status":    "error",
			"connected": false,
			"admin_url": c.adminURL,
			"error":     err.Error(),
		}, fmt.Errorf("failed to create caddy status request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return map[string]any{
			"status":    "error",
			"connected": false,
			"admin_url": c.adminURL,
			"error":     err.Error(),
		}, fmt.Errorf("caddy admin api unreachable at %s: %w", configURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return map[string]any{
			"status":      "error",
			"connected":   false,
			"admin_url":   c.adminURL,
			"status_code": resp.StatusCode,
			"error":       strings.TrimSpace(string(body)),
		}, fmt.Errorf("caddy config returned status %d", resp.StatusCode)
	}

	var parsed any
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return map[string]any{
			"status":    "ok",
			"connected": true,
			"admin_url": c.adminURL,
		}, nil
	}

	return map[string]any{
		"status":    "ok",
		"connected": true,
		"admin_url": c.adminURL,
		"config":    parsed,
	}, nil
}
