package plan

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

type BodyPullRequests struct {
	URLs        []string
	ActiveLines map[string]string
}

func githubPRURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || !strings.EqualFold(u.Host, "github.com") || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	match := githubItemRE.FindStringSubmatch(u.EscapedPath())
	if match == nil || match[1] != "pull" {
		return ""
	}
	return "https://github.com" + strings.TrimSuffix(strings.ToLower(u.EscapedPath()), "/")
}

func PullRequestLookupURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if canonical := githubPRURL(raw); canonical != "" {
		return canonical
	}
	return raw
}

const (
	webURL      = `https?://[^\s<>()\[\]"'\x60]+`
	markdownURL = `\[[^\]\n]*\]\([ \t]*<?` + webURL + `>?(?:[ \t]+(?:"[^"]*"|'[^']*'|\([^()]*\)))?[ \t]*\)`
	prShorthand = `(?:\bPR[ \t]+#?|\B#)[0-9]+\b`
)

var (
	bodyReferenceRE  = regexp.MustCompile(`(?i)` + markdownURL + `|<` + webURL + `>|` + webURL + `|` + prShorthand)
	repoQualifierRE  = regexp.MustCompile(`[\w.-]+/[\w.-]+$`)
	activeBeforeRE   = regexp.MustCompile(`(?i)\b(current|open)[ \t]+(?:PR[ \t]+)?$`)
	activeAfterRE    = regexp.MustCompile(`(?i)^[ \t]+(?:is|remains|stays)[ \t]+(?:still[ \t]+)?open\b`)
	activeLabelRE    = regexp.MustCompile(`(?i)\b(current|open)[ \t]+(?:PR|pull request)\b|(?:\bPR[ \t]+#?|#)[0-9]+[ \t]+(?:is|remains|stays)[ \t]+(?:still[ \t]+)?open\b`)
	codeSpanMarkerRE = regexp.MustCompile("`+|\n[ \t\r]*\n")
)

func (p *Plan) BodyPullRequests() BodyPullRequests {
	var refs BodyPullRequests
	type mention struct{ ref, line string }
	var mentions []mention
	lines := strings.Split(p.body, "\n")
	if start, _, _ := findLogSection(lines, 0); start >= 0 {
		lines = lines[:start]
	}
	for i, prose := range bodyProseLines(lines) {
		for _, bounds := range bodyReferenceRE.FindAllStringIndex(prose, -1) {
			start, end := bounds[0], bounds[1]
			token := prose[start:end]
			if token[0] == '#' && repoQualifierRE.MatchString(prose[:start]) {
				continue
			}
			ref, active := bodyReference(token)
			if ref == "" {
				continue
			}
			if strings.HasPrefix(ref, "https://") {
				refs.URLs = append(refs.URLs, ref)
			}
			if active || activeBeforeRE.MatchString(prose[:start]) || activeAfterRE.MatchString(prose[end:]) {
				mentions = append(mentions, mention{ref, strings.TrimSpace(lines[i])})
			}
		}
	}
	refs.URLs = MergeLinks(nil, refs.URLs)
	if len(mentions) == 0 {
		return refs
	}
	byNumber := map[string]string{}
	for _, raw := range MergeLinks(p.Front.PullRequests, refs.URLs) {
		if canonical := githubPRURL(raw); canonical != "" {
			number := canonical[strings.LastIndexByte(canonical, '/')+1:]
			if previous, found := byNumber[number]; found && previous != canonical {
				byNumber[number] = ""
			} else {
				byNumber[number] = canonical
			}
		}
	}
	refs.ActiveLines = map[string]string{}
	for _, mention := range mentions {
		ref := mention.ref
		if !strings.HasPrefix(ref, "https://") {
			ref = byNumber[ref]
		}
		if ref != "" && refs.ActiveLines[ref] == "" {
			refs.ActiveLines[ref] = mention.line
		}
	}
	return refs
}

func bodyProseLines(lines []string) []string {
	prose := slices.Clone(lines)
	fence := ""
	for i, line := range prose {
		wasFenced := fence != ""
		fence = nextFence(strings.TrimSuffix(line, "\r"), fence)
		if wasFenced || fence != "" {
			prose[i] = ""
		}
	}
	block := strings.Join(prose, "\n")
	if !strings.ContainsRune(block, '`') {
		return prose
	}
	markers := codeSpanMarkerRE.FindAllStringIndex(block, -1)
	masked := []byte(block)
	// A code span ends at an equal-length run in the same paragraph.
	// Preserve newlines so a finding can quote the original Markdown line.
	for i := 0; i < len(markers); i++ {
		open := markers[i]
		if block[open[0]] != '`' {
			continue
		}
		for j := i + 1; j < len(markers); j++ {
			close := markers[j]
			if block[close[0]] != '`' {
				break
			}
			if close[1]-close[0] != open[1]-open[0] {
				continue
			}
			for k := open[0]; k < close[1]; k++ {
				if masked[k] != '\n' {
					masked[k] = '`'
				}
			}
			i = j
			break
		}
	}
	return strings.Split(string(masked), "\n")
}

func bodyReference(token string) (ref string, active bool) {
	if label, target, ok := strings.Cut(token, "]("); ok && strings.HasPrefix(token, "[") {
		target = strings.Fields(strings.TrimSpace(strings.TrimSuffix(target, ")")))[0]
		return githubPRURL(strings.Trim(target, "<>")), activeLabelRE.MatchString(label)
	}
	if token[0] == '#' {
		return token[1:], false
	}
	if strings.HasPrefix(strings.ToUpper(token), "PR") {
		return strings.TrimPrefix(strings.TrimSpace(token[2:]), "#"), false
	}
	return githubPRURL(strings.TrimRight(strings.Trim(token, "<>"), ".,;:!?")), false
}
