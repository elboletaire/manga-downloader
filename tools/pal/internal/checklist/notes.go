package checklist

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	whatsNewLimit    = 4000 // runes, App Store Connect's cap
	whatsNewFallback = "Bug fixes and improvements."
)

var (
	whatsNewBlockRe = regexp.MustCompile(`(?s)<!-- whats-new(.*?)-->`)
	htmlCommentRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	headingRe       = regexp.MustCompile(`^#+\s*`)
	linkRe          = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	prRefRe         = regexp.MustCompile(` \(#\d+\)`)
	emphasisRepl    = strings.NewReplacer("**", "", "__", "", "`", "")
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

// plainText strips the Markdown the notes use, line by line.
func plainText(body string) string {
	body = htmlCommentRe.ReplaceAllString(body, "")
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "**Full Changelog**") {
			continue
		}
		line = headingRe.ReplaceAllString(line, "")
		line = strings.TrimPrefix(line, "> ")
		line = linkRe.ReplaceAllString(line, "$1")
		line = prRefRe.ReplaceAllString(line, "")
		line = emphasisRepl.Replace(line)
		line = dropSymbols(line)
		line = strings.TrimSpace(line)
		// blank runs collapse to one, and leading ones go
		if line == "" && (len(lines) == 0 || lines[len(lines)-1] == "") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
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

// cutAtLine keeps at most limit runes, ending at the last whole line that fits.
// A first line longer than limit is cut inside, so the limit always holds.
func cutAtLine(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	head := string(runes[:limit])
	if i := strings.LastIndex(head, "\n"); i > 0 {
		head = head[:i]
	}
	return strings.TrimSpace(head)
}
