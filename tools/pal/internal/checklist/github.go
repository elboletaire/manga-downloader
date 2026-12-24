package checklist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// ErrDryRun is returned for every request a dry run refuses: all but GET.
var ErrDryRun = errors.New("dry run: the request writes, so it isn't sent")

// Error is a reply that isn't 2xx, with the request it answers.
type Error struct {
	Status  int
	Method  string
	Target  string
	Limited bool // a rate limit: Retry-After is set, or no requests are left
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d", e.Method, e.Target, e.Status)
}

// readError is a reply that broke off while it was read.
type readError struct{ err error }

func (e *readError) Error() string { return "reading the reply: " + e.err.Error() }
func (e *readError) Unwrap() error { return e.err }

// IsTransient reports a 429, a 5xx, a rate-limited 403, a network failure or a
// reply cut off while read, which the next pass retries.
func IsTransient(err error) bool {
	var apiErr *Error
	var urlErr *url.Error
	var readErr *readError
	if errors.As(err, &apiErr) {
		return apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500 ||
			(apiErr.Status == http.StatusForbidden && apiErr.Limited)
	}
	return errors.As(err, &urlErr) || errors.As(err, &readErr)
}

var nextLinkRe = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// GitHub talks to the REST API of one repository. Token is sent, never printed.
type GitHub struct {
	BaseURL string       // https://api.github.com, or a test server
	Repo    string       // owner/name
	Token   string       // sent as a bearer token, never printed
	DryRun  bool         // refuses every request but GET
	HTTP    *http.Client // nil means http.DefaultClient
}

type apiIssue struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	PullRequest *struct{} `json:"pull_request"`
	User        struct {
		Login string `json:"login"`
	} `json:"user"`
}

// Pending returns the newest open checklist whose PAL section Parse accepts,
// or nil. A body from the old wording is skipped, never edited.
func (g *GitHub) Pending(ctx context.Context) (*Issue, error) {
	issues, err := g.checklists(ctx, "open", titleRe)
	if err != nil {
		return nil, err
	}
	var best *Issue
	for i := range issues {
		iss := issues[i]
		if !iss.Open || !accepted(iss.Body) {
			continue
		}
		if best == nil || newer(iss.Tag, best.Tag) {
			best = &iss
		}
	}
	return best, nil
}

// ForTag returns the checklist of tag, open or closed, or nil when there is none.
func (g *GitHub) ForTag(ctx context.Context, tag string) (*Issue, error) {
	issues, err := g.checklists(ctx, "all", titleRe)
	if err != nil {
		return nil, err
	}
	for i := range issues {
		if issues[i].Tag == tag {
			return &issues[i], nil
		}
	}
	return nil, nil
}

// Issue reads issue n afresh, so an edit starts from the body GitHub has now.
func (g *GitHub) Issue(ctx context.Context, n int) (*Issue, error) {
	var a apiIssue
	if _, err := g.request(ctx, http.MethodGet, g.issueURL(n, ""), nil, &a); err != nil {
		return nil, err
	}
	return &Issue{Number: a.Number, Tag: tagOf(titleRe, a.Title), Body: a.Body, Open: a.State == "open"}, nil
}

// Edit applies edit to the body of issue n and saves it, but only when the
// edit changes it.
func (g *GitHub) Edit(ctx context.Context, n int, edit func(string) string) error {
	iss, err := g.Issue(ctx, n)
	if err != nil {
		return err
	}
	body := edit(iss.Body)
	if body == iss.Body {
		return nil
	}
	_, err = g.request(ctx, http.MethodPatch, g.issueURL(n, ""), map[string]string{"body": body}, nil)
	return err
}

// Comment posts text on issue n.
func (g *GitHub) Comment(ctx context.Context, n int, text string) error {
	_, err := g.request(ctx, http.MethodPost, g.issueURL(n, "/comments"), map[string]string{"body": text}, nil)
	return err
}

// Close posts comment, when not empty, and then closes issue n as completed.
func (g *GitHub) Close(ctx context.Context, n int, comment string) error {
	if comment != "" {
		if err := g.Comment(ctx, n, comment); err != nil {
			return err
		}
	}
	_, err := g.request(ctx, http.MethodPatch, g.issueURL(n, ""),
		map[string]string{"state": "closed", "state_reason": "completed"}, nil)
	return err
}

// Release reads the release of tag: its notes, its asset names and whether it's a pre-release.
func (g *GitHub) Release(ctx context.Context, tag string) (body string, assets []string, prerelease bool, err error) {
	var rel struct {
		Body       string `json:"body"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if _, err := g.request(ctx, http.MethodGet, g.repoURL("/releases/tags/"+url.PathEscape(tag)), nil, &rel); err != nil {
		return "", nil, false, err
	}
	for _, a := range rel.Assets {
		assets = append(assets, a.Name)
	}
	return rel.Body, assets, rel.Prerelease, nil
}

// Dispatch starts workflow (a file name, such as pages.yaml) on ref.
func (g *GitHub) Dispatch(ctx context.Context, workflow, ref string) error {
	target := g.repoURL("/actions/workflows/" + url.PathEscape(workflow) + "/dispatches")
	_, err := g.request(ctx, http.MethodPost, target, map[string]string{"ref": ref}, nil)
	return err
}

// checklists lists the issues of state (open, closed or all) whose titles title matches.
func (g *GitHub) checklists(ctx context.Context, state string, title *regexp.Regexp) ([]Issue, error) {
	var out []Issue
	// the search index lags, so every issue is listed and filtered here
	next := g.repoURL("/issues?state=" + state + "&per_page=100")
	for next != "" {
		var page []apiIssue
		header, err := g.request(ctx, http.MethodGet, next, nil, &page)
		if err != nil {
			return nil, err
		}
		for _, a := range page {
			tag := tagOf(title, a.Title)
			if tag == "" || a.PullRequest != nil || a.User.Login != Author {
				continue
			}
			out = append(out, Issue{Number: a.Number, Tag: tag, Body: a.Body, Open: a.State == "open"})
		}
		next = nextLink(header.Get("Link"))
		// the token goes to the next page, so it never leaves the API
		if next != "" && !strings.HasPrefix(next, g.BaseURL+"/") {
			return nil, fmt.Errorf("GET issues: next page %s is outside the API", next)
		}
	}
	return out, nil
}

func (g *GitHub) repoURL(suffix string) string {
	return g.BaseURL + "/repos/" + g.Repo + suffix
}

func (g *GitHub) issueURL(n int, suffix string) string {
	return g.repoURL(fmt.Sprintf("/issues/%d%s", n, suffix))
}

// request sends one call and decodes its JSON answer into out, when not nil.
// It returns the response headers, for the pagination link.
func (g *GitHub) request(ctx context.Context, method, target string, in, out any) (http.Header, error) {
	if g.DryRun && method != http.MethodGet {
		return nil, fmt.Errorf("%s %s: %w", method, target, ErrDryRun)
	}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if g.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	client := g.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		limited := resp.Header.Get("Retry-After") != "" || resp.Header.Get("X-RateLimit-Remaining") == "0"
		return nil, &Error{Status: resp.StatusCode, Method: method, Target: target, Limited: limited}
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &readError{fmt.Errorf("%s %s: %w", method, target, err)}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return nil, fmt.Errorf("%s %s: %w", method, target, err)
		}
	}
	return resp.Header, nil
}

// nextLink returns the URL of the next page in a Link header, or "".
func nextLink(header string) string {
	if m := nextLinkRe.FindStringSubmatch(header); m != nil {
		return m[1]
	}
	return ""
}
