package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type StaleDocuments struct {
	Plan      string   `yaml:"Plan" json:"Plan"`
	Reason    string   `yaml:"Reason" json:"Reason"`
	Documents []string `yaml:"Documents" json:"Documents"`
}

func SetStaleDocuments(c *Corpus, source *Plan, targetRef string, files []string, reason string, clear bool) error {
	data, err := os.ReadFile(source.Path)
	if err != nil {
		return err
	}
	front, err := DecodeFrontMatter(data)
	if err != nil {
		return fmt.Errorf("%s: %w", source.RelPath, err)
	}
	link, target, err := staleTarget(c, targetRef, front.StaleDocuments, clear)
	if err != nil {
		return err
	}
	var documents []string
	for _, file := range files {
		name := filepath.Clean(file)
		if name == "." || !filepath.IsLocal(file) {
			return fmt.Errorf("expected a file path within the affected plan: %q", file)
		}
		if target != nil && target.Directory == "" && name != filepath.Base(target.Path) {
			return fmt.Errorf("standalone plan documents must name %q", filepath.Base(target.Path))
		}
		if !clear {
			if err := checkDocumentFile(target, name); err != nil {
				return err
			}
		}
		name = filepath.ToSlash(name)
		if !slices.Contains(documents, name) {
			documents = append(documents, name)
		}
	}
	entries, changed := updateStaleDocuments(front.StaleDocuments, link, documents, reason, clear)
	if !changed {
		return nil
	}
	edit := fieldEdit{key: "StaleDocuments"}
	if len(entries) > 0 {
		block, err := yaml.Marshal(map[string][]StaleDocuments{edit.key: entries})
		if err != nil {
			return err
		}
		edit.text = strings.TrimSuffix(string(block), "\n")
	}
	updated, err := updateFrontMatter(data, []fieldEdit{edit})
	if err != nil {
		return fmt.Errorf("%s: %w", source.RelPath, err)
	}
	return writePlanFile(source.Path, data, updated)
}

func staleTarget(c *Corpus, ref string, entries []StaleDocuments, clear bool) (string, *Plan, error) {
	target, err := Find(c, ref)
	if clear {
		for _, entry := range entries {
			if ref == entry.Plan || "[["+ref+"]]" == entry.Plan {
				if err == nil && entry.Plan == "[["+target.Identity+"]]" {
					return entry.Plan, target, nil
				}
				// The stored identity still selects this record after a target is deleted or duplicated.
				return entry.Plan, nil, nil
			}
		}
	}
	if err != nil {
		return "", nil, err
	}
	link := "[[" + target.Identity + "]]"
	if matches := c.Lookup(target.Identity); len(matches) > 1 {
		return "", nil, ambiguousReference(ref, matches)
	}
	if ReduceLinkTarget(link) != target.Identity || (target.Directory != "" && !validDirectoryID(target.Identity)) {
		return "", nil, fmt.Errorf("cannot store a stable reference to plan %s", target.RelPath)
	}
	return link, target, nil
}

func checkDocumentFile(target *Plan, name string) error {
	dir := filepath.Dir(target.Path)
	resolved, err := filepath.EvalSymlinks(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(dir, resolved)
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("document %q is outside the affected plan", name)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("document %q must be a regular file", name)
	}
	return nil
}

func updateStaleDocuments(entries []StaleDocuments, link string, documents []string, reason string, clear bool) ([]StaleDocuments, bool) {
	if clear {
		changed := false
		kept := entries[:0]
		for _, entry := range entries {
			if entry.Plan == link {
				before := len(entry.Documents)
				entry.Documents = slices.DeleteFunc(entry.Documents, func(doc string) bool { return slices.Contains(documents, doc) })
				changed = changed || len(entry.Documents) != before
				if len(entry.Documents) == 0 {
					continue
				}
			}
			kept = append(kept, entry)
		}
		return kept, changed
	}
	for i, entry := range entries {
		if entry.Plan == link && entry.Reason == reason {
			for _, document := range documents {
				if !slices.Contains(entries[i].Documents, document) {
					entries[i].Documents = append(entries[i].Documents, document)
				}
			}
			return entries, len(entries[i].Documents) != len(entry.Documents)
		}
	}
	return append(entries, StaleDocuments{Plan: link, Reason: reason, Documents: documents}), true
}

func checkStaleDocuments(c *Corpus, source *Plan, add addFunc) {
	if len(source.Front.StaleDocuments) == 0 {
		return
	}
	origin := source.Identity
	if len(c.Lookup(origin)) != 1 {
		origin = source.Path
	}
	type marker struct{ plan, document, reason string }
	seen := make(map[marker]bool)
	for _, entry := range source.Front.StaleDocuments {
		identity := ReduceLinkTarget(entry.Plan)
		matches := c.Lookup(identity)
		if identity == "" || entry.Plan != "[["+identity+"]]" || len(matches) != 1 {
			add(source, "invalid-stale-document", Failure, fmt.Sprintf("StaleDocuments.Plan %q must identify exactly one plan (matches %d)", entry.Plan, len(matches)))
			continue
		}
		if strings.TrimSpace(entry.Reason) == "" || len(entry.Documents) == 0 {
			add(source, "invalid-stale-document", Failure, fmt.Sprintf("StaleDocuments entry for %s requires a reason and documents", entry.Plan))
			continue
		}
		target := matches[0]
		for _, doc := range entry.Documents {
			if doc == "." || !filepath.IsLocal(doc) || filepath.ToSlash(filepath.Clean(doc)) != doc || (target.Directory == "" && doc != filepath.Base(target.Path)) {
				add(source, "invalid-stale-document", Failure, fmt.Sprintf("invalid document path %q for %s", doc, entry.Plan))
				continue
			}
			key := marker{entry.Plan, doc, entry.Reason}
			if !seen[key] {
				add(target, "stale-document", Advisory, fmt.Sprintf("%q (source %s): %s", doc, origin, strings.Join(strings.Fields(entry.Reason), " ")))
				seen[key] = true
			}
		}
	}
}
