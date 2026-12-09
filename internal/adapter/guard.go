package adapter

import (
	"context"

	"cui-proxy/internal/transform"
)

// GuardOptions holds the request contract for an opt-in guarded route.
type GuardOptions struct {
	Instructions    string
	Attachments     string
	MaxTextBytes    int
	MaxItems        int
	MaxOutputTokens int
	MaxBodyBytes    int64
}

// GuardedRequest carries the provider body and an optional NFC screening copy
// of text whose original representation was preserved in the provider body.
type GuardedRequest struct {
	Body           []byte
	NormalizedBody []byte
}

// GuardedSanitizer validates, normalizes and sanitizes a request before screening.
type GuardedSanitizer interface {
	SanitizeGuardedRequest(context.Context, []byte, *transform.Sanitizer, GuardOptions) (GuardedRequest, error)
}
