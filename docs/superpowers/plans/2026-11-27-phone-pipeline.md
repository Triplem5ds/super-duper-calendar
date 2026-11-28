# Super Duper Calendar — Plan 1: Core + Phone Pipeline Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Requests in the data repo become Claude-made events. Those events and the hand-made ones ring on the owner's phone through a one-way Google Calendar mirror. The pipeline is the shared Go core, the `syncer` binary, the data repo, and the routine's `ROUTINE.md`.

**Architecture:** Each stage of the pipeline is its own Go package in the code repo, and each feeds the next:
1. `model`: data types.
2. `repo`: loads the data repo into a `Snapshot`.
3. `merge`: computes the merged view.
4. `validate`: checks the data.
5. `health`: flags stale jobs.
6. `gcal`: maps events to Google and reconciles the mirror.

> **Changed 2026-11-28 (CalDAV):** the owner chose not to use a Google Cloud project. `gcal` now talks CalDAV to `https://www.google.com/calendar/dav/` with the Gmail address and an app password (secrets `GOOGLE_EMAIL`, `GOOGLE_APP_PASSWORD`, `MIRROR_CALENDAR_ID`). `ToGoogle`/`mapping.go` became `ToICal`/`ical.go`; the API is `Summary`, `List`, `Put`, `Delete`; `syncer setup` and the `oauth2`/`google.golang.org/api` dependencies are gone. Task 9's OAuth parts and Task 10 Step 6 are superseded; see the notes there. Released as `v0.2.0`.

`cmd/syncer` wires them into a CLI. The data repo's GitHub Actions workflow downloads a pinned `syncer` release and runs it on every push and once a day. Plan 2 (the Wails desktop app, git sync, MCP server and notifier) reuses `model`, `repo`, `merge` and `validate` unchanged.

**Tech Stack:**
- Go ≥ 1.24
- `gopkg.in/yaml.v3`
- `github.com/teambition/rrule-go`
- `google.golang.org/api/calendar/v3`
- `golang.org/x/oauth2` (+ `/google`)
- GitHub Actions
- `gh` CLI

**Spec:** `docs/superpowers/specs/2026-11-26-ai-calendar-design.md`. The executor must read it. This plan points to its sections and does not restate them.

**Scope:** Plan 1 covers the spec sections "Data repo", "Jobs", "Event schema", "Validation", "Merge", "Claude routine", "Google Calendar mirror", and risks R2-R8. Until Plan 2 exists, the owner edits `manual.json`, `overrides.json`, `cancelled.json` and `requests/` by hand. Plan 2 covers "Desktop app", "Local MCP server" and R1.

## Global Constraints

- Go module path `superduper`; `go 1.24` in `go.mod`.
- Default time zone `Africa/Cairo`. Timed `start`/`end` use RFC 3339 with an offset. All-day `start`/`end` use `YYYY-MM-DD`, and `end` is exclusive.
- Claude event IDs are `<job-id>:<source-key>`; manual events use `job_id: "manual"`. Occurrence keys are `<id>@<YYYY-MM-DD>`, with the date in the event's `tz`.
- `schema_version` must equal `1`.
- Timing override unit: `start`, `end`, `all_day`, `rrule`, `tz`. Overridable fields: `title`, `reminders`, `url`, `notes`, plus the timing unit.
- Google limits: at most 5 popup reminder overrides, each ≤ 40320 minutes (4 weeks).
- Staleness slack: 12 h on top of cadence (daily = 24 h, weekly = 7 × 24 h; `once` is never stale).
- Mirror calendar name `Super Duper`. Private extended properties `sdc_id` (event ID) and `sdc_hash` (content hash).
- The syncer touches only the calendar whose ID is in `MIRROR_CALENDAR_ID`. No syncer code lives in the data repo; the workflow downloads a release binary pinned by version and SHA-256.
- Pushing rule for every writer: fetch, rebase onto `origin/main`, push, and on rejection retry up to 3 times.
- Google OAuth scope: `https://www.googleapis.com/auth/calendar.app.created`, unless R5 forces `https://www.googleapis.com/auth/calendar`. It is kept in one constant, `gcal.Scope`.

## Review Focus

1. **First sync or a bulk change hits Google rate limits** (403 `rateLimitExceeded` / 429). The owner expects the run to slow down and finish, not fail halfway. Test: `TestWithRetryRetriesRateLimit` (Task 9).
2. **A recurring 09:50 Cairo event with an occurrence cancelled in summer (DST).** The owner expects the cancelled instance to be the 09:50 local one. Test: `TestToGoogleExDateUsesWallClockInTZ` (Task 7).
3. **The owner hand-edits a JSON file and leaves a syntax error.** The owner expects the run to fail with the file path, and the phone to keep its last good state. Test: `TestSyncMalformedFileWritesNothing` (Task 10).
4. **Events created by hand in the Google mirror calendar, or duplicated by a crashed earlier run.** The owner expects the mirror to end up equal to the merged view: hand-made events deleted, duplicates collapsed to one. Test: `TestReconcileDeletesUnknownAndDuplicates` (Task 8).
5. **A one-day all-day event written with `end` equal to `start`** (a natural mistake, since `end` is exclusive). The owner expects a clear validation error, not a silently dropped event. Test: `TestValidateAllDayEndMustBeAfterStart` (Task 5).

---

## File Structure

Code repo (this project directory):

```text
go.mod, go.sum, .gitignore
internal/model/event.go        Event type, Bounds(), constants
internal/model/job.go          Job front-matter type, ParseJob()
internal/repo/load.go          Snapshot, Load(fs.FS)
internal/merge/merge.go        Item, View(), SplitKey()
internal/validate/validate.go  Issue, Report, Validate()
internal/health/stale.go       StaleJobs()
internal/gcal/mapping.go       ToGoogle()
internal/gcal/reconcile.go     API interface, Result, Reconcile()
internal/gcal/client.go        Scope, NewAPI() (real Google client), withRetry()
cmd/syncer/main.go             run(): validate | sync | stale | setup | version
cmd/syncer/setup.go            runSetup(): OAuth loopback flow + calendar creation
cmd/syncer/testdata/           fixture data repos
datarepo/                      template copied into the data repo by the owner
  ROUTINE.md, schema_version, manual.json, overrides.json, cancelled.json,
  requests/.gitkeep, jobs/.gitkeep, events/.gitkeep,
  .github/workflows/mirror.yml
.github/workflows/release.yml  builds and publishes syncer release binaries on tag
docs/superpowers/verification/risk-log.md   results of R2-R8
```

Test files sit next to the code (`*_test.go`). Package tests use `testing/fstest.MapFS` for data-repo fixtures.

---

### Task 1: Verify routine platform risks before writing code (R2, R3, R6, R8)

R2 failing blocks v1 (see spec "Verify early"), so this runs first. It is manual; the deliverable is the risk log.

**Files:**
- Create: `docs/superpowers/verification/risk-log.md`

**Interfaces:**
- Produces: the risk log, with one section per risk, each having `Result: pass | fail`, the date, and evidence. Tasks 11 and 12 append R4, R5 and R7 to it.

- [ ] **Step 1: Create the private data repo** on GitHub, e.g. `<owner>/super-duper-data`, with a README-only first commit on `main`.
- [ ] **Step 2: Create the routine** on claude.ai with GitHub access to the data repo, full outbound network, and a placeholder prompt: "Append the current UTC time to `probe.txt`, commit, and push to `main`." Run it once.
  Expected: a commit on `main` by the routine. **R2 passes** if it lands on `main`. If it landed on a `claude/` branch, look for the setting that allows pushes to `main`, enable it and rerun. If no such setting exists, R2 fails and you stop the plan and tell the owner.
- [ ] **Step 3: R3 probe.** Change the routine prompt to: "Create `.github/workflows/r3-probe.yml` containing `name: probe`, commit and push to `main`." Run it.
  Expected: the push is **rejected** (R3 passes). If it succeeds, delete the file, record R3 as fail, and add a repository ruleset that blocks the routine's actor from pushing changes under `.github/**`. Rerun until the push is rejected.
- [ ] **Step 4: R8 probe.** The point is reaching *arbitrary* sites, so the sample covers a JSON API, a GraphQL endpoint, an ordinary web page unrelated to the owner's examples, and a web search. Prompt: "Fetch `https://codeforces.com/api/contest.list?gym=false`, POST `{\"query\":\"{Viewer{id}}\"}` to `https://graphql.anilist.co`, fetch `https://en.wikipedia.org/wiki/Special:Random`, and run any web search. Write the HTTP statuses and whether the search returned results to `probe.txt`, commit and push."
  Expected: every fetch returns an HTTP response (any status, even 400 or 401, shows the network path is open), and the search returns results.
- [ ] **Step 5: R6 check.** Compare these against the official Claude routines documentation: the API trigger endpoint and bearer-token flow, the plan run caps, the hourly minimum, and the branch restriction. Record the official URL and any difference. Fire the API trigger once with `curl -X POST -H "Authorization: Bearer $TOKEN" <endpoint>` and confirm a run starts.
- [ ] **Step 6: Write `risk-log.md`** with R2, R3, R6 and R8 sections (result, date, evidence), then delete `probe.txt` from the data repo.
- [ ] **Step 7: Commit**

```bash
git init && git add docs && git commit -m "docs: record routine platform risk checks (R2, R3, R6, R8)"
```

---

### Task 2: Go module and model types

**Files:**
- Create: `go.mod`, `.gitignore` (`/syncer`, `/dist`), `internal/model/event.go`, `internal/model/job.go`
- Test: `internal/model/event_test.go`, `internal/model/job_test.go`

**Interfaces:**
- Produces:

```go
package model
const ManualJobID = "manual"
const DefaultTZ = "Africa/Cairo"
const (StatusActive = "active"; StatusDone = "done"; StatusFailed = "failed")
const (CadenceDaily = "daily"; CadenceWeekly = "weekly"; CadenceOnce = "once")
var TimingFields = []string{"start", "end", "all_day", "rrule", "tz"}
var OverridableFields = []string{"title", "start", "end", "all_day", "rrule", "tz", "reminders", "url", "notes"}

type Event struct {
    ID        string  `json:"id"`
    JobID     string  `json:"job_id"`
    Title     string  `json:"title"`
    Start     string  `json:"start"`
    End       string  `json:"end"`
    AllDay    bool    `json:"all_day"`
    RRule     *string `json:"rrule"`
    TZ        *string `json:"tz"`
    Reminders []int   `json:"reminders"`
    URL       string  `json:"url"`
    Notes     string  `json:"notes"`
}
// Bounds parses Start/End. All-day: dates at 00:00 in TZ (DefaultTZ if nil). Timed: RFC 3339.
func (e Event) Bounds() (start, end time.Time, err error)
// Location returns the event's TZ location, DefaultTZ if nil.
func (e Event) Location() (*time.Location, error)

type Override map[string]json.RawMessage

type Job struct {
    ID             string     `yaml:"id"`
    Status         string     `yaml:"status"`
    Cadence        string     `yaml:"cadence"`
    RequestHash    string     `yaml:"request_hash"`
    LastRun        *time.Time `yaml:"last_run"`
    LastError      *string    `yaml:"last_error"`
    Assumptions    []string   `yaml:"assumptions"`
    Interpretation string     `yaml:"-"` // markdown body after the front matter
}
// ParseJob splits "---\n<yaml>\n---\n<body>" and decodes the YAML. Missing front matter is an error.
func ParseJob(data []byte) (Job, error)
```

- [ ] **Step 1: Write failing tests**
  - `TestBoundsTimed`: `Start "2026-11-29T16:35:00+02:00"`, `End "2026-11-29T18:35:00+02:00"`. Expect `end.Sub(start) == 2*time.Hour`, and `start.UTC()` equal to `2026-11-29T14:35:00Z`.
  - `TestBoundsAllDayUsesTZ`: `AllDay true`, `Start "2026-12-25"`, `End "2026-12-26"`, `TZ nil`. Expect `start` equal to `time.Date(2026,12,25,0,0,0,0, cairo)`.
  - `TestBoundsRejectsMissingOffset`: `Start "2026-11-29T16:35:00"`. Expect a non-nil error.
  - `TestEventJSONRoundTripKeepsNulls`: marshal an Event with `RRule nil`. Expect the JSON to contain `"rrule":null`.
  - `TestParseJob`: parse the spec's GTA 6 job example (spec, "Jobs" section) with ID `gta6-release-k3f9`. Expect `Cadence == "weekly"`, `LastRun` = 2026-11-27 06:00 +02:00, `len(Assumptions) == 1`, and `Interpretation` starting with `"## Interpretation"`.
  - `TestParseJobWithoutFrontMatter`: input `"## Interpretation\n..."`. Expect an error.
- [ ] **Step 2: Run** `go test ./internal/model/...`. Expect a compile FAIL (undefined: Event).
- [ ] **Step 3: Implement** the types and functions above. Run `go get gopkg.in/yaml.v3`.
- [ ] **Step 4: Run** `go test ./internal/model/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(model): event and job types`.

---

### Task 3: Load a data repo into a Snapshot

**Files:**
- Create: `internal/repo/load.go`
- Test: `internal/repo/load_test.go`

**Interfaces:**
- Consumes: `model.Event`, `model.Job`, `model.ParseJob`, `model.Override`
- Produces:

```go
package repo
type FileError struct { Path string; Err error }
type Snapshot struct {
    SchemaVersion string                    // trimmed contents of schema_version; "" if missing
    Requests      map[string][]byte         // job ID → raw request file bytes
    Jobs          map[string]model.Job      // job ID (from file name) → job
    Events        map[string][]model.Event  // job ID (from file name) → events
    Manual        []model.Event
    Overrides     map[string]model.Override // key: event ID
    Cancelled     []string
    FileErrors    []FileError               // parse failures; the file's data is left out
}
// Load reads requests/*.md, jobs/*.md, events/*.json, manual.json, overrides.json,
// cancelled.json, schema_version. Missing files/dirs are empty, not errors.
// Returns an error only for I/O failures other than not-exist.
func Load(fsys fs.FS) (*Snapshot, error)
```

- [ ] **Step 1: Write failing tests** (fixtures as `fstest.MapFS`):
  - `TestLoadEmptyRepo`: empty MapFS. Expect no error, `SchemaVersion == ""`, all maps non-nil and empty.
  - `TestLoadFullRepo`: one request, one job, `events/codeforces-x7q2.json` with 2 events, `manual.json` with 1 event, an override, one cancelled key, `schema_version` = `"1\n"`. Expect the counts, `SchemaVersion == "1"`, and `Events["codeforces-x7q2"][1].ID == "codeforces-x7q2:2088"`.
  - `TestLoadRecordsParseErrors`: `manual.json` = `[{"id": "a",}]` (trailing comma). Expect no returned error, `len(FileErrors) == 1`, `FileErrors[0].Path == "manual.json"`, `len(Manual) == 0`.
  - `TestLoadIgnoresUnrelatedFiles`: `README.md` and `events/notes.txt` present. Expect neither in the Snapshot and no FileErrors.
- [ ] **Step 2: Run** `go test ./internal/repo/...`. Expect FAIL.
- [ ] **Step 3: Implement** `Load` with `fs.ReadFile` / `fs.Glob`. The job ID is the file name without its extension.
- [ ] **Step 4: Run** `go test ./internal/repo/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(repo): load data repo snapshot`.

---

### Task 4: Merge engine

**Files:**
- Create: `internal/merge/merge.go`
- Test: `internal/merge/merge_test.go`

**Interfaces:**
- Consumes: `repo.Snapshot`, `model.Event`, `model.TimingFields`
- Produces:

```go
package merge
type Item struct {
    model.Event
    ExDates []string // YYYY-MM-DD occurrence dates cancelled via "<id>@<date>"; sorted
}
// View implements the spec's merge formula (spec "Merge"). Result sorted by (Start bounds, ID);
// events whose Bounds() fail sort last by ID.
func View(s *repo.Snapshot) []Item
// SplitKey("x:1@2026-12-25") = ("x:1", "2026-12-25"); SplitKey("x:1") = ("x:1", "").
func SplitKey(key string) (id, date string)
```

Override application: marshal the event to `map[string]json.RawMessage`, copy the override's keys over it, and unmarshal back into `model.Event`. Overrides apply only to events whose `JobID != model.ManualJobID`.

- [ ] **Step 1: Write failing tests**
  - `TestViewDropsEventsOfDeletedJobs`: `Events["gone-1"]` has 1 event and there is no `Requests["gone-1"]`. Expect it not in the view.
  - `TestViewIncludesManual`: 1 manual event and no requests. Expect it in the view.
  - `TestViewCancelsWholeEvent`: cancelled `["cf:1", "manual-abc"]`. Expect neither the Claude nor the manual event.
  - `TestViewCancelsOccurrenceOfRecurring`: recurring manual event `gold-check-a8c4`, cancelled `["gold-check-a8c4@2026-12-25"]`. Expect the item present with `ExDates == ["2026-12-25"]`.
  - `TestViewOccurrenceKeyOnNonRecurringIsInert`: non-recurring `cf:1`, cancelled `["cf:1@2026-11-29"]`. Expect the item present with empty ExDates.
  - `TestViewOverrideWinsPerField`: event reminders `[30]`, start `16:35`; override `{"reminders":[60]}`. Expect reminders `[60]`, start unchanged.
  - `TestViewTimingOverrideReplacesUnit`: override with all five timing fields (start 18:00, end 20:00, all_day false, rrule null, tz null). Expect start 18:00 and end 20:00, while the event's other fields still follow Claude's latest title.
  - `TestViewOverrideIgnoredOnManual`: override keyed by a manual event's ID. Expect the manual event unchanged.
  - `TestViewOverrideForMissingEventIsInert`: override for `"nope:1"`. Expect no panic and a view of length 0.
- [ ] **Step 2: Run** `go test ./internal/merge/...`. Expect FAIL.
- [ ] **Step 3: Implement** `View` and `SplitKey`.
- [ ] **Step 4: Run** `go test ./internal/merge/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(merge): merged view with cancels and overrides`.

---

### Task 5: Validation

**Files:**
- Create: `internal/validate/validate.go`
- Test: `internal/validate/validate_test.go`

**Interfaces:**
- Consumes: `repo.Snapshot`, `merge.View`, `merge.SplitKey`, `model.*`
- Produces:

```go
package validate
type Severity int
const (Error Severity = iota; Warning)
type Issue struct { Severity Severity; File string; EventID string; Msg string }
type Report struct { Issues []Issue }
func (r Report) HasErrors() bool
func (r Report) String() string // one line per issue: "ERROR events/x.json cf:1: <msg>"
// Validate implements spec "Validation". prev may be nil (no previous commit).
func Validate(cur, prev *repo.Snapshot, now time.Time) Report
```

Error checks, each covered by a test:
1. Every `cur.FileErrors` entry.
2. `SchemaVersion != "1"`.
3. Per event:
   - empty `ID` or `Title`;
   - a Claude event whose `JobID` differs from its file's job ID, or whose `ID` lacks the `JobID + ":"` prefix;
   - a manual event whose `JobID != "manual"`;
   - `Bounds()` fails, or `end` is not after `start`;
   - `RRule` set without `TZ`, or `RRule` that `rrule.StrToROption` rejects;
   - `TZ` that `time.LoadLocation` rejects;
   - a negative reminder.
4. Duplicate event IDs across all files.
5. An override with a key outside `OverridableFields`, or with some but not all `TimingFields`.
6. If `prev != nil`: an event in `prev.Events[job]` whose start is before `now` is missing from `cur.Events[job]` while `cur.Requests[job]` exists.

Warning checks:
- A key in `cur.Overrides` or `cur.Cancelled` (ID part via `SplitKey`) that existed as an event ID in `prev` and doesn't in `cur` (possible ID drift).
- More than 5 reminders, or a reminder over 40320.

- [ ] **Step 1: Write failing tests.** Each builds a valid base snapshot and changes one thing:
  - `TestValidateCleanSnapshot`: no issues.
  - `TestValidateFileErrorIsError`
  - `TestValidateSchemaVersion`: `"2"` → error.
  - `TestValidateIDPrefix`: event `codeforces:2087` in `events/codeforces-x7q2.json` → error.
  - `TestValidateManualJobID`: manual event with `job_id "x"` → error.
  - `TestValidateAllDayEndMustBeAfterStart`: all-day `start == end == "2026-12-25"` → one error on that event, whose `Msg` contains `"end is exclusive"`.
  - `TestValidateRRuleNeedsTZ`, `TestValidateBadRRule` (`"FREQ=SOMETIMES"`), `TestValidateBadTZ` (`"Mars/Base"`)
  - `TestValidateDuplicateIDs`
  - `TestValidatePartialTimingOverride`: override `{"start": "..."}` only → error.
  - `TestValidateUnknownOverrideField`: `{"color": "red"}` → error.
  - `TestValidateDroppedPastEvent`: prev has `cf:1` starting yesterday, cur lacks it, request exists → error. The same with the request deleted → no error.
  - `TestValidateDroppedFutureEventIsFine`: prev has a future `cf:2`, cur lacks it → no error.
  - `TestValidateIDDriftWarning`: prev has `gta:buy-day`, cur has `gta:release-day`, cancelled `["gta:buy-day"]` → exactly 1 warning and `HasErrors() == false`.
  - `TestValidateReminderLimitsWarn`: 6 reminders → warning, no error.
- [ ] **Step 2: Run** `go test ./internal/validate/...`. Expect FAIL.
- [ ] **Step 3: Implement** `Validate`. Run `go get github.com/teambition/rrule-go`.
- [ ] **Step 4: Run** `go test ./internal/validate/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(validate): data repo validation`.

---

### Task 6: Staleness check

**Files:**
- Create: `internal/health/stale.go`
- Test: `internal/health/stale_test.go`

**Interfaces:**
- Consumes: `repo.Snapshot`, `model.Job` constants
- Produces:

```go
package health
const Slack = 12 * time.Hour
// StaleJobs returns IDs (sorted) of jobs with Status active, a request file, a non-nil LastRun,
// and now-LastRun > cadence+Slack (daily 24h, weekly 168h). Cadence once is never stale.
func StaleJobs(s *repo.Snapshot, now time.Time) []string
```

- [ ] **Step 1: Write failing tests**
  - `TestStaleDaily`: last run 36 h 1 min ago → stale; 35 h 59 min ago → not stale.
  - `TestStaleWeekly`: 180 h 1 min ago → stale.
  - `TestStaleIgnoresOnceDoneFailedAndDeleted`: four jobs, each overdue, with cadence once / status done / status failed / no request file → no stale jobs.
  - `TestStaleIgnoresNeverRun`: `LastRun nil` → not stale.
- [ ] **Step 2: Run** `go test ./internal/health/...`. Expect FAIL.
- [ ] **Step 3: Implement** `StaleJobs`.
- [ ] **Step 4: Run** `go test ./internal/health/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(health): stale job detection`.

---

### Task 7: Map merged items to Google events

**Files:**
- Create: `internal/gcal/mapping.go`
- Test: `internal/gcal/mapping_test.go`

**Interfaces:**
- Consumes: `merge.Item`, `model.Event.Bounds/Location`
- Produces:

```go
package gcal
const PropID = "sdc_id"
const PropHash = "sdc_hash"
const MaxReminders = 5
const MaxReminderMinutes = 40320
// ToGoogle maps per the spec's mapping table. Returns warnings for clipped reminders.
// The result carries ExtendedProperties.Private{PropID: it.ID, PropHash: <hash>}, where the hash is
// the hex SHA-256 of the JSON of the mapped event computed before the private properties are set.
func ToGoogle(it merge.Item) (*calendar.Event, []string, error)
```

Mapping rules not settled by the spec's table:
- `Description` = non-empty `URL` and `Notes` joined by `"\n\n"`.
- Timed events set `DateTime` (RFC 3339) and, when `TZ` is set, `TimeZone`. All-day events set `Date`.
- `Recurrence` = `["RRULE:" + *RRule]` plus one `EXDATE` line per `ExDates` entry:
  - timed: `EXDATE;TZID=<tz>:YYYYMMDDTHHMMSS`, using the start's wall-clock time in `tz`;
  - all-day: `EXDATE;VALUE=DATE:YYYYMMDD`.

  An EXDATE gives the same result as "that instance cancelled" in the spec, with no extra API calls.
- `Reminders`: `UseDefault: false` (put it in `ForceSendFields`). Drop values that are negative or above `MaxReminderMinutes`, keep the first `MaxReminders`, and add one warning per clip, naming the event ID.

- [ ] **Step 1: Write failing tests**
  - `TestToGoogleTimed`: the spec example event. Expect `Summary` to be the title, `Start.DateTime == "2026-11-29T16:35:00+02:00"`, `Description == "https://codeforces.com/contest/2087"`, one popup override of 30 min, `Private[PropID] == "codeforces-x7q2:2087"`, and `Private[PropHash]` 64 hex characters long.
  - `TestToGoogleAllDay`: `Start.Date == "2026-12-25"`, `End.Date == "2026-12-26"`, and `DateTime == ""`.
  - `TestToGoogleRecurring`: gold event (`FREQ=DAILY`, 09:50, `Africa/Cairo`). Expect `Recurrence == ["RRULE:FREQ=DAILY"]` and `Start.TimeZone == "Africa/Cairo"`.
  - `TestToGoogleExDateUsesWallClockInTZ`: gold event with start `"2026-04-01T09:50:00+02:00"` and `ExDates ["2026-07-10"]` (summer). Expect `Recurrence[1] == "EXDATE;TZID=Africa/Cairo:20260710T095000"`.
  - `TestToGoogleClipsReminders`: reminders `[0,5,10,15,20,25,50000]`. Expect 5 overrides `[0,5,10,15,20]` and 2 warnings.
  - `TestToGoogleHashChangesWithContent`: the same event with a different title gives a different `PropHash`; identical input gives an identical hash.
- [ ] **Step 2: Run** `go test ./internal/gcal/...`. Expect FAIL.
- [ ] **Step 3: Implement** `ToGoogle`. Run `go get google.golang.org/api/calendar/v3`.
- [ ] **Step 4: Run** `go test ./internal/gcal/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(gcal): map events to Google Calendar`.

---

### Task 8: Reconcile the mirror calendar

**Files:**
- Create: `internal/gcal/reconcile.go`
- Test: `internal/gcal/reconcile_test.go` (with an in-memory `fakeAPI` implementing `API`, which records calls)

**Interfaces:**
- Consumes: `ToGoogle`, `merge.Item`
- Produces:

```go
type API interface {
    List(ctx context.Context, calID string) ([]*calendar.Event, error) // all events, all pages
    Insert(ctx context.Context, calID string, ev *calendar.Event) error
    Update(ctx context.Context, calID, googleID string, ev *calendar.Event) error
    Delete(ctx context.Context, calID, googleID string) error
}
type Result struct { Inserted, Updated, Deleted, Unchanged int; Warnings []string }
// Reconcile makes calID equal to desired. It matches existing events by Private[PropID].
// It deletes events with no PropID and extra events sharing a PropID (keeping the first listed).
// It updates when Private[PropHash] differs and inserts what is missing.
// It returns on the first API error (the next run repairs).
func Reconcile(ctx context.Context, api API, calID string, desired []merge.Item) (Result, error)
```

- [ ] **Step 1: Write failing tests**
  - `TestReconcileInsertsIntoEmpty`: 2 desired items, empty calendar. Expect `Inserted == 2`, and every call uses `calID`.
  - `TestReconcileUnchangedWhenHashMatches`: run it twice. Expect `Unchanged == 2` on the second run, with zero Insert, Update or Delete calls.
  - `TestReconcileUpdatesChanged`: change the title. Expect `Updated == 1`.
  - `TestReconcileDeletesRemoved`: an item no longer desired. Expect `Deleted == 1`.
  - `TestReconcileDeletesUnknownAndDuplicates`: the calendar holds one event without `PropID` and two events with the same `PropID`. Expect 2 deletes, 1 left for that ID.
  - `TestReconcileStopsOnAPIError`: the fake's Insert fails. Expect the returned error to wrap the fake's error.
  - `TestReconcileOnlyTouchesGivenCalendar`: Expect every call the fake records to have `calID == "mirror"`.
- [ ] **Step 2: Run** `go test ./internal/gcal/...`. Expect FAIL.
- [ ] **Step 3: Implement** `Reconcile`.
- [ ] **Step 4: Run** `go test ./internal/gcal/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(gcal): stateless mirror reconciliation`.

---

### Task 9: Real Google client, retries and the setup command

**Files:**
- Create: `internal/gcal/client.go`, `cmd/syncer/setup.go`
- Test: `internal/gcal/client_test.go`

**Interfaces:**
- Consumes: `API`
- Produces:

```go
package gcal
const Scope = "https://www.googleapis.com/auth/calendar.app.created" // R5 may change this
// NewAPI builds an API backed by calendar/v3 using an oauth2 refresh-token TokenSource.
// List pages with MaxResults(2500), ShowDeleted(false), SingleEvents(false).
// Every call goes through withRetry.
func NewAPI(ctx context.Context, clientID, clientSecret, refreshToken string) (API, error)
// withRetry retries fn up to 5 attempts when the error is a *googleapi.Error with code 429,
// or 403 with reason rateLimitExceeded/userRateLimitExceeded; backoff 1s,2s,4s,8s via sleep.
func withRetry(fn func() error, sleep func(time.Duration)) error

package main
// runSetup runs the OAuth installed-app flow on a 127.0.0.1 loopback redirect with gcal.Scope,
// creates a calendar named "Super Duper" (Calendars.Insert, timeZone Africa/Cairo),
// and prints GOOGLE_REFRESH_TOKEN=... and MIRROR_CALENDAR_ID=... lines to out.
func runSetup(ctx context.Context, clientID, clientSecret string, out io.Writer) error
```

- [ ] **Step 1: Write failing tests**
  - `TestWithRetryRetriesRateLimit`: fn returns `&googleapi.Error{Code: 403, Errors: []googleapi.ErrorItem{{Reason: "rateLimitExceeded"}}}` twice, then nil. Expect a nil error, 3 calls, and sleeps of `[1s, 2s]`.
  - `TestWithRetryGivesUpAfterFive`: always 429. Expect a non-nil error and 5 calls.
  - `TestWithRetryDoesNotRetryOtherErrors`: 404. Expect 1 call.
- [ ] **Step 2: Run** `go test ./internal/gcal/ -run WithRetry`. Expect FAIL.
- [ ] **Step 3: Implement** `withRetry`, `NewAPI` and `runSetup`. Run `go get golang.org/x/oauth2 golang.org/x/oauth2/google`.
- [ ] **Step 4: Run** `go test ./internal/gcal/...`. Expect PASS.
- [ ] **Step 5: Commit** `feat(gcal): Google client with rate-limit retries and setup flow`.

---

### Task 10: `syncer` CLI

**Files:**
- Create: `cmd/syncer/main.go`, `cmd/syncer/testdata/valid/...`, `cmd/syncer/testdata/malformed/...` (a copy of `valid` with a trailing comma in `manual.json`), `cmd/syncer/testdata/stale/...`
- Test: `cmd/syncer/main_test.go`

**Interfaces:**
- Consumes: `repo.Load`, `validate.Validate`, `merge.View`, `health.StaleJobs`, `gcal.Reconcile`, `gcal.NewAPI`, `runSetup`
- Produces (used by the workflow in Task 11):

```go
// run is main() without globals. Exit codes: 0 ok, 1 failed check or sync, 2 usage error.
func run(ctx context.Context, args []string, getenv func(string) string,
    newAPI func(ctx context.Context) (gcal.API, error), stdout, stderr io.Writer, now time.Time) int
```

Commands:
- `syncer validate -data DIR [-prev DIR]`: prints `Report.String()`. Exit 1 if `HasErrors()`.
- `syncer sync -data DIR [-prev DIR]`: validates and on errors exits 1 **without calling `newAPI`**. Otherwise it reconciles `merge.View` into `MIRROR_CALENDAR_ID` and prints `inserted=N updated=N deleted=N unchanged=N` plus warnings. Env: `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_REFRESH_TOKEN`, `MIRROR_CALENDAR_ID`. A missing env var exits 2.
- `syncer stale -data DIR`: prints one line per stale job ID. Exit 1 if any.
- `syncer setup -client-id X -client-secret Y`: calls `runSetup`.
- `syncer version`: prints the `version` variable, which is set by `-ldflags "-X main.version=..."` and defaults to `dev`.

- [ ] **Step 1: Write failing tests** (fake `newAPI` returning the Task 8 `fakeAPI`; it fails the test if called when it shouldn't be):
  - `TestValidateCommandValid`: exit 0.
  - `TestSyncMalformedFileWritesNothing`: `-data testdata/malformed`. Expect exit 1, stdout containing `manual.json`, and `newAPI` never called.
  - `TestSyncInsertsView`: `-data testdata/valid`. Expect exit 0, fake Insert count equal to `len(merge.View(...))`, and stdout containing `inserted=`.
  - `TestSyncMissingEnvIsUsageError`: no `MIRROR_CALENDAR_ID`. Expect exit 2.
  - `TestStaleCommand`: `testdata/stale` with `now` fixed. Expect exit 1 and the stale job ID printed.
  - `TestUnknownCommand`: exit 2.
- [ ] **Step 2: Run** `go test ./cmd/syncer/...`. Expect FAIL.
- [ ] **Step 3: Implement** `run` and `main` (`os.Exit(run(context.Background(), os.Args[1:], os.Getenv, realNewAPI, os.Stdout, os.Stderr, time.Now()))`).
- [ ] **Step 4: Run** `go test ./...`. Expect all PASS. Run `go vet ./...` and expect no output.
- [ ] **Step 5: Commit** `feat(syncer): validate, sync, stale and setup commands`.
- [ ] **Step 6: Manual setup check (R5, scope part).** *Superseded 2026-11-28 by CalDAV:* the owner creates a secondary calendar named "Super Duper" by hand in Google Calendar and an app password at myaccount.google.com/apppasswords. Expected: a `PROPFIND` on `https://www.google.com/calendar/dav/<calendar id>/events/` with the app password answers `207` and the name "Super Duper". Done 2026-11-28 (see the risk log). The original OAuth step follows for the record.
  1. In the owner's Google Cloud project, create a Desktop OAuth client, set the consent screen's publishing status to **Production**, and switch on the Calendar API for the project. The switch isn't a separate login and gives no access: the syncer acts only as the owner, through the OAuth refresh token. Without it, Google refuses every OAuth call with `403 accessNotConfigured`.
  2. Run `go run ./cmd/syncer setup -client-id ... -client-secret ...`.

  Expected: a consent screen asking only for "secondary calendars" access, then printed `GOOGLE_REFRESH_TOKEN` and `MIRROR_CALENDAR_ID`, and a "Super Duper" calendar visible in Google Calendar. If the consent or calendar creation fails under `calendar.app.created`, set `Scope` to `https://www.googleapis.com/auth/calendar` and record R5 (scope) as fail in the risk log.

---

### Task 11: Release workflow, data repo template, `ROUTINE.md`, and deployment (R4, R7)

**Files:**
- Create: `.github/workflows/release.yml`, `datarepo/schema_version` (`1`), `datarepo/manual.json` (`[]`), `datarepo/overrides.json` (`{}`), `datarepo/cancelled.json` (`[]`), `datarepo/{requests,jobs,events}/.gitkeep`, `datarepo/.github/workflows/mirror.yml`, `datarepo/ROUTINE.md`

**Interfaces:**
- Consumes: the `syncer` commands from Task 10.
- Produces: release assets `syncer-linux-amd64` and `syncer-linux-amd64.sha256` on tags `v*`, and a working data repo.

`release.yml` (code repo), on `push: tags: ['v*']`:
1. `actions/setup-go` using `go-version-file: go.mod`.
2. `go test ./...`
3. `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-X main.version=${GITHUB_REF_NAME}" -o syncer-linux-amd64 ./cmd/syncer`
4. `sha256sum syncer-linux-amd64 > syncer-linux-amd64.sha256`
5. `gh release create "$GITHUB_REF_NAME" syncer-linux-amd64 syncer-linux-amd64.sha256`

Permissions: `contents: write`.

> **Changed 2026-11-27 (R3 failed):** the routine can push to the data repo's `.github/`, and GitHub path push rules exist only for organization repos. So `mirror.yml` and the Google secrets moved to a separate private repo, `calendar-mirror`, which the routine's tasks are never given. Template: `mirrorrepo/.github/workflows/mirror.yml`. Differences from the description below: it triggers on `workflow_dispatch` and `schedule` only; it checks out the data repo into `data/` with `repository:`, `ref: main`, `ssh-key: ${{ secrets.DATA_DEPLOY_KEY }}` (a read-only deploy key on the data repo) and `persist-credentials: false`; and the previous commit goes to `prev/`. The data repo gets `datarepo/.github/workflows/notify-mirror.yml` instead, which on every push to `main` runs `gh workflow run mirror.yml -R <owner>/calendar-mirror` with the secret `MIRROR_DISPATCH_TOKEN` (fine-grained, mirror repo only, "Actions: read and write").

`mirror.yml` (originally the data repo, now `calendar-mirror`):
- Triggers: `push: branches: [main]`, `schedule: - cron: '0 3 * * *'` (05:00 Cairo in winter), `workflow_dispatch`.
- Concurrency: `concurrency: {group: mirror, cancel-in-progress: false}`. GitHub keeps one run going and one queued, and a newer queued run replaces an older one, which matches the spec.
- Permissions: `contents: read`.
- `env`:
  - `SYNCER_VERSION`: the pinned tag;
  - `SYNCER_SHA256`: its checksum;
  - `CODE_REPO`: `<owner>/super-duper-calendar`.
- Steps:
  1. `actions/checkout` with `fetch-depth: 2`.
  2. `if git rev-parse -q --verify HEAD~1; then git worktree add ../prev HEAD~1; fi`
  3. `gh release download "$SYNCER_VERSION" -R "$CODE_REPO" -p syncer-linux-amd64`, with `GH_TOKEN: ${{ secrets.CODE_REPO_TOKEN || github.token }}`.
  4. `echo "$SYNCER_SHA256  syncer-linux-amd64" | sha256sum -c` and `chmod +x`.
  5. `./syncer-linux-amd64 sync -data . $( [ -d ../prev ] && echo -prev ../prev )`, with env from the secrets `GOOGLE_EMAIL`, `GOOGLE_APP_PASSWORD`, `MIRROR_CALENDAR_ID` (was the three OAuth secrets before 2026-11-28).
  6. `if: github.event_name == 'schedule'`: `./syncer-linux-amd64 stale -data .`

`ROUTINE.md` must contain these sections, written as direct instructions to the routine (exact wording is the builder's call; the rules are fixed by the spec):
- **Steps 1-5** from spec "Claude routine → Prompt responsibilities".
- **Job lifecycle:**
  - the request/job comparison;
  - `request_hash` = hex SHA-256 of the request file bytes (`sha256sum requests/<id>.md`);
  - when to use `failed`;
  - `assumptions`.
- **Due rule**, copied from spec "Jobs".
- **Event rules:**
  - ID format `<job-id>:<source-key>`, and reuse existing IDs;
  - merge, don't replace: keep past events, and remove future ones only when the source drops them;
  - the schema, with the spec's example;
  - all-day `end` is exclusive.
- **Interpretation is per job:** when interpreting a request, the routine decides and writes into the job's `## Interpretation`:
  - what to look for;
  - which sources to use (official structured APIs first, then web search);
  - the `source-key` scheme;
  - how far ahead to look;
  - the cadence and default reminders.

  Every later run follows the job's own interpretation (spec "Jobs").
- **No topic-specific rules:** `ROUTINE.md` must not name any particular site, API, topic or request. The owner's examples (contests, anime, a game release, a daily check) illustrate kinds of requests and are not rules. A request on a new topic must work with no change to `ROUTINE.md`.
- **Validation:** the R7 outcome. Either "download `syncer-linux-amd64` from release `<version>` of `<CODE_REPO>` and run `./syncer-linux-amd64 validate -data .`, fixing every ERROR before committing", or "validation runs in the syncer; skip".
- **Pushing rule:** fetch, `git rebase origin/main`, push, retry up to 3 times.
- **Never:** edit `requests/`, `manual.json`, `overrides.json`, `cancelled.json`, `ROUTINE.md`, `schema_version` or `.github/`.

- [ ] **Step 1: Lint the workflows.** Run `go run github.com/rhysd/actionlint/cmd/actionlint@latest .github/workflows/release.yml datarepo/.github/workflows/mirror.yml`. Expect no output.
- [ ] **Step 2: Check the template.** Run `go run ./cmd/syncer validate -data datarepo`. Expect exit 0 and no output.
- [ ] **Step 3: Commit** `feat: release workflow, data repo template and ROUTINE.md`.
- [ ] **Step 4: Publish v0.1.0.** Push the code repo to GitHub, then run `git tag v0.1.0 && git push --tags`. Expected: the release has both assets. Copy the checksum from `syncer-linux-amd64.sha256`.
- [ ] **Step 5: Populate the data repo.**
  1. Copy `datarepo/` into the data repo and `mirrorrepo/` into `calendar-mirror`.
  2. Fill in `DATA_REPO`, `SYNCER_VERSION`, `SYNCER_SHA256` and `CODE_REPO` in `mirror.yml`, and `MIRROR_REPO` in `notify-mirror.yml`.
  3. Add the deploy key (public half on the data repo, read-only; private half as `DATA_DEPLOY_KEY` in `calendar-mirror`), the Google secrets `GOOGLE_EMAIL`, `GOOGLE_APP_PASSWORD` and `MIRROR_CALENDAR_ID` **to `calendar-mirror`**, and `MIRROR_DISPATCH_TOKEN` to the data repo. Add `CODE_REPO_TOKEN` (a fine-grained, read-only "Contents" token for the code repo) only if the code repo is private.
  4. Commit and push to `main` following the pushing rule.

  Expected: the `mirror` workflow run is green and prints `inserted=0 updated=0 deleted=0 unchanged=0`.
- [ ] **Step 6: Point the routine at `ROUTINE.md`.** Replace the Task 1 probe prompt with: "Read `ROUTINE.md` in the repository and follow it exactly." Turn on the daily schedule, early morning Cairo time.
- [ ] **Step 7: R4.** Run the routine once by hand. Expected: its push triggers a `mirror` run, visible in the Actions tab with the routine's commit SHA. Record R4 in the risk log.
- [ ] **Step 8: R7.** Check the routine's run log for the validate step. Expected: it downloaded and ran `syncer validate`, or it recorded why it couldn't. Record R7, and if it failed, change `ROUTINE.md`'s validation section to "skip".
- [ ] **Step 9: Commit** the risk-log update: `docs: record R4 and R7`.

---

### Task 12: End-to-end acceptance on the owner's phone (R5)

The owner does this manually and records each result in `risk-log.md` under "Acceptance". These checks are the spec's success criteria and its first two anti-goals.

**Files:**
- Modify: `docs/superpowers/verification/risk-log.md`

- [ ] **Step 1: Manual event reaches the phone (R5).** In the data repo, add to `manual.json` a timed event 15 minutes from now with `reminders: [5]`, and push. Expected: the workflow is green within 10 minutes of the push, the event shows in the Google Calendar phone app under "Super Duper", and the phone rings 5 minutes before start.
- [ ] **Step 2: Requests of each kind.** The owner writes one request file per kind in spec "Success". Use real needs the owner has today; the spec's examples are fine but not required. Name the files with IDs that follow the spec (slug + 4-character suffix):
  - a structured feed;
  - a watch-list of a series;
  - a fuzzy one-shot watch;
  - a fixed recurring reminder.

  Push, then fire the API trigger. Expected:
  - each request gets a `jobs/` file whose `## Interpretation` names its sources, `source-key` scheme, horizon and cadence, with assumptions where the request was ambiguous;
  - the recurring reminder becomes one event with an `rrule` and `tz`;
  - `syncer validate` passes in the workflow;
  - the events show on the phone, and the recurring one rings at its time the next day.
- [ ] **Step 3: A request unlike the examples.** The owner writes a request on a topic none of the earlier requests touch (for example, a local event, a product restock, or a public holiday). No code or `ROUTINE.md` change is allowed. Push and fire the trigger. Expected: a sensible interpretation, events on the phone or a clear `last_error` explaining why none exist yet. If it fails because `ROUTINE.md` assumes a topic, fix `ROUTINE.md` to remove the assumption and repeat this step.
- [ ] **Step 4: Cancel sticks (anti-goal 1).** Add one Claude-made event ID from Step 2 to `cancelled.json` and push. Expected: it disappears from the phone. Fire the trigger again. Expected: it does not come back.
- [ ] **Step 5: Edit sticks (anti-goal 2).** Add `{"<another Claude-made event id>": {"reminders": [60]}}` to `overrides.json` and push. Fire the trigger. Expected: the phone still shows a 60-minute reminder.
- [ ] **Step 5b: Phone edits are overwritten.** On the phone, change one occurrence of the recurring event from Step 2 (for example its time), then push any change to the data repo. Expected: after the run, the series is intact and that occurrence is back to the data repo's version.
- [ ] **Step 5c: Bulk first sync.** Add about 100 throwaway manual events at once and push. Expected: the run finishes green (rate-limit retries may slow it down). Then remove them and push. Expected: they disappear from the phone.
- [ ] **Step 6: Stale alert.** Disable the routine's schedule for 2 days. Expected: a `schedule` run of `mirror` fails, and GitHub notifies the owner by email or in the GitHub mobile app. Re-enable the schedule.
- [ ] **Step 7: Login lifetime (R5).** Record today's date. On or after 2026-12-05, check that a `mirror` run still succeeds, which means the app-password login still works after a week. Record the result.
- [ ] **Step 8: Commit** `docs: record end-to-end acceptance and R5`.

---

## Next: Plan 2

Plan 2 (to be written after Plan 1 passes Task 12) builds the Wails v3 desktop app on top of `model`, `repo`, `merge` and `validate`:
- R1 spike first;
- git sync using the pushing rule;
- the API trigger with debounce and the daily cap;
- the calendar UI and jobs panel;
- the MCP server with a bearer token and `Host`/`Origin` checks;
- the desktop notifier, last;
- the `ROUTINE.md`/`schema_version` change warning.
