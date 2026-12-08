package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"cui-proxy/internal/adapter"
	"cui-proxy/internal/detect"
	"cui-proxy/internal/transform"
)

func (*Adapter) SanitizeGuardedRequest(ctx context.Context, body []byte, s *transform.Sanitizer, opts adapter.GuardOptions) (adapter.GuardedRequest, error) {
	var out adapter.GuardedRequest
	if !utf8.Valid(body) || !json.Valid(body) || int64(len(body)) > opts.MaxBodyBytes {
		return out, ErrBadBody
	}
	root, err := parseStrict(body, 0)
	if err != nil {
		return out, err
	}
	if err := checkGuardShape(root, opts, false); err != nil {
		return out, err
	}
	if input := root.get("input"); input.kind == '"' {
		message := &node{kind: '{', keys: []string{"role", "content"}, kids: []*node{guardString("user"), input}, dirty: true}
		root.setGuardMember("input", &node{kind: '[', kids: []*node{message}, dirty: true})
	}
	if root.get("stream") == nil {
		root.setGuardMember("stream", &node{kind: 'l', raw: []byte("true")})
	}
	if opts.Instructions != "" {
		root.setGuardMember("instructions", guardString(opts.Instructions))
	}
	limit := opts.MaxOutputTokens
	if requested := root.get("max_output_tokens"); requested != nil {
		n, _ := strconv.Atoi(requested.str) // validated by checkGuardShape
		limit = min(limit, n)
	}
	tokenLimit := []byte(strconv.Itoa(limit))
	root.setGuardMember("max_output_tokens", &node{kind: '0', raw: tokenLimit, str: string(tokenLimit)})
	w := reqWalker{s: s, guarded: true}
	if err := w.walkRequest(ctx, root, opts.Attachments); err != nil {
		return out, err
	}
	if err := checkGuardShape(root, opts, true); err != nil {
		return out, err
	}
	out.Body = root.encode(true)
	if int64(len(out.Body)) > opts.MaxBodyBytes {
		return adapter.GuardedRequest{}, ErrBadBody
	}
	// The exact provider body is already serialized. Use the tree to create
	// an additional screening view if preserved text differs under NFC.
	changed, err := normalizeGuardView(root, 0)
	if err != nil {
		return adapter.GuardedRequest{}, err
	}
	if changed {
		if !guardTextBudget(root, opts.MaxTextBytes) {
			return adapter.GuardedRequest{}, ErrBadBody
		}
		out.NormalizedBody = root.encode(true)
		if int64(len(out.NormalizedBody)) > opts.MaxBodyBytes {
			return adapter.GuardedRequest{}, ErrBadBody
		}
	}
	return out, nil
}

// guardText checks both forms before deciding which representation to use.
// A detection introduced or removed by normalization cannot safely be
// rewritten at original offsets in a field that must preserve its bytes.
func (w reqWalker) guardText(text string, preserve bool) (string, error) {
	if !w.guarded {
		return w.text(text)
	}
	normalized := norm.NFC.String(text)
	if normalized == text {
		return w.text(text)
	}
	original := w.s.ScanText(text)
	if err := original.Blocked(); err != nil {
		return "", fmt.Errorf("codex: sanitize request: %w", err)
	}
	canonical := w.s.ScanText(normalized)
	if err := canonical.Blocked(); err != nil {
		return "", fmt.Errorf("codex: sanitize request: %w", err)
	}
	originalHits, normalizedHits := original.Detections(), canonical.Detections()
	if !sameGuardHits(text, normalized, originalHits, normalizedHits) && (preserve || len(originalHits) > 0) {
		return "", fmt.Errorf("%w: sensitive text changed under normalization", ErrBadBody)
	}
	selected := canonical
	if preserve {
		selected = original
	}
	out, err := selected.Rewrite()
	if err != nil {
		return "", fmt.Errorf("codex: sanitize request: %w", err)
	}
	return out, nil
}

func sameGuardHits(a, b string, x, y []detect.Span) bool {
	if len(x) != len(y) {
		return false
	}
	for i, span := range x {
		other := y[i]
		if span.Rule != other.Rule || span.Class != other.Class || a[span.Start:span.End] != b[other.Start:other.End] {
			return false
		}
	}
	return true
}

func guardString(s string) *node {
	n := &node{}
	n.setString(s)
	return n
}

func (n *node) setGuardMember(key string, value *node) {
	for i, k := range n.keys {
		if k == key {
			n.kids[i] = value
			n.dirty = true
			return
		}
	}
	n.keys = append(n.keys, key)
	n.kids = append(n.kids, value)
	n.dirty = true
}

func checkGuardShape(root *node, opts adapter.GuardOptions, final bool) error {
	if !guardObject(root, "model input stream store max_output_tokens tools tool_choice parallel_tool_calls instructions") ||
		!guardHasString(root, "model") || root.get("input") == nil {
		return ErrBadBody
	}
	if instructions := root.get("instructions"); instructions != nil && (!final || instructions.kind != '"') {
		return ErrBadBody
	}
	if stream := root.get("stream"); stream != nil && (stream.kind != 'l' || string(stream.raw) != "true") {
		return ErrBadBody
	}
	for _, key := range []string{"store", "parallel_tool_calls"} {
		if v := root.get(key); v != nil && !guardBool(v) {
			return ErrBadBody
		}
	}
	if v := root.get("max_output_tokens"); v != nil {
		n, err := strconv.Atoi(v.str)
		if v.kind != '0' || err != nil || n < 16 || final && n > opts.MaxOutputTokens {
			return ErrBadBody
		}
	}
	if v := root.get("tool_choice"); v != nil && (v.kind != '"' || v.str != "auto" && v.str != "none" && v.str != "required") {
		return ErrBadBody
	}
	items := opts.MaxItems
	if input := root.get("input"); input.kind == '[' && len(input.kids) > 0 && userMessage(input.kids[0]) {
		for _, item := range input.kids {
			items--
			if !guardInputItem(item, &items, !final && opts.Attachments == "extract_text") {
				return ErrBadBody
			}
		}
	} else if final || input.kind != '"' || input.str == "" {
		return ErrBadBody
	}
	if tools := root.get("tools"); tools != nil {
		if tools.kind != '[' {
			return ErrBadBody
		}
		items -= len(tools.kids)
		if items < 0 {
			return ErrBadBody
		}
		for _, tool := range tools.kids {
			if !guardFunctionTool(tool) {
				return ErrBadBody
			}
		}
	}
	if items < 0 || final && !guardTextBudget(root, opts.MaxTextBytes) {
		return ErrBadBody
	}
	return nil
}

func guardObject(n *node, allowed string) bool {
	if n == nil || n.kind != '{' {
		return false
	}
	for _, k := range n.keys {
		// Pad both strings so a key must match one whole field name.
		if k == "" || strings.ContainsRune(k, ' ') || !strings.Contains(" "+allowed+" ", " "+k+" ") {
			return false
		}
	}
	return true
}

func guardHasString(n *node, key string) bool {
	s, ok := n.getString(key)
	return ok && s != ""
}

func guardBool(n *node) bool {
	return n.kind == 'l' && (bytes.Equal(n.raw, []byte("true")) || bytes.Equal(n.raw, []byte("false")))
}

func guardFunctionTool(n *node) bool {
	if !guardObject(n, "type name description parameters strict") || itemType(n) != "function" || !guardHasString(n, "name") {
		return false
	}
	for _, key := range []string{"description", "parameters", "strict"} {
		if v := n.get(key); v != nil {
			switch key {
			case "description":
				if v.kind != '"' {
					return false
				}
			case "parameters":
				if v.kind != '{' && !bytes.Equal(v.raw, []byte("null")) {
					return false
				}
			case "strict":
				if !guardBool(v) && !bytes.Equal(v.raw, []byte("null")) {
					return false
				}
			}
		}
	}
	return true
}

func guardInputItem(n *node, remaining *int, attachments bool) bool {
	if *remaining < 0 || n.kind != '{' {
		return false
	}
	switch itemType(n) {
	case "", "message":
		role, _ := n.getString("role")
		return guardObject(n, "type role content") && (n.get("type") == nil || itemType(n) == "message") &&
			role == "user" && guardContent(n.get("content"), remaining, attachments, false)
	case "function_call":
		return guardObject(n, "type call_id name arguments") && guardHasString(n, "call_id") &&
			guardHasString(n, "name") && guardHasString(n, "arguments") && guardArguments(n.get("arguments").str)
	case "function_call_output":
		return guardObject(n, "type call_id output") && guardHasString(n, "call_id") &&
			guardContent(n.get("output"), remaining, attachments, true)
	}
	return false
}

func guardArguments(s string) bool {
	return first(s) == '{' && json.Valid([]byte(s))
}

func guardContent(n *node, remaining *int, attachments, tool bool) bool {
	if n == nil {
		return false
	}
	if n.kind == '"' {
		return tool || n.str != ""
	}
	if n.kind != '[' || len(n.kids) == 0 || len(n.kids) > *remaining {
		return false
	}
	*remaining -= len(n.kids)
	for _, part := range n.kids {
		switch itemType(part) {
		case "input_text":
			if !guardObject(part, "type text") || !guardHasString(part, "text") {
				return false
			}
		case "input_image":
			if !attachments || !guardObject(part, "type image_url detail") {
				return false
			}
		case "input_file":
			if !attachments || tool || !guardObject(part, "type filename file_data") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func guardTextBudget(root *node, limit int) bool {
	var fit func(*node) bool
	take := func(s string) bool {
		limit -= len(s)
		return limit >= 0
	}
	fit = func(n *node) bool {
		if n.kind == '"' && !take(n.str) {
			return false
		}
		for _, key := range n.keys {
			if !take(key) {
				return false
			}
		}
		for _, child := range n.kids {
			if !fit(child) {
				return false
			}
		}
		return true
	}
	return fit(root)
}

// normalizeGuardView keeps the meaning and message boundaries of the request.
// Embedded JSON is decoded for the screening view, including tool arguments.
func normalizeGuardView(n *node, depth int) (bool, error) {
	if n.kind == '"' {
		var text string
		if c := first(n.str); (c == '{' || c == '[') && json.Valid([]byte(n.str)) {
			tree, err := parseStrict([]byte(n.str), depth)
			if err != nil {
				return false, err
			}
			if _, err := normalizeGuardView(tree, depth); err != nil {
				return false, err
			}
			text = string(tree.encode(true))
		} else {
			text = norm.NFC.String(n.str)
		}
		if text != n.str {
			n.setString(text)
			return true, nil
		}
		return false, nil
	}
	changed := false
	if len(n.keys) > 0 {
		seen := make(map[string]bool, len(n.keys))
		for i, key := range n.keys {
			canonical := norm.NFC.String(key)
			if seen[canonical] {
				return false, ErrBadBody
			}
			seen[canonical] = true
			if canonical != key {
				n.keys[i] = canonical
				changed = true
			}
		}
	}
	for _, kid := range n.kids {
		childChanged, err := normalizeGuardView(kid, depth+1)
		if err != nil {
			return false, err
		}
		changed = changed || childChanged
	}
	return changed, nil
}

func (w reqWalker) checkOpaqueText(text string) error {
	if !w.guarded {
		return w.checkBlocked(text)
	}
	original := w.s.ScanText(text)
	if err := original.Blocked(); err != nil {
		return fmt.Errorf("codex: sanitize request: %w", err)
	}
	normalized := norm.NFC.String(text)
	canonical := original
	if normalized != text {
		canonical = w.s.ScanText(normalized)
		if err := canonical.Blocked(); err != nil {
			return fmt.Errorf("codex: sanitize request: %w", err)
		}
	}
	if len(original.Detections()) > 0 || normalized != text && len(canonical.Detections()) > 0 {
		return fmt.Errorf("%w: identifier cannot be safely rewritten", ErrBadBody)
	}
	return nil
}
