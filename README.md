# cui-proxy

**Current published patch: [v0.7.4](https://github.com/cnopslabs/cui-proxy/releases/tag/v0.7.4).** See the [supervised text-only guide](https://github.com/cnopslabs/cui-proxy/blob/main/docs/early-trial.md). The recommended trial configuration blocks attachments. Version 0.7.4 publishes the unchanged, qualified frozen artifacts. Its native attachment checks, full soak and scoped 123-job reference verification pass; independent manual assessment supports the documented four-client technical scope. See the [qualification closeout](https://github.com/cnopslabs/cui-proxy/blob/main/docs/verification-results/2026-11-27-v074-closeout.md) for capacity limits.

**[Read the documentation](https://cnopslabs.github.io/cui-proxy/)** ·
[Quick start](https://cnopslabs.github.io/cui-proxy/quickstart/) ·
[Configuration recipes](https://cnopslabs.github.io/cui-proxy/recipes/) ·
[Dashboard guide](https://cnopslabs.github.io/cui-proxy/dashboard/)

Local proxy for Codex CLI that masks values recognized by configured rules in
supported requests and restores known replacements in supported streamed
responses. This can preserve usable tool arguments, but does not guarantee
complete detection, unchanged model reasoning, or compatibility with every tool.

It sits between Codex and the model backend. Detected values (IP addresses,
OCIDs, emails, SSNs, card numbers, tokens, and your own dictionary of host
names) are swapped for synthetic values from reserved ranges (RFC 5737 /
RFC 3849 addresses, `.example` host and mail names) on the way out, and
swapped back on the way in.

The starter policy blocks [suspected CUI](docs/policy.md#suspected-cui-checker).
Operators can also require approval from a [local request classifier](docs/configuration.md#screen-responses-requests-with-a-local-classifier)
before forwarding a Codex Responses request. [Attachment extraction](docs/attachments.md)
screens text from supported inline PDFs, Word and Excel files, and images.

> **Important: this tool reduces risk; it is not a compliance control.**
> It does not make it permissible to use a cloud model with CUI or other
> sensitive government data. Detection and optional local screening can
> miss sensitive content. **You still need GOVSEC / ISSM approval** for your use
> case before sending any such data through it.

What it is not: not a DLP product, not a guarantee that nothing sensitive
leaves the machine, not a MITM proxy (Codex is pointed at it explicitly),
and it never stores or alters your upstream credentials.



## Contents

- [Quick start (macOS menu bar)](#quick-start-macos-menu-bar)
- [Quick start (terminal, Linux or no menu bar)](#quick-start-terminal-linux-or-no-menu-bar)
- [How it works](#how-it-works)
- [Everyday use](#everyday-use)
- [Decision log](#decision-log)
- [Known limitations (short list)](#known-limitations-short-list)
- [Documentation](#documentation)
- [Support](#support)

## Quick start (macOS menu bar)

The easiest way to run it: no terminal stays open, and one click opens the
dashboard. The steps below require Homebrew and Apple’s Command Line Tools.

**1. Install**

```sh
brew install cnopslabs/tap/cui-proxy
```

**2. Create your starter config**

```sh
cui-proxy init
```

Then put your own sensitive host names in `~/.config/cui-proxy/hosts.txt`, one
per line (the file explains the format).

**3. Install the menu-bar app**

```sh
cui-proxy menubar install
```

This compiles a tiny native app on your Mac (it needs Apple's Command Line
Tools: `xcode-select --install`), starts it, and starts the proxy for you. A
**shield icon** appears in the menu bar.

**4. Use it**

Click the shield:

- **Open Dashboard** shows live requests, metrics and the active config.
  Try the "test a string" box with `ssh admin@10.20.30.15`: you get a fake
  address back.
- **Open Documentation** opens the bundled manual in your browser, even offline
  or with the proxy stopped. Re-run `cui-proxy menubar install` after an upgrade
  to refresh the menu and manual.
- **Copy Codex command**, then paste it in a terminal to run Codex through
  the proxy for one session. Use a synthetic prompt the first time.
- Tick **Start at Login** once and it is always there.

That is the whole setup. Everything else on this page is optional detail.
Not on a Mac, or prefer a terminal? See the next section.

> **Live backend smoke passed:** Codex CLI 0.167.0 with `gpt-6-astra` was
> verified on 2026-11-07 for routing, streamed value restoration, and a tool-call
> round trip. See [verification results](docs/verification.md) and
> [Known limitations](docs/limitations.md#known-limitations--behavior).

Codex workspace paths and Git remotes are sanitized from v0.3.2; no new
configuration is needed. Strict/block rules still reject matching metadata.
See [metadata verification](docs/verification.md#workspace-metadata-smoke-2026-11-08).

If the icon shows `!`, or Codex gets an error, see
[If the first Codex run fails](#if-the-first-codex-run-fails).

## Quick start (terminal, Linux or no menu bar)

```sh
brew install cnopslabs/tap/cui-proxy              # or the curl installer, see docs/install.md
cui-proxy init                                      # writes ~/.config/cui-proxy/{config.yaml,hosts.txt}
$EDITOR ~/.config/cui-proxy/hosts.txt               # your own sensitive host names, one per line
cui-proxy check-config -config ~/.config/cui-proxy/config.yaml
cui-proxy serve -config ~/.config/cui-proxy/config.yaml     # leave this running
```

Then, in another terminal, point Codex at the proxy for one run (a permanent
setup is in [Point Codex at the proxy](docs/configuration.md#point-codex-at-the-proxy)). Use a
**synthetic prompt** the first time:

```sh
codex -c 'model_provider="cui-proxy"' \
      -c 'model_providers.cui-proxy={name="cui-proxy",base_url="http://127.0.0.1:8787/v1",wire_api="responses",requires_openai_auth=true}'
```

Dashboard: <http://127.0.0.1:8788/>. Stop the proxy with Ctrl-C.

### If the first Codex run fails

Look at the dashboard's *Blocked* column and the `cui-proxy` terminal (or
**Open Log** in the menu-bar app):

| You see | Likely cause |
|---|---|
| Nothing in the dashboard | Codex is not reaching the proxy: is it running, and did you pass the `-c` flags? |
| `403 route` or a 404 | Check that the configured upstream base and requested route match the supported Codex endpoints. See the symptom table in [docs/verification.md](docs/verification.md#5-what-to-look-for-first-prompt). |
| `422 request blocked ...` | A safety check refused the request; the message names the rule and kind, never the value. See [Block diagnostics](docs/block-diagnostics.md#block-diagnostics). |


## How it works

```mermaid
flowchart LR
    subgraph local["Your machine (inspection and mappings)"]
        codex["Codex CLI"]
        subgraph proxy["cui-proxy  127.0.0.1:8787"]
            checks["Fail-closed checks<br/>route, size, headers,<br/>compression"]
            adapter["Codex adapter<br/>parses request JSON"]
            detect["Detectors<br/>built-in rules +<br/>your dictionary"]
            policy{"Policy profile<br/>sanitize or strict"}
            synth["Synthetic values<br/>RFC 5737 / 3849 ranges,<br/>.example names"]
            restore["Streaming restorer<br/>synthetic to real"]
        end
        vault[("Vault<br/>real to synthetic map<br/>AES-GCM file")]
        cfg[/"config.yaml<br/>hosts.txt"/]
        dash["Dashboard 127.0.0.1:8788<br/>live feed, metrics, config"]
        menu["Menu-bar app<br/>start, stop, open dashboard"]
    end
    up["Model backend<br/>HTTPS upstream"]

    codex -- "1 request with real values" --> checks
    checks --> adapter --> detect
    cfg -. "rules, loaded and hot-reloaded" .-> detect
    detect --> policy
    policy -- "strict or rule action: block" --> block["422 blocked<br/>names rule, never the value"]
    block --> codex
    policy -- "effective action: sanitize" --> synth
    synth <--> vault
    synth -- "2 request with detected values masked" --> up
    up -- "3 streamed response" --> restore
    restore <--> vault
    restore -- "4 response with real values" --> codex
    proxy -. "metadata only: rule names, counts" .-> dash
    menu -. "supervises" .-> proxy
    menu -. "opens" .-> dash
```

In words:

1. Codex sends its request to the proxy instead of the model backend. The
   proxy refuses anything it cannot inspect safely (unknown route, oversize or
   compressed body, bad headers) rather than forwarding it.
2. The detectors find sensitive values using the built-in rules and your own
   dictionary. Under the `strict` profile any match blocks the request.
   Under `sanitize` (the default), detected values are swapped for synthetic
   ones unless an explicit rule blocks. The pairs are stored in the vault.
3. The masked request is forwarded over HTTPS; unmatched content and
   documented inspection exceptions remain unchanged.
4. As the response streams back, the restorer replaces synthetic values with
   originals from the vault in supported fields. Modified replacements may not
   restore; review generated commands before execution.

Activity views show metadata rather than request bodies. Dashboard configuration
views expose paths and patterns; Test a string shows supplied text and its result.
Use fabricated samples and review screens before sharing them. Your upstream credentials pass through unchanged
and are never stored.

## Everyday use

| I want to... | Do this |
|---|---|
| Run Codex through the proxy | Menu bar: **Copy Codex command**, paste it. Or set it permanently: [Point Codex at the proxy](docs/configuration.md#point-codex-at-the-proxy). |
| Read the manual offline (macOS) | Menu bar: **Open Documentation**; bundled with the app from v0.4.0. |
| Read the published manual for my version (macOS) | Menu bar: **Online Documentation** (from v0.5.0); opens the pages for the installed release. |
| See what is happening | Menu bar: **Open Dashboard**, or <http://127.0.0.1:8788/>. |
| Add a sensitive name | Add a line to `~/.config/cui-proxy/hosts.txt`, then **Reload rules** (menu bar) or `kill -HUP <pid>`. No restart. |
| Preview what the rules do | `echo 'ssh admin@10.20.30.15' \| cui-proxy test-rules -config ~/.config/cui-proxy/config.yaml` |
| Check my config is valid | `cui-proxy check-config -config ~/.config/cui-proxy/config.yaml` |
| Refuse restricted data instead of masking it | `cui-proxy policy init -profile strict`, see [Policy profiles](docs/policy.md#policy-profiles-sanitize-or-strict). |
| See what is and is not enforced | `cui-proxy policy check -config ~/.config/cui-proxy/config.yaml` |
| Find out why a request was blocked | The `422` message names the rule, never the value: [Block diagnostics](docs/block-diagnostics.md#block-diagnostics). |
| Check the state of the menu-bar app | `cui-proxy menubar status` |
| Upgrade | `brew update && brew upgrade cui-proxy`, then **Quit** and reopen the menu-bar app. |
| Remove it | [Uninstall](docs/install.md#uninstall) |

All commands and flags: [Commands](docs/configuration.md#commands).

## Decision log

When audit logging is enabled and the write succeeds, a request decision is recorded on disk: **forwarded**, **sanitized**
or **blocked**, why, and which rules matched. It never contains the data
itself, headers, prompts, URLs or account ids. Lines are hash-chained, so an
edited, reordered or missing line in the middle is detectable.

```sh
cui-proxy audit verify -config ~/.config/cui-proxy/config.yaml    # check the chain, exit 1 on a break
cui-proxy explain -config ~/.config/cui-proxy/config.yaml <request-id>   # one decision in plain words
```

- **On by default**, in `~/.local/state/cui-proxy/decisions.jsonl` (mode 0600,
  in a private directory). Rotates at 50 MB and keeps 90 days by default.
- **Fail closed:** the record is written *before* the request is forwarded.
  Under `strict`, if it cannot be written the request is blocked (reason
  `audit`, HTTP 503). Under `sanitize` the default is to warn and continue.
- **Tamper-evident, not tamper-proof.** It does not catch a full rewrite with
  recomputed hashes or deletion of the newest lines. Do not name rules after
  sensitive things: rule names are recorded.

Settings, limits and details: [docs/decision-log.md](docs/decision-log.md).

## Known limitations (short list)

Read these before relying on it. The full list is in [docs/limitations.md](docs/limitations.md).

- Detectors and local classifiers can miss sensitive values. A value that passes all enabled checks can reach the upstream unchanged.
- The upstream mapping passed one live smoke test (2026-11-07, Codex CLI 0.167.0, `gpt-6-astra`); that is evidence, not a guarantee. Repeat the checks in [docs/verification.md](docs/verification.md) after upgrades.
- Attachments are blocked by default. Opt-in [local attachment extraction](docs/attachments.md) forwards sanitized text from supported PDFs, Word and Excel documents, and PNG/JPEG images. Vendor encrypted fields receive shape checks.
- Credential headers pass through unchanged; the proxy never stores them.
- It protects only traffic that is pointed at it; it does not stop a client that bypasses it.

## Documentation

For local file access restrictions, see [Isolate Codex to a project](docs/isolation.md),
including the difference between workspace write protection and restricting reads.

The [documentation site](https://cnopslabs.github.io/cui-proxy/) provides a searchable
manual with tutorials, copyable configurations, dashboard screenshots and a
request-lifecycle walkthrough. Operator guides describe the v0.7.0 release scope. On macOS, **Open Documentation** in the menu bar opens the bundled offline manual and **Online Documentation** opens the published pages for the installed version. Dated specs, plans and spikes are
historical records; ADR proposals include features that have not shipped.
See the [documentation status](docs/documentation-status.md) for that distinction.

| I want to... | Read |
|---|---|
| Understand the purpose and current scope | [Executive overview](EXECUTIVE-OVERVIEW.md) |
| See what stands between this release and 1.0 | [Roadmap](ROADMAP.md) |
| Know what a release may change | [docs/compatibility.md](docs/compatibility.md) |
| See which Codex versions were checked | [docs/upstream-changes.md](docs/upstream-changes.md) |
| Contribute or review changes | [CONTRIBUTING.md](CONTRIBUTING.md), [docs/maintaining.md](docs/maintaining.md) |
| Install, upgrade or uninstall (Homebrew, curl, manual) | [docs/install.md](docs/install.md) |
| Use the menu-bar app | [docs/menubar.md](docs/menubar.md) |
| Configure defaults, sanitize/strict, overrides, Git/SSH, reload and vault | [docs/configuration.md](docs/configuration.md) |
| Choose `sanitize` or `strict` | [docs/policy.md](docs/policy.md) |
| Understand a blocked request | [docs/block-diagnostics.md](docs/block-diagnostics.md) |
| Audit what the proxy decided | [docs/decision-log.md](docs/decision-log.md) |
| Know what it cannot do | [docs/limitations.md](docs/limitations.md) |
| See measured detection rates | [docs/detection-quality.md](docs/detection-quality.md) |
| Test it against real Codex | [docs/verification.md](docs/verification.md) |
| See why it works this way | [Design decisions (ADRs)](docs/adr/) |
| Read the threat model, evidence and operating requirements | [docs/assurance.md](docs/assurance.md) |
| Build or release it | [docs/development.md](docs/development.md) |

See [assurance and operations](docs/assurance.md) for the reviewed threat
model, verification evidence, operating requirements, and remaining limits.

## Support

- Trying it in your own work: [join the operator trial](docs/trial.md) and tell us what goes wrong.
- Questions, bugs, feature requests: [GitHub issues](https://github.com/cnopslabs/cui-proxy/issues).
  **Never paste real sensitive data into an issue or log excerpt**; use made-up values of the same shape.
- Security problems (a way around the protections, a leak): report privately, see [SECURITY.md](SECURITY.md).
- Best-effort software under the [MIT license](LICENSE), no warranty, and not an approved compliance control.

### Stream timing and mixed-load diagnostics

The workflow benchmark records upstream write/flush timing and paired relay delay. The load module adds continuous stage collection and an isolated four-client text/image fairness phase. These are diagnostic infrastructure, not a performance qualification. See [the increment record](docs/verification-results/2026-11-11-stream-fairness-increment.md) for accounting semantics, validation and remaining work.

### Open-loop overload diagnostics

Use `scripts/workflow/overload_performance.py` with `--binary`, `--seed-binary`, and a new `--output` path to run the declared text sizes at 1, 2, 4 and 8 requests/second, 120 seconds per rate, against an isolated fake upstream and proxy. It caps outstanding client requests at 16 and records unsent slots separately. `--sizes`, `--rates`, `--duration`, `--max-outstanding`, `--warmup-seconds`, and `--warmup-count` support short diagnostics. Reduced runs do not qualify performance.

The runner refuses to overwrite an existing report, saves progress atomically after each phase, and exits unsuccessfully on unexpected outcomes or collection failures. See [the overload increment record](docs/verification-results/2026-11-11-overload-diagnostic-increment.md).

Extraction phases now retain stage timings continuously across recent-history expiration and validate fixture font metadata before running. See [the long-run retention record](docs/verification-results/2026-11-11-extraction-stage-retention.md).

### Resumable performance campaigns

`performance_campaign.py` runs the normal text, throughput, extraction, fairness and overload matrix sequentially with private logs and atomic checkpoints. Use `--profile smoke` for a short integration check, or `--profile reference` for contract-sized measurements. Resume verifies source/input/report identities and skips only completed, verified jobs. See [the campaign guide](docs/verification-results/2026-11-11-reference-campaign-runner.md) for commands and qualification limits.
