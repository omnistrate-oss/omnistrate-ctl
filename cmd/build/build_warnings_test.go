package build

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func setBuildTestHost(t *testing.T, rawURL string) {
	t.Helper()
	serverURL, err := url.Parse(rawURL)
	require.NoError(t, err)
	t.Setenv("OMNISTRATE_HOST", serverURL.Host)
	t.Setenv("OMNISTRATE_HOST_SCHEME", serverURL.Scheme)
	t.Setenv("OMNISTRATE_CLIENT_TIMEOUT_IN_SECONDS", "5")
	t.Setenv("OMNISTRATE_RETRY_MAX", "0")
}

const strictBuildError = `strict build failed: MyService cannot be validated: workflows fail to render: ` +
	`systemWorkflows.delete: task "remove-resource", resource.flags[0]: unsupported delete flag "--grace-period=0"`

// newBuildServer serves the service plan spec build API. It returns one
// warning, or a bad request when the request sets strict.
func newBuildServer(t *testing.T, requests *[]map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/2022-09-01-00/service/serviceplanspec", r.URL.Path)
		var request map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		*requests = append(*requests, request)

		w.Header().Set("Content-Type", "application/json")
		if strict, _ := request["strict"].(bool); strict {
			w.WriteHeader(http.StatusBadRequest)
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"name": "bad_request", "id": "1", "message": strictBuildError,
				"temporary": false, "timeout": false, "fault": false,
			}))
			return
		}
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"serviceID":            "s-1",
			"productTierID":        "pt-1",
			"serviceEnvironmentID": "se-1",
			"warnings": []map[string]any{{
				"code":         "UNSUPPORTED_RESOURCE_FLAG",
				"resourceName": "MyService",
				"verb":         "systemWorkflows.delete",
				"task":         "remove-resource",
				"template":     "remove-resource",
				"field":        "resource.flags[0]",
				"message":      `unsupported delete flag "--grace-period=0"`,
			}},
		}))
	}))
}

func TestBuildServiceReturnsWarnings(t *testing.T) {
	var requests []map[string]any
	server := newBuildServer(t, &requests)
	defer server.Close()
	setBuildTestHost(t, server.URL)

	serviceID, _, productTierID, _, _, warnings, err := BuildService(context.Background(), []byte("name: plan\n"), "token", "My Service",
		ServicePlanSpecType, nil, nil, nil, nil, true, true, nil, false, false, false)
	require.NoError(t, err)
	require.Equal(t, "s-1", serviceID)
	require.Equal(t, "pt-1", productTierID)
	require.Len(t, warnings, 1)
	require.Equal(t, "UNSUPPORTED_RESOURCE_FLAG", warnings[0].GetCode())
	require.Equal(t, "resource.flags[0]", warnings[0].GetField())
	require.Len(t, requests, 1)
	require.Equal(t, false, requests[0]["strict"])
}

func TestBuildServiceStrictFailureIsAnError(t *testing.T) {
	var requests []map[string]any
	server := newBuildServer(t, &requests)
	defer server.Close()
	setBuildTestHost(t, server.URL)

	_, _, _, _, _, warnings, err := BuildService(context.Background(), []byte("name: plan\n"), "token", "My Service",
		ServicePlanSpecType, nil, nil, nil, nil, true, true, nil, false, false, true)
	require.Error(t, err)
	require.ErrorContains(t, err, strictBuildError)
	require.Nil(t, warnings)
	require.Len(t, requests, 1)
	require.Equal(t, true, requests[0]["strict"])
}
