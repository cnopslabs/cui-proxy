package attachment

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestOfficeAttachments(t *testing.T) {
	const ole = "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"
	const zip = "PK\x03\x04"
	formats := []struct{ name, mime, signature string }{
		{"doc", "application/msword", ole},
		{"docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", zip},
		{"xls", "application/vnd.ms-excel", ole},
		{"xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", zip},
	}
	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			fakeTool(t, dir, "tika", fmt.Sprintf("test -f input.%s && test -f tika-config.xml && test \"$TMPDIR\" -ef . && test \"$JAVA_TOOL_OPTIONS\" = \"-Xmx256m -Djava.io.tmpdir=.\" || exit 1\nprintf '%%s' '[{\"Content-Type\":%q,\"X-TIKA:content\":\"Garden notes\"}]'\n", format.name, format.mime))
			e := New(context.Background())
			defer e.Close()
			data := "data:" + format.mime + ";base64," + base64.StdEncoding.EncodeToString([]byte(format.signature))
			got, err := e.Extract(File, data)
			if err != nil || got != "Garden notes" {
				t.Fatalf("extraction failed: %v", err)
			}
		})
	}
}

func TestOfficeExtractionRefusesUnvalidatedResults(t *testing.T) {
	const input = "data:application/msword;base64,0M8R4KGxGuE="
	for _, tc := range []struct{ name, result, cause string }{
		{"missing helper", "", "missing_tool"},
		{"wrong type", `[{"Content-Type":"application/vnd.ms-excel","X-TIKA:content":"Garden notes"}]`, "invalid"},
		{"invalid output", `[`, "failed"},
		{"parser exception", `[{"Content-Type":"application/msword","X-TIKA:content":"Garden notes","X-TIKA:EXCEPTION:container_exception":"error"}]`, "failed"},
		{"truncated output", `[{"Content-Type":"application/msword","X-TIKA:content":"Garden notes","X-TIKA:Exception:write_limit_reached":"true"}]`, "failed"},
		{"empty text", `[{"Content-Type":"application/msword"}]`, "empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			if tc.result != "" {
				fakeTool(t, dir, "tika", fmt.Sprintf("printf '%%s' '%s'\n", tc.result))
			}
			e := New(context.Background())
			defer e.Close()
			got, err := e.Extract(File, input)
			if got != "" || err == nil || !strings.HasSuffix(err.Error(), "_"+tc.cause) {
				t.Fatalf("expected %s refusal, got %v", tc.cause, err)
			}
		})
	}
}
