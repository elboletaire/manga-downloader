package checklist

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	whatsNewLimit    = 4000 // runes, App Store Connect's cap
	whatsNewFallback = "Bug fixes and improvements."
	whatsNewMore     = "More in the release notes on GitHub."
)

var (
	whatsNewBlockRe = regexp.MustCompile(`(?s)<!-- whats-new(.*?)-->`)
	htmlCommentRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	codeSpanRe      = regexp.MustCompile("`[^`]*`")
	autolinkRe      = regexp.MustCompile(`<(https?://[^>\s]+)>`)
	htmlTagRe       = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	imageRe         = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	linkRe          = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	boldRe          = regexp.MustCompile(`\*\*|__`)
	italicRe        = regexp.MustCompile(`\*([^\s*](?:[^*]*[^\s*])?)\*`)
	headingRe       = regexp.MustCompile(`^#+\s*`)
	doubleSpaceRe   = regexp.MustCompile(` {2,}`)
	prRefRe         = regexp.MustCompile(` \(#\d+(?:, ?#\d+)*\)`)
	tableRuleRe     = regexp.MustCompile(`^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?$`)
)

// WhatsNew is the What's New text of a release: the <!-- whats-new --> block
// when the notes have one, else their Markdown as plain text.
func WhatsNew(releaseBody string) string {
	var text string
	if m := whatsNewBlockRe.FindStringSubmatch(releaseBody); m != nil {
		text = m[1]
	} else {
		text = plainText(releaseBody)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return whatsNewFallback
	}
	return cutAtLine(text, whatsNewLimit)
}

// plainText strips the Markdown and HTML of the notes, line by line. Indentation
// stays, so nested list items keep their level.
func plainText(body string) string {
	body = htmlCommentRe.ReplaceAllString(body, "")
	var lines []string
	for _, raw := range strings.Split(body, "\n") {
		content := strings.TrimSpace(raw)
		if tableRuleRe.MatchString(content) || strings.HasPrefix(content, "**Full Changelog**") {
			continue
		}
		line := ""
		if text := plainContent(content); text != "" {
			indent := raw[:len(raw)-len(strings.TrimLeft(raw, " \t"))]
			line = indent + text
		}
		// blank runs collapse to one, and leading ones go
		if line == "" && (len(lines) == 0 || lines[len(lines)-1] == "") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// plainContent turns one trimmed line of Markdown into text.
func plainContent(s string) string {
	s = headingRe.ReplaceAllString(s, "")
	s = strings.TrimPrefix(s, "> ")
	// the markup inside code spans is literal, so it's left alone
	s = outsideCode(s, func(t string) string {
		t = autolinkRe.ReplaceAllString(t, "$1")
		t = htmlTagRe.ReplaceAllString(t, "")
		t = imageRe.ReplaceAllString(t, "")
		t = linkRe.ReplaceAllString(t, "$1")
		t = boldRe.ReplaceAllString(t, "")
		t = italicRe.ReplaceAllString(t, "$1")
		// what the removals leave behind
		return doubleSpaceRe.ReplaceAllString(t, " ")
	})
	s = prRefRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "`", "")
	return strings.TrimSpace(dropSymbols(s))
}

// outsideCode applies f to the parts of s that aren't in code spans.
func outsideCode(s string, f func(string) string) string {
	var b strings.Builder
	last := 0
	for _, loc := range codeSpanRe.FindAllStringIndex(s, -1) {
		b.WriteString(f(s[last:loc[0]]))
		b.WriteString(s[loc[0]:loc[1]])
		last = loc[1]
	}
	b.WriteString(f(s[last:]))
	return b.String()
}

// dropSymbols removes emoji (Unicode category So) and the variation selector
// that makes one colourful.
func dropSymbols(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\uFE0F' || unicode.Is(unicode.So, r) {
			return -1
		}
		return r
	}, s)
}

// cutAtLine keeps text within limit runes. When it doesn't fit, it ends at the
// last whole line before whatsNewMore, which takes the last line.
func cutAtLine(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	room := limit - utf8.RuneCountInString("\n\n"+whatsNewMore)
	head := string([]rune(text)[:room])
	if i := strings.LastIndex(head, "\n"); i >= 0 {
		head = head[:i]
	}
	head = strings.TrimSpace(head)
	if head == "" {
		return whatsNewMore
	}
	return head + "\n\n" + whatsNewMore
}
