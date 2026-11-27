# Stage 6: Comprehension Test

- **Target:** `docs/superpowers/specs/2026-11-26-ai-calendar-design.md`
  - FeatureRange: lines 1-340
  - DetailedRange: N/A, because the doc has no implementation plan section
- **Reviewer:** `egm-comprehension`, dispatched directly with no document standard and no Goldfish context. It read only the doc.
- **Failed reviewers:** none

## What this proposes

This proposes a single-user desktop calendar for Linux, with a Go backend, a Wails v3 shell and a Svelte 5 UI. Most of its events come from plain-language requests ("jobs"), and a Claude routine running in Anthropic's cloud researches each request and turns it into events. All data lives in a private GitHub "data repo". The app writes the requests, the hand-made events, the per-field overrides and the cancellations. The routine writes the job interpretations and the generated events. Each file has exactly one writer, so the two never conflict. One shared Go merge package produces the view the user sees: generated events plus manual events, minus cancellations, with overrides applied field by field. The desktop app and a GitHub Action both use it. On every push, the Action mirrors that view one way into a dedicated Google Calendar so reminders reach the phone. The app also runs a local MCP server so Claude Code and Claude Desktop can read and change the calendar. The routine runs once a day on a schedule, plus debounced, capped API triggers from the app when requests are new or edited.

## How the existing system works, per this document

Nothing exists yet. The owner has no calendar setup they rely on, and this is a greenfield build that Claude will write. The document describes outside systems the design depends on. Claude routines are a research-preview product: they run in Anthropic's cloud and cannot reach the laptop. They have a daily run cap that depends on the plan (Pro 5 / Max 15 / Team 25), they take cron and HTTP/bearer-token triggers, they may only be allowed to push to `claude/`-prefixed branches, and their outbound network may be restricted. In the Google Calendar API, reminder overrides only apply to the user who is signed in, so the mirror must use the owner's OAuth refresh token. The Cloud project must be in production status, or refresh tokens expire after 7 days. An earlier version of the design used ntfy for phone pushes and was dropped.

## Findings

**Summary:** 6 Major, 12 Nit. Findings 1, 2, 3, 5 and 6 repeat Stage 5 findings that this reviewer reached on its own (see the cross-reference column). Finding 4, the merge formula ignoring tombstones, is new.

| # | Severity | Topic | Also in Stage 5 |
| :--- | :--- | :--- | :--- |
| 1 | Major | No rule for stable IDs when the source has none | Zoom Out M3, Catalyst F2 |
| 2 | Major | Branch model undefined (main vs data vs `claude/`) | Zoom Out M1 |
| 3 | Major | Routine never pulls/rebases before pushing | Zoom Out M2, Catalyst F4 |
| 4 | Major | Merge formula ignores tombstoned requests | — |
| 5 | Major | Routine rewrite vs merge of `events/<job-id>.json` | Zoom Out M3, Catalyst F2 |
| 6 | Major | Job/request file formats incomplete | Zoom Out N2 |
| 7-18 | Nit | See below | 13 ≈ Zoom Out N4 |

1. **Severity: Major**
   **Affected Scope:** Event schema, lines 211-213; Anti-goals line 62; GTA 6 and Gold examples, lines 42-43
   **Description:** Stable IDs are what make cancel and overrides stick. The only rule given for them is "derived from the source's own ID where one exists". The document never says how an ID is formed when no source ID exists. That covers web-search jobs (the "Buy GTA 6" event) and synthesized reminders (the gold 09:50 event). An LLM routine that re-derives IDs on each run could produce a different ID. A cancelled or edited event would then come back, which is the document's first anti-goal. A reader cannot tell what keeps these IDs stable. One possibility is that the routine reuses IDs already in `events/<job-id>.json`.

2. **Severity: Major**
   **Affected Scope:** Lines 78-80, 281, 333, 335-336 (branch model)
   **Description:** Three terms are used for the branch and never tied together: "data branch" (lines 79, 281), "main branch" (line 333) and the routine's `claude/` branch. The fallback ("have the app read the routine's branch") is not followed through. If the app pushes to main and the routine pushes to `claude/...`, the document does not say:
   - which branch the routine reads requests and `cancelled.json` from,
   - whether the app merges the routine's branch into main or reads both,
   - which branch's contents the mirror syncer merges. Line 336 only says the workflow triggers on that branch. A syncer that sees only one branch would mirror a partial view.

   The ownership rule (line 157) assumes a single shared branch, and the fallback breaks that assumption without saying so.

3. **Severity: Major**
   **Affected Scope:** Claude routine responsibilities, lines 246-255; Ownership rule, lines 157-158
   **Description:** Only the app is said to "pull (rebase) before pushing". The routine pulls at the start of its run (step 1) and later does "Commit once and push" (step 4). If the app pushes in between, the routine's push is rejected. The document never says the routine must pull and rebase before pushing, or what it does when the push is rejected. The anti-goal at line 67 ("App and routine clobbering each other's data in git") depends on this, and it is missing from the routine's listed responsibilities.

4. **Severity: Major**
   **Affected Scope:** Merge formula, line 222; job deletion, lines 179-181
   **Description:** The formula `view = (events/* ∪ manual.json) − cancelled, then apply overrides` says nothing about tombstoned requests. The text says the app hides a deleted job's events immediately, but the routine only removes `events/<job-id>.json` on its next run. The syncer uses the same merge code (line 231) "so the phone and the laptop always show the same events". So either the merge also drops events whose request is tombstoned, or the phone keeps showing them until the next routine run. A reader cannot tell which, and the formula as written is incomplete.

5. **Severity: Major**
   **Affected Scope:** Line 192 ("Past events produced by Claude are kept"); routine step 3, line 252
   **Description:** Step 3 has the routine write `events/<job-id>.json`. It is not stated whether this rewrites the whole file or merges with what is already there. Sources such as Codeforces "contests in the next 7 days" only return upcoming items. Keeping history therefore requires the routine to carry past events forward, and that requirement is missing from the numbered prompt responsibilities that `ROUTINE.md` is built from. It is also unclear whether a re-interpreted (edited) request keeps or replaces the job's past events.

6. **Severity: Major**
   **Affected Scope:** Job file schema, lines 165-172, against lines 189 and 247-248
   **Description:** The example job file omits two fields that the text relies on:
   - `assumptions:` (line 189), which the app displays,
   - a "request hash" (line 247), which is how edited requests are detected.

   The format of the request file is also never shown. Line 147 describes it only as "raw request (+ deleted: true tombstone)", and it is unclear whether the tombstone is YAML front matter or something else. The app and the routine both have to parse these files, so the exact fields matter.

7. **Severity: Nit**
   **Affected Scope:** Line 147; `<job-id>`
   **Description:** The app creates `requests/<job-id>.md`, so the app must choose the job ID. The examples (`gta6-release`, `codeforces-weekly`) look like meaningful slugs that would need someone to interpret the request first. The document does not say how the app generates the job ID.

8. **Severity: Nit**
   **Affected Scope:** Event schema, lines 196-208 against lines 215-217
   **Description:** The `tz` field that recurring events must carry is missing from the example schema.

9. **Severity: Nit**
   **Affected Scope:** Architecture diagram, line 133, against line 229
   **Description:** The diagram says the routine "reads ... overrides", but line 229 says the routine never needs to know about overrides. Line 230 also says the routine "must not produce work for cancelled IDs", and "produce work" is vague. It probably means not writing those events into `events/`, but the merge already removes cancelled events.

10. **Severity: Nit**
    **Affected Scope:** Lines 218, 224-228 (manual events and overrides)
    **Description:** The app owns `manual.json`, so editing a manual event could either rewrite `manual.json` or add an entry to `overrides.json`. The document does not say which. It also does not say:
    - which fields can be overridden,
    - how an override is removed to go back to Claude's value,
    - what happens to overrides or cancellations whose event no longer exists.

11. **Severity: Nit**
    **Affected Scope:** Line 39 against lines 40-46
    **Description:** "The five motivating examples" are followed by four examples plus a cross-cutting phone-mirroring requirement, and the Intent section lists four examples. It is also not said whether the Gold reminder is a job (and with what cadence) or a manual recurring event.

12. **Severity: Nit**
    **Affected Scope:** Lines 40 and 199
    **Description:** The Codeforces job is described as a daily refresh, but the example event's `job_id` is `codeforces-weekly`, which is confusing.

13. **Severity: Nit**
    **Affected Scope:** Lines 330-340 (Open risks)
    **Description:** The items are numbered 1, 2, 3, 5, 6, 4. Item 4 ("API trigger endpoint + token flow from the official docs (third-party write-ups only so far)") is a sentence fragment. It seems to mean the trigger API is only known from unofficial sources and needs checking against the official docs. No link is given for Claude routines or their API trigger anywhere in the document (lines 74-77).

14. **Severity: Nit**
    **Affected Scope:** Lines 92, 121, 4-5
    **Description:** Three references assume context a new reader doesn't have:
    - "owner's existing tooling uses it" (line 92) appears to contradict "no existing calendar setup" (line 16), and the tooling is never named.
    - "owner's 'one routine, add steps' idea" (line 121) points to a conversation the reader never saw.
    - "ntfy" (line 4) is introduced before it is explained, and it is only explained briefly at line 114.

15. **Severity: Nit**
    **Affected Scope:** "builder" (lines 72, 79, 83, 227, 263, 312, section at line 316)
    **Description:** "Builder" is never defined. It probably means Claude as the implementer (line 20: "Claude writes the code"), but this is not stated.

16. **Severity: Nit**
    **Affected Scope:** Line 291 (Mapping)
    **Description:** "title, start/end, all-day, url and notes go into the description" can be read as all five fields going into the Google event description. Presumably only url and notes go into the description, and the others map to native fields.

17. **Severity: Nit**
    **Affected Scope:** Lines 168, 253
    **Description:** The document does not say when a job moves to `status: failed` rather than just recording `last_error`. It is unclear whether it happens after one failure, after N failures, or whether failed jobs are retried on later runs.

18. **Severity: Nit**
    **Affected Scope:** Lines 240-242, 185, 311
    **Description:** It is implied but not stated that "run now" (line 185) and the MCP `run_jobs_now` tool count against the app's daily trigger cap. The default cap of 4 plus 1 scheduled run equals the Pro plan's cap of 5, but the plan is never named. The document also does not say whether the plan cap is shared with any other routines the owner runs.
