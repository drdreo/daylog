# daylog

A local journal with **private agent reports, Athena gatekeeping, human notes/todos, and GitHub snapshots**.

**Athena is daylog's gatekeeping subsystem**, implemented in `internal/athena`—not a model name or persona. It coordinates bounded curation, policy checks, durable decisions, retries, and replay-safe publication. Its configured pi model proposes outcomes; Athena's Go code validates and applies them through daylog's shared store. Capture feeds its private queue; human notes and todos remain outside automated curation.

This is a clean-break **store/event/view v2** implementation of the [gatekeeper plan](docs/gatekeeper-plan.md). There are no legacy readers, direct-agent mode, migrations, or history import. Existing unversioned/unsupported data is refused, never converted or deleted.

## Build and start fresh

Go 1.25.13+ (patched Go 1.25). See [dependency notices](docs/dependencies.md).

```sh
./install.sh                         # binary only; no hooks, store, or network calls
export DAYLOG_DIR="$HOME/daylog-v2"  # choose a NEW private directory
# --data-dir /absolute/path overrides DAYLOG_DIR for any command
daylog init
daylog add "A human quick note"
daylog today --json
daylog version
```

Do not point the new binary at old data or mix binaries against one store. Keep archived history outside the active directory. Nothing needs pi, credentials, or network access to capture reports, write human notes, or read the journal.

## Report, don't publish

Set `DAYLOG_SOURCE=agent:pi`, `agent:claude`, or `agent:codex` in the corresponding harness launch environment. Without an override the source is `human:cli`; source strings prevent attribution accidents, not access by another same-user process.

```sh
daylog add --type work --ref '#142' \
  "Implemented refresh locking. The regression test passed locally; deployment not attempted."
# agent source: queued <candidate-id>
# human source: logged <entry-id>
```

All agent `work`, `sidequest`, and `note` reports **always enqueue**. The worker being absent, broken, stopped, or being previewed never enables direct publication. Reports are brief handovers: what changed or was learned, checks actually performed, and important limitations. They are bounded at 16 KiB; Athena writes a headline of at most 100 characters, optional expandable details of at most 2,000 characters, and up to three optional tags. Human notes and historical TLDRs retain their 280-character limit. No fixed form, proof attachments, or extra verification work are required just to report. `--idempotency-key REQUEST` deduplicates identical keyed reports; ordinary unkeyed CLI calls are retained independently.

Athena's `athena-v2.5` editorial policy keeps the journal at outcome level: related same-day fixes, follow-ups, and verification normally update one concise entry rather than generate a row per agent turn. Same-day outcomes can be linked by an exact shared PR/issue ref across turns; the model receives an explicit list of editable targets. Mere repository/session similarity cannot authorize an edit. Human-edited entries remain protected, later-day milestones stay separate, and verification of an earlier build never certifies later changes. Routine review housekeeping, unchanged tests, and redundant progress skip; meaningful independent outcomes and unresolved risks remain visible. No entry-count quota or automatic cleanup of existing history is introduced.

Athena's voice is warm, concise, and quietly sassy: simplify complicated work and allow an occasional dry nudge without obscuring facts or limitations. Plain language beats forced jokes. The [small personality eval loop](docs/athena-evals.md) uses eight synthetic cases, deterministic checks, and a separate tool-free Pi judge for fidelity, editorial judgment, simplicity, and voice. Judge verdicts include reasons and quotes; they are fallible assessments, not factual proof. This adds no chat interface or personal-memory storage.

A receipt's `attempts` counts report-processing attempts, including local input rejections. Several receipts can share one batch. The daily `calls` counter instead counts durable runner reservations, including previews. A crash after reservation or a runner failure can consume a slot without a provider request; neither counter measures provider calls. If the configured Pi executable is missing, the worker leaves otherwise eligible receipts and the budget untouched. `doctor --check-model` verifies the exact provider/model catalog listing without testing inference.

`queued` means durably captured, **not visible in the journal**. Athena may rewrite, combine, amend, merge, skip, or hold reports. Concrete agent reports are sufficient source material: Athena curates them rather than requiring independent proof. It preserves reported uncertainty and holds only genuinely unclear or contradictory results. See the single [reporting skill](skills/daylog/SKILL.md) and [instruction block](docs/AGENT_INSTRUCTIONS.md).

Refs distinguish GitHub issues (`gh:issue:github.com/owner/repo#142`) from pull requests (`gh:pr:github.com/owner/repo#142`); `linear:ABC-123` and `jira:PROJ-45` are also supported. `daylog add --ref https://github.com/owner/repo/issues/142 "Report"` normalizes an HTTPS issue URL to `gh:issue`, including GitHub Enterprise hosts. An optional trailing slash, query, and fragment are discarded; credentials, explicit ports, encoded path components, and non-HTTPS URLs are rejected. This is offline path parsing, not a check that the host runs GitHub or that the issue exists. PR URLs are not accepted. `#142` still expands to a **PR** using capture-time repository host/path; do not use it for an issue. Issue links open `/issues/N`, never `/pull/N`, and issue refs do not add PR polling/status.

The store/event/view version remains v2 and existing refs retain their meaning. Older binaries reject the new `gh:issue` refs in candidates/events, and older widgets may omit issue links. Update the CLI/worker and relevant consumers together before storing issue refs; do not mix old writers/readers with that store. Until then, omit `--ref` and include the issue URL in the report text (without typed linkage).

Context has `context.repository.{host,path}`, cwd, worktree, branch, HEAD, and available session/turn/task/parent identifiers. Set `DAYLOG_TASK_ID` to an explicit shared task identity when multiple agents really are collaborating; repository/session alone is not a task key.

## Assistant boundary

Owner memory, dreams, and assistant experiments now live in the separate [Athena repository](https://github.com/drdreo/Athena). Daylog no longer provides `daylog athena memory` or `daylog athena dreams`; there are no forwarding commands or data migrations. The journal curator remains here, unchanged. See [curator data boundaries and retention](docs/athena-data-boundaries.md).

## Human controls

```sh
daylog add --type todo "Check the release plan"
daylog accept ENTRY                       # adopt an agent proposal
daylog decline ENTRY --note "Not needed"
daylog done ENTRY --note "Verified locally"
daylog reopen ENTRY                         # undo completion; human only
daylog amend ENTRY "Corrected wording"    # pins wording against automation
daylog amend ENTRY "Reclassified outcome" --type work
daylog dismiss ENTRY --reason too-minor
daylog restore ENTRY
daylog merge PRIMARY DUPLICATE "Combined wording"
daylog prefer ENTRY skip --reason "Routine operational noise"
```

These controls are human-only. In a shell inheriting agent identity, explicitly use `--source human:cli` for commands that offer it, or unset `DAYLOG_SOURCE`. Agent todos are deliberate proposals, never Athena-created obligations; adoption precedes completion. Corrections resolve **folded current wording/revision**, not the original text. Merge is one atomic logical event, requires the same project/day, and leaves contributor identities inspectable.

## Configure Athena deliberately

New configurations are **live by default**: the worker curates queued reports from any project and publishes useful outcomes. There is no shadow rollout to complete. Use an explicit **dry run** when you want to inspect proposed decisions without processing reports.

```sh
daylog setup --pi /absolute/path/to/pi \
  --pi-agent-dir "$HOME/.pi/agent"

daylog curate --once --dry-run  # optional preview JSON; reports stay pending
daylog curate --once            # fresh evaluation and publication
daylog explain CANDIDATE
```

The journal and queue are local, but curation sends queued reports and bounded evidence to your configured Pi model/provider, **including a dry run**. There is no per-project submission allowlist. The legacy `cloud_projects` config field is accepted but ignored and omitted when config is saved. Native transcript scanning still requires explicit capture scopes; submitting a report does not authorize scanning sessions or uploading a repository.

Configuration is versioned `<data>/config.json`. `setup` persists executable paths and PATH for scheduled runs. Athena's default model is `openai-codex/gpt-6.2-astra` (listed by Pi 1.6.0). Provider/model are configurable; no provider fallback exists. Daylog reuses your installed pi harness, its configured model catalog, and existing authentication; it does not require a separate paid AI service or new API subscription. Authentication/refresh belongs to installed pi. If that harness/model is unavailable, Athena reports a clear error and retains the reports in the queue—there is no paid-provider fallback. The worker invokes Pi directly with its normal configuration and authentication—no credential copying or custom token handling. CLI flags disable tools, extensions, skills, prompt templates and context discovery, including global `APPEND_SYSTEM.md`. Normal Pi retry settings apply within Daylog's subprocess deadline.

Initial bounds: 60-second episode quiet period, 300-second maximum wait, 8 inputs per batch, 2 model invocations per run, 40 per day, 120-second overall subprocess deadline, 64 KiB input, 1 MiB event-stream output, and 3 failed attempts with backoff. These are configurable limits, **not measured latency/cost promises**. A call cap is not a dollar budget.

For an opt-in editorial check using only synthetic reports and temporary stores (not your journal), run:

```sh
DAYLOG_LUNA_SMOKE=1 DAYLOG_SMOKE_PI="$HOME/.local/bin/pi" \
  DAYLOG_SMOKE_PI_AGENT_DIR="$HOME/.pi/agent" \
  go test ./internal/athena -run TestOptInEditorialConsolidation -v
```

These checks exercise model choices about updates, noise, batching, independent risks, and stale verification. Ordinary tests cover deterministic linkage, day boundaries, and human protection without inference. A passing synthetic check is not a guarantee of every future editorial judgment.

Dry runs return `preview` actions without changing candidates, receipts, saved plans, or the journal. They still send queued inputs to Pi and count against the model-call budget. The next normal run evaluates pending reports afresh; no retry is needed after a dry run.

Reports already in error from the removed project gate still need `daylog queue retry CANDIDATE` to request fresh evaluation; removing the gate does not silently reset exhausted retries or replay previously held/skipped reports.

For agent recovery, keep the harness's actual `DAYLOG_SOURCE` (no `--source` override):

- `daylog select-model MODEL` changes only `runner.model`. It checks the configured Pi executable's offline catalog for the exact provider and model ID; aliases, fuzzy matches and other providers do not qualify. It does not test inference.
- `daylog queue retry-error CANDIDATE` queues one additional attempt for one failed report from that agent source, even after automatic attempts are exhausted. Processed reports, saved plans (including shadow), and previously requested agent retries are ineligible. `explain` shows `receipt.agent_retry_by`. The worker evaluates the retry alone under its normal budget; queueing does not run Pi, clear attempts, or replenish calls. Upgrade the CLI and worker together before using this command: older readers reject the optional receipt field.

For old installations only, an existing `mode: shadow` configuration stays paused until `daylog setup --mode live`. Old persisted shadow decisions are **never auto-applied**; use `daylog queue retry CANDIDATE` to explicitly request fresh evaluation against current outcomes/pins/dismissals. A crashed live plan resumes its saved operations without another model call. Stale targets or a policy change stop the affected plan and make its reports explicitly retryable without blocking unrelated reports. The plan and already-applied operations are retained, including writes recovered from an append-before-ack crash.

## Optional fallback capture and recovery

Adapters enqueue only. They never request another agent turn or run Athena's curation worker. Verified contract targets and sanitized fixtures:

| Harness | Hook boundaries | Native recovery |
|---|---|---|
| pi 0.85.1 | SessionStart, `agent_settled` | Session v3 JSONL, native node IDs, request ancestry |
| Claude Code 2.1.224 | SessionStart, Stop, SubagentStop, StopFailure | Version-tagged user/assistant JSONL records |
| Codex 0.153.2 | SessionStart, Stop, SubagentStop, Interrupt | Version-tagged rollout session metadata, turn context, terminal events |

```sh
daylog setup --approve-project /absolute/project \
  --capture-scope pi=/absolute/approved/pi-session-directory \
  --capture-scope claude=/absolute/approved/claude-project-directory \
  --capture-scope codex=/absolute/approved/codex-session-directory \
  --install-adapters --install-skills

daylog reconcile
```

Capture approval is required **both for the native session directory and for the original project**. `--approve-project` supplies the project roots for the specified `--capture-scope` entries; it is not needed for curation. Capture scopes remain an explicit restriction on which transcripts can be read. Once captured, reports are eligible for curation without another project gate. Stop the worker if you want intake without model submission.

Setup preserves unrelated hook/settings entries and never grants harness trust. Review Claude/Codex hook trust yourself; restart/reload pi. Installed hook definitions are pinned to the listed contracts: revalidate adapters when upgrading harnesses. Unsupported native versions, partial tails, replaced/truncated files, scope failures, and cursor bounds are reported, not called complete coverage.

Recovery reads at most 64 files per wakeup (rotating), 2 MiB per file, and 128 candidate records per file. It keeps per-file offsets and native ancestry rather than resummarizing whole histories. Original context comes from native metadata or a SessionStart capture, **never the worker's git checkout**. Deleted worktrees remain identifiable to the extent metadata was captured before deletion.

Only bounded assistant-text excerpts are copied as **claims**, not proof of execution. Hidden reasoning, images, arbitrary repository files, and raw tool output are excluded. Sensitive-line redaction is best-effort and can miss secrets: directory approval is still required. Excerpts live separately from compact native-boundary candidates. `daylog prune` removes aged processed excerpts and their copied plan-input text after the configured retention period (default 14 days); pending/error/unfinished-plan evidence is retained. Report text and compact receipts remain; a retry after evidence pruning fails visibly rather than inventing evidence.

See [capture contracts and limits](integrations/README.md). Tests verify fixtures and the pi extension through a mock API, **not live end-to-end execution of all harnesses**. Ephemeral sessions can be captured while alive; unsaved hard-crash evidence cannot be recovered. Unknown child lineage remains unknown. Codex logical history references and Claude files without supported session metadata are diagnosed as coverage gaps rather than followed outside approved scopes.

## Schedule without a daemon

```sh
daylog setup --schedule              # write resources only
daylog setup --schedule --activate   # explicit scheduler registration/start
```

The generated one-shot job runs `daylog --data-dir ABSOLUTE tick`, which runs reconciliation and curation alongside independently throttled GitHub snapshot polling. Platform resources are launchd on macOS, systemd user units on Linux, and Task Scheduler XML on Windows. No scheduler or integrations are installed by `install.sh` alone.

- [macOS launchd](docs/launchd/README.md)
- [Linux systemd](docs/systemd/README.md)
- [Windows setup](docs/windows-setup.md)

Pause by stopping the scheduled job. For a one-off preview, use `daylog curate --once --dry-run`. Intake continues to queue, never flushes directly to the ledger. Fix the problem, inspect `explain`, and resume. Stop/disable jobs **before** `daylog setup --uninstall-resources`; only unchanged owned files and the exact registered hook commands are removed. Store/config/history remain. Modified resources are retained with an error.

## Read and diagnose

```sh
daylog today [YYYY-MM-DD] --json
daylog days [YYYY-MM] --json          # nonempty journal days and entry counts
daylog recall --project github.com/owner/repo --limit 5  # scoped work evidence (JSON)
daylog render [YYYY-MM-DD]
daylog status --json
daylog doctor --check-model          # catalog check, no inference
daylog explain ENTRY_OR_CANDIDATE
daylog repair-tail YYYY-MM-DD --confirm
```

To group **new explicit agent reports** independently of their repository, use a report label:

```sh
# In the reporting agent's normal DAYLOG_SOURCE environment:
daylog add --project-label cli-chat --type work "Tested cancellation in the chat CLI."
daylog recall --project-label cli-chat --limit 3
```

A label is local report metadata (1–63 lowercase ASCII letters, digits or hyphens; start with a letter or digit). It needs no registry and does not change source, repository, transcript approval, editorial authority, or earlier reports. Label lookup returns only exact matches, across repositories, including reports without a repository. JSON `reports` contains candidate/receipt pairs, newest occurrence first (ID breaks ties); `report_matches` counts matches before the limit. This mode does not read the ledger or verify publication. The 1–5 limit and 48 KiB response cap still apply. Use either `--project-label` or `--project`, never both. Before recording labels, update the CLI and worker together: older candidate readers reject the optional `project_label` field.

`recall --project` returns bounded project work evidence: separate current narrative `entries`
and private candidate/receipt `reports`, including unpublished and processed inputs.
The required `--project HOST/OWNER/REPO` matches the captured
`context.repository.{host,path}` exactly and case-sensitively, never cwd, worktree,
refs, aliases or repository basename. Missing identities are excluded; there is no
all-project/path fallback. Supply the explicit Daylog identity rather than deriving
an Athena memory binding from it. Private report reads require their own source and
provider authorization; this command does not grant either.

The JSON-only response has `version:1` (a read response, not a new store schema),
`project`, `observed_at`, `entries`, `reports` and `coverage`. `--limit` is 1–5 per
collection, default 5, with a 48 KiB total output cap. Entries sort by `display_at`
and reports by `occurred_at`, descending by instant then ID ascending; recency is
not authority. Coverage includes exact matching/omitted counts for this read,
orders, exclusions, `atomic_snapshot:false` and `complete_history:false`. Even an
empty/short page is not complete history. Current implementation reads the existing
ledger and candidate index locally before native filtering; the limits bound
returned evidence, not disk scans. There is no cursor or automatic paging.

Entries preserve folded current wording, revisions, sources/provenance and
suppression flags, including dismissed/merged identities so stale reports do not
silently become current accomplishments. Each entry's `recorded_events` retains
all affecting event IDs, sources, types and occurrence/recording timestamps in
ledger order, including human corrections. The folded entry's top-level source
and timestamps still describe its original event, not the author/time of later
wording or state changes. If a historical merge connects the selected repository
to a repository-less or different-identity entry, recall withholds all evidence
rather than reuse the writer's cwd fallback or omit correction attribution.
Reports preserve IDs, capture/occurrence times, sources, origins, completeness and receipts. All processing states are
included; processed hold/skip/outcome is not itself publication. A report's
`publication_state:recorded` requires matching ledger writes; `recorded_events`
contains their IDs, sources, timestamps and affected entry IDs. Provenance catches
append-before-ack crashes, including a pending receipt with a recorded write.
Do not double-count linked reports and entries as separate outcomes or independent
corroboration. Linked entries may fall outside the bounded page, leaving their
current wording/state unknown there. `not_observed` means no linked write observed,
not proof a report was never published. Receipt and ledger reads are not atomic.

`recall` never initializes a missing store, reads native excerpts/plans/transcripts
or PR snapshots, invokes curation, retries reports, or imports into Athena memory.
Compact hook/recovery candidates are included, but their separate supporting
excerpts are not. Todos are excluded. Ledger/queue read errors and oversized output
fail closed with no evidence emitted; missing/older CLI or failed reads are gaps,
not empty results. Store paths containing `*`, `?`, `[` or Unix backslashes are
unsupported and fail closed before reading because the shared ledger reader
interprets them as glob patterns. It uses the existing ledger lock (which can create a lock file),
without changing candidates, receipts or journal events. No migration or install
is required to build/test; activation of a new binary remains a separate action.

An empty recent journal is not proof of absent work. `status` shows a current local queue snapshot: `pending`, `processing`, `processed`, and `error` are processing states; `hold` and `skip` are independent dispositions, usually on `processed` items, not extra queue items. Held/skipped reports are not a publication backlog and are reconsidered only with new same-episode evidence or explicit human retry. `processing` alone does not prove a worker is still running. `doctor` summarizes aged unfinished intake, exhausted retries, retained failed plans, local input problems, and today's model-call budget (including dry runs). A runner/model failure does not by itself identify a provider outage. Older local-rejection receipts may still have consumed call allowance; diagnostics neither infer refunds nor change accounting. Diagnostic commands do not retry, replay, scan transcripts, reset budgets, or restart anything.

Use the existing timestamps separately; **status does not aggregate global latest processing or publication times**:

| Question | Existing diagnostic data |
|---|---|
| Latest captured input? | `status.last_observed_input` / `candidate.captured_at`, including reports not published |
| Latest processing-state change? | `queue list` / `explain CANDIDATE`: `receipt.updated_at`; a pending receipt can use capture time, and a retry is not a model call |
| Was a report published? | `receipt.applied_events`, then `explain ENTRY` → `history[]` confirms recorded writes; a saved plan's proposed event alone does not |
| Why is it shown on an older day? | `candidate.occurred_at` and `entry.display_at`; recording/recovery can happen later |

`history[].recorded_at` is the event's saved recording timestamp. Athena sets it when making the plan and preserves it during recovery, so it is **not an exact wall-clock publication time** after delayed replay. A crash can also leave a ledger write awaiting receipt acknowledgment; inspect entry history rather than assuming an empty `applied_events` means no write.

`status.coverage` describes **optional native recovery**, not explicit-report availability. Explicit `add` reports can enqueue without transcript scopes. A configured scope is not verified coverage; `source_health.last_scan`, observation times, and errors are saved observations, not a live scan or proof that the source remains fresh. Missing scopes, unsupported sessions, and unsaved/crashed sessions remain coverage gaps. `doctor` also flags unfinished inputs whose retained report text or evidence consists only of `[sensitive line excluded]` markers. This is redaction, not absent work or a provider failure; truncation cannot establish what unretained content contained. Original reports stay private, and redaction remains best-effort.

`version` and `status.build`/`policy` describe **the executable being invoked**, not the checkout, a scheduler's other binary, or the policy that made an old decision. Compare the exact scheduled executable with the one on PATH; `explain` retains `receipt.policy` and `plan.input.policy`. An upgrade does not rewrite history or re-evaluate held/skipped reports. Compatible live plans resume saved operations without another model call; incompatible plans stop for inspection and explicit human retry. Old shadow plans never auto-publish. `doctor` reports ready live policy mismatches without applying or changing them.

Every raw event has `recorded_at` and `occurred_at`; files are partitioned by recording day. The view's required `display_at` drives sorting/display: captured occurrence day for narrative, completion occurrence time for completed todos. `filed_at` preserves the original todo filing time. Amendments do not move work to the correction day. There are no `ts`/`done_ts` compatibility fields.

`days --json` returns `{version: 2, month: "YYYY-MM", days: [{date: "YYYY-MM-DD", count: N}]}` for the requested month (current month by default). It reads an existing store once and counts the same effective entries as `today`: narrative plus completed todos, excluding open obligations, suppressed entries, queue items, and PR snapshots. Dates retain captured display components; amendments do not add a dot on the correction day. Empty months return `days: []`.

Ledger corruption blocks publication, including dedup retries. `repair-tail` only removes an unterminated final line and first saves **all original bytes** beside the day file. Malformed complete/middle records require explicit inspection; no reader silently skips them. Interrupted atomic-file temporaries are diagnostic artifacts, never completed candidates.

## GitHub and widgets

```sh
daylog poll gh                         # requires authenticated gh CLI
daylog poll gh --owner 'myorg,!oldorg'
```

With the scheduled worker active, GitHub PRs refresh automatically every **5 minutes**, even while the macOS panel is closed. Set `github_poll_seconds` in `<data>/config.json` to change the interval (60–86400 seconds), or `0` to disable automatic polling. Existing configs default to 300 seconds. Failed attempts are throttled too and retain the previous snapshot timestamp; each scheduled fetch is bounded to two minutes. Manual `poll gh` and the app's refresh button remain immediate. Scheduled runs use the PATH captured by `setup` to locate `gh` and its existing authentication, independently of Athena's model budget or queue state.

Configure machine scope with `github_owners` in config, `DAYLOG_GH_OWNERS`, or `--owner` (flag wins). Open PRs remain a **separate current-state snapshot**, never journal work. Snapshot PRs use their own `repo` display label and provider URLs; narrative context uses structured repository identity.

The desktop consumers read only `today --json`, using `display_at` and `filed_at`:

- [Native macOS app (SwiftUI POC)](macos-app/README.md) — no SwiftBar required
- [Omarchy](omarchy-plugin/README.md)
- [Windows tray](windows-plugin/README.md)
- [SwiftBar (optional legacy widget)](swiftbar-plugin/README.md)

Install/update consumers together with this binary; keep the selected data directory consistent. No consumer reads the queue or Athena's decision output.

## Validation

```sh
go test ./...
go vet ./...
swift run --package-path macos-app DaylogCoreChecks  # macOS only
go test -race ./...
node --experimental-strip-types --test integrations/pi/daylog.test.mjs integrations/consumers.test.mjs swiftbar-plugin/daylog.test.mjs
GOOS=linux GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```

Tests include concurrent producer **processes**, a killed worker after append/before acknowledgment, mid-plan replay, human edits during inference, hostile output rejection, private-file permissions, occurrence-day folding, scoped native fixtures, scratch-HOME installation, and scheduler escaping. All test data is temporary; default tests require no model credentials. Cross-compilation is **not** Linux/Windows runtime validation, and mocked widget/adapters do not establish live desktop behavior. macOS has also been exercised with real Pi/Luna calls, nine backlog publications, Swift CLI decoding, and an activated LaunchAgent that successfully retried a rejected model decision. This does not establish live native-hook capture coverage or Linux/Windows runtime behavior.

Optional synthetic-only smoke test using your existing configured pi model (not run by default). This invokes the model and uses whatever quota or billing already applies to that setup; no separate paid service is required:

```sh
DAYLOG_LUNA_SMOKE=1 DAYLOG_SMOKE_PI=/absolute/pi \
DAYLOG_SMOKE_PI_AGENT_DIR=/absolute/pi-agent-dir \
go test ./internal/athena -run TestOptInLunaSmoke -v
```

The optional Luna checks exercise eight synthetic cases: a report without proof attachments, partial work, an attempted fix, routine noise, unclear and contradictory results, an overbroad claim, and a detailed handover that needs a short headline plus expandable details. Dispositions are checked automatically; emitted wording still needs human review. These small samples do not establish a general quality/recall or latency guarantee. Dry-run evaluation is optional, not an installation prerequisite.
