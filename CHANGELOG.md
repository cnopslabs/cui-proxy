# Changelog

## Unreleased

### Added

- **Local Word and Excel extraction.** Set `policy.attachments: extract_text` and put an Apache Tika launcher on the proxy service PATH to accept inline DOC, DOCX, XLS, and XLSX files. The proxy screens the extracted text and blocks requests when extraction fails. [Attachment inspection](docs/attachments.md)
- **Suspected CUI screening.** The optional `type: cui` rule checks text for control markings, established CUI phrases, and combinations of defense-contract and engineering-document signals. It also checks text extracted from supported PDF, Word, Excel, PNG, and JPEG attachments when attachment extraction is enabled. A match blocks the request under either policy profile and returns HTTP 422 with the rule name. The detector uses heuristics and can miss unmarked material or signals spread across message parts. [Policy](docs/policy.md#suspected-cui-checker) · [Attachment inspection](docs/attachments.md)
- **Local screening for Codex Responses requests.** The optional `policy.request_guard` sends a sanitized request to an operator-provided classifier over a Unix socket before forwarding. The proxy requires an explicit `allow` verdict. A rejection returns HTTP 422 with `classifier_rejected`. An unavailable classifier or invalid verdict returns HTTP 503 with `classifier_unavailable`. The classifier service is deployed separately. [Configuration](docs/configuration.md#screen-responses-requests-with-a-local-classifier) · [Block diagnostics](docs/block-diagnostics.md#local-classifier-refusals)
- **Guarded request validation and limits.** Guarded requests use a constrained Responses schema and support inline messages, local function definitions and calls, tool results, and configured attachment extraction. The proxy rejects unsupported input, provider-side history, privileged client roles, and provider-hosted tools. The guard bounds decoded text, item counts, output tokens, and classifier time.

### Changed

- Guarded screening decodes JSON and checks Unicode NFC before policy evaluation. It keeps the original Unicode form of document text and structured tool data, sends the classifier a normalized screening copy when needed, and refuses sensitive matches that cannot be safely rewritten. Added `golang.org/x/text` for Unicode normalization.
- Guarded requests reuse existing detector scans and attachment setup. Existing sensitive-data rules run before local classification.
- Classifier decisions use fixed diagnostic codes and record classifier latency. `cui-proxy explain` shows the recorded refusal by request ID when decision logging is enabled. Request text and matched excerpts stay out of diagnostics.

### Fixed

- Guarded requests stage new mappings and reservations until the classifier allows the request. A refusal or classifier failure leaves the shared vault unchanged by that request. The proxy retries concurrent vault conflicts up to three preparation attempts and requests a fresh verdict if the classifier input changes. It returns HTTP 503 if conflicts persist. File mode still checkpoints approved mappings before forwarding.

### Documentation and coverage

- Updated configuration, CUI policy, attachment inspection, refusal diagnostics, and the embedded offline manual.
- Added tests for CUI screening, policy validation, guarded request parsing and limits, local classifier outcomes, and fail-closed behavior.

The two screening features are opt-in and require `policy.on_error: block` when enabled.
