# Super Duper Calendar — Design

- **Date:** 2026-11-26
- **Status:** approved 2026-11-27. Revised the same day to replace ntfy (a
  push-notification service) with a one-way Google Calendar mirror, and again after
  a Goldfish review (see `goldfish_review_report.md`).

## Intent

A personal desktop calendar where most events are produced by Claude, not typed
in. The owner's reminder needs are ad hoc ("upcoming Codeforces contests",
"new episodes of these anime", "tell me when GTA 6 releases so I buy it",
"gold market check at 9:50 every day"). These are examples, not the scope: any
need the owner can state in plain language should work, on any topic. They want to
state a need once and have the calendar keep itself current, while still being
able to add, edit, and cancel events by hand.

The owner has no calendar setup they rely on today and wants their calendar data
to live outside Google Calendar. They do want Google Calendar's phone
notifications, which fire with the laptop off, so Google Calendar is used only as a
one-way mirror for notifications; it can be switched off without losing anything.
Single user, built for themselves. Claude writes the code; "the builder" below
means Claude as the implementer.

## Goals

1. Desktop app (Linux first) showing a calendar of events from all sources.
2. Natural-language requests become **jobs**; Claude researches and turns each job
   into events, and keeps refreshing recurring jobs.
3. Manual add / edit / cancel of events.
   - **Cancel is permanent**: a cancelled event never reappears after a refresh.
   - **Edits are remembered** and survive refreshes.
4. Reminders: phone reminders via a one-way mirror into a dedicated Google
   Calendar, so reminders arrive even when the laptop is off; plus native desktop
   notifications while the app runs.
5. Data synced through a private GitHub repo (the source of truth).
6. A local MCP server so Claude Code / Claude Desktop on the laptop can read and
   change the calendar directly.
7. A mirror syncer (GitHub Action in a separate private mirror repo) that keeps the Google Calendar
   mirror equal to the merged view after every push.

Success = requests of each kind below work end to end and reach the phone. The
owner's examples show one request of each kind; they are acceptance samples, not a
list of supported sources or topics:
- **A structured feed** (e.g. "upcoming Codeforces contests"): refreshed on a
  cadence; upcoming items appear with reminders.
- **A watch-list of a series** (e.g. "new episodes of these anime"): new items
  appear as they are announced.
- **A fuzzy one-shot watch** (e.g. "tell me when GTA 6 releases so I buy it"):
  watched until the fact is known, then one event appears.
- **A fixed recurring reminder** (e.g. "gold market check at 9:50 every day"): one
  recurring event in the owner's time zone, created from a request or by hand.
- **A request unlike any of the above** works with no change to code or
  `ROUTINE.md`.
- **Phone delivery:** each of the above, including events added or changed by hand
  in the app, rings on the owner's phone through the Google Calendar mirror within
  10 minutes of the change being pushed.

Cadence, look-ahead horizon and sources are not fixed per topic; the routine
decides them per job from the request (see "Jobs").

## Non-goals (v1)

- Mobile app, hosted server, remote MCP (planned later; design must not block it).
- Reading from Google Calendar, or two-way sync. The mirror is output only; edits
  made in Google Calendar are overwritten on the next sync.
- ntfy or any other push service (replaced by the Google Calendar mirror).
- Blacklisting / rule-based filtering (owner explicitly dropped it).
- Multiple users, sharing, invitations.
- Sub-daily refresh cadence for AI jobs.
- Deterministic fetch rules (see "Approaches considered").
- Editing a single occurrence of a recurring event. Cancelling a single occurrence
  is supported; the key format leaves room to add edits later.
- Surfacing desktop reminders missed while the app was closed (the phone covers
  that case).

## Anti-goals (failure even if it "works")

- Cancelled events coming back after a refresh.
- Manual edits silently overwritten by Claude.
- Spending more Claude routine runs than needed: steady state is one scheduled run
  per day, plus at most one per debounced batch of new or edited requests.
- Reminders that silently fail to fire.
- App and routine clobbering each other's data in git.
- The syncer touching any Google calendar other than the dedicated mirror calendar.

## Constraints

- **Backend in Go.** Desktop shell: Wails v3. UI: Svelte 5 (the owner knows it).
- **Claude routines** (research preview; the facts below come from third-party
  write-ups as of 2026-11 and are verified in risk R6): run in Anthropic's cloud,
  cannot reach the laptop. Daily run cap per plan (Pro 5 / Max 15 / Team 25).
  Triggers: cron schedule and an API trigger (HTTP POST + bearer token). Minimum
  schedule granularity is hourly. By default a routine may only push to
  `claude/`-prefixed branches (see "Data repo" for how v1 handles this).
- Routine cloud environments may restrict outbound network. This design needs
  **full outbound access**, because jobs can target arbitrary sites (web search for
  GTA 6). Prompt-injection risk is handled by limiting what the routine's
  credentials can change, not by limiting its network (see "Risks & mitigations").
- Google Calendar over CalDAV: the syncer logs in to Google's CalDAV endpoint
  (`https://www.google.com/calendar/dav/`) as the owner, with the Gmail address and
  an app password (needs 2-Step Verification). No Google Cloud project, OAuth
  client or refresh token. Reminders are `VALARM`s in each event and ring for the
  owner. The syncer keeps at most 5 reminders per event, each at most 4 weeks
  before start. An app password opens the whole Google account, not only the
  calendar (see "Risks & mitigations"). Changed 2026-11-28: the owner chose this
  over the Calendar API to avoid a Google Cloud project.
- GitHub Actions minutes on a private repo (free plan: 2,000/month). Estimate: about
  10 pushes a day plus one scheduled check, each run about 1 minute (it downloads a
  prebuilt binary; see "Google Calendar mirror"), so about 350 minutes a month.
- Timezone: Africa/Cairo by default; all stored times are RFC 3339 with offset.
- Recurrence expansion uses an existing RFC 5545 library (e.g.
  `github.com/teambition/rrule-go`), never hand-written code.

## Approaches considered

### Desktop shell

| | Shell | Trade-off |
|---|---|---|
| **A (chosen)** | Wails v3: single Go binary + webview UI | Small (~15 MB), one process, native tray. v3 only recently left alpha/beta; smaller ecosystem. |
| B | Electron + Go sidecar | Most mature tray/notifications; two runtimes, ~150 MB, localhost API + sidecar lifecycle to maintain. |
| C | Headless Go daemon + browser UI at localhost | Simplest; doesn't feel like a desktop app. Fallback if risk R1 fails — Go core ports over unchanged. |

The owner picked A. The Go core must stay independent of Wails (UI bindings are a
thin layer) so C remains a cheap fallback.

### Where the Google Calendar syncer runs

| | Where | Trade-off |
|---|---|---|
| **A (chosen)** | GitHub Action in a separate private mirror repo, started by every push to the data repo | Syncs any change (app or routine) within 10 minutes, laptop on or off; deterministic code, no Claude runs. Needs Google credentials as repo secrets, kept in the mirror repo (see Security). |
| B | Inside the desktop app | Routine-made events don't reach the phone while the laptop is off. |
| C | Inside the Claude routine | Manual events wait for the next run; spends Claude effort on mechanical work. |

ntfy (scheduled pushes by the routine) was the previous choice; dropped because it
left manual events off the phone until the next routine run and capped scheduling
at ~3 days.

### Claude routine topology

Considered: one routine per job (rejected: hits the daily cap), editing a single
routine's prompt per new request (rejected: routine prompts aren't editable by the
app; no history), and **one routine with a fixed prompt that reads job files from
the repo** (chosen).

### Data store and sync

A private git repo on GitHub is the store because the routine can only reach
GitHub; a hosted database or a laptop-only store would be unreachable from the
routine or need a server. Concurrency is handled by giving each file one writer
(below). A later remote MCP server must not become a second app-side writer of the
same files: it either replaces the laptop app as the app-side writer (the laptop
app then talks to it), or the ownership rule is revisited at that point.

Deterministic, Claude-authored fetch rules (for jobs backed by structured APIs such
as Codeforces and AniList) were considered and deferred: the single daily routine
run covers all jobs at no extra run cost, and daily freshness meets the success
criteria. If added later, the syncer's GitHub Action is the natural place to run
them, since it is already deterministic and runs with the laptop off.

## Architecture

```text
┌──────────── Laptop ────────────┐          ┌──────── Cloud ────────┐
│ Wails app (Go)                 │          │ Claude routine        │
│  ├ calendar UI (Svelte)        │  git     │  triggers:            │
│  ├ merge engine + validate     │◀───────▶ │   daily cron          │
│  ├ desktop notifier (tray)     │ GitHub   │   API (from app)      │
│  ├ git sync                    │ data repo│  reads requests/,     │
│  └ MCP server (127.0.0.1)      │ (main)   │  jobs/, cancelled.json│
│        ▲                       │    │     │  writes jobs/, events/│
│  Claude Code / Desktop         │    │     └───────────────────────┘
└────────────────────────────────┘    │ on every push to main + daily
                                      ▼
                         GitHub Action: mirror syncer (pinned Go binary)
                         validate → merged view → "Super Duper" Google calendar
                                      ▼
                            Google Calendar app → phone
```

### Data repo (private GitHub repo, separate from the code repo)

One branch, `main`. Setup must allow the routine to push to `main` (risk R2). If
that is impossible, v1 is blocked and the data-flow design is revisited; v1 does
not carry a half-built two-branch model.

```text
requests/<job-id>.md    app writes: the raw request
jobs/<job-id>.md        routine writes: interpretation + status
events/<job-id>.json    routine writes: events produced by that job
manual.json             app writes: hand-made events
overrides.json          app writes: per-event edits to Claude's events
cancelled.json          app writes: cancelled event IDs / occurrence keys
ROUTINE.md              setup (owner): the routine's instructions
schema_version          setup (owner): data format version, e.g. "1"
.github/workflows/      setup (owner): notify-mirror workflow (starts the mirror run)
```

**Ownership rule:** every file has exactly one writer: the app, the routine, or
setup (the owner, by hand, rarely). Because writers never touch the same file, git
never produces merge conflicts between them.

**Pushing rule (every writer):** fetch, rebase onto `origin/main`, push; on a
rejected push, repeat up to 3 times. A rebase can't conflict because files are
disjoint. A final failure is recorded (app: shown in the UI; routine: the run ends
without a commit, which the daily staleness check catches).

`schema_version` lets the app and the syncer refuse data in a format they don't
know instead of misreading it.

### Jobs: request (app) + state (routine)

The app creates a job by writing `requests/<job-id>.md`. The app makes `<job-id>`
from a slug of the request text plus a short random suffix (e.g. `gta6-release-k3f9`);
it never changes afterwards, even when the request text is edited.

```markdown
Tell me when GTA 6 releases so I buy it. Remind me at 9am on release day.
```

The routine writes `jobs/<job-id>.md`:

```markdown
---
id: gta6-release-k3f9
status: active            # active | done | failed
cadence: weekly           # daily | weekly | once
request_hash: 9c1e…       # sha256 of the request file it interpreted
last_run: 2026-11-27T06:00:00+02:00
last_error: null
assumptions:
  - "Only official Rockstar announcements count as a release date."
---
## Interpretation
Look for: a confirmed GTA 6 release date.
Sources: web search, trusting only official Rockstar announcements.
source-key: `buy-day` (one event only).
Horizon: until release day. Cadence: weekly.
Output: a timed event "Buy GTA 6" at 09:00-09:15 on release day, reminder at
start. Keep watching until release day (dates slip), then mark done.
```

- **The interpretation is the job's own rulebook.** Nothing in the code or in
  `ROUTINE.md` is specific to any topic, site or API. When the routine interprets a
  request it decides, and writes into `## Interpretation`:
  - what to look for;
  - which sources to use (official structured APIs where they exist, web search
    otherwise);
  - the `source-key` scheme for event IDs;
  - how far ahead to look;
  - the cadence and default reminders.

  Every later run follows the job's interpretation, so results and IDs stay
  consistent from run to run.

- **One comparison drives job lifecycle** (routine, every run):
  - request file with no job file, or `request_hash` differs → interpret (new or
    edited);
  - job file with no request file → delete the job's `jobs/` and `events/` files.
- **Deleting a job:** the app deletes `requests/<job-id>.md`. The merge drops events
  of jobs with no request file, so the job disappears from the app and the phone as
  soon as the delete is pushed; the routine cleans up its files on its next run.
  History is kept while a job exists; deleting a job deletes its past events too.
- **Editing a job:** the owner edits the request text in the app. The routine
  re-interprets it on the next run (or immediately via "run now", which costs one
  run). The job ID stays; event IDs survive where the routine still finds the same
  items, but an edit that changes the source may reset per-event edits for that
  job. This is accepted for v1.
- **Status:** `failed` means the request could not be interpreted at all. A job
  whose run fails keeps its status, records `last_error`, and is retried on its
  next due run.
- **No clarification round-trips (owner's decision):** the routine never pauses a
  job to ask a question. When a request is ambiguous it makes its best guess and
  records it in `assumptions`, which the app shows in the jobs panel. The owner
  corrects by editing the request.
- **Due rule** (Cairo calendar dates, so cron jitter can't skip a day): a job is
  due when it is new or edited, or `daily` and `last_run`'s date is before today,
  or `weekly` and `last_run`'s date is 6 or more days before today. `once` jobs run
  when new or edited only. Every run, whatever triggered it, handles new/edited
  requests and all due jobs.

### Event schema

```json
{
  "id": "codeforces-x7q2:2087",
  "job_id": "codeforces-x7q2",
  "title": "Codeforces Round 1012 (Div. 2)",
  "start": "2026-11-29T16:35:00+02:00",
  "end":   "2026-11-29T18:35:00+02:00",
  "all_day": false,
  "rrule": null,
  "tz": null,
  "reminders": [30],
  "url": "https://codeforces.com/contest/2087",
  "notes": ""
}
```

- **Event IDs** are `<job-id>:<source-key>`, which keeps them stable across
  refreshes, and that is what makes cancel and overrides stick:
  - `source-key` follows the scheme in the job's interpretation: the source's own
    stable ID where one exists (e.g. a contest ID, or a show ID plus episode number
    such as `21:1094`);
  - otherwise it is a short slug chosen once (e.g. `buy-day`), and the routine must
    reuse the ID already in `events/<job-id>.json` for the same real-world item.
- **The routine merges into `events/<job-id>.json`; it does not replace it.** It
  keeps every event whose start is in the past, updates or adds future events, and
  removes a future event only when the source no longer lists it.
- `reminders` = minutes before start. All-day events use `YYYY-MM-DD` for `start`
  and `end` (end exclusive).
- Recurring events set `rrule` (RFC 5545) and `tz`, and are expanded in that zone
  (Egypt has DST; a fixed offset would shift a 09:50 reminder by an hour in
  summer). Example, the gold check: `"rrule": "FREQ=DAILY"`, start 09:50,
  `"tz": "Africa/Cairo"`, `"reminders": [0]`.
- Manual events use the same schema with `job_id: "manual"` and app-generated IDs.

`overrides.json` and `cancelled.json`:

```json
{ "codeforces-x7q2:2087": { "reminders": [60] } }
```

```json
["anime-p0m1:21:1094", "gold-check-a8c4@2026-12-25"]
```

### Validation

`validate` is a command in the shared Go merge package. It reads the data repo
(and, when given one, the previous commit) and reports:

- **Errors** (data must not be used): a file that doesn't parse; a field that
  breaks the schema (bad time, unknown field type, invalid `rrule` or `tz`); an
  unknown `schema_version`; a past event that was present in the previous commit
  and is now missing while its job still exists.
- **Warnings** (shown, data still used): a future event ID named in
  `overrides.json` or `cancelled.json` that no longer exists (possible ID drift);
  reminders beyond Google's limits.

Who runs it:
- **Syncer (required):** before syncing. On any error it fails the run and writes
  nothing to Google, so the phone keeps the last good state.
- **App (required):** after every pull; errors and warnings are shown in the jobs
  panel, and on error the app keeps showing the last good data.
- **Routine (if its environment can run the binary; risk R7):** before committing.

### Merge (what the user sees)

```text
view = events of jobs that still have a request file
       ∪ manual.json
       − cancelled (whole events by ID, single occurrences by <id>@<date>)
       then apply overrides to Claude-produced events
```

- **Overrides** apply to Claude-produced events only. Fields present in an override
  win; other fields keep updating from Claude (contest rescheduled → start updates;
  the owner's reminder offset stays). The timing fields `start`, `end`, `all_day`,
  `rrule` and `tz` are overridden together as one unit, so an override can't leave
  an event ending before it starts. "Revert to Claude's value" deletes the
  override.
- **Manual events** are edited in place in `manual.json`; they never use overrides.
- **Cancel** targets an event ID (the whole event or series) or, for a recurring
  event, one occurrence as `<id>@<YYYY-MM-DD>` (the date in the event's `tz`).
- Overrides and cancels whose event no longer exists are inert and kept.
- The routine doesn't need to know about overrides or cancels for correctness; the
  merge applies them. It reads `cancelled.json` only to skip pointless research.
- The app and the mirror syncer compute the merged view with the same package and
  version (see "Google Calendar mirror"), so they compute the same events.

### Claude routine

One routine, fixed prompt, two triggers:
- **Schedule:** daily (early morning Cairo time).
- **API:** fired by the app after it successfully pushes one or more new or edited
  requests. The app debounces (2 min) so several requests in a row cost one run. No
  payload is needed; the routine discovers work from the repo.
- **Cap:** the app counts every trigger it fires, including "run now" and the MCP
  `run_jobs_now` tool, against a daily cap set to the plan cap minus 1 (Pro: 4),
  leaving one run for the schedule. The count is per Cairo day and persists across
  app restarts. Past the cap, new requests wait for the next scheduled run.

Prompt responsibilities (written as `ROUTINE.md` in the data repo and referenced by
the routine prompt, so they are versioned):
1. Clone or pull `main`. Compare `requests/` with `jobs/` (see "Jobs"): interpret
   new or edited requests, delete files of deleted jobs.
2. Run every due job by following its `## Interpretation`. Prefer official
   structured APIs over scraping; use web search where no API exists.
3. Merge results into `events/<job-id>.json` following the ID and merge rules in
   "Event schema"; update `last_run` / `last_error`. A failing job records its
   error and does not stop the others.
4. Run `validate` if available (risk R7) and fix any errors it reports.
5. Commit once and push using the pushing rule (fetch, rebase, retry up to 3
   times). The push triggers the mirror syncer; the routine does nothing about
   notifications.

Secrets in the routine environment: none beyond GitHub access. Network access: full.

### Desktop app

- **Tray-resident**; closing the window keeps it running so the MCP server,
  background sync and notifications keep working. Autostart on login (builder's
  call on mechanism).
- **Sync:** clone the data repo locally; pull every 5 minutes (tunable) and on
  window focus; run `validate` after each pull. After firing the API trigger, poll
  until the routine's commit lands and show progress ("Claude is working on 2
  requests…"); stop polling and show a warning after 30 minutes.
- **Notifications:** compute upcoming reminders from the merged view and fire
  native notifications while the app runs. No catch-up for reminders missed while
  the app was closed. A setting turns desktop notifications off for people who
  find laptop + phone double-ringing annoying. Built last (see the plan); the phone
  mirror is the primary reminder channel.
- **UI:** month / week / agenda views; event color by job; a request box
  ("remind me…") that creates a job; a jobs panel (status, last run, assumptions,
  errors, validation warnings, delete, "run now"); event detail with edit, cancel,
  and "revert to Claude's value".
- **Secrets** (GitHub token, routine trigger token, MCP bearer token) in the OS
  keyring.

### Google Calendar mirror (phone reminders)

A Go program (`syncer`) built from the code repo, sharing the merge package with
the app, run by a GitHub Actions workflow in a separate private mirror repo, which
checks out the data repo with a read-only deploy key:
- on every push to the data repo's `main` (a small data-repo workflow starts the
  mirror run with `workflow_dispatch`), plus a manual "run" button;
- once a day on a `schedule:` trigger, which also runs the staleness check below.

Workflow concurrency is limited to one run at a time; a newer push cancels a queued
older run.

- **Distribution:** the code repo publishes versioned `syncer` release binaries.
  The workflow downloads one, pinned by version and SHA-256 checksum. No syncer code
  lives in the data repo, so nothing that writes the data repo can change the code
  that holds the Google token. If the code repo is private, the workflow needs one
  read-only token for its releases (a repo secret). Upgrading means changing the
  pinned version, by hand.
- **One-way.** The syncer runs `validate` (stopping on errors), computes the merged
  view, lists every event in the dedicated mirror calendar, matches them to
  Super Duper events by iCalendar `UID` (derived from the event ID), then
  creates and deletes so the mirror equals the merged view. A changed event is
  deleted and created again: Google answers `409` to overwriting an event that
  was once deleted and recreated. It holds no
  state of its own, so a failed run is fixed by the next one.
- **Dedicated calendar only** ("Super Duper"), created once by hand in Google
  Calendar; its ID is a repo secret. The syncer refuses any calendar that isn't a
  secondary calendar named "Super Duper". Events in the owner's other calendars are never touched.
- **Mapping:**

  | Super Duper field | iCalendar `VEVENT` |
  |---|---|
  | `title` | `SUMMARY` |
  | `start`, `end`, `all_day` | `DTSTART` / `DTEND` (`VALUE=DATE` for all-day; `TZID` wall time when `tz` or `rrule` is set; UTC otherwise) |
  | `rrule`, `tz` | `RRULE`, in the event's zone (default Africa/Cairo) |
  | `reminders` | one `VALARM` each, clipped to 5 and to 4 weeks (with a warning) |
  | `url`, `notes` | `DESCRIPTION` |
  | `id` | `UID` (`sdc-<hash of id>@superduper`) and `X-SDC-ID`; `X-SDC-HASH` holds a hash of the content |
  | cancelled occurrence `<id>@<date>` | `EXDATE` |
  | cancelled event | deleted from the mirror |

- **Edits made in Google Calendar** are overwritten on the next sync (accepted; the
  app is the place to edit).
- **Secrets** (repo secrets of the mirror repo, never the data repo):
  `GOOGLE_EMAIL`, `GOOGLE_APP_PASSWORD`, `MIRROR_CALENDAR_ID`. The owner creates
  the app password at myaccount.google.com/apppasswords and loads it with
  `gh secret set`; no setup command.
- **Failure visibility:**
  - A failed run (validation error, Google error, revoked app password) is a failed
    workflow run. GitHub's own failed-run notifications (email / GitHub mobile app)
    reach the owner with the laptop off.
  - The daily scheduled run fails when any active job's `last_run` is older than
    its cadence plus 12 hours, which catches a routine that has stopped pushing.
  - The app also reads the latest workflow run status and shows a warning.
- **Switching off:** disable the workflow; optionally delete the mirror calendar.
  The data repo is unaffected.

### Local MCP server

Served by the running app on 127.0.0.1 (streamable HTTP), so all writes go through
one process and one git working copy. Every request must carry a bearer token
(generated at setup, kept in the keyring, given to Claude Code's MCP config), and
the server rejects requests whose `Host` or `Origin` header isn't localhost, which
blocks web pages using DNS rebinding.

v1 tools: `list_events(range)`, `add_event`, `edit_event`, `cancel_event`,
`list_jobs`, `add_job(request)`, `run_jobs_now` (counts toward the trigger cap).
Use the official Go MCP SDK. Claude Code connects directly; how Claude Desktop
connects to a local HTTP server is left to the builder.

Later, mobile = host the same MCP server remotely against the same data repo (see
"Data store and sync" for the writer rule).

## Left to the builder

- Git library vs shelling out to `git`.
- Whether the syncer expands far-future recurrences or relies on Google recurrence
  (Google recurrence preferred).
- (Decided in Plan 1: an item that needs a reminder at a time of day is written as
  a timed event at that time, because all-day reminders in Google count back from
  midnight.)
- Calendar UI component choice and visual design.
- Exact routine prompt wording; daily run time.
- Autostart mechanism; packaging.
- Recurring-event cancel UX.
- Test strategy (merge engine, `validate` and ID stability deserve the most
  coverage).

## Risks & mitigations

### Security

- **Prompt injection in the routine.** The routine reads untrusted web pages, has
  full network access, and can push to the data repo. Mitigations:
  - no syncer code in the data repo (pinned binary);
  - the Google secrets live in a separate private mirror repo that the routine's
    tasks are never given (R3). The routine can change the data repo's `.github/`
    (GitHub push rules that block paths exist only for organization repos), so
    the data repo holds only a token that can start mirror runs;
  - `ROUTINE.md` changes are visible in git history, and the app shows a warning
    when a commit not made by the owner changes `ROUTINE.md` or `schema_version`.

  Accepted risk: an injected routine can still write bad events into its own
  files; `validate` limits the damage and git history allows reverting.
- **Google app password.** It opens the whole Google account (Gmail included),
  so it lives only in the mirror repo, which the routine can't reach (R3). The
  dedicated-calendar-only rule is enforced in code, and the syncer only ever
  calls the mirror calendar's CalDAV path. Revoke it at
  myaccount.google.com/apppasswords if it leaks. Accepted risk: Google could stop
  accepting app passwords for CalDAV; the fallback is the Calendar API with OAuth.
- **Local MCP server.** Bearer token and `Host`/`Origin` checks (see "Local MCP
  server"). `run_jobs_now` counts toward the trigger cap, so a misbehaving client
  can't exhaust the plan.
- **Secrets at rest.** On the laptop, in the OS keyring; in GitHub, as repo secrets
  of the mirror repo, used only by its sync workflow. The data repo holds one
  low-value secret: a fine-grained token limited to "Actions: read and write" on
  the mirror repo. The mirror repo reads the data repo with a read-only deploy key.

### Verify early (each with its fallback)

| # | Risk | Fallback if it fails |
|---|---|---|
| R1 | Wails v3 tray + notifications work on the owner's Linux desktop. | Approach C (headless Go daemon + browser UI); the Go core is unchanged. |
| R2 | The routine can push to `main` of the data repo. | v1 blocked; revisit the data-flow design before building further. |
| R3 | A workflow the routine pushes cannot reach the Google secrets. | Result 2026-11-27: the routine *can* push to `.github/`, and path push rules need an organization repo. Fix adopted: secrets and the sync workflow moved to a private mirror repo the routine can't reach (verified: clone refused). |
| R4 | Pushes made by the routine trigger the syncer workflow. | The daily scheduled run still syncs once a day; the app can also trigger the workflow via the GitHub API after it sees a routine commit. |
| R5 | Reminders written as `VALARM`s over CalDAV ring on the owner's phone, and the app-password login keeps working. (Was: OAuth scope and refresh-token lifetime; replaced 2026-11-28 by the CalDAV design.) | Without phone reminders the core goal fails, so stop and rethink. If app passwords stop working for CalDAV, move back to the Calendar API with OAuth. |
| R6 | Routine facts (API trigger endpoint and token flow, run caps, branch restriction, hourly minimum, network setting) match the official docs; only third-party write-ups so far. | Adjust cap defaults, trigger code and setup steps to the official behaviour. |
| R7 | The routine environment can run the `validate` binary (download from releases or build with Go). | Skip step 4 of the routine; the syncer and the app still run `validate`. |
| R8 | The routine environment allows full outbound network access. | Allowlist the job sources the owner needs and note that new sites need a settings change. |
