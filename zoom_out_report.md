# Stage 5: Initial Zoom Out Review

- **Target:** `docs/superpowers/specs/2026-11-26-ai-calendar-design.md` (lines 1-340, full file)
- **Goldfish context:** none supplied. The doc has no markdown links. The only URL, on line 206, is a sample value inside the example JSON.
- **Reviewers:** `egm-zoom-out` (standard: `zoom-out-standard`) and `egm-inventive-catalyst` (Mode: REVIEW). Each ran in a fresh, isolated context.
- **Failed reviewers:** none

## Where the reviewers agree

Both reviewers raised two problems on their own:

| Topic | Zoom Out | Inventive Catalyst |
| :--- | :--- | :--- |
| Stable IDs, history retention and schema validity rest only on the routine's LLM prompt. Move the checks into a deterministic Go step built from the shared merge package. | M3 | Finding 2 |
| Disjoint files prevent content conflicts but not non-fast-forward push rejections. The routine's single "commit once and push" can lose a whole run. Every writer needs fetch, rebase, push and retry. | M2 | Finding 4 |

**Verdict:** No blockers. Between them the reviewers raised 7 Majors once the two overlaps are counted once.
- **Zoom Out:** M1, M4, M5, plus the two shared Majors above.
- **Inventive Catalyst:** Finding 1 (failures are visible only on the laptop) and Finding 2. Finding 2 is shared with M3 but proposes a larger fix.

**False compromise:** found (see the Inventive Catalyst section).

---

## Zoom Out Review (egm-zoom-out)

**Verdict: Pass with changes. No blockers, five majors and four nits.**

The overall shape is sound and fairly lean. The design has:
- one routine with a fixed prompt;
- a stateless mirror that reconciles the calendar to the desired state;
- one merge package shared by the app and the syncer;
- a single writer per file;
- a Go core kept independent of Wails, so approach C stays a fallback;
- deterministic fetch rules and remote MCP deferred.

Three of the majors are data-flow gaps the plan has to settle before work starts (M1–M3). The other two challenge scope (M4, M5).

**Context and reuse checks**
- **Context sufficiency: passes.** The Intent, Goals, Success, Non-goals and Anti-goals sections (lines 7-68) make the purpose and the reasons clear.
- **Project alignment: nothing to check against.** The project directory holds only this spec. There is no README.md, context.md or code, so this is greenfield.
- **Codebase reuse: no in-repo code to reuse.** The reuse check comes down to platform choices. Most are good: the official Go MCP SDK (line 311), the Codeforces API and AniList GraphQL (lines 250-251), Google recurrence instead of expanding occurrences ourselves (lines 319-320), and the OS keyring (line 275). One gap is in N3.

### M1. Unresolved branch fork changes the data flow of every component
- **Severity:** Major
- **Affected scope:** Constraints (lines 78-80); Open risks 2 and 5 (lines 333, 335-336); Data repo and Ownership rule (lines 144-158); Mirror (lines 279-282).
- **Rationale:**
  - The design calls the data repo "the source of truth" with one branch. Lines 78-80 leave open that the routine may only be able to push to a `claude/` branch.
  - If so, the truth is split across two branches:
    - The app writes `requests/`, `cancelled.json` and `overrides.json` on main.
    - The routine writes `events/` and `jobs/` on `claude/*`.
  - Then the routine has to read main while writing its own branch. The merge has to union two refs. The Action has to fetch both refs whichever one triggered it.
  - This is not a "verify early" detail. It changes the architecture of the app's sync, the routine prompt and the syncer.
- **Recommendation:** Settle it now. Simplest: require routine pushes to the data branch and treat a failure as a setup blocker. Otherwise, specify the two-branch read model once, in the shared merge package. Don't leave it to three components to handle separately.

### M2. The one-writer rule stops content conflicts but not push races
- **Severity:** Major
- **Affected scope:** Ownership rule (lines 157-158); routine step 4 (lines 254-255); API trigger (lines 238-240); Anti-goal (line 67).
- **Rationale:**
  - Disjoint files prevent merge conflicts. Concurrent pushes are still rejected as non-fast-forward.
  - A routine run takes minutes. If the app pushes an edit, cancel or request meanwhile, the routine's single "Commit once and push" fails. The whole run is lost, which wastes a capped Claude run and touches two anti-goals (lines 64-67).
  - Only the app is told to pull and rebase (line 158).
  - Line 238 also says the app fires the trigger after it "commits" requests. It must be after it *pushes*, or the routine clones without them.
- **Recommendation:** State one symmetric rule: every writer runs fetch, rebase and push with retry, and the trigger fires only after a successful push. One sentence in the routine responsibilities is enough.

### M3. The core invariants are enforced only by an LLM prompt
- **Severity:** Major
- **Affected scope:** Event schema IDs (lines 211-213); Past events kept (line 192); routine step 3 (lines 252-253); Anti-goals (lines 62-63).
- **Rationale:**
  - Anti-goals #1 and #2 depend on IDs that stay stable across refreshes ("This is what makes cancel and overrides stick").
  - Keeping history depends on the routine rewriting `events/<job-id>.json` without dropping past events.
  - Both are left to a non-deterministic prompt. If one run reformats an ID (say `cf-2087` becomes `codeforces-2087`), cancels and overrides silently detach and cancelled events come back. Nothing in the design would catch it.
  - The design already has a deterministic Go merge package used by two binaries, so this is a placement problem. The checks belong in code, not in prose.
- **Recommendation:** Keep it minimal. Add a `validate` entry point to the shared Go package. The routine runs it before committing, and the Action can run it too. It checks:
  - the schema;
  - that previously present past events are kept;
  - that no event ID vanished while an override or cancel still refers to it, unless the job was deleted.

  No new service is needed.

### M4. Per-occurrence overrides on recurring events are speculative and cut across three components
- **Severity:** Major
- **Affected scope:** Merge (lines 226-228); Mirror mapping, "an edited occurrence → that instance patched" (lines 293-295); Left to builder, recurring cancel UX (line 327).
- **Rationale:**
  - The only recurring example is gold at 09:50 (lines 43, 214-217).
  - Skipping one occurrence is plausible (a holiday). *Editing* one occurrence's fields is not in any motivating example.
  - Supporting it needs three things:
    - occurrence-level override keys plus occurrence expansion in the merge engine;
    - patching of individual Google event instances (the most fragile part of the Calendar API);
    - matching UI.
  - Cancelling a single occurrence maps to EXDATE or instance cancellation, which is much cheaper.
- **Recommendation:** For v1, support `<id>@<date>` for cancel only. Series-level overrides stay. Per-occurrence edits can be added later without changing the key format, so this creates no dead end.

### M5. The desktop notifier subsystem is redundant now that the mirror exists
- **Severity:** Major. This questions a decision the owner made, so it may be kept deliberately.
- **Affected scope:** Goal 4 (lines 30-32); Desktop app, tray-resident and notifications (lines 262-263, 267-271); Open risk 1 (line 332); Approaches table (lines 97-104).
- **Rationale:**
  - The revision added a mirror that rings on the phone whether the laptop is on or off. It still kept the full laptop reminder stack:
    - tray residency and autostart;
    - reminder scheduling from the merged view;
    - "missed in the last 12 h" catch-up;
    - a setting to turn desktop notifications off to stop laptop and phone ringing twice.
  - The design itself expects users to want it off.
  - This stack is the main reason for open risk #1 (Wails v3 tray and notifications) and much of why approach A beats the simpler approach C.
  - The stated reason, "Google has no Linux desktop app" (line 269), is weak: Google Calendar on the web already notifies on the desktop.
- **Recommendation:** Defer desktop notifications and tray residency to after v1, or at least mark them optional and build them last. Then reconsider whether C, the "simplest" option, now fits better (line 101).

### N1. A tombstone is unnecessary when deleting the file works
- **Severity:** Nit
- **Affected scope:** lines 147, 179-181, 248.
- **Rationale:** "Job file with no request file means orphan, so remove it" is the mirror image of the existing "request with no job file means new" rule (lines 162-163). The app deletes its own file, so the ownership rule still holds. It can hide the job immediately just the same. That removes the `deleted:` field and a second code path.

### N2. The job file example doesn't match the fields the text relies on
- **Severity:** Nit
- **Affected scope:** job YAML (lines 165-172) compared with `assumptions:` (line 189) and the "request hash in the job file" (line 247).
- **Rationale:** The example is the interface between the routine and the app, which displays `assumptions`. It should list every field the app reads, or the routine prompt and app parser will drift apart.

### N3. No RRULE library is named
- **Severity:** Nit
- **Affected scope:** lines 214-217, 222-228, 267.
- **Rationale:**
  - The app has to expand `rrule` + `tz` itself for desktop notifications and views, and for occurrence keys in the merge engine.
  - The design should say to use an existing RFC 5545 library rather than leave room for hand-written expansion. DST correctness (line 217) is exactly where hand-written code fails.
  - This becomes much smaller if M4 and M5 are adopted.

### N4. The open risks are numbered out of order
- **Severity:** Nit
- **Affected scope:** lines 330-340.
- **Rationale:** They run 1, 2, 3, 5, 6, 4. Fix the order so the plan's references to risk numbers aren't ambiguous.

**Altitude check:** No significant drops into the weeds. The specifics that look like weeds are either real external constraints (the Google reminder-override limit and the 7-day refresh tokens in testing status, lines 84-89) or tunable parameters (2-minute debounce, cap of 4, 12-hour window). Implementation choices are sensibly delegated to the builder (lines 316-328). The MCP tool list is marked "roughly" (lines 309-311), which is the right level of detail.

---

## Inventive Catalyst Review (egm-inventive-catalyst, Mode: REVIEW)

**Contradiction check (step 0):** The document contains real false compromises, so the verdict is not "No false compromise detected". Several parts of the design already avoid false compromises, and the reviewer raised no findings against them:
- The mirror syncer is a stateless reconciler (L284-288). This is the Self-Service pattern, and a failed run is fixed by the next one.
- Each file has a single writer (L157-158). This removes merge contention instead of managing it.
- The app and the syncer use one merge package (L231-232, L279), so the laptop and phone views cannot drift apart.
- The Go core does not depend on Wails (L103-104), so the shell can be swapped cheaply.
- All writes go through one process and one working copy (L308-309), which acts as an Intermediary.
- The plan run caps (L75) and the Google rules on reminder overrides and OAuth (L84-89) are hard limits of the platforms. The reviewer treated them as fixed constraints, not as contradictions to resolve.

### Finding 1: Every failure is visible only on the laptop
1. **Severity:** Major
2. **Affected scope:** Google Calendar mirror, "Failure visibility" (L301-302); Anti-goals (L66); Goals 4 and 7 (L30-32, L36-37); routine error reporting (L189-190, L252-253, L273-274)
3. **False compromise:** The phone channel exists so reminders arrive "even when the laptop is off" (L31-32). But every failure signal goes only to the laptop:
   - Mirror failures are shown as a warning in the app (L301-302).
   - Job errors and assumptions are shown in the app's jobs panel (L190, L274).
   - If the routine stops pushing entirely (cap used up, preview service failing, branch restriction, environment network change), nothing is recorded anywhere. No commit means no `last_error` and no workflow run.
   - If the Google refresh token is revoked, the syncer fails. The only place this shows up is the app.

   So the design accepts, without saying so, that the user can only find out reminders are broken by being at the laptop. That is the one situation where the phone channel is least needed. It works directly against "Reminders that silently fail to fire" (L66). The syncer also runs only on push (L280-281), so a dead routine combined with an idle app means no code runs at all that could notice.
4. **Proposed resolution:** Preliminary Action plus Blessing in Disguise, using a dead-man's switch kept inside the mirror itself.
   - Add a daily `schedule:` cron trigger to the syncer workflow, alongside the existing on-push trigger.
   - On each successful run, the syncer keeps one sentinel event in the mirror calendar, for example "Super Duper: reminders may be stale — open the app". It sits N hours in the future (for example 36 h) with a popup reminder. The syncer moves it forward only when its own Google write succeeded and the freshest job `last_run` is within its cadence plus some slack.
   - If the token is revoked, the Action is broken, or the routine has stopped, the sentinel is never moved forward. The phone then rings with it, because the alarm was set up in advance and only fires when the system fails. This uses the very channel whose health is in question, so it works with the laptop off.
   - Optionally, the syncer can add one synthetic "job X failing since <date>" event for each job whose `last_error` has persisted for more than one cadence. That brings routine-side errors to the phone too.
5. **Secondary liabilities:**
   - A synthetic event appears in the user's calendar.
   - The horizon and slack need tuning, or there will be false alarms (for example a one-day routine delay).
   - "Switching off" (L303-304) must also delete the sentinel, or it will ring once after the workflow is disabled.
   - The cron trigger adds a small amount of Actions minutes (about 30 short runs a month, well inside L90).
   - The sentinel cannot report a failure to write to Google at the moment of that failure. It only reports it later, by staying put.

### Finding 2: Stable IDs and history rest on LLM output
1. **Severity:** Major
2. **Affected scope:** Event schema, "IDs are stable across refreshes" (L211-213); Merge (L222-230); history retention (L192); routine step 3 (L252-253); mirror reconciliation (L284-288)
3. **False compromise:** The design's most important invariants all rest on the routine (an LLM) writing correct structured output every day:
   - Stable IDs are what make cancel and overrides stick (L211-213). These guard anti-goals L62 and L63.
   - Past events must be kept while the routine rewrites `events/<job-id>.json` (L192).
   - The file must follow the schema.

   The only thing enforcing this is prompt discipline. The document presents "IDs are stable" as a fact of the design, but it is really a behaviour hoped for from a non-deterministic writer. The failure modes are silent:
   - If the ID format drifts (`cf-2087` becomes `codeforces-2087`), cancelled events come back and overrides detach.
   - If a dropped history entry or a truncated or empty array is committed, the stateless syncer faithfully deletes those events from the phone (L286-288).
   - A malformed file may break the shared merge for the app and the syncer at once (L231-232).

   The design trades determinism of identity for flexibility of research, as if the two had to go together. They do not.
4. **Proposed resolution:** Extraction, plus Beforehand Cushioning.
   - Extraction: separate "research" from "identity and persistence". The routine produces candidate items, each with a `source_key` (contest ID, AniList media ID + episode, or a slug for fuzzy jobs). A small deterministic tool is checked into the data repo, built from the same Go merge package, and listed as a required step in ROUTINE.md. It:
     - derives the final ID from `(job_id, source_key)`;
     - merges the candidates into the existing file, keeping every event whose start is in the past;
     - validates the schema;
     - refuses to write if the change is suspicious, for example more than X% of the job's future IDs disappearing while new ones appear. In that case it records `last_error` instead.
   - Beforehand Cushioning (circuit breaker in the syncer):
     - If a run would delete more than N mirror events or more than X% of them, the syncer aborts and fails loudly, which Finding 1 then delivers to the phone. An explicit manual "run" (L281-282) can override this for a real bulk delete such as removing a job.
     - The merge engine isolates parse failures per file. A corrupt `events/<job>.json` is quarantined and keeps its last-known-good mirror events. It does not make those events vanish from the desired state.
5. **Secondary liabilities:**
   - There is a second artefact (the normalizer) to version alongside ROUTINE.md.
   - The routine's cloud environment needs a prebuilt binary or a Go toolchain (a new item for "Open risks").
   - The diff thresholds can block a legitimate large change until someone overrides them by hand.
   - Holding last-known-good on parse failure means events can be stale until the file is fixed.
   - A `source_key` slug for fuzzy jobs such as GTA 6 is still LLM-chosen. This narrows the risk without removing it.

### Finding 3: The reason for deferring deterministic fetch rules is out of date
1. **Severity:** Nit (advisory; the owner made this decision explicitly)
2. **Affected scope:** Non-goals, deterministic fetch rules deferred (L56-58); Success criteria (L40-41); Anti-goal on run budget (L64-65); routine step 2 (L249-251)
3. **False compromise:** Freshness and robustness are traded against Claude run budget. Two of the four motivating jobs call fixed, keyless, structured APIs (Codeforces `contest.list`, AniList GraphQL; L250-251). Even so, they consume an LLM run, are capped at daily freshness (L56), and depend entirely on a research-preview service (L74). Deterministic rules were deferred on the grounds that they would be "run locally by the Go app" (L57-58). That rationale is out of date: the same-day revision added a deterministic, always-on, laptop-independent Go executor, namely the syncer's GitHub Action (L36-37, L110). So the real trade-off is no longer "laptop-bound rules vs. cloud routine".
4. **Proposed resolution:** Extraction plus Preliminary Action.
   - When interpreting a request, Claude may optionally emit a declarative fetch spec into `jobs/<job-id>.md`: endpoint, query, field mapping, `source_key` path.
   - A cron-scheduled Action step runs these specs with no LLM. It can run hourly or more often at no cost to the Claude budget.
   - Its output goes to a separate path such as `fetched/<job-id>.json`, so the single-writer rule (L157) still holds, and the merge engine unions it in.
   - The routine handles only the fuzzy jobs and the authoring or repair of specs. Deterministic jobs would then keep working through routine outages or cap exhaustion.
5. **Secondary liabilities:**
   - It adds a third writer and a third directory. The ownership table and merge rule both have to be extended.
   - A Claude-authored spec can be wrong or go stale when an API changes. Failures need to flow into `last_error` and Finding 1's alerting.
   - Commits pushed with `GITHUB_TOKEN` do not trigger other workflows. The fetch and the sync must therefore run in the same workflow run, or the push will not reach the mirror. On the plus side, this also prevents push loops.
   - It uses more Actions minutes. Hourly runs of about 1 minute each come to roughly 720 minutes a month, which is still under the 2,000 limit in L90 but no longer "a few hundred".
   - The spec interpreter is a small DSL to maintain.

### Finding 4: Disjoint files don't stop push rejections
1. **Severity:** Nit
2. **Affected scope:** Ownership rule (L157-158); routine step 4 (L254)
3. **False compromise:** The text concludes that because the two writers touch disjoint files, they "never conflict". But only the app is told to pull and rebase before pushing. A routine run lasts minutes. During that time the app may push (manual edits, cancels, new requests; L238-239). The routine's single "commit once and push" then gets a non-fast-forward rejection. Disjoint files remove content conflicts but not ref conflicts. The cost is a whole run (the scarce budget unit, L64-65) that is lost or left unpushed, with no record of it.
4. **Proposed resolution:** Self-Service, as a bounded reconcile loop. ROUTINE.md step 4 becomes "pull --rebase, push, retry up to K times on rejection". Because the files are disjoint, the rebase is guaranteed to be trivial, so this is safe to automate. If the routine is limited to `claude/` branches (L78-80, L333), the same applies to whatever process merges or reads that branch.
5. **Secondary liabilities:**
   - The retry adds a little to the prompt and script.
   - There is a theoretical retry storm if the app pushes continuously. A bound on K handles this.
   - A final rejection should still write a recoverable error marker, which ties into Finding 1.

**Inventive Catalyst summary:** There are 4 advisory findings (2 Major, 2 Nit). The main contradiction is that the phone-reminder channel was added so the system works without the laptop, but failure detection and the guarantees on data identity still depend on the laptop and on LLM discipline. Findings 1 and 2 close that gap with patterns that add little operational overhead and reuse the Action and merge package that already exist.
