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
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/asc"
	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

const (
	testRepo = "elboletaire/manga-downloader"
	testTag  = "v30.0.1"
)

// testNow is the clock every test starts from; the harness moves it.
var testNow = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

// palBody is a checklist as release-checklist.yaml writes it, with a section
// of another workflow before and after the PAL section.
const palBody = `Manual steps for the release.

## AltStore PAL

The ` + "`AltStore PAL`" + ` workflow does these by itself.

- [ ] Store build uploaded to App Store Connect <!-- pal:upload -->
- [ ] Submitted to Apple for notarization <!-- pal:submit -->
- [ ] Accepted by Apple, and its package attached to the release <!-- pal:attach -->
- [ ] Website deployed with the new version <!-- pal:website -->

Status: waiting for the upload <!-- pal:status -->
<!-- pal-state: {} -->
`

// harness wires the real clients to httptest servers: a fake App Store Connect
// and a fake GitHub that record every request.
type harness struct {
	t         *testing.T
	gh        *fakeGH
	asc       *fakeASC
	ghURL     string
	ascURL    string
	env       map[string]string
	out       bytes.Buffer
	attached  []string // "adpID tag" of each attach call
	attachErr error
	now       time.Time
	r         *reconciler
}

func newHarness(t *testing.T, dry bool) *harness {
	t.Helper()
	h := &harness{t: t, now: testNow}
	h.gh = &fakeGH{t: t, issue: fakeIssue{number: 1, title: "Release " + testTag + ": manual steps", body: palBody, state: "open"},
		releaseBody: "## Notes\n- A fix."}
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
	}
}

// clock is the harness time, which a test moves by setting now.
func (h *harness) clock() time.Time { return h.now }

// body is the checklist's current body.
func (h *harness) body() string { return h.gh.issue.body }

// expectStatus fails unless the status line reads text.
func (h *harness) expectStatus(text string) {
	h.t.Helper()
	want := "Status: " + text + " <!-- pal:status -->"
	if !strings.Contains(h.body(), want) {
		h.t.Errorf("status line: want %q in\n%s", want, h.body())
	}
}

// expectTicks fails unless exactly the named boxes are ticked.
func (h *harness) expectTicks(ticked ...string) {
	h.t.Helper()
	boxes, _, ok := checklist.Parse(h.body())
	if !ok {
		h.t.Fatalf("body no longer parses:\n%s", h.body())
	}
	for _, box := range []string{checklist.BoxUpload, checklist.BoxSubmit, checklist.BoxAttach, checklist.BoxWebsite} {
		want := false
		for _, t := range ticked {
			want = want || t == box
		}
		if boxes[box] != want {
			h.t.Errorf("box %s ticked = %v, want %v", box, boxes[box], want)
		}
	}
}

// expectComments fails unless exactly n comments were posted, the first
// containing want when given.
func (h *harness) expectComments(n int, want string) {
	h.t.Helper()
	if len(h.gh.comments) != n {
		h.t.Fatalf("comments = %d, want %d: %q", len(h.gh.comments), n, h.gh.comments)
	}
	if n > 0 && want != "" && !strings.Contains(h.gh.comments[0], want) {
		h.t.Errorf("comment %q does not contain %q", h.gh.comments[0], want)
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

// fakeGH is the checklist repository: one issue, a release and the calls made.
type fakeGH struct {
	t              *testing.T
	issue          fakeIssue
	assets         []string
	releaseBody    string
	comments       []string
	dispatched     []string
	writes         []string
	failPatch      bool
	failComment    bool
	listStatus     int // when not 0, the issue listing answers this status
	releaseStatus  int // when not 0, the release read answers this status
	dispatchStatus int // when not 0, the workflow dispatch answers this status
	reads          []string
}

type fakeIssue struct {
	number int
	title  string
	body   string
	state  string
}

func (g *fakeGH) issueJSON() map[string]any {
	return map[string]any{"number": g.issue.number, "title": g.issue.title, "body": g.issue.body,
		"state": g.issue.state, "user": map[string]any{"login": checklist.Author}}
}

func (g *fakeGH) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	if r.Method == http.MethodGet {
		g.reads = append(g.reads, r.URL.Path)
	}
	issuePath := fmt.Sprintf("/repos/%s/issues/%d", testRepo, g.issue.number)
	if r.Method != http.MethodGet {
		g.writes = append(g.writes, r.Method+" "+r.URL.Path)
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/repos/"+testRepo+"/issues":
		if g.listStatus != 0 {
			rawJSON(w, g.listStatus, map[string]string{"message": "down"})
			return
		}
		var list []map[string]any
		if r.URL.Query().Get("state") == "all" || g.issue.state == "open" {
			list = append(list, g.issueJSON())
		}
		rawJSON(w, 200, list)
	case r.Method == http.MethodGet && r.URL.Path == issuePath:
		rawJSON(w, 200, g.issueJSON())
	case r.Method == http.MethodPatch && r.URL.Path == issuePath:
		if g.failPatch {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		if b, ok := body["body"].(string); ok {
			g.issue.body = b
		}
		if s, ok := body["state"].(string); ok {
			g.issue.state = s
		}
		rawJSON(w, 200, g.issueJSON())
	case r.Method == http.MethodPost && r.URL.Path == issuePath+"/comments":
		if g.failComment {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		text, _ := body["body"].(string)
		g.comments = append(g.comments, text)
		rawJSON(w, 201, map[string]any{"id": len(g.comments)})
	case r.Method == http.MethodGet && r.URL.Path == "/repos/"+testRepo+"/releases/tags/"+testTag:
		if g.releaseStatus != 0 {
			http.Error(w, "down", g.releaseStatus)
			return
		}
		var assets []map[string]string
		for _, a := range g.assets {
			assets = append(assets, map[string]string{"name": a})
		}
		rawJSON(w, 200, map[string]any{"body": g.releaseBody, "assets": assets, "prerelease": false})
	case r.Method == http.MethodPost && r.URL.Path == "/repos/"+testRepo+"/actions/workflows/pages.yaml/dispatches":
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
