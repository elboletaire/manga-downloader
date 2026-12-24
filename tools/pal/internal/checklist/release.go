package checklist

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
)

// releaseTagRe matches the tags of releases the workflow plans: vX.Y.Z.
var releaseTagRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// notifyFooter closes the body of an issue the workflow opens.
const notifyFooter = "Opened by the `AltStore PAL` workflow, which closes it once nothing is needed from a person."

// Newest returns the newest published release whose tag is vX.Y.Z and newer
// than after, when after isn't empty, with its notes and asset names. tag is
// "" when there is none. Only the first page of releases is read.
func (g *GitHub) Newest(ctx context.Context, after string) (tag, body string, assets []string, err error) {
	var list []struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Body       string `json:"body"`
		Assets     []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if _, err := g.request(ctx, http.MethodGet, g.repoURL("/releases?per_page=100"), nil, &list); err != nil {
		return "", "", nil, err
	}
	var best int
	for i, rel := range list {
		if rel.Draft || rel.Prerelease || !releaseTagRe.MatchString(rel.TagName) {
			continue
		}
		if after != "" && !newer(rel.TagName, after) {
			continue
		}
		if tag == "" || newer(rel.TagName, tag) {
			tag, best = rel.TagName, i
		}
	}
	if tag == "" {
		return "", "", nil, nil
	}
	for _, a := range list[best].Assets {
		assets = append(assets, a.Name)
	}
	return tag, list[best].Body, assets, nil
}

// EditRelease applies edit to the notes of the release of tag and saves them,
// but only when the edit changes them.
func (g *GitHub) EditRelease(ctx context.Context, tag string, edit func(string) string) error {
	var rel struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
	}
	if _, err := g.request(ctx, http.MethodGet, g.repoURL("/releases/tags/"+url.PathEscape(tag)), nil, &rel); err != nil {
		return err
	}
	body := edit(rel.Body)
	if body == rel.Body {
		return nil
	}
	// legacy keeps an older release from becoming the latest one
	target := g.repoURL(fmt.Sprintf("/releases/%d", rel.ID))
	_, err := g.request(ctx, http.MethodPatch, target, map[string]any{"body": body, "make_latest": "legacy"}, nil)
	return err
}

// Notify tells owner about tag: it reopens the PAL issue of tag when it is
// closed, or opens one with text, and comments text on it. An open issue only
// gets the comment.
func (g *GitHub) Notify(ctx context.Context, tag, owner, text string) error {
	issues, err := g.checklists(ctx, "all")
	if err != nil {
		return err
	}
	var found *Issue
	for i := range issues {
		iss := issues[i]
		if iss.Tag != tag {
			continue
		}
		if found == nil || iss.Open || (!found.Open && iss.Number > found.Number) {
			found = &iss
		}
	}
	if found == nil {
		body := text + "\n\n---\n\n" + notifyFooter
		_, err := g.request(ctx, http.MethodPost, g.repoURL("/issues"),
			map[string]any{"title": Title(tag), "assignees": []string{owner}, "body": body}, nil)
		return err
	}
	if !found.Open {
		_, err := g.request(ctx, http.MethodPatch, g.issueURL(found.Number, ""), map[string]string{"state": "open"}, nil)
		if err != nil {
			return err
		}
	}
	return g.Comment(ctx, found.Number, text)
}

// CloseOpen closes the open PAL issues whose tag match accepts, posting
// comment first when it isn't empty.
func (g *GitHub) CloseOpen(ctx context.Context, comment string, match func(tag string) bool) error {
	issues, err := g.checklists(ctx, "open")
	if err != nil {
		return err
	}
	for _, iss := range issues {
		if !match(iss.Tag) {
			continue
		}
		if err := g.Close(ctx, iss.Number, comment); err != nil {
			return err
		}
	}
	return nil
}
