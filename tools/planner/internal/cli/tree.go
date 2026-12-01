package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/surajssd/dotfiles/tools/planner/internal/plan"
)

// displayPath shortens a path under the home directory to a ~ form.
func displayPath(path, home string) string {
	if home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return "~/" + filepath.ToSlash(rel)
	}
	return path
}

type listOptions struct {
	all       bool
	related   bool
	output    string
	noHeaders bool
	repo      string
	status    string
	pr        string
}

func (o listOptions) wide() bool { return o.output == "wide" }

// table reports whether the output is one of the two table formats rather
// than a machine-readable one.
func (o listOptions) table() bool { return o.output == "" || o.output == "wide" }

// repoExclusion is the prefix that turns the --repo filter into an exclusion.
const repoExclusion = "!="

// matchesRepo reports whether a repository label passes the --repo filter: an
// empty filter matches everything, otherwise a case-insensitive substring,
// inverted when the filter starts with !=.
func matchesRepo(repo, filter string) bool {
	if filter == "" {
		return true
	}
	text, exclude := strings.CutPrefix(filter, repoExclusion)
	return strings.Contains(strings.ToLower(repo), strings.ToLower(text)) != exclude
}

// selects reports whether the list filters keep a plan. --status and --pr
// include matching inactive plans without --all.
func (o listOptions) selects(p *plan.Plan) bool {
	if !matchesRepo(p.Repo, o.repo) {
		return false
	}
	if o.pr != "" && !p.HasPullRequest(o.pr) {
		return false
	}
	if o.status != "" {
		return p.Valid() && p.Front.ImplementationStatus == o.status
	}
	return o.all || o.pr != "" || (p.Valid() && p.Active())
}

// hidden reports whether a plan is left out only for lacking valid front
// matter, which is what the note about --all counts. Under --status or --pr
// no such plan can match, so the note does not apply.
func (o listOptions) hidden(p *plan.Plan) bool {
	return o.pr == "" && o.status == "" && !p.Valid() && matchesRepo(p.Repo, o.repo)
}

// inactive reports whether a valid plan is left out only for being
// Implemented, Superseded, or Abandoned, which the note about an empty list
// counts so it can point at --all.
func (o listOptions) inactive(p *plan.Plan) bool {
	return !o.all && o.pr == "" && o.status == "" && p.Valid() && !p.Active() && matchesRepo(p.Repo, o.repo)
}

func listHeader(opts listOptions) []string {
	header := []string{"NAME", "REPO", "STATUS", "CHECKED", "TITLE"}
	if opts.wide() {
		header = append(header, "TYPE", "PATH", "NOTE")
	}
	return header
}

// listWidth returns the terminal width to truncate to, or 0 for no truncation.
func listWidth(deps dependencies, opts listOptions) int {
	width, isTerminal := deps.stdoutWidth()
	if opts.wide() || !isTerminal {
		return 0
	}
	return width
}

// writeList prints the output on stdout and the notes about empty output and
// hidden plans on stderr. The empty note is skipped when plans were named,
// because their errors already say what is missing; otherwise it also counts
// the inactive plans the filters passed over.
func writeList(deps dependencies, output string, skipped, inactive int, noteWhenEmpty bool) error {
	if err := writeOutput(deps.stdout, output); err != nil {
		return err
	}
	var notes []string
	if output == "" && noteWhenEmpty {
		notes = append(notes, "No plans found.")
		if inactive > 0 {
			notes = append(notes, fmt.Sprintf("%s hidden (--all shows them)", plural(inactive, "Implemented, Superseded, or Abandoned plan", "Implemented, Superseded, or Abandoned plans")))
		}
	}
	if skipped > 0 {
		notes = append(notes, fmt.Sprintf("%s without valid front matter hidden %s", plural(skipped, "plan", "plans"), hiddenHint))
	}
	if len(notes) == 0 {
		return nil
	}
	return writeOutput(deps.stderr, strings.Join(notes, "\n")+"\n")
}

// runGet lists plans as a flat table or as records. Named plans are shown
// whatever their status, in the order given, and a name that resolves to no
// plan is reported after the output; otherwise the --all, --repo, and
// --status filters apply. --pr filters both named and unnamed selections.
func runGet(deps dependencies, root string, opts listOptions, names []string) error {
	c, err := plan.Load(root)
	if err != nil {
		return err
	}
	if opts.related {
		return runRelated(deps, c, names[0], opts)
	}
	var plans []*plan.Plan
	var missing error
	skipped, inactive := 0, 0
	if len(names) > 0 {
		plans, missing = plan.FindAll(c, names)
		if opts.pr != "" {
			plans = slices.DeleteFunc(plans, func(p *plan.Plan) bool { return !p.HasPullRequest(opts.pr) })
		}
	} else {
		for _, p := range c.Plans {
			switch {
			case opts.selects(p):
				plans = append(plans, p)
			case opts.hidden(p):
				skipped++
			case opts.inactive(p):
				inactive++
			}
		}
		sort.Slice(plans, func(i, j int) bool {
			if plans[i].Repo != plans[j].Repo {
				return plans[i].Repo < plans[j].Repo
			}
			return plans[i].Identity < plans[j].Identity
		})
	}
	output := ""
	switch {
	case opts.table():
		if len(plans) > 0 {
			home, _ := os.UserHomeDir()
			now := deps.now()
			var cells [][]string
			if !opts.noHeaders {
				cells = append(cells, listHeader(opts))
			}
			for _, p := range plans {
				cells = append(cells, row{node: &node{plan: p}, showRepo: true}.cells(opts, now, home))
			}
			output = renderTable(cells, listWidth(deps, opts))
		}
	case len(plans) > 0 || len(names) == 0:
		if output, err = renderRecords(plans, opts.output, len(names) == 1); err != nil {
			return err
		}
	}
	if err := writeList(deps, output, skipped, inactive, len(names) == 0); err != nil {
		return err
	}
	return missing
}

type node struct {
	plan     *plan.Plan
	group    string
	parent   *node
	children []*node
	problem  string
	visible  bool
}

const staleAfterDays = 7

// runTree prints the forest, or, when plans are named, the subtree under each
// named plan, which is always shown itself.
func runTree(deps dependencies, root string, opts listOptions, names []string) error {
	c, err := plan.Load(root)
	if err != nil {
		return err
	}
	roots, byPlan := buildForest(c)
	home, _ := os.UserHomeDir()
	if len(names) > 0 {
		found, missing := plan.FindAll(c, names)
		roots = nil
		for _, p := range found {
			n := byPlan[p]
			markVisible(n, opts)
			n.visible = true
			roots = append(roots, n)
		}
		output := ""
		if len(found) > 0 {
			output = renderForest(roots, opts, deps.now(), listWidth(deps, opts), home)
		}
		if err := writeList(deps, output, 0, 0, false); err != nil {
			return err
		}
		return missing
	}
	for _, n := range roots {
		markVisible(n, opts)
	}
	hidden, inactive := 0, 0
	for _, n := range byPlan {
		switch {
		case n.visible:
		case opts.hidden(n.plan):
			hidden++
		case opts.inactive(n.plan):
			inactive++
		}
	}
	return writeList(deps, renderForest(roots, opts, deps.now(), listWidth(deps, opts), home), hidden, inactive, true)
}

// buildForest links every plan to its parent. External parents (paths and
// URLs) become group nodes; unresolved parents and cycles turn the plan into a
// root that carries the problem in its header. Plans without valid front
// matter become nodes too, so a legacy parent can hold its children.
func buildForest(c *plan.Corpus) (roots []*node, nodes map[*plan.Plan]*node) {
	nodes = make(map[*plan.Plan]*node, len(c.Plans))
	var plans []*node
	for _, p := range c.Plans {
		n := &node{plan: p}
		nodes[p] = n
		plans = append(plans, n)
	}
	groups := map[string]*node{}
	for _, n := range plans {
		value := n.plan.Front.Parent
		switch plan.ClassifyParent(value) {
		case plan.ParentNone:
		case plan.ParentWikilink:
			matches := c.Lookup(plan.ReduceLinkTarget(value))
			if len(matches) != 1 {
				n.problem = fmt.Sprintf("(parent not found: %s)", value)
			} else {
				n.parent = nodes[matches[0]]
			}
		case plan.ParentPath, plan.ParentURL:
			group, ok := groups[value]
			if !ok {
				group = &node{group: value}
				groups[value] = group
			}
			n.parent = group
		default:
			n.problem = fmt.Sprintf("(parent not found: %s)", value)
		}
	}
	var inCycle []*node
	for _, n := range plans {
		if _, cycle := plan.ParentChain(c, n.plan); cycle {
			inCycle = append(inCycle, n)
		}
	}
	for _, n := range inCycle {
		n.parent = nil
		n.problem = "(parent cycle)"
	}
	for _, g := range groups {
		roots = append(roots, g)
	}
	for _, n := range plans {
		if n.parent == nil {
			roots = append(roots, n)
			continue
		}
		n.parent.children = append(n.parent.children, n)
	}
	sort.Slice(roots, func(i, j int) bool { return lessRoot(roots[i], roots[j]) })
	for _, n := range plans {
		slices.SortFunc(n.children, compareChild)
	}
	for _, g := range groups {
		slices.SortFunc(g.children, compareChild)
	}
	return roots, nodes
}

func compareChild(a, b *node) int {
	if order := strings.Compare(a.plan.Identity, b.plan.Identity); order != 0 {
		return order
	}
	return strings.Compare(a.plan.Path, b.plan.Path)
}

func lessRoot(a, b *node) bool {
	if (a.plan == nil) != (b.plan == nil) {
		return a.plan == nil
	}
	if a.plan == nil {
		return a.group < b.group
	}
	if a.plan.Repo != b.plan.Repo {
		return a.plan.Repo < b.plan.Repo
	}
	return a.plan.Identity < b.plan.Identity
}

func markVisible(n *node, opts listOptions) bool {
	childVisible := false
	for _, child := range n.children {
		if markVisible(child, opts) {
			childVisible = true
		}
	}
	self := false
	if n.plan != nil {
		self = opts.selects(n.plan)
	}
	n.visible = self || childVisible
	return n.visible
}

type row struct {
	node   *node
	prefix string
	// showRepo is false for a child filed in the same repository as its parent.
	showRepo bool
}

const (
	columnGap    = "   "
	emptyCell    = "-"
	ellipsis     = "..."
	hiddenHint   = "(--all shows them; planner check lists the problems)"
	externalName = "External"
)

// collectRows flattens the visible part of a tree into rows whose NAME cell
// carries the connectors that draw the hierarchy.
func collectRows(n *node, prefix, childPrefix string, rows *[]row) {
	if !n.visible {
		return
	}
	showRepo := n.parent == nil || n.parent.plan == nil || n.parent.plan.Repo != n.plan.Repo
	*rows = append(*rows, row{node: n, prefix: prefix, showRepo: showRepo})
	var visible []*node
	for _, child := range n.children {
		if child.visible {
			visible = append(visible, child)
		}
	}
	for i, child := range visible {
		connector, continuation := "├── ", "│   "
		if i == len(visible)-1 {
			connector, continuation = "└── ", "    "
		}
		collectRows(child, childPrefix+connector, childPrefix+continuation, rows)
	}
}

func renderForest(roots []*node, opts listOptions, now time.Time, width int, home string) string {
	var rows []row
	for _, r := range roots {
		collectRows(r, "", "", &rows)
	}
	if len(rows) == 0 {
		return ""
	}
	var table [][]string
	if !opts.noHeaders {
		table = append(table, listHeader(opts))
	}
	for _, r := range rows {
		table = append(table, r.cells(opts, now, home))
	}
	return renderTable(table, width)
}

func (r row) cells(opts listOptions, now time.Time, home string) []string {
	name := r.prefix
	if r.node.plan == nil {
		cells := []string{name + r.node.group, emptyCell, externalName, emptyCell, "not a dumped plan"}
		if opts.wide() {
			cells = append(cells, emptyCell, emptyCell, emptyCell)
		}
		return cells
	}
	p := r.node.plan
	name += p.Name
	if r.node.problem != "" {
		name += " " + r.node.problem
	}
	repo := ""
	if r.showRepo {
		repo = orDash(p.Repo)
	}
	cells := []string{name, repo, orDash(p.Front.ImplementationStatus), checkedText(p, now), p.Title}
	if opts.wide() {
		cells = append(cells, orDash(p.Front.Type), displayPath(p.Path, home), orDash(strings.TrimSpace(p.Front.StatusNote)))
	}
	return cells
}

func orDash(value string) string {
	if value == "" {
		return emptyCell
	}
	return value
}

// renderTable pads every column but the last to its widest cell, kubectl
// style. When width is positive the last column is cut to fit the terminal.
func renderTable(table [][]string, width int) string {
	if len(table) == 0 {
		return ""
	}
	columns := len(table[0])
	widths := make([]int, columns-1)
	for _, cells := range table {
		for i := 0; i < columns-1; i++ {
			widths[i] = max(widths[i], utf8.RuneCountInString(cells[i]))
		}
	}
	used := len(columnGap) * (columns - 1)
	for _, w := range widths {
		used += w
	}
	var out strings.Builder
	for _, cells := range table {
		var line strings.Builder
		for i := 0; i < columns-1; i++ {
			line.WriteString(cells[i])
			line.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cells[i])))
			line.WriteString(columnGap)
		}
		last := cells[columns-1]
		if width > 0 {
			last = truncate(last, width-used)
		}
		line.WriteString(last)
		out.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
	return out.String()
}

// checkedText is the CHECKED cell: calendar days since StatusChecked, with !
// after an active plan that has not been checked for more than a week.
func checkedText(p *plan.Plan, now time.Time) string {
	if !p.Valid() {
		return emptyCell
	}
	days, ok := daysSince(p.Front.StatusChecked, now)
	if !ok {
		return "?d"
	}
	text := fmt.Sprintf("%dd", days)
	if p.Active() && days > staleAfterDays {
		text += "!"
	}
	return text
}

// daysSince counts local calendar days from a YYYY-MM-DD date to now. Both
// dates are rebuilt at UTC midnight so a daylight-saving day still counts as
// one day.
func daysSince(checked string, now time.Time) (int, bool) {
	date, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(checked), now.Location())
	if err != nil {
		return 0, false
	}
	from := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return int(to.Sub(from).Hours() / 24), true
}

// truncate cuts text to width runes, ending in an ellipsis. A width too small
// to show anything useful leaves the text alone.
func truncate(text string, width int) string {
	if width <= 2*len(ellipsis) || utf8.RuneCountInString(text) <= width {
		return text
	}
	runes := []rune(text)
	return string(runes[:width-len(ellipsis)]) + ellipsis
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
