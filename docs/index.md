---
hide:
  - toc
---

<div class="hero" markdown>

<p class="eyebrow">The cui-proxy operator guide</p>

# Real systems. Less exposure.

<p class="lead">Local proxy for Codex CLI that masks values recognized by configured rules in supported requests and restores known replacements in supported streamed responses. This can preserve usable tool arguments, but does not guarantee complete detection, unchanged model reasoning, or compatibility with every tool.</p>

[Get started](quickstart.md){ .md-button .md-button--primary }
[Follow a request](architecture.md){ .md-button }

</div>

The current published patch is [v0.7.4](https://github.com/cnopslabs/cui-proxy/releases/tag/v0.7.4). For supervised text/code use, start with the [text-only guide](early-trial.md).
Version 0.7.4 publishes the unchanged frozen artifacts. Its full soak and scoped 123-job reference verification passed. Independent manual assessment supports the documented four-client technical scope; live-model task quality remains unmeasured;
see [release readiness](release-readiness.md). Stable distribution is not a performance certification.

## Find your next step

<div class="grid cards" markdown>

- **Set up your first session**

    Install the binary, choose how to run it, connect Codex, and verify the route.

    [Quick start →](quickstart.md)

- **Work through a complete example**

    Use a fictional service to learn dictionaries, masking, strict blocking, and reloads.

    [End-to-end tutorial →](tutorial.md)

- **Configure for your use case**

    Download complete YAML files for everyday masking, selective blocking, strict inspection, and persistent mappings.

    [Configuration recipes →](recipes.md)

- **Inspect documents and images locally**

    Convert supported inline PDFs, Word and Excel documents, and images to
    sanitized text. Use request diagnostics to explain attachment blocks.

    [Attachment inspection →](attachments.md)

- **Understand the dashboard**

    Read the counters, interpret a blocked request, and use Test a string to refine your rules locally.

    [Dashboard walkthrough →](dashboard.md)

- **Understand what each rule means**

    Learn `type`, `pattern`, `synth`, and `action`, and see exactly what the built-in bundle detects.

    [Rules and synthetic values →](rules.md)

- **See the technical design**

    Follow a request through guards, parsing, detection, the vault, audit, upstream forwarding, and response restoration.

    [Life of a request →](architecture.md)

</div>

## What the proxy does

Codex sends supported model requests to a loopback listener on your machine.
With the default `sanitize` policy, matching values become synthetic stand-ins:
an address becomes a documentation-range address, a dictionary hostname becomes
an `.example` name, and an opaque token becomes a `REDACTED-…` value. A local
vault remembers the mapping. Supported streamed response text and tool arguments
are restored before Codex uses them.

With `strict`, a detected value stops the entire request. You can also mask most
values while blocking selected rules. Neither policy improves what the detectors
can recognize; your dictionaries and regex rules extend their coverage.

| Component | Job | Default location |
|---|---|---|
| Codex | Sends requests and executes approved local tools | Your client |
| Proxy | Inspects, masks or blocks; restores streamed responses | Loopback port `8787` |
| Dashboard | Shows activity/configuration and tests text locally | Loopback port `8788` |
| YAML and dictionaries | Define your policy and sensitive-name coverage | `~/.config/cui-proxy/` |
| Vault | Stores real ↔ synthetic mappings | Memory by default; optional encrypted file |
| Decision log | Records decisions and rule counts without request content | `~/.local/state/cui-proxy/decisions.jsonl` |

!!! warning "Understand the boundary"
    Detection is pattern- and dictionary-based. Unmatched content can leave the
    machine. Credentials pass through, some protocol fields have inspection
    exceptions, and unsupported payloads are refused. This is not a DLP product
    or a compliance approval. Read [capabilities and limitations](limitations.md)
    before using it with sensitive material; CUI use still requires the relevant
    GOVSEC / ISSM approval.

## About this manual

These guides describe **v0.7.0**, including [PDF/image text extraction](attachments.md)
and the menu bar's [offline manual](menubar.md#offline-documentation).
Use the version selector in the header to read the guide for a different
release: `latest` is the newest release and `dev` follows the main branch. The
menu-bar app's **Online Documentation** item opens the pages for the version
you installed. Commands use fabricated values and the default configuration
directory unless stated otherwise. Downloadable recipes are checked by the real CLI on every
documentation build. [Dated backend verification](verification.md) records the
specific client and model tested; repeat the checks after upgrades.

For a question or reproducible bug, use [GitHub issues](https://github.com/cnopslabs/cui-proxy/issues)
with fabricated input. Report bypasses privately using the
[security policy](https://github.com/cnopslabs/cui-proxy/security/policy).
