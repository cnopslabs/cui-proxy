# Changelog

## Unreleased

### Added

- Enable a deterministic block rule in new starter configs for explicit
  instruction overrides paired with requests to disclose hidden prompts.
  The rule runs locally without a classifier.

- **Local Word and Excel extraction.** Inline DOC, DOCX, XLS, and XLSX files previously stopped at the unsupported-attachment check. With `policy.attachments: extract_text` and an Apache Tika launcher on the proxy service PATH, users can submit those files directly. The proxy screens the extracted text under the configured policy, forwards only that text, and blocks the request if extraction fails. [Attachment inspection](docs/attachments.md)
- **Suspected CUI screening.** An organization may need to block a document based on its markings or context, even when it contains no configured dictionary term or identifier. The starter configuration includes a `type: cui` rule that checks for control markings, established CUI phrases, and combinations of defense-contract and engineering-document signals. It also checks text extracted from supported attachments when extraction is enabled. A match blocks under either policy profile and returns HTTP 422 with the rule name. The heuristic can miss unmarked material or signals split across message parts. [Policy](docs/policy.md#suspected-cui-checker) · [Attachment inspection](docs/attachments.md)
- **Local classifier for Codex Responses requests.** Existing rules handle known sensitive-data patterns. Operators who need an additional decision based on request context can enable `policy.request_guard`. After the existing rules run, the proxy sends the sanitized request to a separately deployed classifier over a Unix socket and forwards only after an explicit `allow` verdict. A rejection returns HTTP 422 with `classifier_rejected`. An unavailable classifier or invalid verdict returns HTTP 503 with `classifier_unavailable`. [Configuration](docs/configuration.md#screen-responses-requests-with-a-local-classifier)
- **Guarded request validation and limits.** The classifier needs the context the provider will use, and the proxy needs to bound the cost of screening it. Guarded requests accept inline messages, local function definitions and calls, tool results, and configured attachment extraction. They refuse provider-side history, privileged client roles, provider-hosted tools, and other unsupported input. Limits cover decoded text, item counts, output tokens, and classifier time. [Guarded request format and limits](docs/configuration.md#screen-responses-requests-with-a-local-classifier)

### Changed

- **Consistent Unicode screening.** Canonically equivalent spellings can use different code points. Guarded screening decodes JSON and checks Unicode NFC so those spellings are evaluated consistently. It preserves the original form of document text and structured tool data, sends a normalized screening copy when needed, and blocks sensitive matches it cannot safely rewrite. This adds `golang.org/x/text` for normalization.
- **Less duplicate work during screening.** Guarded requests reuse detector scans and attachment setup between the existing sensitive-data checks and local classification. This avoids repeating preparation on requests that already require a classifier call.
- **Diagnosable classifier refusals.** Fixed reason codes distinguish a deliberate rejection from a classifier failure, and timing metrics show time spent in classification. With decision logging enabled, operators can use `cui-proxy explain` with the request ID to investigate without exposing request text or matched excerpts. [Block diagnostics](docs/block-diagnostics.md#local-classifier-refusals)

### Fixed

- **Rejected requests no longer add mappings to the shared vault.** Guarded requests previously reserved originals and created mappings before the classifier returned a verdict. Even when a request never reached the provider, those mappings could grow the vault and later be saved to disk. The proxy now stages header and body mappings and reservations until approval. A refusal or classifier failure discards the staged changes. If a concurrent vault update causes a conflict, the proxy makes up to three preparation attempts and asks for a fresh verdict if the classifier input changes. Persistent conflicts return HTTP 503. File mode still checkpoints approved mappings before forwarding. [Vault recovery](docs/vault-recovery.md)

### Documentation and coverage

- Updated the configuration, policy, attachment, diagnostics, testing, and recovery guides and the bundled offline manual so operators can configure and verify the new paths.
- Added coverage for CUI checks, policy validation, guarded request parsing and limits, classifier outcomes, and staging across vault conflicts. Verified locally that rejected requests leave the vault unchanged and an approved file-vault mapping survives a forced restart.

Existing configurations can enable suspected CUI screening by adding the rule. The request guard remains opt-in. Both require `policy.on_error: block`.
