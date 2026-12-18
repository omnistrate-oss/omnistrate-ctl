package buildwarnings

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclient "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
	"github.com/stretchr/testify/require"
)

func sampleAPIWarning() openapiclient.BuildWarning {
	return openapiclient.BuildWarning{
		Code:         new("UNSUPPORTED_RESOURCE_FLAG"),
		ResourceName: new("MyService"),
		Verb:         new("systemWorkflows.delete"),
		Task:         new("remove-resource"),
		Template:     new("remove-resource"),
		Field:        new("resource.flags[0]"),
		Message:      new(`unsupported delete flag "--grace-period=0"`),
	}
}

func TestFromAPI(t *testing.T) {
	require.Equal(t, []model.BuildWarning{{
		Code:         "UNSUPPORTED_RESOURCE_FLAG",
		ResourceName: "MyService",
		Verb:         "systemWorkflows.delete",
		Task:         "remove-resource",
		Template:     "remove-resource",
		Field:        "resource.flags[0]",
		Message:      `unsupported delete flag "--grace-period=0"`,
	}}, FromAPI([]openapiclient.BuildWarning{sampleAPIWarning()}))

	// JSON output always has a warnings list, so a caller can check it.
	empty := FromAPI(nil)
	require.NotNil(t, empty)
	data, err := json.Marshal(model.ServicePlanVersionWithWarnings{
		ServicePlanVersion: model.ServicePlanVersion{PlanID: "pt-1"},
		Warnings:           empty,
	})
	require.NoError(t, err)
	require.JSONEq(t, `{"plan_id":"pt-1","warnings":[]}`, string(data))
}

func TestPrint(t *testing.T) {
	var out bytes.Buffer
	Print(&out, nil)
	require.Empty(t, out.String())

	Print(&out, FromAPI([]openapiclient.BuildWarning{sampleAPIWarning()}))
	require.Equal(t, `Warning: the build found 1 problem that would stop a workflow run:
  [UNSUPPORTED_RESOURCE_FLAG] MyService systemWorkflows.delete: task "remove-resource", resource.flags[0]: unsupported delete flag "--grace-period=0"
Fix the spec, or build with --strict to fail the build on these problems.
`, out.String())
}

func TestLocation(t *testing.T) {
	require.Equal(t, `task "apply", template "create", arguments.parameters["image"]`,
		Location(model.BuildWarning{Task: "apply", Template: "create", Field: `arguments.parameters["image"]`}))
	require.Equal(t, "arguments", Location(model.BuildWarning{Field: "arguments"}))
}
