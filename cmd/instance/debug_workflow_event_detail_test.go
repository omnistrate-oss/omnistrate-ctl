package instance

import (
	"testing"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/stretchr/testify/require"
)

func TestFormatEventDetail(t *testing.T) {
	const header = "Time:  2026-12-01T00:00:00Z\nType:  Debug\n\n"

	tests := []struct {
		name    string
		message string
		want    string
	}{
		{
			name:    "kustomize render event prints manifests as YAML",
			message: `{"action":"GenerateKustomizeCRDs","actionStatus":"Completed","kustomizeCRDsTemplate":["apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n","apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n"]}`,
			want: header + "{\n  \"action\": \"GenerateKustomizeCRDs\",\n  \"actionStatus\": \"Completed\"\n}" +
				"\n\nRendered manifests:\n\n" +
				"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n---\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web",
		},
		{
			name:    "ordinary JSON event is unchanged",
			message: `{"action":"CreateKustomizeCRDs","actionStatus":"Running","message":"waiting"}`,
			want:    header + "{\n  \"action\": \"CreateKustomizeCRDs\",\n  \"actionStatus\": \"Running\",\n  \"message\": \"waiting\"\n}",
		},
		{
			name:    "kustomizeCRDsTemplate that is not a list of strings is unchanged",
			message: `{"action":"GenerateKustomizeCRDs","kustomizeCRDsTemplate":"single string"}`,
			want:    header + "{\n  \"action\": \"GenerateKustomizeCRDs\",\n  \"kustomizeCRDsTemplate\": \"single string\"\n}",
		},
		{
			name:    "non-JSON message is unchanged",
			message: "workflow failed. Reason: waiting for applications to be ready",
			want:    header + "workflow failed. Reason: waiting for applications to be ready",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatEventDetail(&dataaccess.DebugEvent{EventTime: "2026-12-01T00:00:00Z", EventType: "Debug", Message: tt.message})
			require.Equal(t, tt.want, got)
		})
	}

	require.Empty(t, formatEventDetail(nil))
}
