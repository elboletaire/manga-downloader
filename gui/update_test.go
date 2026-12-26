// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/update"
)

func TestNewerRelease(t *testing.T) {
	cases := []struct {
		current, latest string
		want            *Update
		wantErr         bool
	}{
		{current: "v1.12.0", latest: "v1.13.0", want: &Update{Latest: "v1.13.0"}},
		{current: "v23.0.0", latest: "v1.22.0"},
		{current: "dev", latest: "v1.13.0", wantErr: true},
	}
	for _, tc := range cases {
		got, err := newerRelease(tc.current, tc.latest)
		if tc.wantErr {
			if err == nil {
				t.Errorf("newerRelease(%q, %q): want an error", tc.current, tc.latest)
			}
			continue
		}
		if err != nil {
			t.Errorf("newerRelease(%q, %q): %v", tc.current, tc.latest, err)
			continue
		}
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("newerRelease(%q, %q) = %+v, want %+v", tc.current, tc.latest, got, tc.want)
		}
	}
}

// releaseServer answers the latest-release API with status and body, and
// remembers the request's headers
func releaseServer(t *testing.T, status int, body string) (*httptest.Server, *http.Header) {
	t.Helper()
	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return srv, &seen
}

// testSource asks srv for the Worker's answer and GitHub's alike
func testSource(srv *httptest.Server) update.Source {
	return update.Source{Worker: srv.URL, GitHub: srv.URL, HTTP: srv.Client()}
}

func TestCheckUpdateFetchesTheLatestTag(t *testing.T) {
	srv, seen := releaseServer(t, http.StatusOK, `{"tag_name":"v2.0.0","name":"x"}`)

	got, err := checkUpdate(context.Background(), update.Check{Client: "gui", Version: "v1.12.0"}, testSource(srv))
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Latest != "v2.0.0" {
		t.Fatalf("checkUpdate = %+v, want an update to v2.0.0", got)
	}
	if accept := (*seen).Get("Accept"); accept != "application/vnd.github+json" {
		t.Errorf("Accept = %q", accept)
	}
	if (*seen).Get("User-Agent") == "" {
		t.Error("the request has no User-Agent")
	}
}

func TestCheckUpdateErrors(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"http error":   {http.StatusForbidden, `{"message":"rate limited"}`},
		"bad JSON":     {http.StatusOK, `<html>`},
		"no tag":       {http.StatusOK, `{"name":"untagged"}`},
		"not a semver": {http.StatusOK, `{"tag_name":"nightly"}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, _ := releaseServer(t, tc.status, tc.body)
			if got, err := checkUpdate(context.Background(), update.Check{Client: "gui", Version: "v1.12.0"}, testSource(srv)); err == nil || got != nil {
				t.Errorf("checkUpdate = %+v, %v; want no update and an error", got, err)
			}
		})
	}
}

func TestCheckUpdateRecordsTheUpdateAndStaysSilentOnFailure(t *testing.T) {
	notified := 0
	c := NewController(&grabber.Settings{}, func() { notified++ })

	srv, _ := releaseServer(t, http.StatusOK, `{"tag_name":"v1.13.0"}`)
	c.CheckUpdate(context.Background(), "v1.12.0", testSource(srv))
	if u := c.Update(); u == nil || u.Latest != "v1.13.0" {
		t.Fatalf("Update() = %+v, want a minor update to v1.13.0", u)
	}
	if notified == 0 {
		t.Error("finding an update doesn't notify the window")
	}

	failing, _ := releaseServer(t, http.StatusInternalServerError, "")
	c = NewController(&grabber.Settings{}, func() { notified++ })
	notified = 0
	c.CheckUpdate(context.Background(), "v1.12.0", testSource(failing))
	if u := c.Update(); u != nil {
		t.Errorf("Update() = %+v after a failed check, want nil", u)
	}
	if notified != 0 {
		t.Error("a failed check notifies the window")
	}
	if log := c.Log(); len(log) != 0 {
		t.Errorf("log = %+v after a failed check, want nothing in the window", log)
	}
}

func TestCheckUpdateStopsWithItsContext(t *testing.T) {
	srv, _ := releaseServer(t, http.StatusOK, `{"tag_name":"v2.0.0"}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := checkUpdate(ctx, update.Check{Client: "gui", Version: "v1.12.0"}, testSource(srv)); err == nil || got != nil {
		t.Errorf("checkUpdate with a cancelled context = %+v, %v; want no update and an error", got, err)
	}
}

// the update check tells the Worker the window's language, and the system's
// locale only when the app follows the system
func TestUpdateCheckSendsTheLanguage(t *testing.T) {
	var h http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h = r.Header.Clone()
		_, _ = w.Write([]byte(`{"tag_name":"v1.12.0"}`))
	}))
	t.Cleanup(srv.Close)

	cases := []struct {
		pref, locale string
		want         map[string]string
		absent       []string
	}{
		{pref: "", locale: "fr-FR", want: map[string]string{"X-MD-Lang": "system", "X-MD-Syslang": "fr-FR"}},
		{pref: "", locale: "", want: map[string]string{"X-MD-Lang": "system"}, absent: []string{"X-MD-Syslang"}},
		{pref: "ja", locale: "fr-FR", want: map[string]string{"X-MD-Lang": "ja"}, absent: []string{"X-MD-Syslang"}},
		{pref: "", locale: "ca_ES.UTF-8@valencia", want: map[string]string{"X-MD-Lang": "system", "X-MD-Syslang": "ca-ES"}},
	}
	for _, tc := range cases {
		c := NewController(&grabber.Settings{}, nil)
		c.SetPrefs(func(p *PrefsDTO) { p.UILanguage = tc.pref })
		c.SetSystemLocale(tc.locale)
		c.CheckUpdate(context.Background(), "v1.11.0", testSource(srv))
		for k, v := range tc.want {
			if got := h.Get(k); got != v {
				t.Errorf("pref %q, locale %q: %s = %q, want %q", tc.pref, tc.locale, k, got, v)
			}
		}
		for _, k := range tc.absent {
			if h.Get(k) != "" {
				t.Errorf("pref %q: %s sent, want none", tc.pref, k)
			}
		}
		if h.Get("X-MD-Client") != "gui" {
			t.Errorf("X-MD-Client = %q, want gui", h.Get("X-MD-Client"))
		}
	}
}

func TestShouldCheckUpdates(t *testing.T) {
	on, off := PrefsDTO{CheckUpdates: true}, PrefsDTO{}
	cases := []struct {
		tag   string
		prefs PrefsDTO
		want  bool
	}{
		{"", on, false},
		{"", off, false},
		{"develop", on, false},
		{"v1.12.0", off, false},
		{"v1.12.0", on, true},
	}
	for _, c := range cases {
		if got := shouldCheckUpdates(c.tag, c.prefs); got != c.want {
			t.Errorf("shouldCheckUpdates(%q, %+v) = %v, want %v", c.tag, c.prefs, got, c.want)
		}
	}
}

func TestClaimUpdateCheckRefusesASecondWhileOneRuns(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	if !c.claimUpdateCheck() {
		t.Fatal("the first check was refused")
	}
	if c.claimUpdateCheck() {
		t.Error("a second check in the same session was allowed")
	}
}

func TestStateCarriesTheReleaseAndTheUpdate(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	a := newApp(c, &fakeSink{}, "", "v1.12.0", "v1.12.0")
	if st := a.State(); st.ReleaseURL != repoURL+"/releases/tag/v1.12.0" || st.Update != nil {
		t.Fatalf("State() before a check = %q, %+v", st.ReleaseURL, st.Update)
	}

	srv, _ := releaseServer(t, http.StatusOK, `{"tag_name":"v2.0.0"}`)
	c.CheckUpdate(context.Background(), "v1.12.0", testSource(srv))
	want := UpdateDTO{Latest: "v2.0.0", URL: latestReleasePage}
	if st := a.State(); st.Update == nil || *st.Update != want {
		t.Errorf("State().Update = %+v, want %+v", st.Update, want)
	}

	dev := newApp(NewController(&grabber.Settings{}, nil), &fakeSink{}, "", "", "abc123")
	if st := dev.State(); st.ReleaseURL != "" {
		t.Errorf("a dev build's ReleaseURL = %q, want none", st.ReleaseURL)
	}
}

// releaseWith is the latest-release API's answer for a release tag with assets
func releaseWith(t *testing.T, tag string, assets ...Asset) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"tag_name": tag, "assets": assets})
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

// releaseAsset is an asset of the release tag, downloaded from its own page
func releaseAsset(tag, name string, size int64) Asset {
	return Asset{Name: name, URL: installerURLPrefix + tag + "/" + name, Size: size}
}

// forceChannel makes the app's install channel ch until the test ends
func forceChannel(t *testing.T, ch string) {
	t.Helper()
	saved := installChannel
	installChannel = ch
	t.Cleanup(func() { installChannel = saved })
}

func TestAndroidAPK(t *testing.T) {
	const tag = "v30.0.1"
	apkName := func(abi string) string { return "manga-downloader-android-" + tag + "-" + abi + ".apk" }
	both := []Asset{releaseAsset(tag, apkName("arm64"), 9), releaseAsset(tag, apkName("x86_64"), 9)}
	cases := []struct {
		name   string
		assets []Asset
		goarch string
		want   string
	}{
		{"arm64 picks its APK", both, "arm64", apkName("arm64")},
		{"amd64 picks the x86_64 APK", both, "amd64", apkName("x86_64")},
		{"no APK on the release", []Asset{releaseAsset(tag, "manga-downloader-gui-"+tag+"-windows-amd64.zip", 3)}, "arm64", ""},
		{"an arch with no APK", both, "386", ""},
		{"a URL outside the release", []Asset{{Name: apkName("arm64"), URL: "https://example.com/a.apk", Size: 9}}, "arm64", ""},
		{"a URL under another tag", []Asset{{Name: apkName("arm64"), URL: installerURLPrefix + "v30.0.0/" + apkName("arm64"), Size: 9}}, "arm64", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := androidAPK(tc.assets, tag, tc.goarch)
			switch {
			case tc.want == "" && got != nil:
				t.Errorf("androidAPK = %+v, want none", got)
			case tc.want != "" && (got == nil || got.Name != tc.want):
				t.Errorf("androidAPK = %+v, want %s", got, tc.want)
			}
		})
	}
}

// the update a phone is offered says how it installs, and what Android downloads
func TestPhoneUpdateSaysHowItInstalls(t *testing.T) {
	const tag = "v30.0.1"
	abi := androidABI(runtime.GOARCH)
	if abi == "" {
		t.Skipf("no APK for %s", runtime.GOARCH)
	}
	apk := releaseAsset(tag, "manga-downloader-android-"+tag+"-"+abi+".apk", 9)
	manifest := releaseAsset(tag, "manifest.json", 3)
	signature := releaseAsset(tag, "signature", 3)
	ipa := releaseAsset(tag, "manga-downloader-ios-"+tag+".ipa", 5)

	cases := []struct {
		name       string
		goos       string
		channel    string
		assets     []Asset
		wantUpdate bool
		install    string
		download   string
	}{
		{"android with its APK", "android", "", []Asset{apk}, true, "apk", apk.Name},
		{"android without its APK", "android", "", nil, true, "apk", ""},
		{"ios sideloaded", "ios", "", []Asset{ipa}, true, "sideload", ""},
		{"ios PAL before Apple's package", "ios", "pal", []Asset{ipa}, false, "", ""},
		{"ios PAL with the manifest only", "ios", "pal", []Asset{ipa, manifest}, false, "", ""},
		{"ios PAL with Apple's package", "ios", "pal", []Asset{ipa, manifest, signature}, true, "pal", ""},
		{"desktop", "linux", "", nil, true, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forceHost(t, tc.goos)
			forceChannel(t, tc.channel)
			srv, _ := releaseServer(t, http.StatusOK, releaseWith(t, tag, tc.assets...))
			got, err := checkUpdate(context.Background(), update.Check{Client: "gui", Version: "v30.0.0"}, testSource(srv))
			if err != nil {
				t.Fatal(err)
			}
			if (got != nil) != tc.wantUpdate {
				t.Fatalf("checkUpdate = %+v, want an update: %v", got, tc.wantUpdate)
			}
			if got == nil {
				return
			}
			if got.Install != tc.install {
				t.Errorf("Install = %q, want %q", got.Install, tc.install)
			}
			download := ""
			if got.Download != nil {
				download = got.Download.Name
			}
			if download != tc.download {
				t.Errorf("Download = %q, want %q", download, tc.download)
			}
		})
	}
}

func TestUpdateDTOCarriesTheInstall(t *testing.T) {
	forceHost(t, "android")
	abi := androidABI(runtime.GOARCH)
	if abi == "" {
		t.Skipf("no APK for %s", runtime.GOARCH)
	}
	const tag = "v30.0.1"
	apk := releaseAsset(tag, "manga-downloader-android-"+tag+"-"+abi+".apk", 9)
	c := NewController(&grabber.Settings{}, nil)
	a := newApp(c, &fakeSink{}, "", "v30.0.0", "v30.0.0")
	srv, _ := releaseServer(t, http.StatusOK, releaseWith(t, tag, apk))
	c.CheckUpdate(context.Background(), "v30.0.0", testSource(srv))

	want := UpdateDTO{Latest: tag, URL: latestReleasePage, Install: "apk", Download: apk.URL}
	if st := a.State(); st.Update == nil || *st.Update != want {
		t.Errorf("State().Update = %+v, want %+v", st.Update, want)
	}
}

// countingSource answers every request with body and counts them
func countingSource(t *testing.T, body string) (*atomic.Int32, update.Source) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return &n, testSource(srv)
}

// checkIdle reports whether no update check is running
func checkIdle(c *Controller) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return !c.updateChecking
}

// resumeFixture is a phone's App whose clock the test moves, with a counting
// update source that has answered its startup check
func resumeFixture(t *testing.T, goos string) (*App, *atomic.Int32, *time.Time) {
	t.Helper()
	forceHost(t, goos)
	a, _, _ := newTestApp(t, 1)
	a.tag = "v1.2.3"
	requests, src := countingSource(t, releaseWith(t, "v1.2.3"))
	a.updateSource = src
	clock := time.Now()
	a.now = func() time.Time { return clock }
	a.SetSystemLocale("en")
	waitUntil(t, "the startup check", func() bool { return requests.Load() == 1 && checkIdle(a.ctrl) })

	return a, requests, &clock
}

func TestPhoneChecksAgainOnceADayIsOver(t *testing.T) {
	a, requests, clock := resumeFixture(t, "android")
	start := *clock

	*clock = start.Add(23 * time.Hour)
	a.Resumed()
	if requests.Load() != 1 || !checkIdle(a.ctrl) {
		t.Errorf("Resumed within a day made a check: %d requests", requests.Load())
	}

	*clock = start.Add(24 * time.Hour)
	a.Resumed()
	waitUntil(t, "the check after a day", func() bool { return requests.Load() == 2 && checkIdle(a.ctrl) })
}

func TestResumedDoesNothingBeforeTheFirstCheck(t *testing.T) {
	forceHost(t, "android")
	a, _, _ := newTestApp(t, 1)
	a.tag = "v1.2.3"
	requests, src := countingSource(t, releaseWith(t, "v1.2.3"))
	a.updateSource = src
	a.Resumed()
	if n := requests.Load(); n != 0 || !checkIdle(a.ctrl) {
		t.Errorf("Resumed before any check made %d requests", n)
	}
}

func TestDesktopNeverChecksOnResume(t *testing.T) {
	a, requests, clock := resumeFixture(t, "linux")
	*clock = clock.Add(48 * time.Hour)
	a.Resumed()
	if requests.Load() != 1 || !checkIdle(a.ctrl) {
		t.Errorf("Resumed on desktop made a check: %d requests", requests.Load())
	}
}

func TestResumedRespectsTheCheckPref(t *testing.T) {
	a, requests, clock := resumeFixture(t, "android")
	if err := a.SetCheckUpdates(false); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(48 * time.Hour)
	a.Resumed()
	if requests.Load() != 1 || !checkIdle(a.ctrl) {
		t.Errorf("Resumed with updates off made a check: %d requests", requests.Load())
	}
}

// a phone whose check fails is told nothing in the window, as on desktop
func TestPhoneFailedUpdateCheckStaysSilent(t *testing.T) {
	forceHost(t, "ios")
	c := NewController(&grabber.Settings{}, nil)
	failing, _ := releaseServer(t, http.StatusInternalServerError, "")
	c.CheckUpdate(context.Background(), "v30.0.0", testSource(failing))
	if u := c.Update(); u != nil {
		t.Errorf("Update() = %+v after a failed check, want nil", u)
	}
	if log := c.Log(); len(log) != 0 {
		t.Errorf("log = %+v after a failed check, want nothing in the window", log)
	}
}
