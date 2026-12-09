package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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

func TestGuardPublishesMappingsOnlyAfterApproval(t *testing.T) {
	for _, tc := range []struct {
		name, verdict    string
		status, mappings int
	}{
		{"allow", "allow", 200, 2},
		{"block", "block", 422, 0},
		{"invalid verdict", "unknown", 503, 0},
		{"unavailable", "", 503, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			h, v := guardedVaultProxy(t, func(w http.ResponseWriter, _ *http.Request, v *vault.Vault) {
				if v.Len() != 0 {
					t.Error("unapproved mappings visible in the shared vault")
				}
				io.WriteString(w, tc.verdict)
			}, func() { calls++ }, tc.verdict != "")
			resp := issueGuardedVaultRequest(h)
			if resp.Code != tc.status || v.Len() != tc.mappings || (calls > 0) != (tc.status == 200) {
				t.Fatalf("status %d, mappings %d, upstream calls %d", resp.Code, v.Len(), calls)
			}
			if tc.status != 200 && v.Changes() != 0 {
				t.Fatal("refused request made the persistent vault dirty")
			}
		})
	}
}

func TestGuardReusesApprovalWhenPreparedBodyIsUnchanged(t *testing.T) {
	var calls atomic.Int32
	h, v := guardedVaultProxy(t, func(w http.ResponseWriter, _ *http.Request, v *vault.Vault) {
		if calls.Add(1) == 1 {
			v.Reserve("unrelated reservation")
		}
		io.WriteString(w, "allow")
	}, func() {}, true)
	resp := issueGuardedVaultRequest(h)
	if resp.Code != 200 || calls.Load() != 1 || v.Len() != 2 {
		t.Fatalf("status %d, approvals %d, mappings %d", resp.Code, calls.Load(), v.Len())
	}
}

func TestGuardRescreensAfterMappingConflict(t *testing.T) {
	var mu sync.Mutex
	var first, approved string
	h, v := guardedVaultProxy(t, func(w http.ResponseWriter, r *http.Request, v *vault.Vault) {
		var envelope struct {
			Request struct {
				Input []struct{ Content []struct{ Text string } }
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&envelope); err != nil {
			t.Error("invalid classifier request")
			return
		}
		alias := envelope.Request.Input[0].Content[0].Text
		mu.Lock()
		defer mu.Unlock()
		if first == "" {
			first = alias
			v.Reserve(alias)
		} else {
			approved = alias
		}
		io.WriteString(w, "allow")
	}, func() {}, true)
	resp := issueGuardedVaultRequest(h)
	mu.Lock()
	defer mu.Unlock()
	if resp.Code != 200 || approved == "" || approved == first || v.IsSynthetic(first) || !v.IsSynthetic(approved) {
		t.Fatal("request was not rescreened with a new mapping after a concurrent reservation")
	}
}

func guardedVaultProxy(t *testing.T, classify func(http.ResponseWriter, *http.Request, *vault.Vault), forward func(), start bool) (http.Handler, *vault.Vault) {
	t.Helper()
	v := vault.New([]byte("local test key"))
	detectors, err := detect.Build([]config.Rule{{Name: "test", Type: "regex", Pattern: "GARDEN-[0-9]{5}", Synth: "secret"}}, "")
	if err != nil {
		t.Fatal("compile synthetic detector")
	}
	dir, err := os.MkdirTemp("/tmp", "cui-g-")
	if err != nil {
		t.Fatal("create short socket directory")
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "g.sock")
	if start {
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal("start local classifier")
		}
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { classify(w, r, v) })}
		t.Cleanup(func() { server.Close() })
		go server.Serve(listener)
	}
	upstream, _ := url.Parse("https://upstream.example")
	cfg := &config.Config{Policy: config.Policy{OnError: "block", RequestGuard: &config.RequestGuard{Socket: socket}}}
	snap := Snapshot{Cfg: cfg, Sanitizer: transform.NewSanitizer(detectors, v, nil), Restorer: transform.NewRestorer(v)}
	h := New(Deps{
		Adapter: codex.New(), Upstream: upstream, Snapshot: func() Snapshot { return snap },
		Metrics: metrics.New(), Audit: audit.New(16), Decisions: decisionlog.Discard,
		PersistMappings: func(context.Context) error {
			if v.Len() != 2 {
				t.Error("approved mappings were not visible at the durability checkpoint")
			}
			return nil
		},
		Transport: guardTestTransport(func(*http.Request) (*http.Response, error) {
			forward()
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: [DONE]\n\n"))}, nil
		}),
	})
	return h, v
}

func issueGuardedVaultRequest(h http.Handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "http://localhost/v1/responses", strings.NewReader(`{"model":"local-test","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"GARDEN-41000"}]}]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Codex-Turn-Metadata", `{"cwd":"/tmp/GARDEN-41001"}`)
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	return resp
}
