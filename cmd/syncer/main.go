// Command syncer validates the data repo and mirrors its merged view into the
// dedicated Google calendar. It runs in the data repo's GitHub Actions workflow.
//
//	syncer validate -data DIR [-prev DIR]
//	syncer sync     -data DIR [-prev DIR]
//	syncer stale    -data DIR
//	syncer setup    -client-id ID -client-secret SECRET
//	syncer version
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"superduper/internal/gcal"
	"superduper/internal/health"
	"superduper/internal/merge"
	"superduper/internal/repo"
	"superduper/internal/validate"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// Exit codes.
const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

var syncEnv = []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REFRESH_TOKEN", "MIRROR_CALENDAR_ID"}

func main() {
	newAPI := func(ctx context.Context) (gcal.API, error) {
		return gcal.NewAPI(ctx, os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"), os.Getenv("GOOGLE_REFRESH_TOKEN"))
	}
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, newAPI, os.Stdout, os.Stderr, time.Now()))
}

// run is main without globals, so it can be tested.
func run(ctx context.Context, args []string, getenv func(string) string,
	newAPI func(ctx context.Context) (gcal.API, error), stdout, stderr io.Writer, now time.Time) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: syncer validate|sync|stale|setup|version [flags]")
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", ".", "data repo checkout")
	prev := fs.String("prev", "", "checkout of the previous commit (optional)")
	clientID := fs.String("client-id", "", "Google OAuth client ID (setup)")
	clientSecret := fs.String("client-secret", "", "Google OAuth client secret (setup)")
	if err := fs.Parse(rest); err != nil {
		return exitUsage
	}

	switch cmd {
	case "version":
		fmt.Fprintln(stdout, version)
		return exitOK

	case "validate":
		report, _, code := check(*data, *prev, now, stdout, stderr)
		if code != exitOK {
			return code
		}
		fmt.Fprint(stdout, report.String())
		if report.HasErrors() {
			return exitFail
		}
		return exitOK

	case "sync":
		for _, k := range syncEnv {
			if getenv(k) == "" {
				fmt.Fprintf(stderr, "missing environment variable %s\n", k)
				return exitUsage
			}
		}
		report, cur, code := check(*data, *prev, now, stdout, stderr)
		if code != exitOK {
			return code
		}
		fmt.Fprint(stdout, report.String())
		if report.HasErrors() {
			fmt.Fprintln(stdout, "validation failed; nothing was written to Google")
			return exitFail
		}
		api, err := newAPI(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "google client: %v\n", err)
			return exitFail
		}
		calID := getenv("MIRROR_CALENDAR_ID")
		if err := gcal.CheckMirror(ctx, api, calID); err != nil {
			fmt.Fprintf(stderr, "sync: %v\n", err)
			return exitFail
		}
		res, err := gcal.Reconcile(ctx, api, calID, merge.View(cur))
		for _, w := range res.Warnings {
			fmt.Fprintln(stdout, "WARNING "+w)
		}
		fmt.Fprintf(stdout, "inserted=%d updated=%d deleted=%d unchanged=%d\n",
			res.Inserted, res.Updated, res.Deleted, res.Unchanged)
		if err != nil {
			fmt.Fprintf(stderr, "sync: %v\n", err)
			return exitFail
		}
		return exitOK

	case "stale":
		cur, err := repo.Load(os.DirFS(*data))
		if err != nil {
			fmt.Fprintf(stderr, "load %s: %v\n", *data, err)
			return exitFail
		}
		stale := health.StaleJobs(cur, now)
		for _, id := range stale {
			fmt.Fprintf(stdout, "stale job: %s (last run older than its cadence + %s)\n", id, health.Slack)
		}
		if len(stale) > 0 {
			return exitFail
		}
		return exitOK

	case "setup":
		if *clientID == "" || *clientSecret == "" {
			fmt.Fprintln(stderr, "setup needs -client-id and -client-secret")
			return exitUsage
		}
		if err := runSetup(ctx, *clientID, *clientSecret, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "setup: %v\n", err)
			return exitFail
		}
		return exitOK

	default:
		fmt.Fprintf(stderr, "unknown command %q\n", cmd)
		return exitUsage
	}
}

// check loads and validates the data repo (and the previous commit, if given).
func check(data, prev string, now time.Time, stdout, stderr io.Writer) (validate.Report, *repo.Snapshot, int) {
	cur, err := repo.Load(os.DirFS(data))
	if err != nil {
		fmt.Fprintf(stderr, "load %s: %v\n", data, err)
		return validate.Report{}, nil, exitFail
	}
	var before *repo.Snapshot
	if prev != "" {
		if before, err = repo.Load(os.DirFS(prev)); err != nil {
			fmt.Fprintf(stderr, "load %s: %v\n", prev, err)
			return validate.Report{}, nil, exitFail
		}
	}
	return validate.Validate(cur, before, now), cur, exitOK
}
