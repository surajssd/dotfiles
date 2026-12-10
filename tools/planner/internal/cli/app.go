package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/surajssd/dotfiles/tools/planner/internal/plan"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

type dependencies struct {
	stdin           io.Reader
	stdout          io.Writer
	stderr          io.Writer
	now             func() time.Time
	stdinIsTerminal func() bool
	stdoutWidth     func() (int, bool)
}

func realDependencies() dependencies {
	return dependencies{
		stdin:           os.Stdin,
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		now:             time.Now,
		stdinIsTerminal: func() bool { return term.IsTerminal(int(os.Stdin.Fd())) },
		stdoutWidth: func() (int, bool) {
			width, _, err := term.GetSize(int(os.Stdout.Fd()))
			if err != nil {
				return 0, false
			}
			return width, true
		},
	}
}

const configName = ".planner.yaml"

var errNoRoot = errors.New(`no plan root configured: put "root: ~/plans" in ~/` + configName + " or pass --root <dir>")

var (
	getFormats     = []string{"wide", "json", "yaml", "name"}
	relatedFormats = []string{"json", "yaml"}
	treeFormats    = []string{"wide"}
)

const getHelp = `Print the plans under the root as a table: NAME, REPO, STATUS, CHECKED, and
TITLE, one row per plan, sorted by repository then effective identity.

Without --all only active plans (every ImplementationStatus except
Implemented, Superseded, and Abandoned) are shown. --all also lists plans
without valid front matter, with - in STATUS and CHECKED. CHECKED counts
calendar days since StatusChecked; ! marks an active plan older than 7 days.
--repo keeps plans whose <org>/<repo> contains the value, ignoring case.
--repo '!=<text>' leaves those plans out instead and keeps plans without a
repository. Spaces after != are ignored.
--status keeps plans with that ImplementationStatus, typed in any case with
or without hyphens, and includes matching inactive plans without --all.
--pr <url> keeps plans whose PullRequests list contains that exact URL,
including inactive plans without --all. --repo and --status can narrow the
results. The lookup uses local front matter and does not query GitHub.

-o wide adds TYPE, PATH (home shown as ~), and NOTE, and never truncates.
-o json and -o yaml print every field of each plan: one named plan is a
single object, anything else a list under items. The keys derived from the
file are lowercase: name, basename, path, repo, title, and
front_matter_error, which appears only when the block is missing or does not
decode. The front matter keys keep their spelling: Type, Parent, Issues,
PullRequests, StaleDocuments, ImplementationStatus, SupersededBy, StatusChecked, and
StatusNote; an empty one is left out. Directory plans add ID and directory;
basename remains plan and path points to plan.md. -o name prints effective
identities (directory IDs or single-file basenames).
--no-headers drops the header row.

With plan names (a path, [[wikilink]], basename, or the short NAME shown in
the table) only those plans are printed, whatever their status. A URL selects
every plan that lists it under Issues, PullRequests, Parent, or
SupersededBy. --pr also filters named plans by their PullRequests list.
A name that matches no plan is reported after the others and
the exit status is 1.

With --related, give exactly one reference that resolves to one plan. Rows
show the selected plan, its parent, siblings, and direct children across all
repositories and statuses. Columns are RELATION, IDENTITY, STATUS, and the
absolute Markdown PATH. Use -o json or -o yaml for the same rows under items.
--all is redundant. --repo, --status, and --pr are incompatible with --related.

planner get repos prints every <org>/<repo> that has plans, one per line,
whatever their status. planner get body <plan> prints its editable Markdown.
planner get artifact <plan> <file> prints a file listed by planner describe.`

const treeHelp = `Print the plans under the root as a table with tree connectors in NAME:
children sit under their parent plan, and one group row per external parent
(a path or URL) collects the plans that point at it.

Without --all only active plans are shown, together with the ancestors needed
to place them. With plan names, each named plan is printed as a root with its
descendants. The columns and the other flags are those of planner get; the
only output format is -o wide. --pr is available only for planner get.`

const describeHelp = `Print one block per named plan, kubectl describe style: the name, title,
file (home shown as ~), repository, type, status, checked date and age, parent,
successor, children, issues, pull requests, the full status note, and the
local check findings for that plan. Directory plans also show their ID
and managed directory. For active and archived OpenSpec changes, Artifacts
lists the standard proposal, design, spec, and task files present in the
change directory, or shows none. Findings include documents marked stale
by another plan and identify the source plan that holds the record.

--github shows the state gh reports for each listed pull request. Body Pull
Requests shows additional GitHub PR URLs from the editable body in order of
appearance. Both lists show OPEN, CLOSED, MERGED, or the reason gh could not
report a state. Findings include the GitHub rules of planner check. This
option needs gh on PATH, logged in, and network access.

<plan> is a path, a [[wikilink]], a basename, the short NAME shown by planner
get, or a URL the plan lists. A name that matches no plan is reported after
the others and the exit status is 1.`

const createHelp = `Create an OpenSpec change under
<root>/github.com/<org>/<repo>/openspec/changes/<name>/ and add plan.md.
Print the absolute metadata path after both operations succeed.

OpenSpec is the default and needs openspec on PATH. Planner creates the
external repository directory under the plan root when needed. If its
OpenSpec tree is missing or incomplete, Planner initializes it with
openspec init --tools none --no-animation, without agent integrations.
Planner checks the selected root with openspec list --json, then invokes
openspec new change <name> --json from the repository's directory under the
plan root. OpenSpec change names use lowercase letters, numbers, and single
hyphens. Each CLI call has a 30-second timeout. Failed creation can leave an
OpenSpec change; inspect it before retrying.

--no-openspec creates the standalone
<root>/github.com/<org>/<repo>/<YYMMDDHHMMSS>-<name>.md file without OpenSpec.

The words of <name> are joined with hyphens; a trailing .md is dropped. The
repository comes from the upstream remote, then from gh repo view on the
origin remote (which maps a fork to its parent), then from origin itself.

When stdin is a terminal the file holds only the generated front matter. When
stdin is piped, its content follows the generated front matter, unless it
already starts with a --- front matter block, which is kept as is.

When the repository is known, look for existing work with planner get --repo
<org>/<repo>. For an OpenSpec plan, pipe a title, behavior summary, and scope:

planner create read-frames <<'PLAN'
# Read frames

Readers can open one recorded frame by number.

## Scope

Support saved recordings. Live capture is separate.
PLAN

As artifacts appear in planner describe, add relative links to the body, e.g.
[Design](design.md) and [Frame requirements](specs/frames/spec.md).
Keep motivation in the proposal, decisions in the design, requirements and
acceptance scenarios in the delta specs, and the checklist in tasks.md.
Use front matter for status and planner log for dated updates.

--parent accepts a dumped plan (as [[wikilink]], basename, or the short name
shown by planner get), a file path, or a URL. A plan under the root is stored
as the wikilink of its effective identity; a file outside the root is stored as a path;
a URL is stored as is.

--status sets ImplementationStatus (default NotImplemented; any case, with
or without hyphens) and needs --note, which sets StatusNote (default
"Implementation has not started."). With piped front matter the flags replace
those lines and set StatusChecked to today. An existing file is never
overwritten.

--issue and --pr, each repeatable, fill the Issues and PullRequests lists
with tracker and pull request URLs; with piped front matter they are merged
into the lists it already holds. planner set issue and planner set pr
add more later.`

func newCommand(deps dependencies) *cobra.Command {
	var rootFlag string
	root := &cobra.Command{
		Use:   "planner",
		Short: "Show, check, and create plans with front matter",
		Long: `planner manages a folder of Markdown plans with YAML front matter.

  planner get [<plan>...]      table of active plans, or of the named plans
  planner get <plan> --related show the plan, its parent, siblings, and children
  planner get repos            every repository that has plans
  planner get body <plan>      print the editable Markdown of one plan
  planner get artifact <plan> <file>  print an OpenSpec artifact
  planner tree [<plan>...]     the same as an effort tree, or the named subtrees
  planner describe <plan>...   every field of a plan, its children, its findings
  planner open <plan>          open a plan file or directory in VS Code
  planner check [<plan>...]    check plan metadata, links, and OpenSpec changes
  planner check --github       compare PR references in the note and body with GitHub
  planner create <name...>     create a plan for the current repository
  planner log <plan> <title>   append a dated entry to a plan's progress log
  planner set status           change a plan's status, checked date, and note
  planner set parent           set the parent of a plan
  planner set body             replace the editable Markdown from a file or stdin
  planner set stale            mark or clear documents affected by a plan
  planner set pr|issue         add pull request or tracker URLs to a plan
  planner version              build information of this binary

Plans include standalone Markdown files named <YYMMDDHHMMSS>-<name>.md under
<root>/github.com/<org>/<repo>/ with a YAML front matter block that holds
Type, ImplementationStatus, StatusChecked, and StatusNote, and optionally
Parent, SupersededBy, Issues, PullRequests, and StaleDocuments. Directory plans use plan.md
with a stable ID instead of the filename for references. The plan root comes from
--root or from the root key in ~/.planner.yaml:

  root: ~/plans

Active means every ImplementationStatus except Implemented, Superseded,
and Abandoned.
planner completion zsh (or bash, fish, powershell) prints a script that
completes commands, flags, plan names, repositories, and statuses.`,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetIn(deps.stdin)
	root.SetOut(deps.stdout)
	root.SetErr(deps.stderr)
	root.PersistentFlags().StringVar(&rootFlag, "root", "", "plan root directory (overrides root in ~/.planner.yaml)")
	resolve := func() (string, error) { return resolveRoot(rootFlag) }
	resolvePlan := func(ref string) (*plan.Plan, error) {
		rootDir, err := resolve()
		if err != nil {
			return nil, err
		}
		c, err := plan.Load(rootDir)
		if err != nil {
			return nil, err
		}
		return plan.Find(c, ref)
	}
	complete := completer{root: resolve}

	var getOpts listOptions
	get := &cobra.Command{
		Use:   "get [<plan>...]",
		Short: "List plans as a table",
		Long:  getHelp,
		Args:  cobra.ArbitraryArgs,
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if getOpts.related {
				return complete.planFirst(cmd, args, toComplete)
			}
			return complete.plans(cmd, args, toComplete)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			formats := getFormats
			if getOpts.related {
				if len(args) != 1 {
					return errors.New("--related requires exactly one plan reference")
				}
				for _, flag := range []string{"repo", "status", "pr"} {
					if cmd.Flags().Changed(flag) {
						return fmt.Errorf("--related cannot be combined with --%s", flag)
					}
				}
				formats = relatedFormats
			}
			if err := getOpts.validate(formats); err != nil {
				return err
			}
			if cmd.Flags().Changed("pr") {
				getOpts.pr = strings.TrimSpace(getOpts.pr)
				if problem := plan.LinkProblem(plan.PullRequestsKey, getOpts.pr); problem != "" {
					return fmt.Errorf("--pr: %s", problem)
				}
			}
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runGet(deps, rootDir, getOpts, args)
		},
	}
	addListFlags(get, &getOpts, complete, getFormats)
	get.Flags().BoolVar(&getOpts.related, "related", false, "show one plan and its immediate relatives with absolute file paths")
	get.Flags().StringVar(&getOpts.pr, "pr", "", "only plans listing this pull request URL, including inactive plans")
	mustCompleteFlag(get, "pr", completeValues(nil))
	get.AddCommand(&cobra.Command{
		Use:   "repos",
		Short: "List every repository that has plans",
		Long:  reposHelp,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runRepos(deps, rootDir)
		},
	})

	get.AddCommand(&cobra.Command{
		Use:               "body <plan>",
		Short:             "Print the editable Markdown of one plan",
		Long:              "Print the exact bytes after front matter and before the first Progress log section, or to the end of the file. Legacy plans without front matter start at the first byte.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: complete.planFirst,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := resolvePlan(args[0])
			if err != nil {
				return err
			}
			body, err := plan.ReadBody(p.Path)
			if err != nil {
				return err
			}
			return writeOutput(deps.stdout, body)
		},
	})

	get.AddCommand(&cobra.Command{
		Use:               "artifact <plan> <file>",
		Short:             "Print an OpenSpec artifact listed by planner describe",
		Long:              "Print the exact bytes of one artifact. Use its path relative to the change directory as listed by planner describe. Active and archived changes are supported.",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: complete.planFirst,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := resolvePlan(args[0])
			if err != nil {
				return err
			}
			content, err := p.ReadOpenSpecArtifact(args[1])
			if err != nil {
				return err
			}
			_, err = deps.stdout.Write(content)
			return err
		},
	})

	var treeOpts listOptions
	tree := &cobra.Command{
		Use:               "tree [<plan>...]",
		Short:             "Show plans as an effort tree",
		Long:              treeHelp,
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: complete.plans,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := treeOpts.validate(treeFormats); err != nil {
				return err
			}
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runTree(deps, rootDir, treeOpts, args)
		},
	}
	addListFlags(tree, &treeOpts, complete, treeFormats)

	var describeGitHub bool
	describe := &cobra.Command{
		Use:               "describe [--github] <plan>...",
		Short:             "Show every field of a plan, its children, and its findings",
		Long:              describeHelp,
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: complete.plans,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runDescribe(deps, rootDir, args, describeGitHub)
		},
	}
	describe.Flags().BoolVar(&describeGitHub, "github", false, "show the state gh reports for each pull request")

	open := &cobra.Command{
		Use:               "open <plan>",
		Short:             "Open a plan file or directory in VS Code",
		Long:              openHelp,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: complete.planFirst,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runOpen(cmd.Context(), deps, rootDir, args[0])
		},
	}

	var checkOpts checkOptions
	check := &cobra.Command{
		Use:               "check [--github] [<plan>...]",
		Short:             "Check plan metadata, links, and OpenSpec changes",
		Long:              checkHelp,
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: complete.plans,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runCheck(cmd.Context(), deps, rootDir, args, checkOpts)
		},
	}
	check.Flags().BoolVar(&checkOpts.github, "github", false, "compare PR references in the note and body with the states gh reports")

	var newOpts createOptions
	create := &cobra.Command{
		Use:   "create [--parent <ref>] [--status <status> --note <text>] <name...>",
		Short: "Create a plan for the current repository and print its path",
		Long:  createHelp,
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			newOpts.NoteSet = cmd.Flags().Changed("note")
			return runCreate(cmd.Context(), deps, rootDir, args, newOpts)
		},
	}
	create.Flags().BoolVar(&newOpts.noOpenSpec, "no-openspec", false, "create a standalone Markdown plan without invoking OpenSpec")
	create.Flags().StringVar(&newOpts.parent, "parent", "", "parent plan: [[wikilink]], basename, file path, or URL")
	create.Flags().StringVar(&newOpts.Status, "status", "", "initial ImplementationStatus (needs --note)")
	create.Flags().StringVar(&newOpts.Note, "note", "", "initial StatusNote")
	create.Flags().StringArrayVar(&newOpts.Issues, "issue", nil, "tracker URL for the Issues list (repeatable)")
	create.Flags().StringArrayVar(&newOpts.PullRequests, "pr", nil, "pull request URL for the PullRequests list (repeatable)")
	mustCompleteFlag(create, "parent", complete.parents)
	mustCompleteFlag(create, "status", completeValues(plan.StatusValues()))

	var logOpts logOptions
	logCmd := &cobra.Command{
		Use:               "log <plan> <title...>",
		Short:             "Append a dated entry to a plan's progress log",
		Long:              logHelp,
		Args:              cobra.MinimumNArgs(2),
		ValidArgsFunction: complete.planFirst,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			logOpts.noteSet = cmd.Flags().Changed("note")
			return runLog(deps, rootDir, args, logOpts)
		},
	}
	logCmd.Flags().StringVar(&logOpts.note, "note", "", "new StatusNote text, replaced in the same write")
	logCmd.Flags().BoolVar(&logOpts.keepChecked, "keep-checked", false, "preserve StatusChecked for an administrative entry")
	logCmd.Flags().StringArrayVar(&logOpts.issues, "issue", nil, "tracker URL to add in the same write (repeatable)")
	logCmd.Flags().StringArrayVar(&logOpts.pullRequests, "pr", nil, "pull request URL to add in the same write (repeatable)")

	set := &cobra.Command{
		Use:   "set",
		Short: "Update a plan's metadata or body",
		Args:  cobra.NoArgs,
	}
	var statusOpts statusOptions
	status := &cobra.Command{
		Use:               "status <plan> [<ImplementationStatus>]",
		Short:             "Change a plan's status, checked date, note, and successor",
		Long:              statusHelp,
		Args:              cobra.RangeArgs(1, 2),
		ValidArgsFunction: complete.planThenStatus,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			statusOpts.noteSet = cmd.Flags().Changed("note")
			return runStatus(deps, rootDir, args, statusOpts)
		},
	}
	status.Flags().StringVar(&statusOpts.note, "note", "", "new StatusNote text")
	status.Flags().StringVar(&statusOpts.noteFile, "note-file", "", "file holding the new StatusNote text; - reads stdin")
	status.Flags().StringVar(&statusOpts.supersededBy, "superseded-by", "", "plan that replaces this one: [[wikilink]], basename, file path, or URL")
	mustCompleteFlag(status, "superseded-by", complete.parents)
	parent := &cobra.Command{
		Use:               "parent <plan> <ref>",
		Short:             "Set a plan's parent",
		Long:              parentHelp,
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: complete.planThenParent,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runSetParent(deps, rootDir, args)
		},
	}
	var bodyFile string
	setBody := &cobra.Command{
		Use:               "body <plan> --body-file <path|->",
		Short:             "Replace the editable Markdown of one plan",
		Long:              "Replace the text printed by planner get body. Preserve the YAML front matter, progress log, and all sections after the log. Change the first # heading to retitle a plan.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: complete.planFirst,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := resolvePlan(args[0])
			if err != nil {
				return err
			}
			body, err := readInputFile(deps, bodyFile)
			if err != nil {
				return fmt.Errorf("--body-file: %w", err)
			}
			return plan.ReplaceBody(p.Path, string(body))
		},
	}
	setBody.Flags().StringVar(&bodyFile, "body-file", "", "file containing the replacement Markdown, or - for stdin")
	if err := setBody.MarkFlagRequired("body-file"); err != nil {
		panic(err)
	}
	set.AddCommand(status, parent, setBody, staleCommand(resolve, complete), linksCommand(deps, resolve, complete, "pr", plan.PullRequestsKey), linksCommand(deps, resolve, complete, "issue", plan.IssuesKey))

	version := &cobra.Command{
		Use:   "version",
		Short: "Print the build information of this binary",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			info, ok := debug.ReadBuildInfo()
			return writeOutput(deps.stdout, versionText(info, ok))
		},
	}

	root.AddCommand(get, tree, describe, open, check, create, logCmd, set, version)
	return root
}

func staleCommand(resolve func() (string, error), complete completer) *cobra.Command {
	var reason string
	var clear bool
	cmd := &cobra.Command{
		Use:   "stale <source> <affected-plan> <file>... (--reason <text> | --clear)",
		Short: "Record or clear documents that a source plan made stale",
		Long: `Use --reason to record existing files relative to the affected plan's directory.
For a standalone plan, give its Markdown filename. Repeating a mark adds only
new documents and reasons. Use --clear to remove all reasons from this source
for the named files, even after a file is removed. If the affected plan is
missing or ambiguous, clear by its stored identity or wikilink.

Use planner describe or planner check on the affected plan to see the findings.
Use planner get -o json or -o yaml on the source plan to read StaleDocuments.`,
		Example: `  planner set stale child parent proposal.md specs/client/spec.md --reason "The client contract changed"
  planner set stale child parent proposal.md --clear`,
		Args: cobra.MinimumNArgs(3),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
			if len(args) < 2 {
				return complete.plans(cmd, args, prefix)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if !clear && strings.TrimSpace(reason) == "" {
				return errors.New("give a nonblank --reason to mark documents, or --clear to clear them")
			}
			root, err := resolve()
			if err != nil {
				return err
			}
			c, err := plan.Load(root)
			if err != nil {
				return err
			}
			source, err := plan.Find(c, args[0])
			if err != nil {
				return err
			}
			return plan.SetStaleDocuments(c, source, args[1], args[2:], strings.TrimSpace(reason), clear)
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why the documents need revision")
	cmd.Flags().BoolVar(&clear, "clear", false, "clear this source's reasons for the named documents")
	cmd.MarkFlagsMutuallyExclusive("reason", "clear")
	return cmd
}

// linksCommand builds planner set pr and planner set issue, which differ
// only in the list they append to.
func linksCommand(deps dependencies, resolve func() (string, error), complete completer, name, key string) *cobra.Command {
	return &cobra.Command{
		Use:               name + " <plan> <url>...",
		Short:             "Add URLs to a plan's " + key + " list",
		Long:              fmt.Sprintf(linksHelp, key, linkRules[key]),
		Args:              cobra.MinimumNArgs(2),
		ValidArgsFunction: complete.planFirst,
		RunE: func(cmd *cobra.Command, args []string) error {
			rootDir, err := resolve()
			if err != nil {
				return err
			}
			return runLinks(deps, rootDir, key, args)
		},
	}
}

// addListFlags attaches the flags that planner get and planner tree share.
func addListFlags(cmd *cobra.Command, opts *listOptions, complete completer, formats []string) {
	cmd.Flags().BoolVar(&opts.all, "all", false, "show Implemented, Superseded, and Abandoned plans too")
	cmd.Flags().StringVarP(&opts.output, "output", "o", "", "output format: "+strings.Join(formats, ", "))
	cmd.Flags().BoolVar(&opts.noHeaders, "no-headers", false, "omit the header row")
	cmd.Flags().StringVar(&opts.repo, "repo", "", "only plans whose <org>/<repo> contains this text (case-insensitive); !=<text> excludes them instead")
	cmd.Flags().StringVar(&opts.status, "status", "", "only plans with this ImplementationStatus (any case, with or without hyphens)")
	mustCompleteFlag(cmd, "output", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if opts.related {
			return completeValues(relatedFormats)(cmd, args, toComplete)
		}
		return completeValues(formats)(cmd, args, toComplete)
	})
	mustCompleteFlag(cmd, "repo", complete.repos)
	mustCompleteFlag(cmd, "status", completeValues(plan.StatusValues()))
}

// validate rejects an output format the command does not offer, an
// exclusion without a repository, and a status it does not recognise. It
// drops the spaces around the text after != and stores the recognised
// spelling of the status.
func (o *listOptions) validate(formats []string) error {
	if o.output != "" && !slices.Contains(formats, o.output) {
		return fmt.Errorf("unknown output format %q; use one of %s", o.output, strings.Join(formats, ", "))
	}
	if text, ok := strings.CutPrefix(o.repo, repoExclusion); ok {
		text = strings.TrimSpace(text)
		if text == "" {
			return fmt.Errorf("--repo %q names no repository; use --repo '!=<org>/<repo>'", o.repo)
		}
		o.repo = repoExclusion + text
	}
	if o.status == "" {
		return nil
	}
	status, ok := plan.CanonicalStatus(o.status)
	if !ok {
		return fmt.Errorf("unknown status %q; use one of %s", o.status, strings.Join(plan.StatusValues(), ", "))
	}
	o.status = status
	return nil
}

// resolveRoot returns the absolute plan root from --root or from ~/.planner.yaml.
// The config file is read only when the flag is empty.
func resolveRoot(flagRoot string) (string, error) {
	if flagRoot != "" {
		expanded, err := plan.ExpandHome(flagRoot)
		if err != nil {
			return "", err
		}
		return filepath.Abs(expanded)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	configPath := filepath.Join(home, configName)
	data, err := os.ReadFile(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		return "", errNoRoot
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", configPath, err)
	}
	var config struct {
		Root string `yaml:"root"`
	}
	if err := yaml.Unmarshal(data, &config); err != nil {
		return "", fmt.Errorf("parse %s: %w", configPath, err)
	}
	if strings.TrimSpace(config.Root) == "" {
		return "", errNoRoot
	}
	expanded, err := plan.ExpandHome(strings.TrimSpace(config.Root))
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(expanded) {
		expanded = filepath.Join(filepath.Dir(configPath), expanded)
	}
	return filepath.Clean(expanded), nil
}

func writeOutput(w io.Writer, text string) error {
	_, err := io.WriteString(w, text)
	return err
}

func Execute() error { return newCommand(realDependencies()).Execute() }
