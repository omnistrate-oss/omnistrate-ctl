package dataaccess

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReleaseServicePlanReturnsWarnings(t *testing.T) {
	var request map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/2022-09-01-00/service/s-1/service-api/sa-1/release", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"warnings": []map[string]any{{"code": "UNRESOLVED_REFERENCE", "verb": "systemWorkflows.deleteBackup", "message": "unresolved workflow input parameters: [$sys.restore.metadata.bucket]"}},
		}))
	}))
	defer server.Close()
	setManagedArtifactTestHost(t, server.URL)

	warnings, err := ReleaseServicePlan(context.Background(), "token", "s-1", "sa-1", "pt-1", nil, true, false, true)
	require.NoError(t, err)
	require.Len(t, warnings, 1)
	require.Equal(t, "UNRESOLVED_REFERENCE", warnings[0].GetCode())
	require.Equal(t, true, request["strict"])
}
