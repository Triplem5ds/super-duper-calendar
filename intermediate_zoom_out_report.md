# Stage 8: Intermediate Zoom Out Review

- **Target:** `docs/superpowers/specs/2026-11-26-ai-calendar-design.md` (lines 1-340, full file). The doc has not changed since Stage 5. No fixes from Comprehension (Stage 6) or Critic (Stage 7) were applied, so there are no additions to audit. This stage re-checks scope and gives guidance for when the findings are resolved.
- **Goldfish context:** `zoom_out_report.md` (Stage 5).
- **Reviewer:** `egm-zoom-out`, standard `zoom-out-standard`, run in a fresh isolated context.
- **Failed reviewers:** none.

**Verdict: pass with changes. No blockers.** The reviewer reaffirms most of the Stage 5 findings, adds one new Major (Z1) and three Nits (Z2-Z4), and proposes smaller fixes for several earlier findings.

## How this applies to the Stage 7 findings

The reviewer did not see `critic_report.md`. The table below is the orchestrator's mapping of its section 4 guidance onto the Stage 7 findings, so you can resolve them without over-building.

| Stage 7 finding | Lean resolution suggested by Stage 8 guidance |
| :--- | :--- |
| C1 (security Blocker) | Add a few rules inside the existing sections, not a separate threat-model section:<br>• Pin the syncer binary from the code repo and keep no syncer code in the data repo (Z1).<br>• Give the routine's GitHub credential no permission to change `.github/`.<br>• Keep the syncer to the configured calendar ID.<br>• Keep secrets in the keyring or in repo secrets.<br>The guidance does not cover the OAuth scope or MCP authentication, so those still need their own decision. |
| C2 (stable IDs, Blocker) | Add one `validate` command in the merge package. The syncer Action runs it before syncing and fails closed; the app runs it on pull. Write down the ID rule. Skip the normalizer, the thresholds and quarantine for now. |
| C3 (push race) | One sentence: every writer fetches, rebases and pushes with retry, and the trigger fires only after the push succeeds. |
| C4 (branch) | Record one decision: a single branch is required as a setup step. Describe a two-branch read model only if you keep the fallback. |
| C5 (silent run failure) | Add a daily cron to the existing workflow that exits non-zero when data is stale, and let GitHub's failure notifications alert you. No heartbeat files, no sentinel events. |
| C7 (malformed output) | Covered by the same `validate` step failing closed. |
| C10 (syncer deploy) | Same as Z1 below. |
| C11 (alternatives) | Don't add new tables. Write one line of rationale where a decision gets reopened. Stage 8 explains why git is forced: the routine can only reach GitHub. |
| C12 (schemas) | Complete the two existing examples. Don't add new schema sections. |

---

## Reviewer report (verbatim content)

### 1. Scope, simplicity and altitude

- **Context: passes.** The purpose, the reasons behind it and the success tests are clear (lines 7-68). The anti-goals (62-68) are concrete and can be tested, which is unusual and useful.
- **Root problem: passes.** The problem is that needs stated once in plain language should keep the calendar current, with manual changes that stick. The jobs, merge and overrides/cancel design (160-232) addresses that directly.
- **Is git the right data store? Yes.** Git sounds heavy for a calendar, but it follows from a hard constraint: the routine runs in the cloud, cannot reach the laptop, and can only push to GitHub (lines 74-80). A git repo is the one shared store all three writers can reach without a server. This should not be challenged.
- **Size of the whole system: acceptable, but at the upper limit.** There are seven components:
  - Wails shell
  - Svelte UI
  - merge package
  - git sync
  - MCP server
  - Claude routine
  - Actions syncer with Google OAuth

  Each one maps to a stated goal (lines 24-37). Few further subsystems can be added before v1 stops being buildable in steps. That is why section 4 below matters.
- **Altitude: still fine.** The details that look like weeds are either platform limits (lines 84-89) or tunable values (2-minute debounce, cap of 4, 12-hour window). Builder decisions are handed off cleanly (316-328). The architecture is still the right altitude for a design. A plan can be written from it once the data-flow gaps below are closed.

### 2. Stage 5 findings: do they still stand, and do I agree?

#### Zoom Out findings

**M1. The branch question is unresolved (lines 78-80, 333, 335-336). Still stands. I agree, with a refinement.**
- Whether the routine can push to the main branch is an external capability, so the doc cannot fully settle it without testing.
- It *can* commit to a single-branch design and make that a setup requirement: if the routine cannot push to the data branch, fix the routine's permissions and do not change the design.
- If the author still wants a fallback, describe the two-branch read model once, in the merge package. Each component should not have to handle it separately.
- Do not design both paths in full.

**M2. The one-writer rule stops content conflicts but not push races (lines 157-158, 254, 238). Still stands. I agree it is Major.**
- A rejected push wastes a capped Claude run and hits the anti-goals on lines 64-67.
- Line 238 still says the trigger fires after the app "commits". It must fire after the app *pushes*.
- The fix is one sentence; don't add more machinery than that.

**M3. The core invariants rest on an LLM prompt (lines 192, 211-213, 252-253). Still stands. I agree, but I'd change where the check runs.**
- Stage 5 suggested a `validate` command that the routine runs before committing. That needs a Go toolchain or a prebuilt binary in the routine's cloud environment. This is an unverified dependency (see new finding Z1), and Stage 5 did not list it as a risk.
- Simpler:
  - The **syncer Action** runs `validate` before it syncs. It **fails closed**: if validation fails, nothing is written to Google, so the phone keeps the last good state. The run fails loudly.
  - The app runs the same check on pull and shows the error.
  - The Action already has the git history, so the "an ID disappeared while an override or cancel still refers to it" check can compare against the parent commit.
  - Running the check inside the routine is a bonus if the environment allows it. It is not required.
- This one fail-closed check also gives most of the benefit of the Inventive Catalyst's circuit breaker, without the thresholds.

**M4. Per-occurrence *edits* on recurring events are speculative (lines 226-228, 293-295). Still stands. I agree.**
- Keep `<id>@<date>` for cancel only in v1.
- The key format leaves room to add edits later.

**M5. The desktop notifier is redundant (lines 262-271). Still stands, but I disagree with part of the reasoning and would lower its weight.**
- The Stage 5 argument that "Google Calendar on the web already notifies on the desktop" is overstated, because that only works with a browser tab open.
- More importantly, Stage 5 missed that a long-running process is needed anyway:
  - The MCP server is "served by the running app" (line 308).
  - Background pull (line 264) also runs in the app.
- So dropping desktop notifications does not remove tray residency or autostart. It only removes the notifier, and it does not by itself make approach C (line 101) the better choice.
- What I recommend instead:
  - Keep the native notifier but build it last.
  - Cut the "missed in the last 12 h" catch-up (line 268) from v1. The phone mirror already covers the laptop-was-off case.
- This is the owner's decision, so it stays advisory.

**N1. The tombstone is unnecessary (lines 147, 179-181). Agree.**
- "Job file with no request file = orphan" is the mirror image of the existing rule on lines 162-163.

**N2. The job YAML example is missing `assumptions:` and the request hash (lines 165-172 vs 189 and 247). Agree, and the same gap exists in the event schema.**
- The event schema example (lines 196-208) leaves out `tz`, which line 216 requires for recurring events. See new finding Z3.

**N3. No RRULE library is named. Agree.**
- It still applies even if M4 is adopted, because the month and week views must expand the gold recurrence.
- Naming a library is one line in the spec.

**N4. The open risks are numbered out of order (lines 330-340). Agree.**
- They still run 1, 2, 3, 5, 6, 4.

#### Inventive Catalyst findings (in the same report)

**Finding 1: every failure is visible only on the laptop. The gap is real; the proposed fix is too heavy.**
- The real gap: if the routine stops pushing, nothing runs that could notice (the syncer only runs on push, lines 280-281). That works against line 66, "Reminders that silently fail to fire".
- The sentinel-event fix brings a synthetic calendar event, horizon and slack tuning, false alarms, and extra switch-off cleanup.
- Simpler, using what already exists:
  - Add a daily `schedule:` trigger to the existing syncer workflow.
  - That run exits non-zero when the newest `last_run` is older than its cadence plus some slack.
  - GitHub's own failed-run notifications (email or the GitHub mobile app) then reach the phone.
- This needs no new events, files or tuning loops. A revoked Google token produces the same failed run.

**Finding 2: stable IDs and history rest on LLM output. Agree on the problem, not on the size of the fix.**
- Use the M3 version above: one `validate` step in the Action, failing closed.
- The `source_key` normalizer, percentage thresholds, manual-override path and per-file last-known-good quarantine are each new behaviour that would need design and tests.
- Add one of those pieces only if the simple check proves insufficient in use.

**Finding 3: deterministic fetch rules could run in the Action. Disagree for v1.**
- It adds a third writer, a third directory and a small DSL, and pushes Actions usage to about 720 minutes a month.
- The owner deferred this on purpose. The success criteria only need daily freshness (lines 40-41), which the routine meets.
- The one valid point is that the reason given on lines 57-58 ("run locally by the Go app") is out of date. Updating that line, and noting that the Action is a possible future host, keeps the option open. Do nothing more for now.

**Finding 4: disjoint files don't stop push rejections.** This is the same issue as M2, and the same one-sentence fix applies.

### 3. What Stage 5 missed

#### Z1. How the shared Go code reaches the data repo's Action (and the routine) is unspecified
- **Severity:** Major
- **Affected scope:**
  - Data repo "separate from the code repo" (line 144)
  - Syncer "sharing the merge engine package with the app", run by a workflow in the data repo (lines 279-281)
  - `.github/workflows/` (lines 153-154)
  - Same-code guarantee (lines 231-232)
- **Simplicity rationale:**
  - The syncer is built from the code repo but runs in the data repo. The design never says how the binary gets there. The options are:
    - check out and build a private code repo, which needs a cross-repo token;
    - download a release binary;
    - vendor the source into the data repo.
  - The choice affects three things:
    - **Correctness of the same-view promise (lines 231-232).** The laptop and phone show the same events only if the app and syncer run the same merge version. That needs pinning.
    - **Actions minutes (line 90).** Building from source on every push costs much more than downloading a binary.
    - **Safety.** If the syncer source or binary sits in the data repo, the routine can write to it. The routine is an LLM with full network access browsing arbitrary sites (lines 257-258), so a prompt injection could edit the code that holds the Google token. That threatens the anti-goal on line 68.
  - This also determines whether M3's validator can run in the routine at all.
- **Recommendation:** Add one sentence:
  - The data repo's workflow downloads a pinned, versioned syncer binary released from the code repo.
  - The app records which merge version it uses.
  - No syncer code lives in the data repo.
- This closes the deployment, minutes and safety questions together.

#### Z2. "New request" is defined two different ways
- **Severity:** Nit
- **Affected scope:** lines 162-163 vs 246-247.
- **Simplicity rationale:**
  - Line 162 defines a new request as one with no `jobs/` file.
  - Line 247 adds a second rule: the request changed since the job was interpreted, tracked by a hash.
  - The hash rule already covers the first case, so state just the hash rule.
  - Together with N1, this turns three rules (new, edited, deleted) into one comparison: requests against jobs, by presence and hash.

#### Z3. The event schema example is missing `tz`
- **Severity:** Nit
- **Affected scope:** lines 196-208 vs 215-217.
- **Simplicity rationale:**
  - The example is the contract between the routine, the app and the syncer, and the validator will check against it.
  - A field that is required but missing from the example is how they drift apart.
  - Fix this together with N2.

#### Z4. Editing a request can quietly detach the owner's cancels and overrides
- **Severity:** Nit (advisory)
- **Affected scope:** lines 183-185 together with 211-213.
- **Simplicity rationale:**
  - Re-interpreting an edited request may change the source the routine uses, and with it the event IDs.
  - Cancels and overrides attached to the old IDs then silently stop applying.
  - Fixing this in code is not worth it for v1. One sentence is enough: "editing a request may reset per-event edits for that job".
  - Do not build an ID-migration mechanism for it.

### 4. Guidance for later stages: which additions are worth it

The design is lean now. Later reviewers will propose more machinery. When resolving their findings, the author should prefer an extra sentence over an extra file, and an extra check over an extra subsystem.

**Worth adding (small and high value):**
- **One sentence on git writes:** every writer (the app and the routine) fetches, rebases and pushes with a retry limit, and the API trigger fires only after a successful push. Covers M2 and Finding 4.
- **One `validate` command in the shared merge package:** the Action runs it before syncing and fails closed if it fails; the app runs it on pull. Covers M3 and Finding 2.
  - It checks the schema, that past events are kept, and that no ID still referenced by an override or cancel has disappeared.
  - The validator code is the schema. A separate formal JSON Schema document is only worth writing if the routine cannot run Go but can run a generic schema checker.
- **Complete examples:** extend the two existing examples (job YAML and event JSON) to include every field that is read. Don't add new schema sections.
- **A daily cron on the existing workflow plus a staleness exit code,** relying on GitHub's built-in failure notifications.
  - **Do not add separate heartbeat files.** `last_run` in `jobs/` and the routine's commit timestamps already act as heartbeats.
- **Security as a few rules inside the sections that already exist,** not as a new threat-model section:
  - Syncer code is pinned from the code repo and never stored in the data repo (Z1).
  - The routine's GitHub access cannot modify `.github/` (no workflow scope or permission).
  - The syncer touches only the configured calendar ID (already on lines 289-290).
  - Secrets live in the OS keyring or repo secrets (already on lines 275 and 298).
- **One decision record for M1** (single branch required, or the two-branch read model), written once.

**Would bloat the spec or the system (decline or defer):**
- Sentinel or synthetic calendar events and per-job failure events (Finding 1's mechanism).
- The `source_key` normalizer, percentage-based delete thresholds with a manual-override path, and per-file quarantine with last-known-good state. Add any of these only after the simple fail-closed check proves insufficient in practice.
- Deterministic fetch specs, a third writer or a `fetched/` directory (Finding 3).
- Lock or lease files, or other coordination protocols for git. Disjoint files plus rebase-and-retry are enough.
- Garbage collection or compaction for `overrides.json`, `cancelled.json` or event history. At single-user scale the files grow too slowly to matter.
- Per-occurrence edits (M4), and ID migration when a request is edited (Z4).
- New alternatives tables. The doc already has two tables and a prose comparison where they matter (lines 95-122). Decisions marked "builder's call" (lines 316-328) don't need trade-off tables. A tradeoff only needs recording where a reviewer reopens a decision, and then as one line of rationale.
- Expanding job status beyond `active | done | failed` into a formal state machine, or adding a clarification round-trip, which the owner explicitly ruled out (lines 187-190).

**Summary of what should change in the spec:**
- **Majors:** M1, M2, M3 (simplified as above), M4, M5 (narrowed to "build the notifier last and drop the missed-reminder catch-up"), Z1, and Inventive Catalyst Finding 1 (simplified to a cron staleness check).
- **Nits:** N1-N4 and Z2-Z4.
- **Declined for v1:** Inventive Catalyst Finding 3, apart from updating the rationale on lines 57-58.
