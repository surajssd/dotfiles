package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/surajssd/dotfiles/tools/planner/internal/github"
	"github.com/surajssd/dotfiles/tools/planner/internal/plan"
)

const (
	prOne   = "https://github.com/acme/widgets/pull/1"
	prTwo   = "https://github.com/acme/widgets/pull/2"
	prThree = "https://github.com/acme/gadgets/pull/3"
	prFour  = "https://github.com/acme/widgets/pull/4"
)

// fakeGhPR puts a gh on PATH that answers gh pr view <url> --json state from
// the table and fails, gh style, for any other URL.
func fakeGhPR(t *testing.T, states map[string]string) string {
	t.Helper()
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	writeFile(t, calls, "")
	t.Setenv("PLANNER_TEST_GH_CALLS", calls)
	var script strings.Builder
	script.WriteString("#!/bin/sh\nprintf '%s\\n' \"$3\" >> \"$PLANNER_TEST_GH_CALLS\"\n[ \"$1 $2\" = \"pr view\" ] || exit 2\ncase \"$3\" in\n")
	for url, state := range states {
		fmt.Fprintf(&script, "  %q) printf '{\"state\":\"%s\"}\\n' ;;\n", url, state)
	}
	script.WriteString("  *) echo 'GraphQL: Could not resolve to a PullRequest with the number of 4.' >&2; echo 'second line' >&2; exit 1 ;;\nesac\n")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

// githubRoot holds one active plan whose note calls #3 open although it is
// closed, mentions #1 only as "Opened", and names #4, which gh cannot answer.
func githubRoot(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "github.com", "acme", "widgets", "260910120000-widgets-plan.md")
	note := "PR #1 merged as abc123; Opened #1 on Monday. PR #2 and #3 are open and need review! Reopen #4 if the open question returns."
	writeFile(t, path, "---\nType: plan\nImplementationStatus: InProgress\nStatusChecked: 2026-09-29\nStatusNote: \""+note+"\"\nPullRequests:\n  - "+prOne+"\n  - "+prTwo+"\n  - "+prThree+"\n  - "+prFour+"\n---\n# Widgets plan\n")
	writeFile(t, filepath.Join(root, "github.com", "acme", "widgets", "260911120000-widgets-done.md"), "---\nType: plan\nImplementationStatus: Implemented\nStatusChecked: 2026-09-29\nStatusNote: \"#1 is open.\"\nPullRequests:\n  - "+prOne+"\n---\n# Widgets done\n")
	fakeGhPR(t, map[string]string{prOne: "MERGED", prTwo: "OPEN", prThree: "CLOSED"})
	return root, path
}

func TestCheckGitHubFlagsStaleNotesAndUnknownStates(t *testing.T) {
	root, _ := githubRoot(t)
	deps, io := testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root, "--github"); err != nil {
		t.Fatal(err)
	}
	out := io.stdout.String()
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("want a header and two rows:\n%s", out)
	}
	if !strings.Contains(lines[1], "pr-state-unknown") || !strings.Contains(lines[1], prFour+": GraphQL: Could not resolve to a PullRequest with the number of 4.") || strings.Contains(lines[1], "second line") {
		t.Errorf("unknown state row: %s", lines[1])
	}
	if !strings.Contains(lines[2], "stale-pr-note") || !strings.Contains(lines[2], "StatusNote calls #3 open; GitHub says CLOSED") {
		t.Errorf("stale note row: %s", lines[2])
	}
	if strings.Contains(out, "widgets-done") {
		t.Errorf("an Implemented plan was checked against GitHub:\n%s", out)
	}
	deps, io = testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root, "--github", "widgets-done"); err != nil {
		t.Fatal(err)
	}
	if out := io.stdout.String(); !strings.Contains(out, "widgets-done") || !strings.Contains(out, "StatusNote calls #1 open; GitHub says MERGED") {
		t.Errorf("a named inactive plan was not checked:\n%s", out)
	}
	deps, io = testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root); err != nil || io.stdout.Len() != 0 || io.stderr.String() != "No findings.\n" {
		t.Errorf("without --github: error = %v, stdout = %q, stderr = %q", err, io.stdout, io.stderr)
	}
}

func TestDescribeGitHubShowsStates(t *testing.T) {
	root, _ := githubRoot(t)
	deps, io := testDependencies("", true, 0)
	if err := run(t, deps, "describe", "--root", root, "--github", "widgets-plan"); err != nil {
		t.Fatal(err)
	}
	out := io.stdout.String()
	for _, want := range []string{
		"  " + prOne + "  MERGED\n",
		"  " + prTwo + "  OPEN\n",
		"  " + prThree + "  CLOSED\n",
		"  " + prFour + "  state unknown: GraphQL: Could not resolve to a PullRequest with the number of 4.\n",
		"advisory  stale-pr-note         StatusNote calls #3 open; GitHub says CLOSED",
		"advisory  pr-state-unknown      " + prFour,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("describe --github lacks %q:\n%s", want, out)
		}
	}
	deps, io = testDependencies("", true, 0)
	if err := run(t, deps, "describe", "--root", root, "widgets-plan"); err != nil {
		t.Fatal(err)
	}
	if out := io.stdout.String(); !strings.Contains(out, "  "+prOne+"\n") || strings.Contains(out, "MERGED") || strings.Contains(out, "stale-pr-note") {
		t.Errorf("describe without --github touched GitHub:\n%s", out)
	}
}

func TestGitHubChecksEditableBody(t *testing.T) {
	const current = "https://github.com/acme/widgets/pull/390"
	const historical = "https://github.com/acme/widgets/pull/356"
	const instruction = "Rebase onto the current PR 390 client."
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "260910120000-client.md"), strings.Join([]string{
		"---", "Type: plan", "ImplementationStatus: InProgress", "StatusChecked: 2026-09-29", "StatusNote: Started.", "---",
		"# Client", instruction, "[Client changes](" + current + "/?view=1#discussion).",
		"PR 356 introduced the client. See <" + historical + "> for the open question.",
		"acme/other#356 is still open.",
		"PR #390 is still open.", "", "## Progress log", "The current PR 356 client.", "",
	}, "\n"))
	fakeGhPR(t, map[string]string{current: "MERGED", historical: "CLOSED"})
	for _, command := range []string{"check", "describe"} {
		deps, io := testDependencies("", true, 0)
		if err := run(t, deps, command, "--github", "--root", root, "client"); err != nil {
			t.Fatal(err)
		}
		out := io.stdout.String()
		if strings.Count(out, "stale-pr-body") != 1 || !strings.Contains(out, current) ||
			!strings.Contains(out, "MERGED") || !strings.Contains(out, instruction) {
			t.Errorf("%s did not identify the first stale instruction:\n%s", command, out)
		}
		switch command {
		case "check":
			if strings.Contains(out, historical) {
				t.Errorf("historical PR produced a finding:\n%s", out)
			}
		case "describe":
			if !strings.Contains(out, "Body Pull Requests:\n  "+current+"  MERGED\n  "+historical+"  CLOSED\n") {
				t.Errorf("missing ordered body states:\n%s", out)
			}
		}
	}
	deps, io := testDependencies("", true, 0)
	if err := run(t, deps, "get", "--root", root, "--pr", current, "-o", "name"); err != nil || io.stdout.Len() != 0 {
		t.Fatalf("body-only PR matched the metadata filter: %q, %v", io.stdout, err)
	}
	if err := run(t, deps, "get", "--root", root, current); err == nil {
		t.Fatal("body-only PR resolved as a plan reference")
	}
}

func TestGitHubFindingsNumberRules(t *testing.T) {
	p := &plan.Plan{HasFront: true, Front: plan.FrontMatter{
		ImplementationStatus: "InProgress",
		PullRequests:         []string{prOne, "https://github.com/acme/gadgets/pull/1", prTwo, "https://gitlab.com/acme/widgets/-/merge_requests/9"},
		StatusNote:           "#1 is open. #12 is open. https://gitlab.com/acme/widgets/-/merge_requests/9 stays open. " + prTwo + " is open.",
	}}
	states := map[string]github.PRState{
		prOne:                                    {State: "MERGED"},
		"https://github.com/acme/gadgets/pull/1": {State: "OPEN"},
		prTwo:                                    {State: "MERGED"},
		"https://gitlab.com/acme/widgets/-/merge_requests/9": {State: "MERGED"},
	}
	var details []string
	review := githubReview{states: states}
	for _, f := range review.findings([]*plan.Plan{p}) {
		details = append(details, f.Detail)
	}
	want := []string{
		"StatusNote calls #2 open; GitHub says MERGED",
		"StatusNote calls https://gitlab.com/acme/widgets/-/merge_requests/9 open; GitHub says MERGED",
	}
	if strings.Join(details, "\n") != strings.Join(want, "\n") {
		t.Errorf("details = %q, want %q", details, want)
	}
}

func TestBodyPullRequestScope(t *testing.T) {
	const otherOne = "https://github.com/acme/gadgets/pull/1"
	const direct = "The [client change](" + otherOne + ") is still open."
	const fromMetadata = "Update the open PR #2 first."
	const meta = "---\nType: plan\nImplementationStatus: InProgress\nStatusChecked: 2026-09-29\nStatusNote: Started.\n"
	root := t.TempDir()
	body := []string{
		"# Client", "The current PR 1 is ambiguous.", "#99 is still open.", fromMetadata,
		"Read " + prOne + "/?q=1#review, then <" + otherOne + "/>.", direct,
		"The [open PR #3](" + prThree + ") already has a reviewer.",
		"An open question about [PR 2](" + prTwo + ") remains.", "The current [draft](" + prFour + ").",
		"`Example: " + prOne + "20`", "``" + prOne + "21``", "`example on two lines",
		prOne + "22`", "~~~md", "## Progress log", prOne + "23", "~~~",
		"## Progress log", "PR 2 is still open.", prOne + "24", "## Appendix", prOne + "25",
	}
	writeFile(t, filepath.Join(root, "client.md"), meta+"PullRequests:\n  - "+prOne+"#review\n  - "+prTwo+"\n---\n"+strings.Join(body, "\r\n"))
	writeFile(t, filepath.Join(root, "peer.md"), meta+"---\n# Peer\nSee "+prOne+".\n")
	writeFile(t, filepath.Join(root, "done.md"), strings.Replace(meta, "InProgress", "Implemented", 1)+"---\n# Done\n"+prOne+"26\n")
	calls := fakeGhPR(t, map[string]string{prOne: "CLOSED", otherOne: "MERGED", prTwo: "CLOSED", prThree: "OPEN"})
	for _, command := range []string{"check", "describe"} {
		deps, output := testDependencies("", true, 0)
		if err := run(t, deps, command, "--root", root, "client"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(output.stdout.String(), "Body Pull Requests") || strings.Contains(output.stdout.String(), "stale-pr-body") {
			t.Errorf("unexpected offline %s output:\n%s", command, output.stdout)
		}
	}
	if out := readFile(t, calls); out != "" {
		t.Fatalf("offline commands invoked gh:\n%s", out)
	}
	for _, command := range []string{"check", "describe"} {
		writeFile(t, calls, "")
		deps, output := testDependencies("", true, 0)
		args := []string{command, "--root", root, "--github"}
		if command == "describe" {
			args = append(args, "client", "peer")
		}
		if err := run(t, deps, args...); err != nil {
			t.Fatal(err)
		}
		got := strings.Fields(readFile(t, calls))
		want := []string{prOne, prTwo, prThree, prFour, otherOne}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s lookups = %q, want %q", command, got, want)
		}
		out := output.stdout.String()
		if strings.Count(out, "stale-pr-body") != 2 || !strings.Contains(out, direct) || !strings.Contains(out, fromMetadata) ||
			strings.Count(out, "pr-state-unknown") != 1 || !strings.Contains(out, prFour+": GraphQL:") {
			t.Errorf("wrong %s findings:\n%s", command, out)
		}
		if command == "describe" {
			_, bodyRows, ok := strings.Cut(out, "Body Pull Requests:\n")
			bodyRows, _, _ = strings.Cut(bodyRows, "Note:")
			if !ok || strings.Contains(bodyRows, prOne) || strings.Contains(bodyRows, prTwo) || !strings.Contains(bodyRows, otherOne) {
				t.Errorf("wrong body-only PRs:\n%s", bodyRows)
			}
		}
	}
}
