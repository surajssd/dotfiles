package openspec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type ValidationIssue struct {
	Level   string
	Path    string
	Message string
}

func Validate(ctx context.Context, store, change string) ([]ValidationIssue, error) {
	output, runErr := invoke(ctx, "openspec", store, "validate", change, "--type", "change", "--json", "--no-interactive")
	if (len(output) == 0 && runErr != nil) || errors.Is(runErr, context.DeadlineExceeded) || errors.Is(runErr, context.Canceled) {
		return nil, runErr
	}
	var report struct {
		Root  struct{ Path string }
		Items []struct {
			ID     string
			Type   string
			Valid  *bool
			Issues []ValidationIssue
		}
		Status []struct{ Message string }
	}
	if err := json.Unmarshal(output, &report); err != nil {
		return nil, errors.Join(fmt.Errorf("read OpenSpec validation report: %w", err), runErr)
	}
	if len(report.Items) == 0 && len(report.Status) > 0 {
		return nil, fmt.Errorf("OpenSpec validation: %s", report.Status[0].Message)
	}
	if report.Root.Path != store {
		return nil, fmt.Errorf("OpenSpec reported root %q, expected %q", report.Root.Path, store)
	}
	if len(report.Items) != 1 || report.Items[0].Type != "change" || report.Items[0].ID != change {
		return nil, fmt.Errorf("expected one OpenSpec validation result for change %q", change)
	}
	item := report.Items[0]
	if item.Valid == nil || item.Issues == nil {
		return nil, errors.New("OpenSpec validation result is missing valid or issues")
	}
	hasError := false
	for _, issue := range item.Issues {
		switch issue.Level {
		case "ERROR":
			hasError = true
		case "WARNING", "INFO":
		default:
			return nil, fmt.Errorf("unknown OpenSpec issue level %q", issue.Level)
		}
		if strings.TrimSpace(issue.Path) == "" || strings.TrimSpace(issue.Message) == "" {
			return nil, errors.New("OpenSpec issue is missing its path or message")
		}
	}
	if !*item.Valid && !hasError {
		return item.Issues, errors.New("OpenSpec marked the change invalid without reporting an error")
	}
	if *item.Valid && runErr != nil {
		return item.Issues, fmt.Errorf("OpenSpec exited unsuccessfully after reporting a valid change: %w", runErr)
	}
	return item.Issues, nil
}
