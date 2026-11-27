# Goldfish Annotated Review Report

**Status: resolved** (2026-11-27). Applied every PROPOSE FIX. E1 and E2 were escalated; the owner chose "Apply both cuts". Items marked CONTEST, DECLINE or ESCALATE were not changed beyond what the table says.

**Target:** `docs/superpowers/specs/2026-11-26-ai-calendar-design.md` (full file, lines 1-340)
**Findings source:** Stages 5-8:
- `zoom_out_report.md`
- `comprehension_report.md`
- `critic_report.md` (IDs C1-C38)
- `intermediate_zoom_out_report.md`

**Resolution instruction from the owner:** "fix reports". Every PROPOSE FIX below is applied. The two ESCALATE items go to the owner, because each would reverse a scope decision the owner made. Where reviewers disagreed about how large a fix should be, the Stage 8 lean guidance wins: a sentence over a file, a check over a subsystem.

Format note: the findings are grouped by theme in tables rather than one block per finding, because there are about 45 of them. Each row keeps the reviewer IDs so you can trace it back.

## Escalations (owner decision needed)

| # | Finding | Sources | Why it's escalated |
| :--- | :--- | :--- | :--- |
| E1 | Per-occurrence *edits* on recurring events are speculative. Keep only cancelling single occurrences in v1. | Zoom Out M4; Stage 8 agrees | The doc deliberately includes "one occurrence can be edited too" (L228). Removing it cuts a feature. |
| E2 | The desktop notifier duplicates the phone mirror. Stage 5 says cut it. Stage 8 says keep it, build it last, and drop the "missed in the last 12 h" catch-up. | Zoom Out M5; Stage 8 M5 | The owner kept the notifier on purpose (L269). Stage 8 is right that the app has to stay running anyway for the MCP server and background pull, so tray residency stays either way. |

## Blockers

| ID | Finding | Category | Change |
| :--- | :--- | :--- | :--- |
| C1 | No security analysis. An injected routine could push a workflow that steals the Google token. The token's scope isn't stated. MCP has no auth. (D-B1, S-1, D-M9, Stage 8 Z1) | PROPOSE FIX | Replace "Open risks" with **"Risks & mitigations"**, which has a short security subsection (Stage 8: rules, not a threat-model essay):<br>(a) The routine's GitHub credential must not be able to change `.github/`. Verify this early, and if it can, add a ruleset.<br>(b) No syncer code lives in the data repo. The workflow downloads a pinned release binary and checks its checksum.<br>(c) Use the narrowest Google scope: `calendar.app.created` if it is enough, otherwise `calendar`. Add a risk to verify this.<br>(d) MCP: bearer token kept in the keyring, plus Host/Origin checks.<br>Each feasibility risk also gets a fallback. |
| C2 | No ID rule when the source has no ID. "Treated as new" is unclear. History kept only by LLM discipline. (D-B2, St-M9, Zoom Out M3, Catalyst F2, Comprehension 1/5, Z4) | PROPOSE FIX | Add an ID rule: `<job-id>:<source-key>`, where the key is the source's ID or a slug chosen once. The routine must reuse the existing ID for the same real-world item. Add a **`validate` command** in the merge package (Stage 8 version). The Action runs it before syncing and stops without writing anything if it fails. The app runs it on pull. The routine may run it. It fails on parse or schema errors and on past events that were dropped, and warns when an ID referenced by an override or cancel disappears. State that the routine merges into `events/<job-id>.json` and does not replace it. State that an edited request keeps its job ID but may reset per-event edits (Z4). |

## Majors

| ID | Finding | Category | Change |
| :--- | :--- | :--- | :--- |
| C3 | Push race; trigger fires after commit, not push (D-M1, St-M5, Zoom Out M2, Catalyst F4, Comprehension 3) | PROPOSE FIX | One rule: every writer fetches, rebases and pushes, retrying up to 3 times. The trigger fires after a successful push. Narrow "never conflict" to "never produce merge conflicts". |
| C4 | `claude/` branch fallback not designed; "data branch" vs "main" (D-M2, S-9, Zoom Out M1, Comprehension 2) | PROPOSE FIX | Decision: one branch, `main`. Setup must let the routine push to `main`. If that can't be done, the v1 design is revisited; we don't half-build a two-branch model. Use the name `main` everywhere. |
| C5 | A routine run that fails entirely is silent. Failures show only on the laptop. The poll has no timeout. (D-M3, Catalyst F1) | PROPOSE FIX | Stage 8 version: a daily `schedule:` trigger on the syncer workflow fails when any active job's `last_run` is past its cadence plus 12 h of slack. GitHub's failed-run notifications then reach the phone. Post-trigger poll timeout: 30 min. No heartbeat files and no sentinel events. |
| C6 | "Due" rule drifts and skips runs (D-M4) | PROPOSE FIX | Define "due" by Cairo calendar date: daily = `last_run` date is before today; weekly = 6 or more days before today. Every run, whatever triggered it, interprets new or edited requests and runs the due jobs. |
| C7 | No policy for malformed output; the syncer may delete phone events (D-M5) | PROPOSE FIX | Covered by `validate` failing closed. The syncer clips reminders to Google's limits (5 overrides, ≤ 4 weeks) and logs a warning. |
| C8 | Field-by-field overrides can produce invalid events (D-M6) | PROPOSE FIX | The timing fields `start`, `end`, `all_day`, `rrule` and `tz` are overridden together as one unit. |
| C9 | Merge formula ignores deleted jobs (D-M7, St-M6, Comprehension 4) | PROPOSE FIX | Combined with N1: deleting a job deletes `requests/<job-id>.md`. The merge drops events whose `job_id` has no request file. The phone and laptop then match as soon as the delete is pushed. |
| C10 / Z1 | Syncer build and deploy unspecified; version skew (D-M8, Stage 8 Z1) | PROPOSE FIX | The code repo publishes versioned syncer release binaries. The data repo's workflow downloads one, pinned by version and checksum. Add a `schema_version` file in the data repo; the app and the syncer refuse a version they don't know. If the code repo is private, the workflow needs one read-only token. |
| C11 | No storage and sync alternatives; future writers break the one-writer rule (D-M10, S-5, Catalyst F3) | PROPOSE FIX (light) | Add one short paragraph to "Approaches considered" explaining git as the store (the routine can only reach GitHub) and how a later remote MCP server fits the ownership rule. Move the deterministic-fetch alternative there and update its out-of-date rationale. No new tables (Stage 8). |
| C12 | File schemas incomplete (S-4, St-M7, D-N1, D-N6, Zoom Out N2, Comprehension 6-8, Z3) | PROPOSE FIX | Complete the existing examples:<br>• job file gets `assumptions`, `request_hash` and the cadence rule;<br>• add a request-file example;<br>• event gets `tz`, plus the all-day date format;<br>• `overrides.json` and `cancelled.json` become valid JSON, including the `@date` key.<br>State that the app makes job IDs as a slug of the request plus a short random suffix. |
| C13 | `ROUTINE.md` missing from the layout; `.github/` has no writer (S-3, D-N6) | PROPOSE FIX | Add `ROUTINE.md` and `schema_version` as "setup (owner)" files. Change the ownership rule to: each file has exactly one writer, which is the app, the routine, or setup. |
| C14 | External constraints have no sources; stated as fact but unverified (S-6, St-M3, Comprehension 13) | PROPOSE FIX | Mark routine facts as "per third-party write-ups as of 2026-11; verify (risk R6)". I can't check official URLs from this session, so I'm adding no links rather than unverified ones. |
| C15 | Network access: allowlist vs "full" (St-M2) | PROPOSE FIX | Keep **full** network access, since the routine has to reach arbitrary sites. The Constraints line becomes "the environment must allow full outbound access". Prompt injection is handled by the C1 credential rules, not by limiting the network. |
| C16 | Success criteria count and measurability (St-M1, S-7, Comprehension 11) | PROPOSE FIX | Change to "four examples, plus phone delivery". Set "within 10 minutes" and an anime horizon of the next 7 days. Say the gold reminder is a manual recurring event. |
| C17 | "Reliable phone reminders" overclaims (St-M4) | PROPOSE FIX | Reword to "Google Calendar's phone notifications, which fire with the laptop off". |
| C18 | Mapping sentence is ambiguous (St-M8, S-13, Comprehension 16) | PROPOSE FIX | Replace it with a field-mapping table. |
| C19 | "History remains" vs deleting a job (St-M10) | PROPOSE FIX | History is kept while the job exists. Deleting a job deletes its events, past ones included. |
| C20 | Trigger cap assumes Pro (St-M11, D-N2, Comprehension 18) | PROPOSE FIX | Cap = plan cap − 1 (Pro: 4), set in settings. The counter is kept per Cairo day and survives restarts. "Run now" and MCP `run_jobs_now` count toward it. |
| C21 | Risk numbering out of order (S-2, D-N5, St-N14, Zoom Out N4) | PROPOSE FIX | Renumber R1-R8 in the new section. |

## Nits and Stage 5/8 extras

| ID | Finding | Category | Change |
| :--- | :--- | :--- | :--- |
| C22 | `codeforces-weekly` | PROPOSE FIX | Rename to `codeforces`. |
| C23 | Metadata renders as one paragraph; status says "approved" | PROPOSE FIX | Turn into a list; status "approved; revised after Goldfish review 2026-11-27". |
| C24 | Approaches section layout inconsistent | PROPOSE FIX (light) | Add H3 subheadings for the three decisions. Leave the table columns as they are. |
| C25 | Fence language tags | PROPOSE FIX | Tag the job example `markdown`, the diagram and file tree `text`. |
| C26 | H2 names differ from the standard | DECLINE | The standard's names are non-exhaustive examples. The open-risks heading changes anyway under C1. |
| C27 | Unbounded retention; no sync window | DECLINE | Single-user scale. Stage 8 lists this as over-building. |
| C28 | "read-only-in-spirit" | PROPOSE FIX | Remove. |
| C29 | "Burning", "~1 run/day" | PROPOSE FIX | Reword. |
| C30 | Subjective words in the approaches table | DECLINE | They are trade-off summaries; the fallback condition is now tied to R1. |
| C31 | "(chosen)" / "Owner picked A" repeated | PROPOSE FIX | Remove "(chosen)" from Constraints. |
| C32 | "Within minutes" vague | PROPOSE FIX | Change to "within 10 minutes" (matches C16). |
| C33 | Diagram labels | PROPOSE FIX | Change to "reads requests/, jobs/, cancelled.json; writes jobs/, events/". |
| C34 | Informal wording and person shifts | PROPOSE FIX | Reword where the sections are being rewritten anyway. |
| C35 | "For anyone who finds…" | PROPOSE FIX | Reword (depends on E2). |
| C36 | Redundant restatements | DECLINE | Minor; some are removed as a side effect of other fixes. |
| C37 | Vague hedges ("roughly", "small", "every few minutes") | PROPOSE FIX | Make the MCP tool list the v1 list, and the polling interval 5 min (still tunable). |
| C38 | "Treated as new" unclear | PROPOSE FIX | Covered by C2. |
| Zoom Out N1 | Tombstone unnecessary | PROPOSE FIX | Delete the request file instead (C9). |
| Zoom Out N3 | No RRULE library named | PROPOSE FIX | Name `github.com/teambition/rrule-go` (or an equivalent RFC 5545 library). |
| Z2 | "New request" defined twice | PROPOSE FIX | Use one rule: compare `requests/` with `jobs/` by presence and `request_hash`. |
| Catalyst F3 | Deterministic fetch rules in the Action | DECLINE (v1) | Update the out-of-date rationale on L57-58 only (Stage 8). |
| Comprehension 9 | Diagram says the routine reads overrides | PROPOSE FIX | Covered by C33. "Produce work for cancelled IDs" becomes "doesn't need to"; the merge removes them anyway. |
| Comprehension 10 | Manual event edit vs override; removing an override; orphaned entries | PROPOSE FIX | Manual events are edited in place in `manual.json`; overrides apply only to Claude events. A "revert to Claude's value" action deletes the override. Overrides and cancels left without an event stay inert. |
| Comprehension 14 | "Owner's existing tooling"; "one routine, add steps" idea; ntfy introduced early | PROPOSE FIX | Remove the tooling reference and the "idea" attribution; explain ntfy in the metadata. |
| Comprehension 15 | "Builder" undefined | PROPOSE FIX | Define it in Intent. |
| Comprehension 17 | When `status: failed` applies | PROPOSE FIX | `failed` means the request could not be interpreted at all. Run errors go to `last_error` and the job is retried on its next due run. |
| Catalyst F2 extras (normalizer, thresholds, quarantine) | — | DECLINE (v1) | Stage 8: add them only if the simple fail-closed check proves too weak. |
