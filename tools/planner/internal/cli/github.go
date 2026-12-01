package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/surajssd/dotfiles/tools/planner/internal/github"
	"github.com/surajssd/dotfiles/tools/planner/internal/plan"
)

type githubReview struct {
	states map[string]github.PRState
	bodies map[*plan.Plan]plan.BodyPullRequests
}

func reviewPullRequests(plans []*plan.Plan) githubReview {
	bodies := make(map[*plan.Plan]plan.BodyPullRequests, len(plans))
	var urls []string
	for _, p := range plans {
		if p.Valid() {
			body := p.BodyPullRequests()
			bodies[p] = body
			urls = append(urls, checkedPullRequests(p, body)...)
		}
	}
	return githubReview{states: github.FetchPRStates(plan.MergeLinks(nil, urls)), bodies: bodies}
}

func checkedPullRequests(p *plan.Plan, body plan.BodyPullRequests) []string {
	var listed []string
	for _, raw := range p.Front.PullRequests {
		listed = append(listed, plan.PullRequestLookupURL(raw))
	}
	return plan.MergeLinks(listed, body.URLs)
}

var (
	prNumberRE   = regexp.MustCompile(`/pull/([0-9]+)/?$`)
	hashNumberRE = regexp.MustCompile(`#([0-9]+)`)
	sentenceRE   = regexp.MustCompile(`[.!?](\s+|$)`)
	openWordRE   = regexp.MustCompile(`(?i)\bopen\b`)
)

func (r githubReview) findings(plans []*plan.Plan) []plan.Finding {
	var findings []plan.Finding
	for _, p := range plans {
		if !p.Valid() {
			continue
		}
		body := r.bodies[p]
		for _, url := range checkedPullRequests(p, body) {
			s := r.states[url]
			if s.Err != nil {
				findings = append(findings, plan.Finding{Plan: p, Rule: "pr-state-unknown", Severity: plan.Advisory, Detail: url + ": " + s.Err.Error()})
			} else if line := body.ActiveLines[url]; line != "" && (s.State == "CLOSED" || s.State == "MERGED") {
				detail := fmt.Sprintf("%s is %s on GitHub: %s", url, s.State, line)
				findings = append(findings, plan.Finding{Plan: p, Rule: "stale-pr-body", Severity: plan.Advisory, Detail: detail})
			}
		}
		findings = append(findings, r.statusNoteFindings(p)...)
	}
	return findings
}

// A StatusNote can name a listed PR by URL or number. If several listed PRs
// share a number, an open or unknown state makes an "open" claim ambiguous.
func (r githubReview) statusNoteFindings(p *plan.Plan) []plan.Finding {
	var findings []plan.Finding
	urls := plan.MergeLinks(nil, p.Front.PullRequests)
	openNumbers := map[string]bool{}
	for _, url := range urls {
		if s := r.states[plan.PullRequestLookupURL(url)]; s.Err != nil || s.State == "OPEN" {
			if m := prNumberRE.FindStringSubmatch(url); m != nil {
				openNumbers[m[1]] = true
			}
		}
	}
	sentences := sentenceRE.Split(p.Front.StatusNote, -1)
	for _, url := range urls {
		s := r.states[plan.PullRequestLookupURL(url)]
		if s.Err != nil || s.State == "OPEN" {
			continue
		}
		number := ""
		if m := prNumberRE.FindStringSubmatch(url); m != nil {
			number = m[1]
		}
		for _, sentence := range sentences {
			if !openWordRE.MatchString(sentence) || !mentionsPullRequest(sentence, url, number, openNumbers) {
				continue
			}
			label := url
			if number != "" {
				label = "#" + number
			}
			findings = append(findings, plan.Finding{Plan: p, Rule: "stale-pr-note", Severity: plan.Advisory, Detail: fmt.Sprintf("StatusNote calls %s open; GitHub says %s", label, s.State)})
			break
		}
	}
	return findings
}

func mentionsPullRequest(sentence, url, number string, openNumbers map[string]bool) bool {
	if strings.Contains(sentence, url) {
		return true
	}
	if number == "" || openNumbers[number] {
		return false
	}
	for _, m := range hashNumberRE.FindAllStringSubmatch(sentence, -1) {
		if m[1] == number {
			return true
		}
	}
	return false
}
