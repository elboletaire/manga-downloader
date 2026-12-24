// Command pal moves one release through the AltStore PAL steps (the
// altstore-pal skill). The AltStore PAL workflow runs it with its secrets.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/asc"
	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

const usage = `usage: pal <command> [flags]

  plan [-tag vX.Y.Z] [-force] [-stop] [-dry-run]      what the workflow needs next (GitHub only)
  uploaded -tag vX.Y.Z [-build N] [-mark] [-dry-run]  whether App Store Connect has the build
  uploaded -tag vX.Y.Z -sent [-build N] [-dry-run]    the upload was sent; no App Store Connect call
  hold -tag vX.Y.Z -reason TEXT [-dry-run]            hold the hourly passes, comment once
  reconcile -tag vX.Y.Z [-submit] [-dry-run]          one pass over the release
`

// lastManual is the last release finished by hand: runs that name no tag take
// only newer ones.
const lastManual = "v30.0.1"

// config is what a command runs with. main fills it from the environment; the
// tests point the URLs at httptest servers.
type config struct {
	getenv         func(string) string
	stdout, stderr io.Writer
	githubURL      string // empty means api.github.com
	ascURL         string // empty means App Store Connect's API
	http           *http.Client
	attach         FetchAttach      // nil runs scripts/ios-pal.sh
	now            func() time.Time // nil means time.Now
	after          string           // the floor a run without a tag plans above; "" means lastManual
}

var tagRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// kv is one output of a command, written as key=value to $GITHUB_OUTPUT.
type kv struct{ key, value string }

func main() {
	cfg := config{getenv: os.Getenv, stdout: os.Stdout, stderr: os.Stderr}
	os.Exit(run(context.Background(), os.Args[1:], cfg))
}

func run(ctx context.Context, args []string, cfg config) int {
	commands := map[string]func(context.Context, []string, config) int{
		"plan":      plan,
		"uploaded":  uploaded,
		"hold":      hold,
		"reconcile": reconcileCmd,
	}
	if len(args) == 0 {
		fmt.Fprint(cfg.stderr, usage)
		return 2
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprint(cfg.stderr, usage)
		return 2
	}
	return cmd(ctx, args[1:], cfg)
}

func plan(ctx context.Context, args []string, cfg config) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(cfg.stderr)
	tag := fs.String("tag", "", "release tag vX.Y.Z (default: the newest release after "+lastManual+")")
	force := fs.Bool("force", false, "clear the hold")
	stop := fs.Bool("stop", false, "hold the release until the next run by hand; wins over -force")
	dryRun := fs.Bool("dry-run", false, "edit nothing; report as if -force or -stop had edited the release")
	if err := fs.Parse(args); err != nil || (*tag != "" && !tagRe.MatchString(*tag)) {
		return badTag(cfg, *tag, err)
	}
	gh, err := newGitHub(cfg, *dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	out, err := planFor(ctx, gh, cfg, *tag, *force, *stop, *dryRun)
	if err != nil {
		var hard hardError
		if errors.As(err, &hard) || !checklist.IsTransient(err) {
			return fatal(cfg, err)
		}
		fmt.Fprintln(cfg.stderr, "pal: warning:", err, "; the next run retries")
		out = emptyPlan()
	}
	if err := writeOutputs(cfg, out); err != nil {
		return fatal(cfg, err)
	}
	return 0
}

// planFor finds the release to plan: the one named by tag, or else the newest
// release after the floor, which closes the PAL issues of the older ones. It
// then plans the release from its state line.
func planFor(ctx context.Context, gh *checklist.GitHub, cfg config, tag string, force, stop, dryRun bool) ([]kv, error) {
	log := logTo(cfg.stderr)
	var body string
	var assets []string
	if tag == "" {
		after := cfg.after
		if after == "" {
			after = lastManual
		}
		newest, notes, files, err := gh.Newest(ctx, after)
		if err != nil {
			return nil, err
		}
		if newest == "" {
			return emptyPlan(), nil
		}
		if err := closeReplaced(ctx, gh, newest, log); err != nil {
			return nil, hardError{err}
		}
		tag, body, assets = newest, notes, files
	} else {
		notes, files, prerelease, err := gh.Release(ctx, tag)
		if err != nil {
			return nil, err
		}
		if prerelease {
			return emptyPlan(), nil
		}
		body, assets = notes, files
	}
	st, ok := checklist.ReadState(body, tag)
	if !ok {
		fmt.Fprintf(cfg.stderr, "::warning::the pal-state line in %s's release notes can't be read, so nothing runs\n", tag)
		return emptyPlan(), nil
	}
	if stop {
		if !dryRun {
			err := gh.EditRelease(ctx, tag, func(notes string) string {
				cur, ok := checklist.ReadState(notes, tag)
				if !ok {
					return notes
				}
				// the hold being replaced forgets its comment, as a resume would
				hold := cur.Hold
				cur.Notified = slices.DeleteFunc(cur.Notified, func(k string) bool { return k == hold })
				cur.Hold = "stopped"
				return checklist.WriteState(notes, tag, cur)
			})
			if err != nil {
				return nil, err
			}
		}
		return nothingFor(tag), nil
	}
	if st.Hold != "" && force {
		hold := st.Hold
		if !dryRun {
			err := gh.EditRelease(ctx, tag, func(notes string) string {
				cur, ok := checklist.ReadState(notes, tag)
				if !ok {
					return notes
				}
				cur.Notified = slices.DeleteFunc(cur.Notified, func(k string) bool { return k == hold })
				cur.Hold = ""
				return checklist.WriteState(notes, tag, cur)
			})
			if err != nil {
				return nil, err
			}
		}
		st.Hold = ""
	}
	if st.Hold != "" || st.Done(checklist.StepWebsite) {
		return nothingFor(tag), nil
	}
	upload := !st.Done(checklist.StepUpload) && slices.Contains(assets, "manga-downloader-ios-"+tag+".ipa")
	return []kv{{"tag", tag}, {"version", strings.TrimPrefix(tag, "v")}, {"upload", fmt.Sprint(upload)}, {"reconcile", "true"}}, nil
}

// hardError is a failure that fails the plan even when it is transient: the
// plan doesn't go on without the closing it asked for.
type hardError struct{ err error }

func (e hardError) Error() string { return e.err.Error() }
func (e hardError) Unwrap() error { return e.err }

// closeReplaced closes the PAL issues of the releases older than newest. A
// refused write is logged as what the dry run would have done.
func closeReplaced(ctx context.Context, gh *checklist.GitHub, newest string, log logger) error {
	comment := "Replaced by " + newest + ": AltStore PAL can skip versions."
	err := gh.CloseOpen(ctx, comment, func(tag string) bool {
		return older(strings.TrimPrefix(tag, "v"), strings.TrimPrefix(newest, "v"))
	})
	if refused(err) {
		log("would: close the AltStore PAL issues of older releases")
		return nil
	}
	return err
}

// emptyPlan is what plan writes when there is nothing to do.
func emptyPlan() []kv {
	return []kv{{"tag", ""}, {"version", ""}, {"upload", "false"}, {"reconcile", "false"}}
}

// nothingFor is the plan of a release that runs no step now: its tag and
// version, and both booleans false.
func nothingFor(tag string) []kv {
	return []kv{{"tag", tag}, {"version", strings.TrimPrefix(tag, "v")}, {"upload", "false"}, {"reconcile", "false"}}
}

// uploaded asks whether App Store Connect lists the build. A transient error
// writes exists=unknown and exits 0. -sent records the upload without asking.
func uploaded(ctx context.Context, args []string, cfg config) int {
	fs := flag.NewFlagSet("uploaded", flag.ContinueOnError)
	fs.SetOutput(cfg.stderr)
	tag := fs.String("tag", "", "release tag vX.Y.Z")
	build := fs.String("build", "", "build number to look for (default: any build of the version)")
	mark := fs.Bool("mark", false, "record the upload when the build exists")
	sent := fs.Bool("sent", false, "record the upload as sent, with -build when it has one")
	dryRun := fs.Bool("dry-run", false, "send no write")
	if err := fs.Parse(args); err != nil || !tagRe.MatchString(*tag) {
		return badTag(cfg, *tag, err)
	}
	if *sent {
		if *mark {
			return badTag(cfg, *tag, errors.New("-sent takes no -mark"))
		}
		return markSent(ctx, *tag, *build, *dryRun, cfg)
	}
	a, err := newASC(cfg, *dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	exists, err := buildExists(ctx, a, *tag, *build)
	if err != nil {
		if !asc.IsTransient(err) {
			return fatal(cfg, err)
		}
		fmt.Fprintln(cfg.stderr, "pal: warning:", err, "; the next run retries")
		if err := writeOutputs(cfg, []kv{{"exists", "unknown"}}); err != nil {
			return fatal(cfg, err)
		}
		return 0
	}
	// exists is written before the marking, so a failed mark still tells the job.
	if err := writeOutputs(cfg, []kv{{"exists", fmt.Sprint(exists)}}); err != nil {
		return fatal(cfg, err)
	}
	if !*mark || !exists {
		return 0
	}
	gh, err := newGitHub(cfg, *dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	o := outcome{steps: []string{checklist.StepUpload}}
	if _, err := save(ctx, gh, *tag, o, logTo(cfg.stderr)); err != nil {
		return fatal(cfg, err)
	}
	return 0
}

// buildExists reports whether App Store Connect lists a build of the version,
// with the build number when one is given.
func buildExists(ctx context.Context, a *asc.Client, tag, build string) (bool, error) {
	appID, err := a.AppID(ctx, bundleID)
	if err != nil {
		return false, err
	}
	builds, err := a.Builds(ctx, appID, strings.TrimPrefix(tag, "v"))
	if err != nil {
		return false, err
	}
	for _, b := range builds {
		if build == "" || sameNumber(b.Number, build) {
			return true, nil
		}
	}
	return false, nil
}

// markSent records the upload and the build as sent, without asking Apple.
// The build defaults to the version's number, which resign builds by default.
func markSent(ctx context.Context, tag, build string, dryRun bool, cfg config) int {
	if build == "" {
		build = strings.TrimPrefix(tag, "v")
	}
	gh, err := newGitHub(cfg, dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	o := outcome{steps: []string{checklist.StepUpload}, sent: &checklist.Sent{Build: build, At: clockOf(cfg)()}}
	if _, err := save(ctx, gh, tag, o, logTo(cfg.stderr)); err != nil {
		return fatal(cfg, err)
	}
	return 0
}

func hold(ctx context.Context, args []string, cfg config) int {
	fs := flag.NewFlagSet("hold", flag.ContinueOnError)
	fs.SetOutput(cfg.stderr)
	tag := fs.String("tag", "", "release tag vX.Y.Z")
	reason := fs.String("reason", "", "why the passes stop")
	dryRun := fs.Bool("dry-run", false, "send no write")
	if err := fs.Parse(args); err != nil || !tagRe.MatchString(*tag) || *reason == "" {
		return badTag(cfg, *tag, err)
	}
	gh, err := newGitHub(cfg, *dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	text := fmt.Sprintf("the AltStore PAL pass is on hold: %s. The hourly passes stop until it is fixed; run AltStore PAL by hand to go on. See the [altstore-pal skill](%s).",
		*reason, fmt.Sprintf(skillURL, cfg.getenv("GITHUB_REPOSITORY")))
	o := outcome{alert: newAlert(ownerOf(cfg), "hold:"+*reason, text, true)}
	if _, err := save(ctx, gh, *tag, o, logTo(cfg.stderr)); err != nil {
		return fatal(cfg, err)
	}
	return 0
}

func reconcileCmd(ctx context.Context, args []string, cfg config) int {
	fs := flag.NewFlagSet("reconcile", flag.ContinueOnError)
	fs.SetOutput(cfg.stderr)
	tag := fs.String("tag", "", "release tag vX.Y.Z")
	submit := fs.Bool("submit", false, "send the version to review when it is ready")
	dryRun := fs.Bool("dry-run", false, "send no write, and fetch no package")
	if err := fs.Parse(args); err != nil || !tagRe.MatchString(*tag) {
		return badTag(cfg, *tag, err)
	}
	repo := cfg.getenv("GITHUB_REPOSITORY")
	gh, err := newGitHub(cfg, *dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	a, err := newASC(cfg, *dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	attach := cfg.attach
	if attach == nil {
		attach = scriptAttach(cfg, repo)
	}
	r := &reconciler{
		asc:     a,
		gh:      gh,
		attach:  attach,
		dryRun:  *dryRun,
		owner:   ownerOf(cfg),
		skill:   fmt.Sprintf(skillURL, repo),
		log:     logTo(cfg.stderr),
		tag:     *tag,
		version: strings.TrimPrefix(*tag, "v"),
		now:     clockOf(cfg),
	}
	return r.run(ctx, *submit)
}

func newGitHub(cfg config, dryRun bool) (*checklist.GitHub, error) {
	token, repo := cfg.getenv("GITHUB_TOKEN"), cfg.getenv("GITHUB_REPOSITORY")
	if token == "" || repo == "" {
		return nil, errors.New("GITHUB_TOKEN and GITHUB_REPOSITORY are required")
	}
	url := cfg.githubURL
	if url == "" {
		url = "https://api.github.com"
	}
	return &checklist.GitHub{BaseURL: url, Repo: repo, Token: token, DryRun: dryRun, HTTP: cfg.http}, nil
}

// newASC builds the App Store Connect client. Its own errors name the key
// file, which the logs don't print, so the reason is replaced.
func newASC(cfg config, dryRun bool) (*asc.Client, error) {
	keyID, issuer, keyPath := cfg.getenv("ASC_KEY_ID"), cfg.getenv("ASC_ISSUER_ID"), cfg.getenv("ASC_KEY_PATH")
	if keyID == "" || issuer == "" || keyPath == "" {
		return nil, errors.New("ASC_KEY_ID, ASC_ISSUER_ID and ASC_KEY_PATH are required")
	}
	client, err := asc.New(asc.Config{
		BaseURL:  cfg.ascURL,
		KeyID:    keyID,
		IssuerID: issuer,
		KeyPath:  keyPath,
		DryRun:   dryRun,
		HTTP:     cfg.http,
	})
	if err != nil {
		return nil, errors.New("loading the App Store Connect key failed")
	}
	return client, nil
}

// ownerOf is the part of GITHUB_REPOSITORY before the slash.
func ownerOf(cfg config) string {
	owner, _, _ := strings.Cut(cfg.getenv("GITHUB_REPOSITORY"), "/")
	return owner
}

// writeOutputs appends key=value lines to $GITHUB_OUTPUT, or prints them when
// it isn't set.
func writeOutputs(cfg config, out []kv) error {
	var b strings.Builder
	for _, o := range out {
		fmt.Fprintf(&b, "%s=%s\n", o.key, o.value)
	}
	path := cfg.getenv("GITHUB_OUTPUT")
	if path == "" {
		_, err := io.WriteString(cfg.stdout, b.String())
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, b.String())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// scriptAttach fetches the package through scripts/ios-pal.sh and attaches it
// to the release, as a person would by hand. The script runs from the
// repository root.
func scriptAttach(cfg config, repo string) FetchAttach {
	return func(ctx context.Context, adpID, tag string) error {
		dir, err := os.MkdirTemp("", "pal-adp-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		adp := filepath.Join(dir, "adp")
		if err := runScript(ctx, cfg, "fetch", adpID, adp); err != nil {
			return err
		}
		args := []string{"attach", tag, adp}
		if repo != "" {
			args = append(args, "--repo", repo)
		}
		return runScript(ctx, cfg, args...)
	}
}

func runScript(ctx context.Context, cfg config, args ...string) error {
	cmd := exec.CommandContext(ctx, "scripts/ios-pal.sh", args...)
	cmd.Stdout = cfg.stdout
	cmd.Stderr = cfg.stderr
	// gh reads GH_TOKEN; the workflow's token is the one it needs.
	cmd.Env = append(os.Environ(), "GH_TOKEN="+cfg.getenv("GITHUB_TOKEN"))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ios-pal.sh %s: %w", args[0], err)
	}
	return nil
}

func logTo(w io.Writer) logger {
	return func(format string, args ...any) {
		fmt.Fprintf(w, format+"\n", args...)
	}
}

func badTag(cfg config, tag string, err error) int {
	if err == nil {
		err = fmt.Errorf("tag %q is not vX.Y.Z", tag)
	}
	fmt.Fprintln(cfg.stderr, "pal:", err)
	return 2
}

func fatal(cfg config, err error) int {
	fmt.Fprintln(cfg.stderr, "pal:", err)
	return 1
}

// clockOf returns the command's clock, time.Now unless a test sets one.
func clockOf(cfg config) func() time.Time {
	if cfg.now == nil {
		return time.Now
	}
	return cfg.now
}
