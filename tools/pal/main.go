// Command pal moves one release through the AltStore PAL steps (the altstore-pal
// skill). The AltStore PAL workflow runs it with its environment's secrets.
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

	"github.com/elboletaire/manga-downloader/tools/pal/internal/asc"
	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

const usage = `usage: pal <command> [flags]

  plan [-tag vX.Y.Z] [-force]                         what the workflow needs next (GitHub only)
  uploaded -tag vX.Y.Z [-build N] [-mark] [-dry-run]  whether App Store Connect has the build
  hold -tag vX.Y.Z -reason TEXT [-dry-run]            hold the hourly passes, comment once
  reconcile -tag vX.Y.Z [-submit] [-dry-run]          one pass over the release
`

// config is what a command runs with. main fills it from the environment; the
// tests point the URLs at httptest servers.
type config struct {
	getenv         func(string) string
	stdout, stderr io.Writer
	githubURL      string // empty means api.github.com
	ascURL         string // empty means App Store Connect's API
	http           *http.Client
	attach         FetchAttach // nil runs scripts/ios-pal.sh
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
	tag := fs.String("tag", "", "release tag vX.Y.Z (default: the newest open checklist)")
	force := fs.Bool("force", false, "clear the hold")
	if err := fs.Parse(args); err != nil || (*tag != "" && !tagRe.MatchString(*tag)) {
		return badTag(cfg, *tag, err)
	}
	gh, err := newGitHub(cfg, false)
	if err != nil {
		return fatal(cfg, err)
	}
	var iss *checklist.Issue
	if *tag == "" {
		iss, err = gh.Pending(ctx)
	} else {
		iss, err = gh.ForTag(ctx, *tag)
	}
	if err != nil {
		return fatal(cfg, err)
	}
	out, err := planOutputs(ctx, gh, iss, *force)
	if err != nil {
		return fatal(cfg, err)
	}
	if err := writeOutputs(cfg, out); err != nil {
		return fatal(cfg, err)
	}
	return 0
}

// planOutputs says what the workflow runs next. A hold makes both booleans
// false until -force clears it. An issue without a readable PAL section counts
// as no issue.
func planOutputs(ctx context.Context, gh *checklist.GitHub, iss *checklist.Issue, force bool) ([]kv, error) {
	out := []kv{{"tag", ""}, {"version", ""}, {"issue", ""}, {"upload", "false"}, {"reconcile", "false"}}
	if iss == nil {
		return out, nil
	}
	boxes, st, ok := checklist.Parse(iss.Body)
	if !ok {
		return out, nil
	}
	if st.Hold != "" && force {
		err := gh.Edit(ctx, iss.Number, func(body string) string {
			_, st, ok := checklist.Parse(body)
			if !ok {
				return body
			}
			st.Hold = ""
			return checklist.SetState(body, st)
		})
		if err != nil {
			return nil, err
		}
		st.Hold = ""
	}
	out[0].value = iss.Tag
	out[1].value = strings.TrimPrefix(iss.Tag, "v")
	out[2].value = fmt.Sprint(iss.Number)
	if st.Hold != "" {
		return out, nil
	}
	upload := false
	if !boxes[checklist.BoxUpload] {
		_, assets, _, err := gh.Release(ctx, iss.Tag)
		if err != nil {
			return nil, err
		}
		upload = slices.Contains(assets, "manga-downloader-ios-"+iss.Tag+".ipa")
	}
	pending := false
	for _, box := range []string{checklist.BoxUpload, checklist.BoxSubmit, checklist.BoxAttach, checklist.BoxWebsite} {
		pending = pending || !boxes[box]
	}
	out[3].value = fmt.Sprint(upload)
	out[4].value = fmt.Sprint(pending)
	return out, nil
}

func uploaded(ctx context.Context, args []string, cfg config) int {
	fs := flag.NewFlagSet("uploaded", flag.ContinueOnError)
	fs.SetOutput(cfg.stderr)
	tag := fs.String("tag", "", "release tag vX.Y.Z")
	build := fs.String("build", "", "build number to look for (default: any build of the version)")
	mark := fs.Bool("mark", false, "tick the upload box when the build exists")
	dryRun := fs.Bool("dry-run", false, "send no write")
	if err := fs.Parse(args); err != nil || !tagRe.MatchString(*tag) {
		return badTag(cfg, *tag, err)
	}
	a, err := newASC(cfg, *dryRun)
	if err != nil {
		return fatal(cfg, err)
	}
	appID, err := a.AppID(ctx, bundleID)
	if err != nil {
		return fatal(cfg, err)
	}
	builds, err := a.Builds(ctx, appID, strings.TrimPrefix(*tag, "v"))
	if err != nil {
		return fatal(cfg, err)
	}
	exists := false
	for _, b := range builds {
		if *build == "" || b.Number == *build {
			exists = true
			break
		}
	}
	if *mark && exists {
		gh, err := newGitHub(cfg, *dryRun)
		if err != nil {
			return fatal(cfg, err)
		}
		iss, err := loadChecklist(ctx, gh, *tag)
		if err != nil {
			return fatal(cfg, err)
		}
		o := outcome{ticks: []string{checklist.BoxUpload}, status: "uploaded, Apple is processing the build"}
		if err := save(ctx, gh, iss.Number, o, logTo(cfg.stderr)); err != nil {
			return fatal(cfg, err)
		}
	}
	if err := writeOutputs(cfg, []kv{{"exists", fmt.Sprint(exists)}}); err != nil {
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
	iss, err := loadChecklist(ctx, gh, *tag)
	if err != nil {
		return fatal(cfg, err)
	}
	o := outcome{alert: newAlert(ownerOf(cfg), "hold:"+*reason,
		fmt.Sprintf("the AltStore PAL pass is on hold: %s. The hourly passes stop until it is fixed; run AltStore PAL by hand to go on.", *reason), true)}
	if err := save(ctx, gh, iss.Number, o, logTo(cfg.stderr)); err != nil {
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

func newASC(cfg config, dryRun bool) (*asc.Client, error) {
	return asc.New(asc.Config{
		BaseURL:  cfg.ascURL,
		KeyID:    cfg.getenv("ASC_KEY_ID"),
		IssuerID: cfg.getenv("ASC_ISSUER_ID"),
		KeyPath:  cfg.getenv("ASC_KEY_PATH"),
		DryRun:   dryRun,
		HTTP:     cfg.http,
	})
}

// ownerOf is the part of GITHUB_REPOSITORY before the slash, the one @-mentioned.
func ownerOf(cfg config) string {
	owner, _, _ := strings.Cut(cfg.getenv("GITHUB_REPOSITORY"), "/")
	return owner
}

// writeOutputs appends key=value lines to $GITHUB_OUTPUT, or prints them when it
// isn't set.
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

// scriptAttach fetches the package through scripts/ios-pal.sh and attaches it to
// the release, as a person would by hand. The script runs from the repository root.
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
