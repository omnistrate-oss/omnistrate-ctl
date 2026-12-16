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

func TestRedactSecretManifest(t *testing.T) {
	tests := []struct {
		name     string
		manifest string
		want     string
	}{
		{
			name:     "secret data and stringData are redacted",
			manifest: "apiVersion: v1\nkind: Secret\nmetadata:\n  name: db-creds\ntype: Opaque\ndata:\n  password: aHVudGVyMg==\nstringData:\n  token: abc123\n  url: example-value\n",
			want:     "apiVersion: v1\nkind: Secret\nmetadata:\n  name: db-creds\ntype: Opaque\ndata:\n  password: <redacted>\nstringData:\n  token: <redacted>\n  url: <redacted>\n",
		},
		{
			name:     "non-secret manifest is unchanged",
			manifest: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\ndata:\n  key: value\n",
			want:     "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\ndata:\n  key: value\n",
		},
		{
			name:     "secret inside a multi-document manifest is redacted",
			manifest: "kind: ConfigMap\ndata:\n  key: value\n---\nkind: Secret\nstringData:\n  password: hunter2\n",
			want:     "kind: ConfigMap\ndata:\n  key: value\n---\nkind: Secret\nstringData:\n  password: <redacted>\n",
		},
		{
			name:     "secret with no data is unchanged",
			manifest: "kind: Secret\nmetadata:\n  name: empty\n",
			want:     "kind: Secret\nmetadata:\n  name: empty\n",
		},
		{
			name:     "unparseable manifest is hidden",
			manifest: "kind: Secret\nstringData:\n  password: [unclosed\n",
			want:     unparseableManifestNotice,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, redactSecretManifest(tt.manifest))
		})
	}
}

func TestFormatEventDetailRedactsSecretManifests(t *testing.T) {
	message := `{"action":"GenerateKustomizeCRDs","kustomizeCRDsTemplate":["apiVersion: v1\nkind: Secret\nmetadata:\n  name: db-creds\nstringData:\n  password: hunter2\n"]}`
	got := formatEventDetail(&dataaccess.DebugEvent{EventTime: "t", EventType: "Debug", Message: message})
	require.Contains(t, got, "kind: Secret")
	require.Contains(t, got, "name: db-creds")
	require.Contains(t, got, "password: <redacted>")
	require.NotContains(t, got, "hunter2")
}
