package config

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// RequestGuard enables local screening on the Responses route.
type RequestGuard struct {
	Socket          string `yaml:"socket"`
	Instructions    string `yaml:"instructions"`
	MaxTextBytes    int    `yaml:"max_text_bytes"`
	MaxItems        int    `yaml:"max_items"`
	MaxOutputTokens int    `yaml:"max_output_tokens"`
	TimeoutMS       int    `yaml:"timeout_ms"`
}

func (g RequestGuard) WithDefaults() RequestGuard {
	if g.MaxTextBytes == 0 {
		g.MaxTextBytes = 64 << 10
	}
	if g.MaxItems == 0 {
		g.MaxItems = 128
	}
	if g.MaxOutputTokens == 0 {
		g.MaxOutputTokens = 4096
	}
	if g.TimeoutMS == 0 {
		g.TimeoutMS = 2000
	}
	return g
}

func (g RequestGuard) Timeout() time.Duration { return time.Duration(g.TimeoutMS) * time.Millisecond }

func (g RequestGuard) validate() error {
	if !filepath.IsAbs(g.Socket) || strings.ContainsRune(g.Socket, 0) || strings.HasSuffix(g.Socket, "/") {
		return errors.New("config: policy.request_guard.socket must be an absolute socket path")
	}
	g = g.WithDefaults()
	if g.MaxTextBytes < 1 || g.MaxItems < 1 || g.MaxOutputTokens < 16 || g.TimeoutMS < 1 || g.TimeoutMS > 30000 {
		return errors.New("config: policy.request_guard has an invalid limit")
	}
	if !utf8.ValidString(g.Instructions) || len(g.Instructions) > g.MaxTextBytes {
		return errors.New("config: policy.request_guard.instructions exceed the text limit or are invalid UTF-8")
	}
	return nil
}
