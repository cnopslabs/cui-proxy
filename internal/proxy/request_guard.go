package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"

	"cui-proxy/internal/adapter"
	"cui-proxy/internal/config"
)

func guardedContentType(header http.Header) bool {
	values := header.Values("Content-Type")
	if len(values) != 1 {
		return false
	}
	media, params, err := mime.ParseMediaType(values[0])
	if err != nil || media != "application/json" {
		return false
	}
	if len(params) == 0 {
		return true
	}
	return len(params) == 1 && strings.EqualFold(params["charset"], "utf-8")
}

// screen sends the exact outgoing body together with any NFC screening copy.
// Only local Unix socket dialing is possible. RoundTrip cannot follow redirects.
func screen(ctx context.Context, guard config.RequestGuard, input adapter.GuardedRequest) string {
	ctx, cancel := context.WithTimeout(ctx, guard.Timeout())
	defer cancel()
	envelope := struct {
		Request           json.RawMessage `json:"request"`
		NormalizedRequest json.RawMessage `json:"normalized_request,omitempty"`
	}{input.Body, input.NormalizedBody}
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(envelope); err != nil {
		return reasonScreenError
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/classify", &body)
	if err != nil {
		return reasonScreenError
	}
	req.Header.Set("Content-Type", "application/json")
	var dialer net.Dialer
	transport := &http.Transport{
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 4 << 10,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", guard.Socket)
		},
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return reasonScreenError
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return reasonScreenError
	}
	// Read one byte beyond the longest supported verdict to detect truncation.
	verdict, err := io.ReadAll(io.LimitReader(resp.Body, 6))
	if err != nil || ctx.Err() != nil {
		return reasonScreenError
	}
	switch string(verdict) {
	case "allow":
		return ""
	case "block":
		return reasonScreenBlock
	default:
		return reasonScreenError
	}
}
