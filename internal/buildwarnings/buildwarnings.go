// Package buildwarnings converts and prints the warnings that a build or a
// release returns.
package buildwarnings

import (
	"fmt"
	"io"
	"strings"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclient "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
)

// FromAPI converts the warnings of a build or release result. It returns an
// empty list, never nil, so that JSON output always has a warnings list.
func FromAPI(warnings []openapiclient.BuildWarning) []model.BuildWarning {
	result := make([]model.BuildWarning, 0, len(warnings))
	for _, warning := range warnings {
		result = append(result, model.BuildWarning{
			Code:         warning.GetCode(),
			ResourceName: warning.GetResourceName(),
			Verb:         warning.GetVerb(),
			Task:         warning.GetTask(),
			Template:     warning.GetTemplate(),
			Field:        warning.GetField(),
			Message:      warning.GetMessage(),
		})
	}
	return result
}

// Location returns the task, the template and the field of a warning.
func Location(warning model.BuildWarning) string {
	var parts []string
	if warning.Task != "" {
		parts = append(parts, fmt.Sprintf("task %q", warning.Task))
	}
	if warning.Template != "" && warning.Template != warning.Task {
		parts = append(parts, fmt.Sprintf("template %q", warning.Template))
	}
	if warning.Field != "" {
		parts = append(parts, warning.Field)
	}
	return strings.Join(parts, ", ")
}

// Print writes the warnings to w, one per line, followed by a hint about
// --strict. It writes nothing when there are no warnings.
func Print(w io.Writer, warnings []model.BuildWarning) {
	if len(warnings) == 0 {
		return
	}
	noun := "problems"
	if len(warnings) == 1 {
		noun = "problem"
	}
	_, _ = fmt.Fprintf(w, "Warning: the build found %d %s that would stop a workflow run:\n", len(warnings), noun)
	for _, warning := range warnings {
		line := fmt.Sprintf("  [%s] %s %s", warning.Code, warning.ResourceName, warning.Verb)
		if location := Location(warning); location != "" {
			line += ": " + location
		}
		_, _ = fmt.Fprintf(w, "%s: %s\n", line, warning.Message)
	}
	_, _ = fmt.Fprintln(w, "Fix the spec, or build with --strict to fail the build on these problems.")
}
