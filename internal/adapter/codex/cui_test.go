package codex

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cui-proxy/internal/config"
	"cui-proxy/internal/detect"
	"cui-proxy/internal/transform"
	"cui-proxy/internal/vault"
)

func TestSuspectedCUIRequestPolicy(t *testing.T) {
	rules := []config.Rule{
		{Name: "manual", Type: "regex", Pattern: "sample-project-id", Synth: "secret"},
		{Name: "suspected", Type: "cui"},
	}
	ds, err := detect.Build(rules, "")
	if err != nil {
		t.Fatal(err)
	}
	s := transform.NewSanitizer(ds, vault.New(make([]byte, 32)), nil)
	for _, tc := range []struct {
		name  string
		text  string
		block bool
	}{
		{"banner", "CUI//SP-CTI\nIllustrative document", true},
		{"alternate banner", "CONTROLLED\nIllustrative document", true},
		{"ordinary controlled", "controlled\nIllustrative document", false},
		{"portion", "(CUI) Illustrative document", true},
		{"designation", "Export-controlled technical data", true},
		{"context", "Engineering drawings\nFor a defense contract", true},
		{"structured", `{"context":"Defense contract","contents":"Engineering drawings"}`, true},
		{"mention", "What do the letters CUI stand for?", false},
		{"ordinary technical text", "Engineering drawings for a kitchen remodel", false},
		{"manual", "sample-project-id", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"input": tc.text})
			if err != nil {
				t.Fatal(err)
			}
			out, err := sanitizeRequest(body, s)
			if tc.block {
				assertSuspectedCUI(t, out, err)
				return
			}
			if err != nil {
				t.Fatal("clean or manually sanitizable request was refused")
			}
			if tc.name == "manual" && strings.Contains(string(out), tc.text) {
				t.Fatal("manual rule did not sanitize the request")
			}
		})
	}
}

func TestSuspectedCUIExtractedPDF(t *testing.T) {
	ds, err := detect.Build([]config.Rule{{Name: "suspected", Type: "cui"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	s := transform.NewSanitizer(ds, vault.New(make([]byte, 32)), nil)
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "pdfinfo"), []byte("#!/bin/sh\nprintf 'Pages: 1\\nEncrypted: no\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-test"))
	body := attachmentBody(fmt.Sprintf(`{"type":"input_file","file_data":"data:application/pdf;base64,%s"}`, pdf))
	for _, tc := range []struct {
		name  string
		text  string
		block bool
	}{
		{"suspected", "Defense contract\nManufacturing process specifications", true},
		{"clean", "Illustrative assembly instructions", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' '%s'\n", tc.text)
			if err := os.WriteFile(filepath.Join(dir, "pdftotext"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			out, err := (&Adapter{}).SanitizeRequestWithPolicy(t.Context(), body, s, "extract_text")
			if tc.block {
				assertSuspectedCUI(t, out, err)
				return
			}
			if err != nil || !strings.Contains(string(out), tc.text) || strings.Contains(string(out), pdf) {
				t.Fatal("clean attachment was not replaced with extracted text")
			}
		})
	}
}

func TestSuspectedCUIExtractedImage(t *testing.T) {
	ds, err := detect.Build([]config.Rule{{Name: "suspected", Type: "cui"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	s := transform.NewSanitizer(ds, vault.New(make([]byte, 32)), nil)
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := "#!/bin/sh\nprintf '%s\\n' 'Illustrative export-controlled technical data'\n"
	if err := os.WriteFile(filepath.Join(dir, "tesseract"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	data := base64.StdEncoding.EncodeToString(raw.Bytes())
	body := attachmentBody(fmt.Sprintf(`{"type":"input_image","image_url":"data:image/png;base64,%s"}`, data))
	out, err := (&Adapter{}).SanitizeRequestWithPolicy(t.Context(), body, s, "extract_text")
	assertSuspectedCUI(t, out, err)
}

func assertSuspectedCUI(t *testing.T, out []byte, err error) {
	t.Helper()
	var span *transform.SpanError
	if len(out) != 0 || !errors.Is(err, transform.ErrBlocked) || !errors.As(err, &span) ||
		span.Rule != "suspected" || span.Class != "cui" {
		t.Fatal("expected a metadata-only suspected CUI policy refusal")
	}
}
