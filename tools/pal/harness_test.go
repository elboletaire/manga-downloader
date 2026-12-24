package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/asc"
	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

const (
	testRepo      = "elboletaire/manga-downloader"
	testTag       = "v30.0.1"
	testReleaseID = 42
)

// testNow is the clock every test starts from; the harness moves it.
var testNow = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

// harness wires the real clients to httptest servers: a fake App Store Connect
// and a fake GitHub that record every request.
type harness struct {
	t         *testing.T
	gh        *fakeGH
	asc       *fakeASC
	ghURL     string
	ascURL    string
	env       map[string]string
	after     string // the floor a run without a tag plans above; "" is the built-in one
	out       bytes.Buffer
	attached  []string // "adpID tag" of each attach call
	attachErr error
	now       time.Time
	r         *reconciler
}

func newHarness(t *testing.T, dry bool) *harness {
	t.Helper()
	h := &harness{t: t, now: testNow, after: "v30.0.0"}
	h.gh = &fakeGH{t: t, releaseBody: "## Notes\n- A fix."}
	h.asc = &fakeASC{t: t, locs: map[string][]*fakeLoc{}, pkgs: map[string]string{}}
	ghSrv := httptest.NewServer(h.gh)
	t.Cleanup(ghSrv.Close)
	ascSrv := httptest.NewServer(h.asc)
	t.Cleanup(ascSrv.Close)
	h.ghURL, h.ascURL = ghSrv.URL, ascSrv.URL
	h.env = map[string]string{
		"GITHUB_TOKEN":      "gh-secret",
		"GITHUB_REPOSITORY": testRepo,
		"ASC_KEY_ID":        "KEY1",
		"ASC_ISSUER_ID":     "ISS1",
		"ASC_KEY_PATH":      writeKey(t),
	}
	gh := &checklist.GitHub{BaseURL: ghSrv.URL, Repo: testRepo, Token: "gh-secret", DryRun: dry, HTTP: ghSrv.Client()}
	client, err := asc.New(asc.Config{BaseURL: ascSrv.URL, KeyID: "KEY1", IssuerID: "ISS1",
		KeyPath: h.env["ASC_KEY_PATH"], DryRun: dry, HTTP: ascSrv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	h.r = &reconciler{asc: client, gh: gh, attach: h.attachFn, dryRun: dry, owner: "elboletaire", now: h.clock,
		skill: fmt.Sprintf(skillURL, testRepo), log: logTo(&h.out), tag: testTag, version: "30.0.1"}
	return h
}

func (h *harness) attachFn(_ context.Context, adpID, tag string) error {
	h.attached = append(h.attached, adpID+" "+tag)
	return h.attachErr
}

func (h *harness) run(submit bool) int {
	return h.r.run(context.Background(), submit)
}

// config is the command configuration the same harness gives main's commands.
func (h *harness) config(stdout, stderr io.Writer) config {
	return config{
		getenv:    func(k string) string { return h.env[k] },
		stdout:    stdout,
		stderr:    stderr,
		githubURL: h.ghURL,
		ascURL:    h.ascURL,
		now:       h.clock,
		after:     h.after,
	}
}

// clock is the harness time, which a test moves by setting now.
func (h *harness) clock() time.Time { return h.now }

// body is the release notes of the test release, which carry the state line.
func (h *harness) body() string { return h.gh.releaseBody }

// state is the state line of the release, as the next command reads it.
func (h *harness) state() checklist.State {
	h.t.Helper()
	st, ok := checklist.ReadState(h.gh.releaseBody, testTag)
	if !ok {
		h.t.Fatalf("the state line can't be read:\n%s", h.gh.releaseBody)
	}
	return st
}

// setState writes st as the state line of the release.
func (h *harness) setState(st checklist.State) {
	h.gh.releaseBody = checklist.WriteState(h.gh.releaseBody, testTag, st)
}

// expectStatus fails unless the last status the pass logged reads text.
func (h *harness) expectStatus(text string) {
	h.t.Helper()
	last := ""
	for _, line := range strings.Split(h.out.String(), "\n") {
		if s, ok := strings.CutPrefix(line, "30.0.1: "); ok {
			last = s
		}
	}
	if last != text {
		h.t.Errorf("status = %q, want %q; log:\n%s", last, text, h.out.String())
	}
}

// expectTicks fails unless the release records exactly the named steps.
func (h *harness) expectTicks(steps ...string) {
	h.t.Helper()
	st := h.state()
	for _, step := range []string{checklist.StepUpload, checklist.StepAttach, checklist.StepWebsite} {
		if st.Done(step) != slices.Contains(steps, step) {
			h.t.Errorf("step %s done = %v, want %v (steps %v)", step, st.Done(step), !st.Done(step), st.Steps)
		}
	}
}

// expectComments fails unless exactly n messages reached the owner, the first
// containing want when given. An issue's opening body is the first message.
func (h *harness) expectComments(n int, want string) {
	h.t.Helper()
	if len(h.gh.comments) != n {
		h.t.Fatalf("messages = %d, want %d: %q", len(h.gh.comments), n, h.gh.comments)
	}
	if n > 0 && want != "" && !strings.Contains(h.gh.comments[0], want) {
		h.t.Errorf("message %q does not contain %q", h.gh.comments[0], want)
	}
}

// noAppleWrites fails if the pass sent App Store Connect any write.
func (h *harness) noAppleWrites() {
	h.t.Helper()
	if len(h.asc.writes) != 0 {
		h.t.Errorf("App Store Connect writes = %+v, want none", h.asc.writes)
	}
}

func writeKey(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "AuthKey.p8")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

// rawJSON writes v as the whole body, the way GitHub replies.
func rawJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errorReply(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"code": code, "detail": detail}}})
}

// fakeGH is the repository: the test release, the releases a test adds, the
// issues, and the calls made.
type fakeGH struct {
	t              *testing.T
	releaseBody    string // the test release's notes, which carry the state line
	assets         []string
	extra          []*fakeRelease // releases a test adds
	issues         []*fakeIssue
	comments       []string // what reached the owner: an issue's opening body, then each comment
	dispatched     []string
	writes         []string
	failPatch      bool // a release PATCH answers 500
	failComment    bool // a comment or an issue POST answers 500
	listStatus     int  // the release and issue listings answer this status when not 0
	issuesStatus   int  // the issue listing alone answers this status when not 0
	releaseStatus  int  // a release read answers this status when not 0
	dispatchStatus int  // the workflow dispatch answers this status when not 0
	reads          []string
}

// fakeRelease is one release of the fake repository.
type fakeRelease struct {
	id                int
	tag, body         string
	assets            []string
	draft, prerelease bool
}

// fakeIssue is one issue of the fake repository.
type fakeIssue struct {
	number    int
	title     string
	author    string
	state     string
	assignees []string
}

// addRelease adds a release of tag to the repository.
func (g *fakeGH) addRelease(tag string, draft, prerelease bool) *fakeRelease {
	rel := &fakeRelease{id: testReleaseID + len(g.extra) + 1, tag: tag, body: "notes of " + tag,
		draft: draft, prerelease: prerelease}
	g.extra = append(g.extra, rel)
	return rel
}

// releases lists every release, the test's own first.
func (g *fakeGH) releases() []*fakeRelease {
	first := &fakeRelease{id: testReleaseID, tag: testTag, body: g.releaseBody, assets: g.assets}
	return append([]*fakeRelease{first}, g.extra...)
}

func (rel *fakeRelease) json() map[string]any {
	var assets []map[string]string
	for _, a := range rel.assets {
		assets = append(assets, map[string]string{"name": a})
	}
	return map[string]any{"id": rel.id, "tag_name": rel.tag, "body": rel.body, "assets": assets,
		"draft": rel.draft, "prerelease": rel.prerelease}
}

func (is *fakeIssue) json() map[string]any {
	return map[string]any{"number": is.number, "title": is.title, "state": is.state,
		"user": map[string]any{"login": is.author}}
}

// issue returns the issue numbered n, or nil.
func (g *fakeGH) issue(n int) *fakeIssue {
	for _, is := range g.issues {
		if is.number == n {
			return is
		}
	}
	return nil
}

func (g *fakeGH) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	if r.Method == http.MethodGet {
		g.reads = append(g.reads, r.URL.Path)
	} else {
		g.writes = append(g.writes, r.Method+" "+r.URL.Path)
	}
	path := strings.TrimPrefix(r.URL.Path, "/repos/"+testRepo)
	var n, id int
	switch {
	case r.Method == http.MethodGet && path == "/releases":
		if g.listStatus != 0 {
			rawJSON(w, g.listStatus, map[string]string{"message": "down"})
			return
		}
		var list []map[string]any
		for _, rel := range g.releases() {
			list = append(list, rel.json())
		}
		rawJSON(w, 200, list)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/releases/tags/"):
		if g.releaseStatus != 0 {
			http.Error(w, "down", g.releaseStatus)
			return
		}
		tag := strings.TrimPrefix(path, "/releases/tags/")
		for _, rel := range g.releases() {
			if rel.tag == tag {
				rawJSON(w, 200, rel.json())
				return
			}
		}
		http.NotFound(w, r)
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/releases/"):
		if g.failPatch {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Sscanf(path, "/releases/%d", &id)
		text, _ := body["body"].(string)
		if id == testReleaseID {
			g.releaseBody = text
		}
		for _, rel := range g.extra {
			if rel.id == id {
				rel.body = text
			}
		}
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodGet && path == "/issues":
		if g.issuesStatus != 0 {
			rawJSON(w, g.issuesStatus, map[string]string{"message": "down"})
			return
		}
		if g.listStatus != 0 {
			rawJSON(w, g.listStatus, map[string]string{"message": "down"})
			return
		}
		state := r.URL.Query().Get("state")
		list := []map[string]any{}
		for _, is := range g.issues {
			if state == "all" || is.state == state {
				list = append(list, is.json())
			}
		}
		rawJSON(w, 200, list)
	case r.Method == http.MethodPost && path == "/issues":
		if g.failComment {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		title, _ := body["title"].(string)
		text, _ := body["body"].(string)
		var assignees []string
		for _, a := range body["assignees"].([]any) {
			assignees = append(assignees, a.(string))
		}
		is := &fakeIssue{number: len(g.issues) + 1, title: title, author: checklist.Author, state: "open", assignees: assignees}
		g.issues = append(g.issues, is)
		g.comments = append(g.comments, text)
		rawJSON(w, 201, is.json())
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/issues/"):
		_, _ = fmt.Sscanf(path, "/issues/%d", &n)
		is := g.issue(n)
		if is == nil {
			http.NotFound(w, r)
			return
		}
		if s, ok := body["state"].(string); ok {
			is.state = s
		}
		rawJSON(w, 200, is.json())
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/issues/") && strings.HasSuffix(path, "/comments"):
		if g.failComment {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		text, _ := body["body"].(string)
		g.comments = append(g.comments, text)
		rawJSON(w, 201, map[string]any{"id": len(g.comments)})
	case r.Method == http.MethodPost && path == "/actions/workflows/pages.yaml/dispatches":
		if g.dispatchStatus != 0 {
			http.Error(w, "down", g.dispatchStatus)
			return
		}
		ref, _ := body["ref"].(string)
		g.dispatched = append(g.dispatched, ref)
		w.WriteHeader(http.StatusNoContent)
	default:
		g.t.Errorf("unexpected GitHub request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

// fakeASC is an in-memory App Store Connect for one app, with the replies the
// client reads and the writes it records. The switches model Apple's behaviour
// the pass depends on.
type fakeASC struct {
	t              *testing.T
	builds         []fakeBuild // newest first
	versions       []*fakeVersion
	subs           []*fakeSub
	locs           map[string][]*fakeLoc
	pkgs           map[string]string
	whatsNewStatus int                // a What's New write answers this status when not 0
	keepReview     bool               // a version write keeps APP_STORE, as a bug would
	skewRead       func(*fakeVersion) // alters the version a read returns, to test the readback
	forbid         bool               // the app lookup answers 403
	limit          bool               // the app lookup answers 429
	writes         []ascCall
	gets           []ascCall
	ids            int
}

type fakeBuild struct {
	id, number, state string
	expired           bool
}

type fakeVersion struct {
	id, vs, state, review, release, build string
}

type fakeSub struct {
	id, state string
	items     []string // version ids; "" is an item naming no version
}

type fakeLoc struct {
	id, locale, whatsNew string
}

type ascCall struct {
	method, path string
	body         map[string]any
}

func (f *fakeASC) newID(prefix string) string {
	f.ids++
	return fmt.Sprintf("%s-%d", prefix, f.ids)
}

func (f *fakeASC) version(id string) *fakeVersion {
	for _, v := range f.versions {
		if v.id == id {
			return v
		}
	}
	return nil
}

func (f *fakeASC) sub(id string) *fakeSub {
	for _, s := range f.subs {
		if s.id == id {
			return s
		}
	}
	return nil
}

// writesTo returns the writes of method to the path.
func (f *fakeASC) writesTo(method, path string) []ascCall {
	var out []ascCall
	for _, c := range f.writes {
		if c.method == method && c.path == path {
			out = append(out, c)
		}
	}
	return out
}

func attrsOf(body map[string]any) map[string]any {
	d, _ := body["data"].(map[string]any)
	a, _ := d["attributes"].(map[string]any)
	return a
}

func versionJSON(v *fakeVersion) map[string]any {
	rel := map[string]any{"build": map[string]any{"data": nil}}
	if v.build != "" {
		rel = map[string]any{"build": map[string]any{"data": map[string]any{"type": "builds", "id": v.build}}}
	}
	return map[string]any{"id": v.id, "type": "appStoreVersions", "relationships": rel,
		"attributes": map[string]any{"versionString": v.vs, "appVersionState": v.state,
			"reviewType": v.review, "releaseType": v.release}}
}

func (f *fakeASC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	c := ascCall{method: r.Method, path: r.URL.Path, body: body}
	if r.Method == http.MethodGet {
		f.gets = append(f.gets, c)
	} else {
		f.writes = append(f.writes, c)
	}
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	m := r.Method
	switch {
	case m == http.MethodGet && r.URL.Path == "/v1/apps":
		if f.forbid {
			errorReply(w, http.StatusForbidden, "FORBIDDEN_ERROR", "the key may not read apps")
			return
		}
		if f.limit {
			errorReply(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "slow down")
			return
		}
		reply(w, 200, []map[string]any{{"id": "app1", "type": "apps"}})
	case m == http.MethodGet && r.URL.Path == "/v1/builds":
		var list []map[string]any
		for _, b := range f.builds {
			list = append(list, map[string]any{"id": b.id, "type": "builds", "attributes": map[string]any{
				"version": b.number, "processingState": b.state, "expired": b.expired,
				"uploadedDate": "2026-12-20T10:00:00Z"}})
		}
		reply(w, 200, list)
	case m == http.MethodGet && r.URL.Path == "/v1/apps/app1/appStoreVersions":
		var list []map[string]any
		for _, v := range f.versions {
			list = append(list, versionJSON(v))
		}
		reply(w, 200, list)
	case m == http.MethodGet && len(p) == 3 && p[1] == "appStoreVersions":
		v := f.version(p[2])
		if v == nil {
			errorReply(w, 404, "NOT_FOUND", "no version")
			return
		}
		out := *v
		if f.skewRead != nil {
			f.skewRead(&out)
		}
		reply(w, 200, versionJSON(&out))
	case m == http.MethodPost && r.URL.Path == "/v1/appStoreVersions":
		a := attrsOf(body)
		v := &fakeVersion{id: f.newID("v"), vs: a["versionString"].(string), state: "PREPARE_FOR_SUBMISSION",
			review: a["reviewType"].(string), release: a["releaseType"].(string)}
		if f.keepReview {
			v.review, v.release = "APP_STORE", "AFTER_APPROVAL"
		}
		f.versions = append(f.versions, v)
		f.locs[v.id] = []*fakeLoc{{id: f.newID("loc"), locale: "en-US"}}
		reply(w, 201, versionJSON(v))
	case m == http.MethodPatch && len(p) == 3 && p[1] == "appStoreVersions":
		v := f.version(p[2])
		a := attrsOf(body)
		if v == nil {
			errorReply(w, 404, "NOT_FOUND", "no version")
			return
		}
		if s, ok := a["versionString"].(string); ok {
			v.vs = s
		}
		if !f.keepReview {
			if s, ok := a["reviewType"].(string); ok {
				v.review = s
			}
			if s, ok := a["releaseType"].(string); ok {
				v.release = s
			}
		}
		reply(w, 200, versionJSON(v))
	case m == http.MethodPatch && len(p) == 5 && p[1] == "appStoreVersions" && p[4] == "build":
		v := f.version(p[2])
		d, _ := body["data"].(map[string]any)
		if v != nil {
			v.build, _ = d["id"].(string)
		}
		reply(w, 200, nil)
	case m == http.MethodGet && len(p) == 4 && p[1] == "appStoreVersions" && p[3] == "appStoreVersionLocalizations":
		var list []map[string]any
		for _, l := range f.locs[p[2]] {
			list = append(list, map[string]any{"id": l.id, "type": "appStoreVersionLocalizations",
				"attributes": map[string]any{"locale": l.locale, "whatsNew": l.whatsNew}})
		}
		reply(w, 200, list)
	case m == http.MethodPatch && len(p) == 3 && p[1] == "appStoreVersionLocalizations":
		if f.whatsNewStatus != 0 {
			errorReply(w, f.whatsNewStatus, "ENTITY_ERROR", "not on the first version")
			return
		}
		for _, locs := range f.locs {
			for _, l := range locs {
				if l.id == p[2] {
					l.whatsNew, _ = attrsOf(body)["whatsNew"].(string)
				}
			}
		}
		reply(w, 200, nil)
	case m == http.MethodGet && r.URL.Path == "/v1/reviewSubmissions":
		var list []map[string]any
		for _, s := range f.subs {
			list = append(list, map[string]any{"id": s.id, "type": "reviewSubmissions",
				"attributes": map[string]any{"state": s.state}})
		}
		reply(w, 200, list)
	case m == http.MethodPost && r.URL.Path == "/v1/reviewSubmissions":
		s := &fakeSub{id: f.newID("s"), state: "READY_FOR_REVIEW"}
		f.subs = append(f.subs, s)
		reply(w, 201, map[string]any{"id": s.id, "type": "reviewSubmissions",
			"attributes": map[string]any{"state": s.state}})
	case m == http.MethodPost && r.URL.Path == "/v1/reviewSubmissionItems":
		rels, _ := body["data"].(map[string]any)["relationships"].(map[string]any)
		subID, _ := rels["reviewSubmission"].(map[string]any)["data"].(map[string]any)["id"].(string)
		verID, _ := rels["appStoreVersion"].(map[string]any)["data"].(map[string]any)["id"].(string)
		if s := f.sub(subID); s != nil {
			s.items = append(s.items, verID)
		}
		reply(w, 201, map[string]any{"id": f.newID("i")})
	case m == http.MethodGet && len(p) == 4 && p[1] == "reviewSubmissions" && p[3] == "items":
		s := f.sub(p[2])
		var list []map[string]any
		if s != nil {
			for _, id := range s.items {
				rel := map[string]any{"appStoreVersion": map[string]any{"data": nil}}
				if id != "" {
					rel = map[string]any{"appStoreVersion": map[string]any{"data": map[string]any{"type": "appStoreVersions", "id": id}}}
				}
				list = append(list, map[string]any{"id": f.newID("i"), "type": "reviewSubmissionItems", "relationships": rel})
			}
		}
		reply(w, 200, list)
	case m == http.MethodPatch && len(p) == 3 && p[1] == "reviewSubmissions":
		s := f.sub(p[2])
		if s == nil {
			errorReply(w, 404, "NOT_FOUND", "no submission")
			return
		}
		if submitted, _ := attrsOf(body)["submitted"].(bool); submitted {
			s.state = "WAITING_FOR_REVIEW"
			for _, id := range s.items {
				if v := f.version(id); v != nil {
					v.state = "WAITING_FOR_REVIEW"
				}
			}
		}
		reply(w, 200, map[string]any{"id": s.id, "type": "reviewSubmissions", "attributes": map[string]any{"state": s.state}})
	case m == http.MethodGet && len(p) == 4 && p[1] == "appStoreVersions" && p[3] == "alternativeDistributionPackage":
		if id, ok := f.pkgs[p[2]]; ok {
			reply(w, 200, map[string]any{"id": id, "type": "alternativeDistributionPackages"})
			return
		}
		errorReply(w, 404, "NOT_FOUND", "no package yet")
	default:
		f.t.Errorf("unexpected App Store Connect request %s %s", m, r.URL.Path)
		errorReply(w, 404, "NOT_FOUND", "no route")
	}
}
