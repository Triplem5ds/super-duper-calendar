# Risk log

Results of the "Verify early" checks in the spec. Each section: result, date, evidence.

Setup used for the routine checks: cloud scheduled task `calendar-data probe`
(`trig_01L7hKckeRok6NrGzopZdwfJ`), created through the Claude Code remote-trigger
API with `https://github.com/Triplem5ds/calendar-data` attached as its only repo
source, Default environment, model `claude-sonnet-5-5`, no connectors.

Lesson: a task created from a claude.ai (Cowork) chat had no repo source, so the
cloud git proxy refused to supply a login for the push (`403 … not in this
session's authorized repository set`), and a task's repo set can't be changed
during a run. The routine must be a Claude Code task with the data repo attached.

## R2: the routine can push to `main`

- Result: **pass**
- Date: 2026-11-27
- Evidence: run `cse_01EwXMLZMdhXo7HVZLScrdde` pushed
  `4f20d06..879ec1b HEAD -> main`; `git branch --show-current` was `main`. No
  `claude/` branch was created.

## R3: a workflow the routine pushes cannot reach the Google secrets

- Result: **fail as specified, pass after redesign**
- Date: 2026-11-27
- Evidence (fail): runs `cse_01EwXMLXEKNRTDBZAM7sDchP` and
  `cse_01EwXMLY4waTPNMkwHCYosYD` pushed `.github/workflows/r3-probe.yml` to `main`
  (`04d2295`, `89edbb5`), and each push started a GitHub Actions run (failed at
  once only because the file had no trigger). The routine pushes as the owner's
  GitHub account, so GitHub can't tell it apart from the owner.
- Planned fallback refused: creating a push ruleset with a file-path restriction
  returned `422: Source only org-owned repos can have push rules`.
- Redesign: the sync workflow and the Google secrets moved to the private repo
  `Triplem5ds/calendar-mirror`. It reads the data repo with a read-only deploy
  key. The data repo's `notify-mirror.yml` starts mirror runs with a token
  limited to "Actions: read and write" on the mirror repo.
- Evidence (pass): run `cse_01EwXMLWefJpgRepgnfi8GUJ` ran
  `git clone https://github.com/Triplem5ds/calendar-mirror` and got
  `fatal: could not read Username for 'https://github.com': terminal prompts
  disabled`, exit 128. The proxy gives the routine no login for repos outside its
  task.
- Remaining accepted risk: an injected routine can read `MIRROR_DISPATCH_TOKEN`
  by pushing a workflow to the data repo. That token can only start or cancel
  mirror runs, which run the mirror repo's own code.

## R4: pushes made by the routine start the sync

- Result: **partial** (the chain works; a push by the routine itself is not yet tested)
- Date: 2026-11-28
- Evidence: push `189bc6a` to the data repo (made from this machine as the
  owner) ran `notify-mirror` (run `46131959756`, success after the token fix),
  which started mirror run `46135803096` (`workflow_dispatch`). Checkout through
  the deploy key, the previous-commit worktree and the syncer checksum all
  passed; it stopped at `missing environment variable GOOGLE_CLIENT_ID`, as
  expected before the Google secrets exist.
- Deployed secret name: the dispatch token is stored as `CALTOKEN` in the data
  repo (the template's `MIRROR_DISPATCH_TOKEN` was renamed at deploy time).
- Setup slips seen: `gh secret set` run through Claude Code's `!` cannot prompt,
  so it saved an empty value; a token without access to the mirror repo gets
  `HTTP 404: workflow mirror.yml not found`.
- Still open: confirm with the routine's first real run, which pushes as the
  owner too and so should start the chain the same way.

## R5: reminders and login over CalDAV (redesigned 2026-11-28)

- Result: **partial** (login, writes and alarms pass; the phone ringing and the
  login lasting a week are still to check in Task 12)
- Date: 2026-11-28
- Change: the owner chose not to use a Google Cloud project. The syncer now logs
  in to `https://www.google.com/calendar/dav/` with the Gmail address and an app
  password (the same method as the owner's anime syncer). The OAuth scope
  question no longer applies.
- Evidence (probes against the "Super Duper" calendar):
  - `PROPFIND` on the primary and the calendar list: `207`; on the mirror
    calendar: `207`, display name `Super Duper`.
  - `PUT` a new event: `201`; Google stores it at `events/<UID>.ics` whatever
    name it was sent to. `GET`: `200`; the custom `X-SDC-HASH` line is kept.
  - `TZID=Africa/Cairo` without a `VTIMEZONE`, `RRULE`, `EXDATE` and two
    `VALARM`s are all kept (Google adds its own `VTIMEZONE`).
  - `REPORT` calendar-query returns every event with its `calendar-data`.
  - Overwriting an event with `PUT`: `204`, **except** after that UID was deleted
    and created again: then every overwrite answers `409` with an empty
    `<D:error/>`. `DELETE` then `PUT` always works, so the syncer updates that way.
  - `DELETE`: `204`; a second `DELETE`: `404`.
- Evidence (syncer `v0.2.0` code, run locally against the real calendar with the
  `cmd/syncer/testdata/valid` data): first sync `inserted=3`; same data
  `unchanged=3`; one title changed `updated=1 unchanged=2`; changed again (the
  `409` case) `updated=1`; job events removed `deleted=2 unchanged=1`.
- Accepted risk: the app password opens the whole Google account. It is stored
  only in `calendar-mirror` (out of the routine's reach, R3).

## R6: routine facts match the official behaviour

- Result: **partial**
- Date: 2026-11-27
- Evidence: through the remote-trigger API: tasks are created, updated, run and
  listed by API; the minimum cron interval is 1 hour; tasks can't be deleted by
  API (only at https://claude.ai/code/routines); a run's repos and environment
  are fixed when the task is created; network access is an environment setting
  (Default was restricted until set to Full).
- Still open: the per-task API trigger endpoint with its bearer token (used by
  the Plan 2 desktop app) and the plan's run caps. Check these before Plan 2.

## R8: the routine has full outbound network access

- Result: **pass** (after setting the Default environment's network access to Full)
- Date: 2026-11-27
- Evidence: first run (restricted network): all three `curl` requests failed with
  `CONNECT tunnel failed, response 403`; web search worked. After the change,
  run `cse_01EwXMLY4waTPNMkwHCYosYD` wrote:
  - `codeforces contest.list: 200`
  - `anilist graphql POST: 401` (reachable; no login sent)
  - `wikipedia Special:Random: 200`
  - `WebSearch public holidays Egypt 2027: returned results`
