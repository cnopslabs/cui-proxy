package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cui-proxy/internal/adapter/codex"
	"cui-proxy/internal/audit"
	"cui-proxy/internal/config"
	"cui-proxy/internal/decisionlog"
	"cui-proxy/internal/detect"
	"cui-proxy/internal/metrics"
	"cui-proxy/internal/transform"
	"cui-proxy/internal/vault"
)

type guardTestTransport func(*http.Request) (*http.Response, error)

func (f guardTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRequestGuardScreensBeforeForwarding(t *testing.T) {
	for _, tc := range []struct {
		name, verdict string
		wantStatus    int
		wantCalls     int
	}{
		{"allow", "allow", 200, 1},
		{"timeout", "slow", 503, 0},
		{"block", "block", 422, 0},
		{"malformed", "allow extra", 503, 0},
		{"unavailable", "", 503, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := os.MkdirTemp("/tmp", "cpg-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			socket := filepath.Join(dir, "classifier")
			screened := make(chan []byte, 1)
			if tc.verdict != "" {
				listener, err := net.Listen("unix", socket)
				if err != nil {
					t.Fatal(err)
				}
				server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					b, _ := io.ReadAll(r.Body)
					screened <- b
					if tc.verdict == "slow" {
						<-r.Context().Done()
						return
					}
					_, _ = io.WriteString(w, tc.verdict)
				})}
				t.Cleanup(func() { _ = server.Close() })
				go func() { _ = server.Serve(listener) }()
			}
			cfg := &config.Config{Policy: config.Policy{RequestGuard: &config.RequestGuard{Socket: socket, TimeoutMS: 500}}}
			upstream, _ := url.Parse("https://example.invalid")
			rules, err := detect.Build([]config.Rule{{Name: "fixture", Type: "regex", Pattern: "sample-label", Synth: "secret"}}, "")
			if err != nil {
				t.Fatal("cannot build test policy")
			}
			v := vault.New(nil)
			calls := 0
			var forwarded []byte
			p := New(Deps{
				Adapter: codex.New(), Upstream: upstream, Metrics: metrics.New(), Audit: audit.New(8), Decisions: decisionlog.Discard,
				Snapshot: func() Snapshot {
					return Snapshot{cfg, transform.NewSanitizer(rules, v, nil), transform.NewRestorer(v)}
				},
				Transport: guardTestTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					forwarded, _ = io.ReadAll(r.Body)
					if !bytes.Contains(forwarded, []byte("Café")) || len(screened) != 1 {
						t.Error("upstream received input before screening or without normalization")
					}
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: [DONE]\n\n"))}, nil
				}),
			})
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"test","input":"Cafe\u0301 sample-label"}`))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Host = "127.0.0.1"
			r.Header.Set("Content-Type", "application/json")
			p.ServeHTTP(w, r)
			if w.Code != tc.wantStatus || calls != tc.wantCalls {
				t.Fatalf("status=%d upstream calls=%d", w.Code, calls)
			}
			if tc.verdict != "" {
				select {
				case body := <-screened:
					var message struct{ Request json.RawMessage }
					if json.Unmarshal(body, &message) != nil || !bytes.Contains(message.Request, []byte("Café")) || bytes.Contains(message.Request, []byte("sample-label")) {
						t.Error("classifier did not receive sanitized, normalized text")
					}
					if tc.wantCalls == 1 && !bytes.Equal(forwarded, message.Request) {
						t.Error("classifier and provider received different requests")
					}
				default:
					t.Error("classifier was skipped")
				}
			}
		})
	}
}
