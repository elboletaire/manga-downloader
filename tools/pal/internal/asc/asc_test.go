package asc

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// endpointsJSON holds the query parameters Apple's OpenAPI spec (4.6.1) gives the
// endpoints this client calls, so the fake rejects a parameter the spec doesn't have.
//
//go:embed testdata/endpoints.json
var endpointsJSON []byte

var fixedNow = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

type param struct {
	Required bool     `json:"required"`
	Enum     []string `json:"enum"`
}

type endpoint struct {
	method string
	re     *regexp.Regexp
	params map[string]param
}

var endpoints = loadEndpoints()

func loadEndpoints() []endpoint {
	var raw map[string]struct {
		Params map[string]param `json:"params"`
	}
	if err := json.Unmarshal(endpointsJSON, &raw); err != nil {
		panic(err)
	}
	var out []endpoint
	for key, v := range raw {
		method, tmpl, _ := strings.Cut(key, " ")
		re := regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(tmpl), `\{id\}`, `[^/]+`) + "$")
		out = append(out, endpoint{method: method, re: re, params: v.Params})
	}
	return out
}

func specFor(method, path string) (endpoint, bool) {
	for _, e := range endpoints {
		if e.method == method && e.re.MatchString(path) {
			return e, true
		}
	}
	return endpoint{}, false
}

type reply struct {
	status int
	body   string
}

type call struct {
	auth   string
	method string
	path   string
	query  url.Values
	body   map[string]any
}

// fake answers the routes keyed by "METHOD path", checks each request against the
// spec's parameters, and returns relationship data only where the request included it.
type fake struct {
	t      *testing.T
	mu     sync.Mutex
	routes map[string]reply
	calls  []call
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	query := r.URL.Query()
	c := call{auth: r.Header.Get("Authorization"), method: r.Method, path: r.URL.Path, query: query}
	if r.Body != nil {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			c.body = body
		}
	}
	f.calls = append(f.calls, c)
	if strings.Contains(strings.ToLower(r.URL.RawQuery), "actor") {
		f.t.Errorf("request asks for actor fields: %s", r.URL.RawQuery)
	}
	ep, ok := specFor(r.Method, r.URL.Path)
	if !ok {
		f.t.Errorf("no spec for %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	checkQuery(f.t, r.Method+" "+r.URL.Path, ep, query)
	rep, ok := f.routes[r.Method+" "+r.URL.Path]
	if !ok {
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if rep.status == 0 {
		rep.status = http.StatusOK
	}
	body := []byte(rep.body)
	if rep.status/100 == 2 {
		body = stripUnincluded(body, query.Get("include"))
	}
	w.WriteHeader(rep.status)
	_, _ = w.Write(body)
}

func checkQuery(t *testing.T, name string, ep endpoint, query url.Values) {
	t.Helper()
	for pname, p := range ep.params {
		if _, ok := query[pname]; p.Required && !ok {
			t.Errorf("%s: missing required query %s", name, pname)
		}
	}
	for pname, values := range query {
		p, ok := ep.params[pname]
		if !ok {
			t.Errorf("%s: query %s is not in the spec", name, pname)
			continue
		}
		if p.Enum == nil {
			continue
		}
		for _, v := range values {
			for _, part := range strings.Split(v, ",") {
				if !slices.Contains(p.Enum, part) {
					t.Errorf("%s: %s=%q is not in the spec's values", name, pname, part)
				}
			}
		}
	}
}

// stripUnincluded removes the data of each primary relationship the request
// didn't include, as Apple does: a relationship then carries links only.
func stripUnincluded(body []byte, include string) []byte {
	var doc map[string]any
	if json.Unmarshal(body, &doc) != nil {
		return body
	}
	included := map[string]bool{}
	for _, name := range strings.Split(include, ",") {
		included[name] = true
	}
	strip := func(res any) {
		obj, ok := res.(map[string]any)
		if !ok {
			return
		}
		rels, _ := obj["relationships"].(map[string]any)
		for name, rel := range rels {
			if r, ok := rel.(map[string]any); ok && !included[name] {
				delete(r, "data")
			}
		}
	}
	switch d := doc["data"].(type) {
	case []any:
		for _, x := range d {
			strip(x)
		}
	default:
		strip(d)
	}
	out, _ := json.Marshal(doc)
	return out
}

func writeKey(t *testing.T) (string, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "key.p8")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, key
}

func newFake(t *testing.T, routes map[string]reply) (*Client, *fake) {
	t.Helper()
	f := &fake{t: t, routes: routes}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	path, _ := writeKey(t)
	c, err := New(Config{
		BaseURL:  srv.URL,
		KeyID:    "KEYID123",
		IssuerID: "issuer-1",
		KeyPath:  path,
		Now:      func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatal(err)
	}
	return c, f
}

func (f *fake) sent() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

func expectBody(t *testing.T, got map[string]any, want string) {
	t.Helper()
	var w map[string]any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, w) {
		t.Errorf("body = %v, want %v", got, w)
	}
}

func verifyToken(t *testing.T, token string, pub *ecdsa.PublicKey) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("signature length %d, err %v", len(sig), err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, digest[:], r, s) {
		t.Error("signature does not verify with the key's public half")
	}
}

func decodePart(t *testing.T, part string, v any) {
	t.Helper()
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

func TestJWT(t *testing.T) {
	path, key := writeKey(t)
	f := &fake{t: t, routes: map[string]reply{"GET /v1/apps": {body: `{"data":[{"id":"1"}]}`}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c, err := New(Config{BaseURL: srv.URL, KeyID: "KEYID123", IssuerID: "issuer-1", KeyPath: path, Now: func() time.Time { return fixedNow }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.AppID(context.Background(), "com.example"); err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(f.sent()[0].auth, "Bearer ")
	parts := strings.Split(token, ".")
	var header, claims map[string]any
	decodePart(t, parts[0], &header)
	decodePart(t, parts[1], &claims)
	if header["alg"] != "ES256" || header["kid"] != "KEYID123" {
		t.Errorf("header = %v", header)
	}
	if claims["iss"] != "issuer-1" || claims["aud"] != "appstoreconnect-v1" {
		t.Errorf("claims = %v", claims)
	}
	if int64(claims["iat"].(float64)) != fixedNow.Unix() || int64(claims["exp"].(float64)) != fixedNow.Add(20*time.Minute).Unix() {
		t.Errorf("iat/exp = %v/%v", claims["iat"], claims["exp"])
	}
	verifyToken(t, token, &key.PublicKey)
}

func TestSignatureRawPadding(t *testing.T) {
	_, key := writeKey(t)
	// Each half is a 32-byte field: sign until both have needed a leading zero.
	var r, s bool
	for range 20000 {
		token, err := signJWT(key, "KEYID123", "issuer-1", fixedNow)
		if err != nil {
			t.Fatal(err)
		}
		verifyToken(t, token, &key.PublicKey)
		sig, err := base64.RawURLEncoding.DecodeString(token[strings.LastIndex(token, ".")+1:])
		if err != nil || len(sig) != 64 {
			t.Fatalf("signature of %d bytes, %v", len(sig), err)
		}
		r, s = r || sig[0] == 0, s || sig[32] == 0
		if r && s {
			return
		}
	}
	t.Fatal("no signature needed padding")
}

func TestTokenRenewal(t *testing.T) {
	path, _ := writeKey(t)
	f := &fake{t: t, routes: map[string]reply{"GET /v1/apps": {body: `{"data":[{"id":"1"}]}`}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	now := fixedNow
	c, err := New(Config{BaseURL: srv.URL, KeyID: "KEYID123", IssuerID: "issuer-1", KeyPath: path, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	get := func() string {
		if _, err := c.AppID(context.Background(), "x"); err != nil {
			t.Fatal(err)
		}
		auth := f.sent()
		return auth[len(auth)-1].auth
	}
	first := get()
	now = fixedNow.Add(17 * time.Minute)
	if get() != first {
		t.Error("token renewed before its renewal window")
	}
	now = fixedNow.Add(19 * time.Minute)
	if second := get(); second == first {
		t.Error("token not renewed in its last two minutes")
	}
}

func TestAppID(t *testing.T) {
	c, f := newFake(t, map[string]reply{"GET /v1/apps": {body: `{"data":[{"id":"123"}]}`}})
	id, err := c.AppID(context.Background(), "com.example.app")
	if err != nil || id != "123" {
		t.Fatalf("AppID = %q, %v", id, err)
	}
	got := f.sent()[0].query
	if got.Get("filter[bundleId]") != "com.example.app" || got.Get("fields[apps]") != "bundleId" {
		t.Errorf("query = %v", got)
	}
	c2, _ := newFake(t, map[string]reply{"GET /v1/apps": {body: `{"data":[]}`}})
	if _, err := c2.AppID(context.Background(), "x"); err == nil {
		t.Error("AppID with no app returned no error")
	}
}

func TestPagedListIsRefused(t *testing.T) {
	c, _ := newFake(t, map[string]reply{"GET /v1/apps": {body: `{"data":[{"id":"1"}],"links":{"self":"x","next":"y"}}`}})
	if _, err := c.AppID(context.Background(), "x"); !errors.Is(err, ErrPaged) {
		t.Errorf("paged reply: err = %v, want ErrPaged", err)
	}
}

func TestBuilds(t *testing.T) {
	body := `{"data":[
		{"id":"b2","attributes":{"version":"42","processingState":"VALID","expired":false,"uploadedDate":"2026-12-23T10:00:00.000+0000"}},
		{"id":"b1","attributes":{"version":"41","processingState":"PROCESSING","expired":true,"uploadedDate":"2026-12-22T10:00:00.000Z"}}]}`
	c, f := newFake(t, map[string]reply{"GET /v1/builds": {body: body}})
	builds, err := c.Builds(context.Background(), "123", "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if len(builds) != 2 || builds[0].ID != "b2" || builds[0].Number != "42" || builds[0].ProcessingState != "VALID" {
		t.Fatalf("builds = %+v", builds)
	}
	if !builds[1].Expired || builds[0].Uploaded.Format(time.RFC3339) != "2026-12-23T10:00:00Z" {
		t.Errorf("builds = %+v", builds)
	}
	q := f.sent()[0].query
	if q.Get("filter[app]") != "123" || q.Get("filter[preReleaseVersion.version]") != "1.2.3" ||
		q.Get("filter[preReleaseVersion.platform]") != "IOS" || q.Get("sort") != "-uploadedDate" {
		t.Errorf("query = %v", q)
	}
}

func TestVersions(t *testing.T) {
	body := `{"data":[{"id":"v1","attributes":{"versionString":"1.2.3","appVersionState":"IN_REVIEW","reviewType":"NOTARIZATION","releaseType":"MANUAL"},"relationships":{"build":{"data":{"type":"builds","id":"b2"}}}}]}`
	c, f := newFake(t, map[string]reply{"GET /v1/apps/123/appStoreVersions": {body: body}})
	versions, err := c.Versions(context.Background(), "123")
	if err != nil {
		t.Fatal(err)
	}
	want := Version{ID: "v1", VersionString: "1.2.3", State: "IN_REVIEW", ReviewType: "NOTARIZATION", ReleaseType: "MANUAL", BuildID: "b2"}
	if len(versions) != 1 || versions[0] != want {
		t.Errorf("versions = %+v", versions)
	}
	q := f.sent()[0].query
	if q.Get("filter[platform]") != "IOS" || q.Get("include") != "build" {
		t.Errorf("query = %v", q)
	}
}

func TestVersion(t *testing.T) {
	body := `{"data":{"id":"v1","attributes":{"versionString":"1.2.3","appVersionState":"PREPARE_FOR_SUBMISSION","reviewType":"APP_STORE","releaseType":"MANUAL"},"relationships":{"build":{"data":{"type":"builds","id":"b3"}}}}}`
	c, _ := newFake(t, map[string]reply{"GET /v1/appStoreVersions/v1": {body: body}})
	v, err := c.Version(context.Background(), "v1")
	if err != nil || v.ReviewType != "APP_STORE" || v.BuildID != "b3" {
		t.Errorf("Version = %+v, %v", v, err)
	}
}

func TestCreateVersion(t *testing.T) {
	body := `{"data":{"id":"v9","attributes":{"versionString":"1.2.3","appVersionState":"PREPARE_FOR_SUBMISSION","reviewType":"NOTARIZATION","releaseType":"MANUAL"}}}`
	c, f := newFake(t, map[string]reply{"POST /v1/appStoreVersions": {status: http.StatusCreated, body: body}})
	v, err := c.CreateVersion(context.Background(), "123", "1.2.3")
	if err != nil || v.ID != "v9" {
		t.Fatalf("CreateVersion = %+v, %v", v, err)
	}
	expectBody(t, f.sent()[0].body, `{"data":{"type":"appStoreVersions",
		"attributes":{"platform":"IOS","versionString":"1.2.3","reviewType":"NOTARIZATION","releaseType":"MANUAL"},
		"relationships":{"app":{"data":{"type":"apps","id":"123"}}}}}`)
}

func TestUpdateVersion(t *testing.T) {
	body := `{"data":{"id":"v1","attributes":{"versionString":"1.2.4","reviewType":"NOTARIZATION","releaseType":"MANUAL"}}}`
	c, f := newFake(t, map[string]reply{"PATCH /v1/appStoreVersions/v1": {body: body}})
	if _, err := c.UpdateVersion(context.Background(), "v1", "1.2.4"); err != nil {
		t.Fatal(err)
	}
	expectBody(t, f.sent()[0].body, `{"data":{"type":"appStoreVersions","id":"v1",
		"attributes":{"reviewType":"NOTARIZATION","releaseType":"MANUAL","versionString":"1.2.4"}}}`)

	c2, f2 := newFake(t, map[string]reply{"PATCH /v1/appStoreVersions/v1": {body: body}})
	if _, err := c2.UpdateVersion(context.Background(), "v1", ""); err != nil {
		t.Fatal(err)
	}
	attrs := f2.sent()[0].body["data"].(map[string]any)["attributes"].(map[string]any)
	if _, has := attrs["versionString"]; has {
		t.Errorf("versionString sent with empty value: %v", attrs)
	}
}

func TestSetBuild(t *testing.T) {
	c, f := newFake(t, map[string]reply{"PATCH /v1/appStoreVersions/v1/relationships/build": {status: http.StatusNoContent}})
	if err := c.SetBuild(context.Background(), "v1", "b2"); err != nil {
		t.Fatal(err)
	}
	expectBody(t, f.sent()[0].body, `{"data":{"type":"builds","id":"b2"}}`)
}

func TestLocalizationsAndWhatsNew(t *testing.T) {
	body := `{"data":[{"id":"l1","attributes":{"locale":"en-US","whatsNew":"old"}}]}`
	c, f := newFake(t, map[string]reply{
		"GET /v1/appStoreVersions/v1/appStoreVersionLocalizations": {body: body},
		"PATCH /v1/appStoreVersionLocalizations/l1":                {body: `{"data":{"id":"l1"}}`},
	})
	locs, err := c.Localizations(context.Background(), "v1")
	if err != nil || len(locs) != 1 || locs[0] != (Localization{ID: "l1", Locale: "en-US", WhatsNew: "old"}) {
		t.Fatalf("Localizations = %+v, %v", locs, err)
	}
	if f.sent()[0].query.Get("fields[appStoreVersionLocalizations]") != "locale,whatsNew" {
		t.Errorf("query = %v", f.sent()[0].query)
	}
	if err := c.SetWhatsNew(context.Background(), "l1", "new text"); err != nil {
		t.Fatal(err)
	}
	expectBody(t, f.sent()[1].body, `{"data":{"type":"appStoreVersionLocalizations","id":"l1","attributes":{"whatsNew":"new text"}}}`)
}

// itemJSON is one review submission item; versionID "" is an item naming no version.
func itemJSON(id, versionID string) string {
	data := "null"
	if versionID != "" {
		data = `{"type":"appStoreVersions","id":"` + versionID + `"}`
	}
	return `{"type":"reviewSubmissionItems","id":"` + id + `","relationships":{"appStoreVersion":{"data":` + data + `}}}`
}

func TestSubmissions(t *testing.T) {
	c, f := newFake(t, map[string]reply{
		"GET /v1/reviewSubmissions": {body: `{"data":[
			{"id":"s1","attributes":{"state":"READY_FOR_REVIEW"}},
			{"id":"s2","attributes":{"state":"IN_REVIEW"}}]}`},
		"GET /v1/reviewSubmissions/s1/items": {body: `{"data":[` + itemJSON("i1", "v1") + `,` + itemJSON("i2", "") + `]}`},
		"GET /v1/reviewSubmissions/s2/items": {body: `{"data":[]}`},
	})
	subs, err := c.Submissions(context.Background(), "123")
	if err != nil {
		t.Fatal(err)
	}
	want := []Submission{
		{ID: "s1", State: "READY_FOR_REVIEW", VersionIDs: []string{"v1"}, OtherItems: 1},
		{ID: "s2", State: "IN_REVIEW"},
	}
	if !reflect.DeepEqual(subs, want) {
		t.Errorf("Submissions = %+v", subs)
	}
	q := f.sent()[0].query
	if q.Get("filter[app]") != "123" || !strings.Contains(q.Get("filter[state]"), "UNRESOLVED_ISSUES") {
		t.Errorf("query = %v", q)
	}
}

func TestCreateSubmissionAndAddVersion(t *testing.T) {
	c, f := newFake(t, map[string]reply{
		"POST /v1/reviewSubmissions":     {status: http.StatusCreated, body: `{"data":{"id":"s9","attributes":{"state":"READY_FOR_REVIEW"}}}`},
		"POST /v1/reviewSubmissionItems": {status: http.StatusCreated, body: `{"data":{"id":"i9"}}`},
	})
	s, err := c.CreateSubmission(context.Background(), "123")
	if err != nil || s.ID != "s9" || s.State != "READY_FOR_REVIEW" {
		t.Fatalf("CreateSubmission = %+v, %v", s, err)
	}
	expectBody(t, f.sent()[0].body, `{"data":{"type":"reviewSubmissions","attributes":{"platform":"IOS"},
		"relationships":{"app":{"data":{"type":"apps","id":"123"}}}}}`)
	if err := c.AddVersion(context.Background(), "s9", "v1"); err != nil {
		t.Fatal(err)
	}
	expectBody(t, f.sent()[1].body, `{"data":{"type":"reviewSubmissionItems","relationships":{
		"reviewSubmission":{"data":{"type":"reviewSubmissions","id":"s9"}},
		"appStoreVersion":{"data":{"type":"appStoreVersions","id":"v1"}}}}}`)
}

// submitRoutes answers Submit's reads: the version with the given attributes, and
// the items of submission s9.
func submitRoutes(versionAttrs string, items ...string) map[string]reply {
	return map[string]reply{
		"GET /v1/appStoreVersions/v1":        {body: `{"data":{"id":"v1","attributes":` + versionAttrs + `}}`},
		"GET /v1/reviewSubmissions/s9/items": {body: `{"data":[` + strings.Join(items, ",") + `]}`},
		"PATCH /v1/reviewSubmissions/s9":     {body: `{"data":{"id":"s9"}}`},
	}
}

func TestSubmit(t *testing.T) {
	notarization := `{"reviewType":"NOTARIZATION"}`
	ok := func(t *testing.T, routes map[string]reply, dryRun bool) (*Client, *fake) {
		t.Helper()
		c, f := newFake(t, routes)
		c.cfg.DryRun = dryRun
		return c, f
	}

	c, f := ok(t, submitRoutes(notarization, itemJSON("i1", "v1")), false)
	if err := c.Submit(context.Background(), "s9", "v1"); err != nil {
		t.Fatal(err)
	}
	expectBody(t, f.sent()[len(f.sent())-1].body, `{"data":{"type":"reviewSubmissions","id":"s9","attributes":{"submitted":true}}}`)

	refused := []struct {
		name  string
		attrs string
		items []string
		want  error
	}{
		{"APP_STORE review", `{"reviewType":"APP_STORE"}`, []string{itemJSON("i1", "v1")}, ErrNotNotarization},
		{"missing reviewType", `{}`, []string{itemJSON("i1", "v1")}, ErrNotNotarization},
		{"version plus an item naming no version", notarization, []string{itemJSON("i1", "v1"), itemJSON("i2", "")}, ErrNotSole},
		{"another version's item", notarization, []string{itemJSON("i1", "v2")}, ErrNotSole},
		{"two versions", notarization, []string{itemJSON("i1", "v1"), itemJSON("i2", "v2")}, ErrNotSole},
		{"no items", notarization, nil, ErrNotSole},
	}
	for _, tc := range refused {
		c, f := ok(t, submitRoutes(tc.attrs, tc.items...), false)
		if err := c.Submit(context.Background(), "s9", "v1"); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
		assertNoPatch(t, f)
	}

	c, f = ok(t, submitRoutes(notarization, itemJSON("i1", "v1")), true)
	if err := c.Submit(context.Background(), "s9", "v1"); !errors.Is(err, ErrDryRun) {
		t.Errorf("dry run: err = %v", err)
	}
	assertNoPatch(t, f)
}

func assertNoPatch(t *testing.T, f *fake) {
	t.Helper()
	for _, c := range f.sent() {
		if c.method == http.MethodPatch && c.path == "/v1/reviewSubmissions/s9" {
			t.Errorf("submit sent a PATCH to %s", c.path)
		}
	}
}

func TestPackageID(t *testing.T) {
	c, _ := newFake(t, map[string]reply{"GET /v1/appStoreVersions/v1/alternativeDistributionPackage": {body: `{"data":{"id":"adp-1"}}`}})
	id, ok, err := c.PackageID(context.Background(), "v1")
	if err != nil || !ok || id != "adp-1" {
		t.Errorf("PackageID = %q, %v, %v", id, ok, err)
	}

	c, _ = newFake(t, map[string]reply{"GET /v1/appStoreVersions/v1/alternativeDistributionPackage": {status: http.StatusNotFound, body: `{"errors":[{"code":"NOT_FOUND","detail":"none"}]}`}})
	id, ok, err = c.PackageID(context.Background(), "v1")
	if err != nil || ok || id != "" {
		t.Errorf("PackageID on NOT_FOUND = %q, %v, %v", id, ok, err)
	}

	c, _ = newFake(t, map[string]reply{"GET /v1/appStoreVersions/v1/alternativeDistributionPackage": {status: http.StatusNotFound, body: `{"errors":[{"code":"OTHER","detail":"x"}]}`}})
	if _, ok, err := c.PackageID(context.Background(), "v1"); err == nil || ok {
		t.Errorf("404 without NOT_FOUND: ok=%v err=%v, want an error", ok, err)
	}
}

func TestAllowlistTable(t *testing.T) {
	want := []string{
		`GET ^/v1/apps$`,
		`GET ^/v1/builds$`,
		`GET ^/v1/apps/[0-9A-Za-z-]+/appStoreVersions$`,
		`GET ^/v1/appStoreVersions/[0-9A-Za-z-]+$`,
		`POST ^/v1/appStoreVersions$`,
		`PATCH ^/v1/appStoreVersions/[0-9A-Za-z-]+$`,
		`PATCH ^/v1/appStoreVersions/[0-9A-Za-z-]+/relationships/build$`,
		`GET ^/v1/appStoreVersions/[0-9A-Za-z-]+/appStoreVersionLocalizations$`,
		`PATCH ^/v1/appStoreVersionLocalizations/[0-9A-Za-z-]+$`,
		`GET ^/v1/reviewSubmissions$`,
		`POST ^/v1/reviewSubmissions$`,
		`POST ^/v1/reviewSubmissionItems$`,
		`PATCH ^/v1/reviewSubmissions/[0-9A-Za-z-]+$`,
		`GET ^/v1/reviewSubmissions/[0-9A-Za-z-]+/items$`,
		`GET ^/v1/appStoreVersions/[0-9A-Za-z-]+/alternativeDistributionPackage$`,
	}
	var got []string
	for _, a := range allowed {
		got = append(got, a.method+" "+a.path.String())
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("allowlist = %v\nwant %v", got, want)
	}
}

func TestAllowlistRefuses(t *testing.T) {
	c, f := newFake(t, map[string]reply{})
	for _, req := range [][2]string{
		{http.MethodDelete, "/v1/appStoreVersions/x"},
		{http.MethodPost, "/v1/appStoreVersionReleaseRequests"},
		{http.MethodPatch, "/v1/apps/x"},
		{http.MethodPatch, "/v1/appStoreVersions/x/y"},
		{http.MethodGet, "/v1/appStoreVersions/x/../y"},
		{http.MethodPatch, "/v1/reviewSubmissions/x/items"},
	} {
		if err := c.do(context.Background(), req[0], req[1], nil, nil, nil); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s %s: err = %v, want ErrNotAllowed", req[0], req[1], err)
		}
	}
	if n := len(f.sent()); n != 0 {
		t.Errorf("%d requests reached the server", n)
	}
}

func TestDryRunSendsNoWrite(t *testing.T) {
	c, f := newFake(t, map[string]reply{"GET /v1/appStoreVersions/v1": {body: `{"data":{"id":"v1"}}`}})
	c.cfg.DryRun = true
	if _, err := c.Version(context.Background(), "v1"); err != nil {
		t.Fatalf("GET in dry run: %v", err)
	}
	if _, err := c.UpdateVersion(context.Background(), "v1", "1.0.0"); !errors.Is(err, ErrDryRun) {
		t.Errorf("PATCH in dry run: err = %v", err)
	}
	if err := c.SetWhatsNew(context.Background(), "l1", "x"); !errors.Is(err, ErrDryRun) {
		t.Errorf("PATCH in dry run: err = %v", err)
	}
	if n := len(f.sent()); n != 1 {
		t.Errorf("%d requests sent, want 1 GET", n)
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	var hits int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{"data":[{"id":"x"}]}`))
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	path, _ := writeKey(t)

	for _, caller := range []*http.Client{nil, {}} {
		atomic.StoreInt32(&hits, 0)
		c, err := New(Config{BaseURL: redirect.URL, KeyID: "KEYID123", IssuerID: "issuer-1", KeyPath: path, HTTP: caller})
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.AppID(context.Background(), "x")
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTemporaryRedirect {
			t.Errorf("redirect: err = %v, want the 307 as the reply", err)
		}
		if n := atomic.LoadInt32(&hits); n != 0 {
			t.Errorf("redirect followed: target got %d requests", n)
		}
		if caller != nil && caller.CheckRedirect != nil {
			t.Error("caller's client was changed")
		}
	}
}

func TestErrorClassification(t *testing.T) {
	body := `{"errors":[{"code":"RATE_LIMIT_EXCEEDED","detail":"slow down","source":{"pointer":"/x"}}],"secret":"do-not-keep"}`
	cases := []struct {
		status    int
		transient bool
		forbidden bool
	}{
		{http.StatusTooManyRequests, true, false},
		{http.StatusInternalServerError, true, false},
		{http.StatusUnauthorized, false, true},
		{http.StatusForbidden, false, true},
		{http.StatusConflict, false, false},
	}
	for _, tc := range cases {
		c, _ := newFake(t, map[string]reply{"GET /v1/apps": {status: tc.status, body: body}})
		_, err := c.AppID(context.Background(), "x")
		if IsTransient(err) != tc.transient || IsForbidden(err) != tc.forbidden {
			t.Errorf("status %d: transient=%v forbidden=%v", tc.status, IsTransient(err), IsForbidden(err))
		}
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Status != tc.status || !reflect.DeepEqual(apiErr.Codes, []string{"RATE_LIMIT_EXCEEDED"}) || !reflect.DeepEqual(apiErr.Details, []string{"slow down"}) {
			t.Errorf("status %d: error = %#v", tc.status, err)
		}
		if strings.Contains(err.Error(), "do-not-keep") {
			t.Errorf("status %d: error text keeps the body: %q", tc.status, err.Error())
		}
	}
}

func TestNetworkErrorIsTransient(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	path, _ := writeKey(t)
	c, err := New(Config{BaseURL: base, KeyID: "k", IssuerID: "i", KeyPath: path})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.AppID(context.Background(), "x")
	if !IsTransient(err) || IsForbidden(err) {
		t.Errorf("closed server: err = %v", err)
	}
}

func TestBodyCutOffIsTransient(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		for {
			line, err := r.ReadString('\n')
			if err != nil || line == "\r\n" {
				break
			}
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 500\r\n\r\n{\"data\":")
	}()
	path, _ := writeKey(t)
	c, err := New(Config{BaseURL: "http://" + ln.Addr().String(), KeyID: "k", IssuerID: "i", KeyPath: path})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.AppID(context.Background(), "x")
	if !IsTransient(err) || IsForbidden(err) {
		t.Errorf("reply cut off while read: err = %v", err)
	}
}
