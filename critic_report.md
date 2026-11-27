# Stage 7: Critic Review (round 1)

- **Target:** `docs/superpowers/specs/2026-11-26-ai-calendar-design.md`, FeatureRange lines 1-340 (whole file).
- **Goldfish context:** none.
- **Reviewers:** three, each run in a fresh, isolated context.
  - `egm-design` (`design_critic.md`), standard `feature-spec-standard`
  - `egm-structural` (`structural.md`), standard `feature-spec-standard`
  - `egm-style` (`style.md`), no standard
- **Failed reviewers:** none.

**Verdicts by reviewer:**

| Reviewer | Verdict | Blockers | Majors | Nits |
| :--- | :--- | :--- | :--- | :--- |
| Design | NOT READY | 2 | 10 | 6 |
| Structural | Does not pass | 1 | 5 | 8 |
| Style | (none given) | 0 | 11 | 15 |

**Round status:** not clean, because there are open Blockers and Majors.

## Consolidated findings (deduplicated)

Finding IDs use the form `<reviewer>-<round>-<n>`, with `D` for Design, `S` for Structural and `St` for Style. "Earlier stages" points to the same issue raised in Stage 5 (`zoom_out_report.md`) or Stage 6 (`comprehension_report.md`).

### 🔴 Blockers

| ID | Finding | Raised by | Earlier stages |
| :--- | :--- | :--- | :--- |
| C1 | **There is no Risks & Mitigations section and no security analysis.** The open-risks list (L330-340) only holds feasibility checks with no mitigations. Four concrete security gaps go unaddressed:<br>• The routine has full network access (L257) and reads untrusted web content (L251). Through prompt injection it could push changes to `.github/workflows/` or `ROUTINE.md` (L153, L244). That workflow runs with the owner's Google refresh token (L298).<br>• The OAuth scope of that token is not stated. A plain `calendar` scope can write to every calendar the owner has, which breaks the anti-goal at L68.<br>• The local MCP server is unauthenticated (L308).<br>• The GitHub Actions minutes estimate is not justified. | D-1-B1, S-1-1 (Blocker); D-1-M9, St-1-N3 | — |
| C2 | **IDs for events with no source ID are unspecified.** This covers web-search jobs such as GTA 6 and synthesized reminders such as gold. A routine that re-derives the ID differently on a later run brings cancelled events back and orphans overrides (anti-goals L62-63). Also:<br>• "Treated as new" (L185) doesn't say whether the job's ID and event IDs survive an edit.<br>• Keeping past events (L192) relies on the LLM carrying them forward. | D-1-B2 (Blocker), St-1-M9 (Major) | Zoom Out M3, Catalyst F2, Comprehension 1 & 5 |

### 🟡 Majors

| ID | Finding | Raised by | Earlier stages |
| :--- | :--- | :--- | :--- |
| C3 | **The routine's push can lose a race with an app push**, and the doc gives no rebase/retry rule for the routine (L157-158, L246, L254). The claim "never conflict" is broader than the mechanism behind it. The trigger should also fire after the app's push, not after its commit (L238). | D-1-M1, St-1-M5, D-1-N2 | Zoom Out M2, Catalyst F4, Comprehension 3 |
| C4 | **The `claude/` branch fallback is not designed.** The doc mentions it but doesn't say how the routine, app and syncer would read across two refs. "Data branch" and "main branch" are also used for the same branch (L78-80, L280, L333, L335-336). | D-1-M2, S-1-9 | Zoom Out M1, Comprehension 2 |
| C5 | **A routine run that fails entirely leaves no trace**: no commit, no `last_error`, no warning. This covers a hit cap, an outage or a rejected push. The post-trigger poll (L265-266) has no timeout. Failures in general show up only on the laptop. | D-1-M3 | Catalyst F1 |
| C6 | **The "due" rule uses exact timestamps** (L169-170, L249). A cron run that starts a little early, or a long run, skips a daily job for a whole day. API-triggered runs also move `last_run`. | D-1-M4 | — |
| C7 | **No policy for malformed routine output.** The doc doesn't cover a bad JSON file, an invalid rrule or tz, or more than 5 reminders on an event. If the merge skips a bad file, the stateless syncer deletes that job's events from the phone (L284-288). If it aborts, all mirroring stops. | D-1-M5 | Catalyst F2 (circuit breaker) |
| C8 | **Field-by-field overrides can produce invalid events.** For example, an overridden `start` combined with a Claude-updated `end` can leave end before start, and `all_day` can mix with timed fields (L222-228). | D-1-M6 | — |
| C9 | **The merge formula ignores tombstoned jobs** (L222 vs L179-181). The phone keeps ringing for a deleted job until the next routine run, which contradicts "the phone and the laptop always show the same events" (L231-232). | D-1-M7, St-1-M6 | Comprehension 4 |
| C10 | **How the syncer is built and deployed is unspecified.** It needs the merge package from the code repo, which is private. The doc doesn't say whether that means a PAT or a release binary, and it gives no versioning rule between the app and the syncer (L279-280). | D-1-M8 | — |
| C11 | **No alternatives were considered for storage and sync** (git repo, single-writer files, override/cancel lists). This model also stops working once a future remote MCP server or mobile app becomes a second writer (L50). The deterministic-fetch alternative sits under Non-goals instead of under Approaches (L57-58). | D-1-M10, S-1-5 | Catalyst F3 |
| C12 | **File schemas are incomplete or scattered.** Missing pieces:<br>• `assumptions:` and the request hash are absent from the job example.<br>• The request file format, including where the tombstone goes, is never shown.<br>• `tz` is missing from the event example.<br>• The `overrides.json` and `cancelled.json` sketches are not valid JSON.<br>• The `<id>@<date>` key is not shown.<br>• Who picks `<job-id>` is not stated.<br>• The date format for all-day events is not stated. | S-1-4, St-1-M7, D-1-N1, D-1-N6 | Zoom Out N2, Comprehension 6, 7, 8 |
| C13 | **`ROUTINE.md` is missing from the repo layout**, and `.github/workflows/` has no writer. The "exactly one writer" rule does not cover setup-time files (L146-158, L244). | S-1-3, D-1-N6 | — |
| C14 | **External constraints have no source links**, and some are stated as fact while open risk 4 calls them unverified. Affected: the routine caps, the `claude/` branch rule, the hourly minimum, the Google override and token rules, and the Actions free tier (L74-93 vs L339-340). | S-1-6, St-1-M3 | Comprehension 13 |
| C15 | **The two network-access statements contradict each other**: an allowlist (L81-83) and "Network access: full" (L257-258). | St-1-M2 | — |
| C16 | **The success criteria can't be measured.** The doc says "five" examples but lists four. "Within a few minutes" (L45) has no number. The anime job has no time horizon (L39-46). | St-1-M1, S-1-7 | Comprehension 11 |
| C17 | **"Reliable phone reminders" (L17) overclaims.** Open risk 6 says it is still unknown whether API-set reminders ring on the phone at all. | St-1-M4 | — |
| C18 | **The field-mapping sentence (L291) can be read as putting the title and start/end into the description.** | St-1-M8, S-1-13 | Comprehension 16 |
| C19 | **"History remains" (L192) conflicts with deleting a job**, which removes past events too (L179-181). | St-1-M10 | — |
| C20 | **The trigger cap of 4 assumes the Pro plan without saying so.** The doc also doesn't say when the counter resets, whether it survives a restart, or whether "run now" and MCP `run_jobs_now` count toward it (L240-242). | St-1-M11, D-1-N2 | Comprehension 18 |
| C21 | **The open risks are numbered 1, 2, 3, 5, 6, 4** (L332-340). Rendered markdown renumbers the list, so a citation by number points at the wrong item. Risk 4 is a sentence fragment. | S-1-2 (Major), D-1-N5, St-1-N14 | Zoom Out N4, Comprehension 13 |

### 🟢 Nits

| ID | Finding | Raised by |
| :--- | :--- | :--- |
| C22 | `codeforces-weekly` job ID vs daily refresh (L40 vs L199) | S-1-8, D-1-N4, St-1-N8 |
| C23 | Date/Status metadata renders as one paragraph; "approved" status during review (L3-5) | S-1-10 |
| C24 | Approaches section layout inconsistent (caption, prose vs table, empty header cells, loose ntfy text) (L95-122) | S-1-11 |
| C25 | Fence language tags: `yaml` block is markdown with front matter and enum notation; untagged diagram/tree fences (L126, L146, L165) | S-1-12 |
| C26 | H2 names differ from standard (Intent / Approaches considered / Open risks) (L7, L95, L330) | S-1-14 |
| C27 | Unbounded retention and full-diff sync; no sync window or Google rate-limit backoff (L192, L284-286) | D-1-N3 |
| C28 | "Read-only-in-spirit" hedge (L18) | St-1-N1 |
| C29 | "Burning" slang; "~1 run/day" weakens a hard limit (L64-65) | St-1-N2 |
| C30 | Subjective words in approaches table ("most mature", "simplest", "misbehaves") (L99-104) | St-1-N4 |
| C31 | "(chosen)" / "Owner picked A" repeated (L72, L103) | St-1-N5 |
| C32 | "Within minutes" vague (L110) | St-1-N6 |
| C33 | Architecture diagram labels: omits `requests/`, lists overrides the routine doesn't need, shortens `cancelled.json` (L133-134) | St-1-N7 |
| C34 | Informal wording / person shifts ("stick", "our events", "where you edit") (L192, L213, L285-286, L297) | St-1-N10 |
| C35 | "For anyone who finds… annoying" subjective; conflicts with single-user scope (L270-271) | St-1-N11 |
| C36 | Redundant restatements (L301, L304, L227, L79-83) | St-1-N12 |
| C37 | Vague hedges: "Tools (roughly)", "a small Go program", "every few minutes" (L264, L279, L309) | St-1-N13 |
| C38 | "Treated as new" doesn't say what is reset (L184-185) — overlaps C2 | St-1-N15 |

---

## Raw reviewer reports

### Design Critic (egm-design): NOT READY, with 2 Blockers, 10 Majors and 6 Nits

**B1. No security analysis, and there is a concrete path to steal the Google refresh token.** Scope: L153-154, 157-158, 257-258, 298-300, 330-340. There is no Risks & Mitigations section.
- The routine has "Network access: full" (L257) and reads untrusted web content (L251), which leaves it open to prompt injection.
- The routine can push to the data repo. That repo holds the Actions workflow (L153) and the secrets, including the owner's Google OAuth refresh token (L298).
- "Neither app nor routine writes it" (L153-154) and the ownership rule (L157) are conventions only. Nothing enforces them.
- An injected routine could therefore modify or add a workflow and push it. The workflow then runs with the Google secrets and can exfiltrate them.
- The token's OAuth scope is not stated. With the usual `calendar` scope it can read and write all of the owner's calendars, which breaks the anti-goal at L68.

Recommendation:
- Deny the routine's credential the `workflows` permission, and add a ruleset that blocks pushes to `.github/**`.
- Keep the secrets in a protected Environment scoped to the one workflow.
- Use the narrowest scope that works. Check whether `calendar.app.created` is enough.
- Narrow the routine's network access, which also removes the contradiction between L258 and L81-83.
- Cover the MCP exposure (see M9).

**B2. Event-ID stability is unspecified for sources with no native ID, so cancelled and edited events can come back.** Scope: L62-63, 183-185, 192, 211-213, 229-230, 246-252.
- The doc gives an ID rule only "where one exists". For web-search jobs the LLM picks the ID on every run, so it can drift.
- L185 "treated as new" doesn't say whether IDs are kept.
- Keeping past events relies on the LLM carrying old entries forward.

Recommendation:
- Use `<job-id>:<source-id>` when the source has an ID. Otherwise use `<job-id>:<normalized-slug>`, and reuse any matching ID already in the file.
- Keep the job ID when an edited request is re-interpreted.
- Run a deterministic validator/merger before each commit.
- Add an ID-drift test.

**M1. A push race leaves the routine with no recovery** (L157-158, 246, 254). Only the app rebases. If the app pushes during a run, the routine's push is rejected and the run is lost. Require fetch, rebase and retry, and define what happens if the push still fails.

**M2. The `claude/` branch fallback is not designed** (L78-80, 333, 335-336). Spell out the data flow across the two refs now: how the routine reads main, how the app merges the branch, and which ref the syncer uses.

**M3. A whole failed routine run is silent** (L66, 252-253, 264-266, 301-302).
- Have the routine commit a heartbeat file every run.
- Warn when the last heartbeat is older than about 26 h.
- Put a timeout on the post-trigger poll.

**M4. The "due" rule drifts and skips runs** (L169-170, 237, 249). Comparing exact timestamps means a cron run that starts a little early skips a daily job for a day. Define "due" by calendar day in Cairo time, or add a tolerance. Also say whether API-triggered runs pick up due jobs.

**M5. Malformed routine output has no defined behavior, and the syncer may delete phone events** (L222, 231-232, 252, 284-288).
- Validate output in the routine and in the merge package.
- When a file fails, keep the last good version, show the error, and never delete mirror events because a parse failed.
- Clip reminders to 5 per event and to 4 weeks.

**M6. Field-by-field overrides can produce invalid events** (L222-228). Treat {start, end, all_day, rrule, tz} as one override unit, or store start plus duration.

**M7. After a job is deleted, the phone and laptop disagree for up to a day** (L179-181, 231-232). Move the tombstone filter into the shared merge formula.

**M8. Syncer build, deploy and version skew are undefined** (L36-37, 144, 153-154, 279-280, 90-91).
- Use a pinned release binary or container.
- Add a schema-version check between the app and the syncer.
- Justify the Actions-minutes estimate.

**M9. The local MCP server has no authentication** (L308-312). Any local process can call it, and so can a web page through DNS rebinding. An attacker could then reach `add_job` and `run_jobs_now`, which feeds into B1.
- Validate the Origin and Host headers.
- Require a bearer token kept in the keyring.
- Count `run_jobs_now` against the trigger cap.

**M10. No alternatives were weighed for storage, sync and merge** (L95-122, 144-158). The planned remote MCP server and mobile app would break the "exactly one writer" rule. Add an alternatives table, and say how the model extends to more than one writer.

Nits:
- **N1.** The job schema is missing `assumptions:` and the request hash.
- **N2.** Trigger-cap reset, persistence and handling of a rejected trigger are unspecified. Fire the trigger after the push, not the commit.
- **N3.** Retention is unbounded. Add a sync window and backoff for Google rate limits.
- **N4.** `codeforces-weekly` vs daily refresh.
- **N5.** The risk numbering is out of order.
- **N6.** Schema gaps: `ROUTINE.md` is not in the layout, the all-day date format is unstated, and the time zone of the occurrence key is unstated.

### Structural (egm-structural): does not pass, with 1 Blocker, 5 Majors and 8 Nits

**Structure map:** one H1, then nine H2 sections: Intent, Goals, Non-goals (v1), Anti-goals, Constraints, Approaches considered, Architecture, Left to the builder, Open risks to verify early. Architecture has eight H3 subsections. No heading level is skipped, and every fence is closed.

**How the sections map to the standard:**
- Problem Statement is covered by Intent.
- Goals and Non-Goals are present.
- Proposed Architecture is present.
- Alternatives is only partly covered.
- Risks & Mitigations is only partly covered.

1. **Blocker: the Risks section has no mitigations or security content** (L330-340, plus related text at L74-93, 101-104, 78-80, 153, 244-245, 257-258, 298-300, 308). Unaddressed:
   - the OAuth token's scope
   - the routine's full network access combined with push access to `ROUTINE.md` and the workflows
   - the unauthenticated MCP server
   - the routine's push being rejected
   - Actions minutes tied to how often the app pushes

   Add a Risks & Mitigations section.
2. **Major: risk numbering 1, 2, 3, 5, 6, 4** (L332-340). Rendered markdown renumbers the list, so references by number become ambiguous.
3. **Major: `ROUTINE.md` is missing from the layout and has no writer, and `.github/workflows/` has no writer** (L146-158 vs L244-245). Reword the rule to allow files written once at setup.
4. **Major: file formats are only partly specified and are scattered** (L147-152, 162-177, 179-190, 196-218, 226-228, 246-248). Missing pieces:
   - the job example lacks `assumptions` and the request hash
   - the request file format is never shown
   - the event example lacks `tz`
   - the `overrides` and `cancelled` sketches are not valid JSON and don't show the occurrence key
   - the doc doesn't say who generates `<job-id>`
5. **Major: no alternatives for the GitHub-repo store and sync model** (L95-122, 33, 144-158, 57-58). The deterministic-fetch alternative sits under Non-goals.
6. **Major: external constraints have no source links** (L74-93, 339-340).
7. **Nit:** "five motivating examples" vs four listed (L39-46 vs L10-12).
8. **Nit:** `codeforces-weekly` vs daily (L40 vs L199).
9. **Nit:** "data branch" vs "main branch" (L79, 280, 333).
10. **Nit:** the Date/Status lines render as one paragraph, and the status says "approved" (L3-5).
11. **Nit:** the Approaches section is formatted inconsistently (L95-122).
12. **Nit:** fence language tags are wrong or missing (L126, 146, 165).
13. **Nit:** the field-mapping sentence is ambiguous (L291). Use a table.
14. **Nit:** H2 names differ from the standard's section names (L7, 95, 330).

### Style (egm-style): no verdict label, with 0 Blockers, 11 Majors and 15 Nits

Majors:
- **M1.** The success criteria say "five" but list four. "Within a few minutes" has no number, and the anime job has no horizon (L39-46).
- **M2.** Network access is described both as an allowlist and as "full" (L81-83 vs 257-258).
- **M3.** The API-trigger facts are stated as verified, but open risk 4 calls them unverified (L74-77 vs 339-340).
- **M4.** "Reliable phone reminders" (L17) overclaims, given open risk 6.
- **M5.** "So the two never conflict" (L157-158) is broader than the mechanism, which does not prevent push races.
- **M6.** "The phone and the laptop always show the same events" (L231-232) overclaims. See L323, L296, the sync latency and L270.
- **M7.** The job example is missing `assumptions` and the request hash, and the request file format is never shown (L165-177 vs 189, 247-248).
- **M8.** The mapping sentence groups the fields wrongly (L291).
- **M9.** The stable-ID rule has no fallback for sources without an ID (L211-213).
- **M10.** "History remains" conflicts with deleting a job (L192 vs 179-181).
- **M11.** The default trigger cap assumes an unstated plan (L240-242).

Nits:
- **N1.** "read-only-in-spirit" (L18).
- **N2.** "Burning" and "~1 run/day" (L64-65).
- **N3.** The Actions-minutes estimate has no basis (L90-91).
- **N4.** Subjective wording in the approaches table (L99-104).
- **N5.** "(chosen)" and "Owner picked A" repeat each other (L72, L103).
- **N6.** "Within minutes" (L110).
- **N7.** The diagram labels don't match the files (L133-134).
- **N8.** `codeforces-weekly` (L199 vs L40).
- **N9.** `tz` is missing from the event example (L196-208 vs L216).
- **N10.** Informal wording and shifts of person (L192, 213, 285-286, 297).
- **N11.** "For anyone who finds…" (L270-271).
- **N12.** Redundant restatements (L301, 304, 227, 79-83).
- **N13.** Vague hedges (L264, 279, 309).
- **N14.** Risk numbering, the risk 4 sentence fragment, and risk 1 doesn't name the desktop environment (L332-340).
- **N15.** "Treated as new" is unclear (L184-185).
