package notify

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"sovereign/internal/netutil"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestWebhookClient_BlocksLoopbackAndMetadata_AllowsRFC1918(t *testing.T) {
	client := NewWebhookClient()
	payload := &WebhookDeadlinePayload{
		ID:            "alert-ssrf-test",
		DocumentID:    "doc-1",
		Title:         "Test",
		DueDate:       "2027-01-15",
		DaysRemaining: 14,
		URL:           "http://sovereign.local/docs/doc-1",
	}

	// 1. Loopback and cloud metadata must be blocked at dial time.
	for _, blockedURL := range []string{
		"http://127.0.0.1:8080/hook",
		"http://169.254.169.254/latest/meta-data/",
	} {
		err := client.SendWebhook(context.Background(), blockedURL, payload)
		if err == nil || !strings.Contains(err.Error(), "destination address is not permitted") {
			t.Errorf("expected SSRF block for %s, got %v", blockedURL, err)
		}
	}

	// 2. Redirect from a public URL to 169.254.169.254 must be blocked at dial time before sending HTTP traffic.
	safeTransport := client.client.Transport
	client.SetHTTPClient(&http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "public.example.test" {
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": []string{"http://169.254.169.254/latest/meta-data/"}},
					Body:       http.NoBody,
					Request:    req,
				}, nil
			}
			return safeTransport.RoundTrip(req)
		}),
	})

	err := client.SendWebhook(context.Background(), "http://public.example.test/redirect", payload)
	if err == nil || !strings.Contains(err.Error(), "destination address is not permitted") {
		t.Fatalf("expected redirect to 169.254.169.254 to be blocked at dial time, got %v", err)
	}

	// 3. Home-LAN RFC1918 Home Assistant target (192.168.1.50) must be ALLOWED by the webhook SSRF policy.
	if netutil.IsBlockedAddr(netip.MustParseAddr("192.168.1.50"), true) {
		t.Fatalf("expected 192.168.1.50 to be permitted by webhook RFC1918 policy")
	}

	// Verify real Home Assistant LAN webhook fixture succeeds end-to-end through the webhook SSRF guard.
	var deliveredToLAN bool
	lanClient := NewWebhookClient()
	lanClient.SetHTTPClient(&http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if netutil.IsBlockedAddr(netip.MustParseAddr(req.URL.Hostname()), true) {
				return nil, netutil.ErrSSRFBlocked
			}
			if req.URL.Host == "192.168.1.50:8123" && req.URL.Path == "/api/webhook/sovereign" {
				deliveredToLAN = true
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       http.NoBody,
					Header:     make(http.Header),
					Request:    req,
				}, nil
			}
			t.Fatalf("unexpected LAN request: %s", req.URL.String())
			return nil, nil
		}),
	})

	if err := lanClient.SendWebhook(context.Background(), "http://192.168.1.50:8123/api/webhook/sovereign", payload); err != nil {
		t.Fatalf("expected Home Assistant LAN webhook delivery to succeed, got %v", err)
	}
	if !deliveredToLAN {
		t.Fatalf("expected LAN webhook fixture to receive payload")
	}
}
