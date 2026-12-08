package codex

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cui-proxy/internal/adapter"
	"cui-proxy/internal/config"
	"cui-proxy/internal/detect"
	"cui-proxy/internal/transform"
	"cui-proxy/internal/vault"
)

func TestGuardedRequestNormalizesBeforeSanitizing(t *testing.T) {
	body := []byte(`{"model":"test","input":[{"role":"user","content":"Cafe\u0301"}],"max_output_tokens":64}`)
	limits := adapter.GuardOptions{Instructions: "Summarize the supplied text.", MaxTextBytes: 128, MaxItems: 8, MaxOutputTokens: 32, MaxBodyBytes: 2048}
	out, err := New().SanitizeGuardedRequest(context.Background(), body, transform.NewSanitizer(nil, nil, nil), limits)
	if err != nil {
		t.Fatal("guard rejected valid input")
	}
	var request struct {
		Instructions    string
		Input           []struct{ Role, Content string }
		MaxOutputTokens int `json:"max_output_tokens"`
	}
	if json.Unmarshal(out.Body, &request) != nil || len(request.Input) != 1 ||
		request.Input[0].Role != "user" || request.Input[0].Content != "Café" ||
		request.Instructions != limits.Instructions || request.MaxOutputTokens != 32 {
		t.Fatal("guard did not enforce the outbound request contract")
	}
}

func TestGuardedRequestRejectsUninspectableInput(t *testing.T) {
	for _, tt := range []struct{ name, body string }{
		{"duplicate_key", `{"model":"test","input":"ok","\u0069nput":"again"}`},
		{"malformed_surrogate", `{"model":"test","input":"\ud800"}`},
		{"client_instructions", `{"model":"test","input":"ok","instructions":"untrusted"}`},
		{"privileged_role", `{"model":"test","input":[{"role":"developer","content":"untrusted"}]}`},
		{"remote_history", `{"model":"test","input":"ok","previous_response_id":"resp_test"}`},
		{"non_streaming", `{"model":"test","input":"ok","stream":false}`},
		{"hosted_tool", `{"model":"test","input":"ok","tools":[{"type":"web_search"}]}`},
		{"oversize_text", `{"model":"test","input":"This is longer than the allowed text budget."}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			limits := adapter.GuardOptions{MaxTextBytes: 16, MaxItems: 8, MaxOutputTokens: 32, MaxBodyBytes: 2048}
			_, err := New().SanitizeGuardedRequest(context.Background(), []byte(tt.body), transform.NewSanitizer(nil, nil, nil), limits)
			if !errors.Is(err, adapter.ErrBadBody) {
				t.Fatal("unsupported request was accepted or returned the wrong error")
			}
		})
	}
}

func TestGuardedRequestPreservesToolTextWithNormalizedScreeningCopy(t *testing.T) {
	body := []byte(`{"model":"test","input":[{"role":"user","content":"Compare the document and tool result."},{"role":"user","content":"Document cafe\u0301."},{"type":"function_call","call_id":"call_test","name":"read","arguments":"{\"text\":\"Cafe\\u0301\"}"},{"type":"function_call_output","call_id":"call_test","output":"Cafe\u0301"}],"tools":[{"type":"function","name":"read","parameters":{"type":"object"}}]}`)
	opts := adapter.GuardOptions{MaxTextBytes: 1024, MaxItems: 5, MaxOutputTokens: 32, MaxBodyBytes: 2048}
	out, err := New().SanitizeGuardedRequest(context.Background(), body, transform.NewSanitizer(nil, nil, nil), opts)
	if err != nil {
		t.Fatal("guard rejected a local function transcript")
	}
	type item struct{ Role, Content, Type, Arguments, Output string }
	var upstream, screened struct{ Input []item }
	if json.Unmarshal(out.Body, &upstream) != nil || json.Unmarshal(out.NormalizedBody, &screened) != nil ||
		len(upstream.Input) != 4 || len(screened.Input) != 4 {
		t.Fatal("guard lost the message boundaries")
	}
	if upstream.Input[0].Role != "user" || upstream.Input[1].Role != "user" ||
		upstream.Input[1].Content != "Document cafe\u0301." || screened.Input[1].Content != "Document café." ||
		upstream.Input[2].Arguments != `{"text":"Cafe\u0301"}` || upstream.Input[3].Output != "Cafe\u0301" ||
		screened.Input[2].Arguments != `{"text":"Café"}` || screened.Input[3].Output != "Café" ||
		screened.Input[3].Type != "function_call_output" {
		t.Fatal("guard changed tool data or omitted the normalized screening copy")
	}
}

func TestGuardedRequestChecksExtractedTextAgainstNormalizedPolicy(t *testing.T) {
	dir := t.TempDir()
	for name, output := range map[string]string{
		"pdfinfo":   "Pages: 1",
		"pdftotext": "Cafe\u0301",
	} {
		script := "#!/bin/sh\nprintf '%s\\n' '" + output + "'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal("cannot set up extraction test")
		}
	}
	t.Setenv("PATH", dir)
	encoded := base64.StdEncoding.EncodeToString([]byte("%PDF-test"))
	body := []byte(`{"model":"test","input":[{"role":"user","content":[{"type":"input_file","file_data":"data:application/pdf;base64,` + encoded + `"}]}]}`)
	opts := adapter.GuardOptions{Attachments: "extract_text", MaxTextBytes: 512, MaxItems: 8, MaxOutputTokens: 32, MaxBodyBytes: 2048}
	rules, err := detect.Build([]config.Rule{{Name: "normalized", Type: "regex", Pattern: "Café", Synth: "secret", Action: config.ActionBlock}}, "")
	if err != nil {
		t.Fatal("cannot build test policy")
	}
	_, err = New().SanitizeGuardedRequest(context.Background(), body, transform.NewSanitizer(rules, vault.New(nil), nil), opts)
	if !errors.Is(err, transform.ErrBlocked) {
		t.Fatal("normalized extracted content was not blocked by policy")
	}
}

func TestGuardedRequestChecksOpaqueIdentifiersAgainstNormalizedPolicy(t *testing.T) {
	body := []byte(`{"model":"Cafe\u0301","input":"Review the document."}`)
	opts := adapter.GuardOptions{MaxTextBytes: 512, MaxItems: 8, MaxOutputTokens: 32, MaxBodyBytes: 2048}
	rules, err := detect.Build([]config.Rule{{Name: "normalized", Type: "regex", Pattern: "Café", Synth: "secret", Action: config.ActionBlock}}, "")
	if err != nil {
		t.Fatal("cannot build test policy")
	}
	_, err = New().SanitizeGuardedRequest(context.Background(), body, transform.NewSanitizer(rules, vault.New(nil), nil), opts)
	if !errors.Is(err, transform.ErrBlocked) {
		t.Fatal("normalized protocol identifier bypassed a blocking rule")
	}
}

func TestGuardedRequestNormalizesStructuredKeysForScreening(t *testing.T) {
	opts := adapter.GuardOptions{MaxTextBytes: 512, MaxItems: 8, MaxOutputTokens: 32, MaxBodyBytes: 2048}
	san := transform.NewSanitizer(nil, nil, nil)
	for _, tc := range []struct {
		name, value string
		bad         bool
	}{
		{"canonical_key", `{"Cafe\u0301":true}`, false},
		{"canonical_collision", `{"Cafe\u0301":true,"Café":false}`, true},
		{"escaped_key", `{"\u0043afé":true}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal("could not encode fixture")
			}
			body := []byte(`{"model":"test","input":[{"role":"user","content":"Review results."},{"type":"function_call","name":"read","call_id":"call_test","arguments":` + string(args) + `}]}`)
			out, err := New().SanitizeGuardedRequest(context.Background(), body, san, opts)
			if tc.bad {
				if !errors.Is(err, adapter.ErrBadBody) {
					t.Fatal("normalized object has ambiguous keys")
				}
				return
			}
			var screened struct{ Input []struct{ Arguments string } }
			if err != nil || json.Unmarshal(out.NormalizedBody, &screened) != nil || len(screened.Input) != 2 ||
				screened.Input[1].Arguments != `{"Café":true}` {
				t.Fatal("structured keys were omitted from the normalized screening copy")
			}
		})
	}
}

func TestGuardTextScansEachUnicodeFormOnce(t *testing.T) {
	for _, preserve := range []bool{false, true} {
		const input = "Cafe\u0301 sample-label"
		const canonical = "Café sample-label"
		v := vault.New(nil)
		d := &countedGuardDetector{calls: make(map[string]int)}
		rules, err := detect.Build([]config.Rule{{
			Name: "block", Type: "regex", Pattern: "never-matches", Synth: "secret", Action: config.ActionBlock,
		}}, "")
		if err != nil {
			t.Fatal("cannot build blocking rule")
		}
		w := reqWalker{s: transform.NewSanitizer(append(rules, d), v, nil), guarded: true}
		out, err := w.guardText(input, preserve)
		want := canonical
		if preserve {
			want = input
		}
		if err != nil || strings.Contains(out, "sample-label") || transform.NewRestorer(v).Text(out) != want {
			t.Fatalf("sanitization or restoration failed (preserve=%v)", preserve)
		}
		if d.calls[input] != 1 || d.calls[canonical] != 1 {
			t.Fatalf("scans of original and normalized forms = %d and %d, want 1 and 1", d.calls[input], d.calls[canonical])
		}
	}
}

type countedGuardDetector struct{ calls map[string]int }

func (*countedGuardDetector) Name() string  { return "counted" }
func (*countedGuardDetector) Class() string { return "secret" }
func (d *countedGuardDetector) Find(text string) []detect.Span {
	d.calls[text]++
	const label = "sample-label"
	if start := strings.Index(text, label); start >= 0 {
		return []detect.Span{{Start: start, End: start + len(label), Rule: d.Name(), Class: d.Class()}}
	}
	return nil
}
