package customapidomain

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/stretchr/testify/require"
)

func TestCustomAPIDomainCommands(t *testing.T) {
	require.Equal(t, "custom-api-domain [operation] [flags]", Cmd.Use)
	require.Equal(t, "Manage the custom API domain for your organization", Cmd.Short)
	require.Contains(t, Cmd.Long, "TXT record")
	require.True(t, Cmd.Hidden)

	expected := []string{"create", "delete", "describe"}
	require.Len(t, Cmd.Commands(), len(expected))
	for index, name := range expected {
		command := Cmd.Commands()[index]
		require.Equal(t, name, command.Name())
		require.NotNil(t, command.RunE)
		require.True(t, command.SilenceUsage)
		require.NotEmpty(t, command.Example)
	}

	command, _, err := Cmd.Find([]string{"get"})
	require.NoError(t, err)
	require.Equal(t, "describe", command.Name())
}

func TestCustomAPIDomainCommandFlagsAndArgs(t *testing.T) {
	hostname := createCmd.Flags().Lookup("hostname")
	require.NotNil(t, hostname)
	require.Equal(t, "string", hostname.Value.Type())
	require.Equal(t, "", hostname.DefValue)
	require.Equal(t, []string{"true"}, hostname.Annotations["cobra_annotation_bash_completion_one_required_flag"])

	require.Error(t, createCmd.Args(createCmd, []string{"extra"}))
	require.Error(t, describeCmd.Args(describeCmd, []string{"extra"}))
	require.Error(t, deleteCmd.Args(deleteCmd, []string{"extra"}))
}

func TestToModel(t *testing.T) {
	domain := &dataaccess.CustomAPIDomain{
		ID:              "controlplane-1",
		Hostname:        "api.example.com",
		Status:          "PENDING",
		TXTChallenge:    &dataaccess.CustomAPIDomainTXTChallenge{RecordName: "_omnistrate.api.example.com", RecordType: "TXT", RecordValue: "token"},
		Placement:       &dataaccess.CustomAPIDomainPlacement{AccountConfigID: "ac-1", RegionID: "region-1", HostClusterID: "hc-1"},
		TrafficDNS:      &dataaccess.CustomAPIDomainTrafficDNS{TrafficDNSTarget: "lb.example.com", RecordType: "CNAME"},
		LastOperationID: "op-1",
	}
	operation := &dataaccess.CustomAPIDomainOperation{Type: "CREATE", Status: "WAITING_FOR_OWNERSHIP", ErrorMessage: "TXT record not found"}

	result := toModel(domain, operation)
	require.Equal(t, "controlplane-1", result.ID)
	require.Equal(t, "_omnistrate.api.example.com", result.TXTRecordName)
	require.Equal(t, "token", result.TXTRecordValue)
	require.Equal(t, "CNAME", result.TrafficDNSRecordType)
	require.Equal(t, "lb.example.com", result.TrafficDNSTarget)
	require.Equal(t, "hc-1", result.HostClusterID)
	require.Equal(t, "CREATE", result.LastOperationType)
	require.Equal(t, "WAITING_FOR_OWNERSHIP", result.LastOperationStatus)
	require.Equal(t, "TXT record not found", result.LastOperationError)

	bare := toModel(&dataaccess.CustomAPIDomain{ID: "controlplane-1"}, nil)
	require.Empty(t, bare.TXTRecordName)
	require.Empty(t, bare.LastOperationType)
}

func TestNextSteps(t *testing.T) {
	txt := &dataaccess.CustomAPIDomainTXTChallenge{RecordName: "_omnistrate.api.example.com", RecordValue: "token"}
	traffic := &dataaccess.CustomAPIDomainTrafficDNS{TrafficDNSTarget: "lb.example.com"}

	for _, testCase := range []struct {
		name     string
		domain   dataaccess.CustomAPIDomain
		contains []string
		empty    bool
	}{
		{name: "pending with TXT", domain: dataaccess.CustomAPIDomain{Hostname: "api.example.com", Status: "PENDING", TXTChallenge: txt},
			contains: []string{"TXT record named _omnistrate.api.example.com", `"token"`, "describe"}},
		{name: "pending with traffic DNS", domain: dataaccess.CustomAPIDomain{Hostname: "api.example.com", Status: "PENDING", TrafficDNS: traffic},
			contains: []string{"CNAME record for api.example.com pointing to lb.example.com"}},
		{name: "pending without records", domain: dataaccess.CustomAPIDomain{Status: "PENDING"}, empty: true},
		{name: "ready", domain: dataaccess.CustomAPIDomain{Status: "READY", TrafficDNS: traffic}, empty: true},
		{name: "deleting", domain: dataaccess.CustomAPIDomain{Status: "DELETING", TXTChallenge: txt}, empty: true},
		{name: "failed", domain: dataaccess.CustomAPIDomain{Status: "FAILED", TXTChallenge: txt}, empty: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			steps := nextSteps(&testCase.domain)
			if testCase.empty {
				require.Empty(t, steps)
				return
			}
			for _, expected := range testCase.contains {
				require.Contains(t, steps, expected)
			}
		})
	}
}

func TestCustomAPIDomainDataAccess(t *testing.T) {
	var createCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/2022-09-01-00/serviceprovider-controlplane-api":
			createCalls.Add(1)
			var body map[string]string
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, "api.example.com", body["hostname"])
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"controlplane-1","hostname":"api.example.com","status":"PENDING","lastOperationId":"op-1",
				"txtChallenge":{"recordName":"_omnistrate.api.example.com","recordType":"TXT","recordValue":"token"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/2022-09-01-00/serviceprovider-controlplane-api":
			_, _ = w.Write([]byte(`{"id":"controlplane-1","hostname":"api.example.com","status":"READY",
				"trafficDns":{"trafficDnsTarget":"lb.example.com","recordType":"CNAME"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/2022-09-01-00/serviceprovider-controlplane-api/controlplane-1/operation/op-1":
			_, _ = w.Write([]byte(`{"id":"op-1","controlPlaneApiId":"controlplane-1","type":"CREATE","status":"COMPLETED"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/2022-09-01-00/serviceprovider-controlplane-api/controlplane-1":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"controlplane-1","hostname":"api.example.com","status":"DELETING","lastOperationId":"op-2"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	setTestHost(t, server.URL)
	ctx := t.Context()

	created, err := dataaccess.CreateCustomAPIDomain(ctx, "test-token", "api.example.com")
	require.NoError(t, err)
	require.Equal(t, "PENDING", created.Status)
	require.Equal(t, "token", created.TXTChallenge.RecordValue)
	require.EqualValues(t, 1, createCalls.Load())

	described, err := dataaccess.DescribeCustomAPIDomain(ctx, "test-token")
	require.NoError(t, err)
	require.Equal(t, "lb.example.com", described.TrafficDNS.TrafficDNSTarget)

	operation, err := dataaccess.DescribeCustomAPIDomainOperation(ctx, "test-token", "controlplane-1", "op-1")
	require.NoError(t, err)
	require.Equal(t, "COMPLETED", operation.Status)

	deleted, err := dataaccess.DeleteCustomAPIDomain(ctx, "test-token", "controlplane-1")
	require.NoError(t, err)
	require.Equal(t, "DELETING", deleted.Status)
	require.Equal(t, "op-2", deleted.LastOperationID)
}

func TestCustomAPIDomainDataAccessErrors(t *testing.T) {
	var createCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"name":"not_found","message":"control plane API not found"}`))
		case http.MethodPost:
			createCalls.Add(1)
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"name":"invalid_state","message":"a control plane API already exists"}`))
		default:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`not json`))
		}
	}))
	t.Cleanup(server.Close)
	setTestHost(t, server.URL)
	t.Setenv("OMNISTRATE_RETRY_MAX", "3")
	ctx := t.Context()

	_, err := dataaccess.DescribeCustomAPIDomain(ctx, "test-token")
	require.ErrorIs(t, err, dataaccess.ErrCustomAPIDomainNotFound)

	_, err = dataaccess.CreateCustomAPIDomain(ctx, "test-token", "api.example.com")
	require.EqualError(t, err, "invalid_state\nDetail: a control plane API already exists")
	require.EqualValues(t, 1, createCalls.Load(), "create must not be retried")

	_, err = dataaccess.DeleteCustomAPIDomain(ctx, "test-token", "controlplane-1")
	require.EqualError(t, err, "403 Forbidden\nDetail: not json")
}

func setTestHost(t *testing.T, rawURL string) {
	t.Helper()
	serverURL, err := url.Parse(rawURL)
	require.NoError(t, err)
	t.Setenv("OMNISTRATE_HOST", serverURL.Host)
	t.Setenv("OMNISTRATE_HOST_SCHEME", serverURL.Scheme)
	t.Setenv("OMNISTRATE_CLIENT_TIMEOUT_IN_SECONDS", "5")
	t.Setenv("OMNISTRATE_RETRY_MAX", "0")
}
