package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/surajssd/dotfiles/tools/planner/internal/github"
	"github.com/surajssd/dotfiles/tools/planner/internal/plan"
)

// runDescribe prints one block per named plan. A name that resolves to no
// plan is reported after the blocks of the plans that were found.
func runDescribe(deps dependencies, root string, names []string, withGitHub bool) error {
	c, err := plan.Load(root)
	if err != nil {
		return err
	}
	_, byPlan := buildForest(c)
	children := map[*plan.Plan][]*plan.Plan{}
	for _, p := range c.Plans {
		n := byPlan[p]
		if n.parent != nil && n.parent.plan != nil {
			children[n.parent.plan] = append(children[n.parent.plan], n.plan)
		}
	}
	findings := plan.Check(c)
	home, _ := os.UserHomeDir()
	plans, missing := plan.FindAll(c, names)
	var states map[string]github.PRState
	if withGitHub {
		states = github.FetchPRStates(pullRequestURLs(plans))
		findings = plan.SortFindings(append(findings, githubFindings(plans, states)...))
	}
	var out strings.Builder
	for i, p := range plans {
		if i > 0 {
			out.WriteString("\n\n")
		}
		describePlan(&out, p, children[p], findings, states, home, deps.now())
	}
	if err := writeOutput(deps.stdout, out.String()); err != nil {
		return err
	}
	return missing
}

// describePlan writes one kubectl describe style block: aligned Key: Value
// lines, with list values on indented lines below their key. With states,
// each pull request URL is followed by what GitHub reports for it.
func describePlan(out *strings.Builder, p *plan.Plan, children []*plan.Plan, findings []plan.Finding, states map[string]github.PRState, home string, now time.Time) {
	field := func(key, value string) {
		if value == "" {
			value = emptyCell
		}
		fmt.Fprintf(out, "%-16s%s\n", key+":", value)
	}
	list := func(key string, items []string) {
		if len(items) == 0 {
			field(key, emptyCell)
			return
		}
		fmt.Fprintf(out, "%s:\n", key)
		for _, item := range items {
			fmt.Fprintf(out, "  %s\n", item)
		}
	}
	field("Name", p.Name)
	field("Title", p.Title)
	field("File", displayPath(p.Path, home))
	if p.Directory != "" {
		field("ID", p.Front.ID)
		field("Directory", displayPath(p.Directory, home))
	}
	field("Repo", p.Repo)
	field("Type", p.Front.Type)
	field("Status", p.Front.ImplementationStatus)
	checked := ""
	if strings.TrimSpace(p.Front.StatusChecked) != "" {
		checked = fmt.Sprintf("%s (%s)", strings.TrimSpace(p.Front.StatusChecked), checkedText(p, now))
	}
	field("Checked", checked)
	field("Parent", p.Front.Parent)
	field("Superseded By", p.Front.SupersededBy)
	var names []string
	for _, child := range children {
		names = append(names, child.Name)
	}
	list("Children", names)
	list("Issues", p.Front.Issues)
	list("Pull Requests", pullRequestLines(p.Front.PullRequests, states))
	if len(p.Front.StaleDocuments) > 0 {
		var entries []string
		for _, entry := range p.Front.StaleDocuments {
			entries = append(entries, fmt.Sprintf("%s %q: %s", entry.Plan, entry.Documents, strings.Join(strings.Fields(entry.Reason), " ")))
		}
		list("Stale Documents", entries)
	}
	field("Note", strings.TrimSpace(p.Front.StatusNote))
	var problems []string
	for _, f := range findings {
		if f.Plan == p {
			problems = append(problems, fmt.Sprintf("%-9s %-21s %s", f.Severity.String(), f.Rule, f.Detail))
		}
	}
	list("Findings", problems)
}

// pullRequestLines pads the URLs to one width and appends the state GitHub
// reports, or returns them as written when no states were fetched.
func pullRequestLines(urls []string, states map[string]github.PRState) []string {
	if states == nil {
		return urls
	}
	width := 0
	for _, url := range urls {
		width = max(width, len(strings.TrimSpace(url)))
	}
	var lines []string
	for _, url := range urls {
		url = strings.TrimSpace(url)
		lines = append(lines, fmt.Sprintf("%-*s  %s", width, url, states[url]))
	}
	return lines
}
