# Responses Request Guard Implementation Plan

**Goal** Add opt-in, fail-closed local screening of Responses requests.
**Architecture** The Codex adapter owns validation and normalization. The
proxy owns classifier gating and reuses the existing audited forwarding path.
**Tech stack** Go, YAML, Unicode NFC, HTTP over a Unix socket.
**Spec** [Responses request guard](../specs/2026-12-08-request-guard-design.md)

- [x] Add tests for the guarded request shape, Unicode normalization and
  preservation, attachment handling, and request/output budgets. Confirm they
  fail before adding the guarded Codex adapter entry point and config settings.
- [x] Add proxy tests for the screened body, allow and block, classifier errors,
  and the unavailable classifier. Confirm they fail before adding the Unix
  socket gate in the normal Responses request path.
- [x] Document config, request shapes, classifier protocol, and audit outcomes.
  Run targeted tests, the race suite and lint, then review the complete diff.

Review decoded duplicate keys, malformed surrogate escapes, normalized text
that triggers policy, uninspectable remote context, and errors that might
otherwise qualify for sanitization passthrough.

Independent review added coverage for NFC blocking of protocol identifiers,
canonical collisions in structured keys, and decoding embedded JSON keys in
the classifier view. All three regressions were reproduced before fixing.

Verification covered the guarded request and classifier contract, schema and
audit compatibility, the race suite, four fuzz targets, static analysis,
dependency advisories, and the online and embedded manuals. The macOS CLI
process-path test requires a run outside the workspace sandbox.
