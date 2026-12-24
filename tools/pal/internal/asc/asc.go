// Package asc is the App Store Connect client of tools/pal. It sends only the
// calls the AltStore PAL pass needs, and none that release, price or delete.
package asc

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	defaultBaseURL   = "https://api.appstoreconnect.apple.com"
	audience         = "appstoreconnect-v1"
	tokenLifetime    = 20 * time.Minute
	tokenRenewBefore = 2 * time.Minute

	platformIOS            = "IOS"
	reviewTypeNotarization = "NOTARIZATION"
	releaseTypeManual      = "MANUAL"
	submissionStateFilter  = "READY_FOR_REVIEW,WAITING_FOR_REVIEW,IN_REVIEW,UNRESOLVED_ISSUES,CANCELING,COMPLETING"
	versionFields          = "versionString,appVersionState,reviewType,releaseType,build"
	localizationFields     = "locale,whatsNew"
	buildFields            = "version,processingState,expired,uploadedDate"
	pageLimit              = "200"
	itemsPageLimit         = "50"
)

// allowed is every request the client may send. Ids are App Store Connect's
// [0-9A-Za-z-] strings, so an id can't add a path segment.
var allowed = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodGet, regexp.MustCompile(`^/v1/apps$`)},
	{http.MethodGet, regexp.MustCompile(`^/v1/builds$`)},
	{http.MethodGet, regexp.MustCompile(`^/v1/apps/[0-9A-Za-z-]+/appStoreVersions$`)},
	{http.MethodGet, regexp.MustCompile(`^/v1/appStoreVersions/[0-9A-Za-z-]+$`)},
	{http.MethodPost, regexp.MustCompile(`^/v1/appStoreVersions$`)},
	{http.MethodPatch, regexp.MustCompile(`^/v1/appStoreVersions/[0-9A-Za-z-]+$`)},
	{http.MethodPatch, regexp.MustCompile(`^/v1/appStoreVersions/[0-9A-Za-z-]+/relationships/build$`)},
	{http.MethodGet, regexp.MustCompile(`^/v1/appStoreVersions/[0-9A-Za-z-]+/appStoreVersionLocalizations$`)},
	{http.MethodPatch, regexp.MustCompile(`^/v1/appStoreVersionLocalizations/[0-9A-Za-z-]+$`)},
	{http.MethodGet, regexp.MustCompile(`^/v1/reviewSubmissions$`)},
	{http.MethodPost, regexp.MustCompile(`^/v1/reviewSubmissions$`)},
	{http.MethodPost, regexp.MustCompile(`^/v1/reviewSubmissionItems$`)},
	{http.MethodPatch, regexp.MustCompile(`^/v1/reviewSubmissions/[0-9A-Za-z-]+$`)},
	{http.MethodGet, regexp.MustCompile(`^/v1/reviewSubmissions/[0-9A-Za-z-]+/items$`)},
	{http.MethodGet, regexp.MustCompile(`^/v1/appStoreVersions/[0-9A-Za-z-]+/alternativeDistributionPackage$`)},
}

var (
	// ErrNotAllowed is returned for a request outside the allowlist.
	ErrNotAllowed = errors.New("asc: request not in the allowlist")
	// ErrDryRun is returned for a write while DryRun is set.
	ErrDryRun = errors.New("asc: dry run, no write sent")
	// ErrNotNotarization refuses to submit a version that isn't a notarization.
	ErrNotNotarization = errors.New("asc: version is not a NOTARIZATION review")
	// ErrNotSole refuses to submit a submission that holds anything but the one version.
	ErrNotSole = errors.New("asc: submission holds other items")
	// ErrPaged is returned for a list with more pages, so no caller acts on a partial list.
	ErrPaged = errors.New("asc: reply has more pages than this client reads")
)

// Config configures a Client. KeyPath is a PKCS#8 P-256 .p8 file.
type Config struct {
	BaseURL  string
	KeyID    string
	IssuerID string
	KeyPath  string
	DryRun   bool
	HTTP     *http.Client
	Now      func() time.Time
}

// Client calls App Store Connect as one API key.
type Client struct {
	cfg      Config
	key      *ecdsa.PrivateKey
	token    string
	tokenExp time.Time
}

// Error is a non-2xx reply. Its codes and details come from the reply's errors;
// the body is never kept.
type Error struct {
	Status  int
	Codes   []string
	Details []string
}

func (e *Error) Error() string {
	if len(e.Details) == 0 {
		return fmt.Sprintf("App Store Connect replied %d", e.Status)
	}
	return fmt.Sprintf("App Store Connect replied %d: %s", e.Status, strings.Join(e.Details, "; "))
}

// readError is a reply whose body broke off while it was read.
type readError struct{ err error }

func (e *readError) Error() string { return "asc: reading the reply: " + e.err.Error() }
func (e *readError) Unwrap() error { return e.err }

// Build is an uploaded build. Number is the build's version, not the app's.
type Build struct {
	ID              string
	Number          string
	ProcessingState string
	Expired         bool
	Uploaded        time.Time
}

// Version is an App Store version.
type Version struct {
	ID            string
	VersionString string
	State         string
	ReviewType    string
	ReleaseType   string
	BuildID       string
}

// Submission is a review submission. VersionIDs lists its app store versions;
// OtherItems counts the items that aren't one.
type Submission struct {
	ID         string
	State      string
	VersionIDs []string
	OtherItems int
}

// Localization is one language of a version, with its What's New text.
type Localization struct {
	ID       string
	Locale   string
	WhatsNew string
}

// New loads the key and returns a client. It sends nothing.
func New(cfg Config) (*Client, error) {
	if cfg.KeyID == "" || cfg.IssuerID == "" || cfg.KeyPath == "" {
		return nil, errors.New("asc: key ID, issuer ID and key path are required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	// A 307 or 308 would resend the method, body and token to a path the allowlist
	// never checked, so a 3xx is returned as the reply. The caller's client is copied.
	h := http.Client{Timeout: 30 * time.Second}
	if cfg.HTTP != nil {
		h = *cfg.HTTP
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cfg.HTTP = &h
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	key, err := loadKey(cfg.KeyPath)
	if err != nil {
		return nil, err
	}
	return &Client{cfg: cfg, key: key}, nil
}

// IsTransient reports whether a failure is worth retrying on the next pass: a
// 429, a 5xx, a network error, or a reply cut off while it was read.
func IsTransient(err error) bool {
	var apiErr *Error
	var urlErr *url.Error
	var readErr *readError
	if errors.As(err, &apiErr) {
		return apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500
	}
	return errors.As(err, &urlErr) || errors.As(err, &readErr)
}

// IsForbidden reports a 401 or 403, which means the key's role is wrong or it
// was revoked.
func IsForbidden(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden)
}

// AppID returns the id of the app with the bundle ID.
func (c *Client) AppID(ctx context.Context, bundleID string) (string, error) {
	var reply struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	query := url.Values{"filter[bundleId]": {bundleID}, "fields[apps]": {"bundleId"}, "limit": {pageLimit}}
	if err := c.do(ctx, http.MethodGet, "/v1/apps", query, nil, &reply); err != nil {
		return "", err
	}
	if len(reply.Data) == 0 {
		return "", fmt.Errorf("asc: no app with bundle ID %s", bundleID)
	}
	return reply.Data[0].ID, nil
}

// Builds returns the app's builds of a version, newest first.
func (c *Client) Builds(ctx context.Context, appID, version string) ([]Build, error) {
	var reply struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Version         string `json:"version"`
				ProcessingState string `json:"processingState"`
				Expired         bool   `json:"expired"`
				UploadedDate    string `json:"uploadedDate"`
			} `json:"attributes"`
		} `json:"data"`
	}
	query := url.Values{
		"filter[app]":                        {appID},
		"filter[preReleaseVersion.version]":  {version},
		"filter[preReleaseVersion.platform]": {platformIOS},
		"sort":                               {"-uploadedDate"},
		"fields[builds]":                     {buildFields},
		"limit":                              {pageLimit},
	}
	if err := c.do(ctx, http.MethodGet, "/v1/builds", query, nil, &reply); err != nil {
		return nil, err
	}
	builds := make([]Build, 0, len(reply.Data))
	for _, d := range reply.Data {
		uploaded, err := parseTime(d.Attributes.UploadedDate)
		if err != nil {
			return nil, err
		}
		builds = append(builds, Build{
			ID:              d.ID,
			Number:          d.Attributes.Version,
			ProcessingState: d.Attributes.ProcessingState,
			Expired:         d.Attributes.Expired,
			Uploaded:        uploaded,
		})
	}
	return builds, nil
}

// Versions returns the app's iOS versions.
func (c *Client) Versions(ctx context.Context, appID string) ([]Version, error) {
	var reply struct {
		Data []appStoreVersion `json:"data"`
	}
	query := url.Values{
		"filter[platform]":         {platformIOS},
		"fields[appStoreVersions]": {versionFields},
		"include":                  {"build"},
		"fields[builds]":           {"version"},
		"limit":                    {pageLimit},
	}
	if err := c.do(ctx, http.MethodGet, "/v1/apps/"+appID+"/appStoreVersions", query, nil, &reply); err != nil {
		return nil, err
	}
	versions := make([]Version, 0, len(reply.Data))
	for _, v := range reply.Data {
		versions = append(versions, v.version())
	}
	return versions, nil
}

// Version returns one version by id.
func (c *Client) Version(ctx context.Context, id string) (Version, error) {
	var reply struct {
		Data appStoreVersion `json:"data"`
	}
	query := url.Values{
		"fields[appStoreVersions]": {versionFields},
		"include":                  {"build"},
		"fields[builds]":           {"version"},
	}
	if err := c.do(ctx, http.MethodGet, "/v1/appStoreVersions/"+id, query, nil, &reply); err != nil {
		return Version{}, err
	}
	return reply.Data.version(), nil
}

// CreateVersion creates an iOS notarization version, manual release.
func (c *Client) CreateVersion(ctx context.Context, appID, versionString string) (Version, error) {
	body := map[string]any{"data": map[string]any{
		"type": "appStoreVersions",
		"attributes": map[string]string{
			"platform":      platformIOS,
			"versionString": versionString,
			"reviewType":    reviewTypeNotarization,
			"releaseType":   releaseTypeManual,
		},
		"relationships": map[string]any{
			"app": map[string]any{"data": map[string]string{"type": "apps", "id": appID}},
		},
	}}
	var reply struct {
		Data appStoreVersion `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/appStoreVersions", nil, body, &reply); err != nil {
		return Version{}, err
	}
	return reply.Data.version(), nil
}

// UpdateVersion sets a version's review and release type, and its version string
// when versionString isn't empty.
func (c *Client) UpdateVersion(ctx context.Context, id, versionString string) (Version, error) {
	attributes := map[string]string{"reviewType": reviewTypeNotarization, "releaseType": releaseTypeManual}
	if versionString != "" {
		attributes["versionString"] = versionString
	}
	body := map[string]any{"data": map[string]any{
		"type":       "appStoreVersions",
		"id":         id,
		"attributes": attributes,
	}}
	var reply struct {
		Data appStoreVersion `json:"data"`
	}
	if err := c.do(ctx, http.MethodPatch, "/v1/appStoreVersions/"+id, nil, body, &reply); err != nil {
		return Version{}, err
	}
	return reply.Data.version(), nil
}

// SetBuild attaches a build to a version.
func (c *Client) SetBuild(ctx context.Context, versionID, buildID string) error {
	body := map[string]any{"data": map[string]string{"type": "builds", "id": buildID}}
	return c.do(ctx, http.MethodPatch, "/v1/appStoreVersions/"+versionID+"/relationships/build", nil, body, nil)
}

// Localizations returns a version's localizations.
func (c *Client) Localizations(ctx context.Context, versionID string) ([]Localization, error) {
	var reply struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Locale   string `json:"locale"`
				WhatsNew string `json:"whatsNew"`
			} `json:"attributes"`
		} `json:"data"`
	}
	query := url.Values{"fields[appStoreVersionLocalizations]": {localizationFields}, "limit": {pageLimit}}
	path := "/v1/appStoreVersions/" + versionID + "/appStoreVersionLocalizations"
	if err := c.do(ctx, http.MethodGet, path, query, nil, &reply); err != nil {
		return nil, err
	}
	locs := make([]Localization, 0, len(reply.Data))
	for _, d := range reply.Data {
		locs = append(locs, Localization{ID: d.ID, Locale: d.Attributes.Locale, WhatsNew: d.Attributes.WhatsNew})
	}
	return locs, nil
}

// SetWhatsNew sets the What's New text of one localization.
func (c *Client) SetWhatsNew(ctx context.Context, localizationID, text string) error {
	body := map[string]any{"data": map[string]any{
		"type":       "appStoreVersionLocalizations",
		"id":         localizationID,
		"attributes": map[string]string{"whatsNew": text},
	}}
	return c.do(ctx, http.MethodPatch, "/v1/appStoreVersionLocalizations/"+localizationID, nil, body, nil)
}

// Submissions returns the app's open review submissions, with their items read
// one submission at a time.
func (c *Client) Submissions(ctx context.Context, appID string) ([]Submission, error) {
	var reply struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				State string `json:"state"`
			} `json:"attributes"`
		} `json:"data"`
	}
	query := url.Values{
		"filter[app]":               {appID},
		"filter[state]":             {submissionStateFilter},
		"fields[reviewSubmissions]": {"state"},
		"limit":                     {pageLimit},
	}
	if err := c.do(ctx, http.MethodGet, "/v1/reviewSubmissions", query, nil, &reply); err != nil {
		return nil, err
	}
	subs := make([]Submission, 0, len(reply.Data))
	for _, d := range reply.Data {
		refs, err := c.itemVersions(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		s := Submission{ID: d.ID, State: d.Attributes.State}
		for _, ref := range refs {
			if ref == "" {
				s.OtherItems++
			} else {
				s.VersionIDs = append(s.VersionIDs, ref)
			}
		}
		subs = append(subs, s)
	}
	return subs, nil
}

// CreateSubmission opens an empty iOS review submission.
func (c *Client) CreateSubmission(ctx context.Context, appID string) (Submission, error) {
	body := map[string]any{"data": map[string]any{
		"type":       "reviewSubmissions",
		"attributes": map[string]string{"platform": platformIOS},
		"relationships": map[string]any{
			"app": map[string]any{"data": map[string]string{"type": "apps", "id": appID}},
		},
	}}
	var reply struct {
		Data struct {
			ID         string `json:"id"`
			Attributes struct {
				State string `json:"state"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/reviewSubmissions", nil, body, &reply); err != nil {
		return Submission{}, err
	}
	return Submission{ID: reply.Data.ID, State: reply.Data.Attributes.State}, nil
}

// AddVersion puts a version into a submission.
func (c *Client) AddVersion(ctx context.Context, submissionID, versionID string) error {
	body := map[string]any{"data": map[string]any{
		"type": "reviewSubmissionItems",
		"relationships": map[string]any{
			"reviewSubmission": map[string]any{"data": map[string]string{"type": "reviewSubmissions", "id": submissionID}},
			"appStoreVersion":  map[string]any{"data": map[string]string{"type": "appStoreVersions", "id": versionID}},
		},
	}}
	return c.do(ctx, http.MethodPost, "/v1/reviewSubmissionItems", nil, body, nil)
}

// Submit sends a submission to review. It refuses unless the version is a
// notarization and the submission holds that version and nothing else.
func (c *Client) Submit(ctx context.Context, submissionID, versionID string) error {
	version, err := c.Version(ctx, versionID)
	if err != nil {
		return err
	}
	if version.ReviewType != reviewTypeNotarization {
		return ErrNotNotarization
	}
	refs, err := c.itemVersions(ctx, submissionID)
	if err != nil {
		return err
	}
	if len(refs) != 1 || refs[0] != versionID {
		return ErrNotSole
	}
	body := map[string]any{"data": map[string]any{
		"type":       "reviewSubmissions",
		"id":         submissionID,
		"attributes": map[string]bool{"submitted": true},
	}}
	return c.do(ctx, http.MethodPatch, "/v1/reviewSubmissions/"+submissionID, nil, body, nil)
}

// PackageID returns the alternative distribution package id of a version. ok is
// false while Apple hasn't generated one, a 404 with NOT_FOUND; a wrong version
// id gets the same reply, so check the id first.
func (c *Client) PackageID(ctx context.Context, versionID string) (id string, ok bool, err error) {
	var reply struct {
		Data *struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	path := "/v1/appStoreVersions/" + versionID + "/alternativeDistributionPackage"
	if err := c.do(ctx, http.MethodGet, path, nil, nil, &reply); err != nil {
		var apiErr *Error
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound && slices.Contains(apiErr.Codes, "NOT_FOUND") {
			return "", false, nil
		}
		return "", false, err
	}
	if reply.Data == nil || reply.Data.ID == "" {
		return "", false, nil
	}
	return reply.Data.ID, true, nil
}

// itemVersions returns, for each item of a submission, the version it names,
// or "" for an item that names none.
func (c *Client) itemVersions(ctx context.Context, submissionID string) ([]string, error) {
	var reply struct {
		Data []struct {
			Relationships struct {
				AppStoreVersion struct {
					Data *struct {
						ID string `json:"id"`
					} `json:"data"`
				} `json:"appStoreVersion"`
			} `json:"relationships"`
		} `json:"data"`
	}
	query := url.Values{
		"include":                       {"appStoreVersion"},
		"fields[reviewSubmissionItems]": {"appStoreVersion"},
		"fields[appStoreVersions]":      {"versionString"},
		"limit":                         {itemsPageLimit},
	}
	if err := c.do(ctx, http.MethodGet, "/v1/reviewSubmissions/"+submissionID+"/items", query, nil, &reply); err != nil {
		return nil, err
	}
	refs := make([]string, 0, len(reply.Data))
	for _, d := range reply.Data {
		ref := ""
		if d.Relationships.AppStoreVersion.Data != nil {
			ref = d.Relationships.AppStoreVersion.Data.ID
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

// appStoreVersion is the JSON:API resource of a version.
type appStoreVersion struct {
	ID         string `json:"id"`
	Attributes struct {
		VersionString   string `json:"versionString"`
		AppVersionState string `json:"appVersionState"`
		ReviewType      string `json:"reviewType"`
		ReleaseType     string `json:"releaseType"`
	} `json:"attributes"`
	Relationships struct {
		Build struct {
			Data *struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"build"`
	} `json:"relationships"`
}

func (v appStoreVersion) version() Version {
	out := Version{
		ID:            v.ID,
		VersionString: v.Attributes.VersionString,
		State:         v.Attributes.AppVersionState,
		ReviewType:    v.Attributes.ReviewType,
		ReleaseType:   v.Attributes.ReleaseType,
	}
	if v.Relationships.Build.Data != nil {
		out.BuildID = v.Relationships.Build.Data.ID
	}
	return out
}

// do sends one request, after checking it against the allowlist, and decodes a
// 2xx reply into out when out isn't nil. It never retries.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, in, out any) error {
	if !isAllowed(method, path) {
		return ErrNotAllowed
	}
	if c.cfg.DryRun && method != http.MethodGet {
		return ErrDryRun
	}
	token, err := c.bearer()
	if err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		payload, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(payload)
	}
	target := c.cfg.BaseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return &readError{err: err}
	}
	if resp.StatusCode/100 != 2 {
		return newError(resp.StatusCode, data)
	}
	if len(data) == 0 {
		return nil
	}
	var page struct {
		Links struct {
			Next string `json:"next"`
		} `json:"links"`
	}
	// A reply that isn't JSON has no links; the decode below reports it.
	if json.Unmarshal(data, &page) == nil && page.Links.Next != "" {
		return ErrPaged
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

func isAllowed(method, path string) bool {
	for _, a := range allowed {
		if a.method == method && a.path.MatchString(path) {
			return true
		}
	}
	return false
}

// bearer returns the cached JWT, renewing it two minutes before it expires.
func (c *Client) bearer() (string, error) {
	now := c.cfg.Now()
	if c.token == "" || now.After(c.tokenExp.Add(-tokenRenewBefore)) {
		token, err := signJWT(c.key, c.cfg.KeyID, c.cfg.IssuerID, now)
		if err != nil {
			return "", err
		}
		c.token, c.tokenExp = token, now.Add(tokenLifetime)
	}
	return c.token, nil
}

func newError(status int, body []byte) *Error {
	var reply struct {
		Errors []struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	e := &Error{Status: status}
	// A body that isn't in Apple's error shape gives no codes or details.
	_ = json.Unmarshal(body, &reply)
	for _, x := range reply.Errors {
		e.Codes = append(e.Codes, x.Code)
		e.Details = append(e.Details, x.Detail)
	}
	return e
}

// parseTime accepts Apple's dates, which carry +0000 rather than +00:00 in some replies.
func parseTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("asc: bad date %q", s)
}

func loadKey(path string) (*ecdsa.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s: not a PEM file", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%s: want a P-256 EC key for ES256", path)
	}
	return key, nil
}

// signJWT returns an ES256 token. JWS wants the raw r||s signature, not the DER
// encoding ecdsa produces, so each half is padded to 32 bytes.
func signJWT(key *ecdsa.PrivateKey, keyID, issuer string, now time.Time) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "ES256", "kid": keyID, "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss": issuer,
		"iat": now.Unix(),
		"exp": now.Add(tokenLifetime).Unix(),
		"aud": audience,
	})
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}
