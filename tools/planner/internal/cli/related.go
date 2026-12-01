package cli

import "github.com/surajssd/dotfiles/tools/planner/internal/plan"

type relatedRecord struct {
	Relation string  `json:"relation" yaml:"relation"`
	Identity string  `json:"identity" yaml:"identity"`
	Status   *string `json:"ImplementationStatus" yaml:"ImplementationStatus"`
	Path     string  `json:"path" yaml:"path"`
}

func relatedRecords(selected *node) []relatedRecord {
	var records []relatedRecord
	add := func(relation string, p *plan.Plan) {
		record := relatedRecord{Relation: relation, Identity: p.Identity, Path: p.Path}
		if p.Valid() && p.Front.ImplementationStatus != "" {
			record.Status = &p.Front.ImplementationStatus
		}
		records = append(records, record)
	}
	add("self", selected.plan)
	if parent := selected.parent; parent != nil {
		if parent.plan != nil {
			add("parent", parent.plan)
		}
		for _, sibling := range parent.children {
			if sibling != selected {
				add("sibling", sibling.plan)
			}
		}
	}
	for _, child := range selected.children {
		add("child", child.plan)
	}
	return records
}

func runRelated(deps dependencies, c *plan.Corpus, ref string, opts listOptions) error {
	selected, err := plan.Find(c, ref)
	if err != nil {
		return err
	}
	_, byPlan := buildForest(c)
	records := relatedRecords(byPlan[selected])
	if opts.output != "" {
		output, err := renderStructured(map[string][]relatedRecord{"items": records}, opts.output)
		if err != nil {
			return err
		}
		return writeOutput(deps.stdout, output)
	}

	var rows [][]string
	if !opts.noHeaders {
		rows = append(rows, []string{"RELATION", "IDENTITY", "STATUS", "PATH"})
	}
	for _, r := range records {
		status := emptyCell
		if r.Status != nil {
			status = *r.Status
		}
		rows = append(rows, []string{r.Relation, r.Identity, status, r.Path})
	}
	return writeOutput(deps.stdout, renderTable(rows, 0))
}
