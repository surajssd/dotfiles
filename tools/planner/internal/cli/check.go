package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/surajssd/dotfiles/tools/planner/internal/openspec"
	"github.com/surajssd/dotfiles/tools/planner/internal/plan"
)

const checkHelp = `Report problems in the plans under the root as a table with one row per
finding: FILE, REPO, SEVERITY, RULE, and DETAIL, sorted by file, then rule.
The exit status is 1 when any error finding exists and 0 when there are only
advisories or no findings.

With plan names (a path, a [[wikilink]], a basename, the short NAME shown by
planner get, or a URL the plan lists) only the findings of those plans are
shown. A name that matches no plan is reported after the table and the exit
status is 1.

For active plans, or all named plans, check runs openspec validate in each
unarchived change's own store when the change has listed artifacts. Each
call times out after 30 seconds. Archived changes, tracking-only changes,
and ordinary plans still receive local checks.

--github checks the active plans, or the named plans when given. It asks
gh pr view once per pull request listed in PullRequests or linked by a
GitHub PR URL in the editable Markdown. It skips code examples and everything
from the Progress log heading onward. It needs gh on PATH, logged in, and
network access.

The body rule recognizes wording such as "current PR 390", "open PR #390",
and "#390 is still open". A Markdown link can identify the PR directly.
A number alone must match one linked PR in that plan's body or PullRequests.

Front matter keys: Type, ImplementationStatus, StatusChecked, and
StatusNote are required; Parent, SupersededBy, Issues, PullRequests, and StaleDocuments
are optional. Parent and SupersededBy hold a "[[wikilink]]", a path, or a
URL; Issues and PullRequests hold lists of URLs. Directory plans also require
ID (twelve digits, a hyphen, and a reference-safe name).
Each StaleDocuments entry lists the affected Plan as a stable wikilink, a
Reason, and Documents relative to that plan. Use planner set stale to mark or clear.

Recognised ImplementationStatus values:

  NotImplemented, InProgress, PartiallyImplemented, ImplementedUnmerged,
  Implemented, Superseded, Abandoned

Rules:

  openspec-validation   advisory or error  the issue path and message reported
                                  by OpenSpec (warnings are advisories)
  openspec-check-failed error     an artifact could not be listed or read, or
                                  validation produced no usable report for
                                  this change

  invalid-id            error     a directory plan has a missing or invalid ID
  duplicate-id          error     an effective identity identifies several plans

  no-front-matter       advisory  the first line is not ---
  invalid-front-matter  error     no closing --- or the YAML does not decode
  missing-field         error     Type, ImplementationStatus, StatusChecked,
                                  or StatusNote is absent or empty
  unknown-key           advisory  a front matter key outside the schema
  unknown-status        error     ImplementationStatus is not a recognised value
  invalid-date          error     StatusChecked is not YYYY-MM-DD
  invalid-link          error     an Issues or PullRequests entry is not an
                                  http(s) URL, a github.com PullRequests entry
                                  is not a pull request, or a github.com Issues
                                  entry is a pull request
  parent-not-found      error     a wikilink parent matches zero or several
                                  plans, or a path parent does not exist
  parent-cycle          error     following parent links returns to the plan
  successor-not-found   error     the same for SupersededBy
  missing-successor     advisory  ImplementationStatus is Superseded but
                                  SupersededBy is empty
  stale-document        advisory  a source plan marked this document for revision
  invalid-stale-document error    a stale record on the source plan has an invalid
                                  or ambiguous target, reason, or document list
  dead-link             error     a link in the body or in StatusNote names a
                                  plan-style file (twelve digits, a hyphen, a
                                  name) that is not under the root, or a link
                                  there or in a listed OpenSpec artifact is a
                                  relative path to a file that does not exist
  open-tasks            advisory  ImplementationStatus is Implemented but
                                  tasks.md of the OpenSpec change has
                                  unchecked tasks
  undumped-reference    advisory  Parent, SupersededBy, or a link in the body
                                  or in StatusNote points into .claude/plans/
  duplicate-title       advisory  two or more plans in one repository folder
                                  share an H1 without replacing one another
                                  through SupersededBy
  stale-pr-note         advisory  (--github) a sentence of StatusNote calls a
                                  listed pull request open, by URL or #<n>,
                                  while GitHub says CLOSED or MERGED
  stale-pr-body         advisory  (--github) a body reference treats a CLOSED
                                  or MERGED pull request as current or open
  pr-state-unknown      advisory  (--github) gh could not report the state of
                                  a listed or body-linked pull request URL`

type checkOptions struct {
	github bool
}

func runCheck(ctx context.Context, deps dependencies, root string, names []string, opts checkOptions) error {
	c, err := plan.Load(root)
	if err != nil {
		return err
	}
	findings := plan.Check(c)
	withArtifacts := c.Plans
	var scope []*plan.Plan
	var missing error
	if len(names) > 0 {
		scope, missing = plan.FindAll(c, names)
		if len(scope) == 0 {
			return missing
		}
		findings = plan.FindingsFor(findings, scope)
		withArtifacts = scope
	} else {
		for _, p := range c.Plans {
			if p.Valid() && p.Active() {
				scope = append(scope, p)
			}
		}
	}
	findings = append(findings, plan.CheckArtifacts(withArtifacts)...)
	seen := make(map[*plan.Plan]bool)
	for _, p := range scope {
		if !seen[p] {
			findings = append(findings, openSpecFindings(ctx, p)...)
			seen[p] = true
		}
	}
	if opts.github {
		review := reviewPullRequests(scope)
		findings = append(findings, review.findings(scope)...)
	}
	plan.SortFindings(findings)
	if len(findings) == 0 {
		if err := writeOutput(deps.stderr, "No findings.\n"); err != nil {
			return err
		}
		return missing
	}
	table := [][]string{{"FILE", "REPO", "SEVERITY", "RULE", "DETAIL"}}
	errorCount, advisoryCount := 0, 0
	for _, f := range findings {
		repo := f.Plan.Repo
		if repo == "" {
			repo = emptyCell
		}
		file := filepath.Base(f.Plan.RelPath)
		if f.Plan.Directory != "" {
			file = f.Plan.RelPath
		}
		table = append(table, []string{file, repo, f.Severity.String(), f.Rule, f.Detail})
		if f.Severity == plan.Failure {
			errorCount++
		} else {
			advisoryCount++
		}
	}
	if err := writeOutput(deps.stdout, renderTable(table, 0)); err != nil {
		return err
	}
	if errorCount > 0 {
		summary := fmt.Errorf("check: %s, %s", plural(errorCount, "error", "errors"), plural(advisoryCount, "advisory", "advisories"))
		if missing != nil {
			return errors.Join(missing, summary)
		}
		return summary
	}
	return missing
}

func openSpecFindings(ctx context.Context, p *plan.Plan) []plan.Finding {
	store, change := p.OpenSpecValidationTarget()
	if change == "" {
		return nil
	}
	artifacts, listErr := p.OpenSpecArtifacts()
	reportedByPlanCheck := listErr != nil
	if reportedByPlanCheck || len(artifacts) == 0 {
		return nil
	}
	var findings []plan.Finding
	issues, err := openspec.Validate(ctx, store, change)
	for _, issue := range issues {
		if issue.Level == "INFO" {
			continue
		}
		severity := plan.Advisory
		if issue.Level == "ERROR" {
			severity = plan.Failure
		}
		detail := strings.Join(strings.Fields(issue.Path+": "+issue.Message), " ")
		findings = append(findings, plan.Finding{Plan: p, Rule: "openspec-validation", Severity: severity, Detail: detail})
	}
	if err != nil {
		detail := strings.Join(strings.Fields(err.Error()), " ")
		findings = append(findings, plan.Finding{Plan: p, Rule: "openspec-check-failed", Severity: plan.Failure, Detail: detail})
	}
	return findings
}
