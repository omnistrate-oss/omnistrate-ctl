package deploymentcell

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/mitchellh/go-homedir"
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"
)

type provisionerCellsServer struct {
	listQueries         []url.Values
	accessRequestBodies []string
}

// startProvisionerCellsServer serves one dataplane cell, plus a provisioner cell
// only when the list request asks for provisioner clusters, like the fleet API.
func startProvisionerCellsServer(t *testing.T) *provisionerCellsServer {
	t.Helper()
	t.Cleanup(homedir.Reset)
	t.Setenv("HOME", t.TempDir())
	homedir.Reset()
	t.Setenv("OMNISTRATE_API_KEY", "")
	t.Setenv("OMNISTRATE_RETRY_MAX", "0")
	// Dry run keeps utils.PrintError from exiting the test binary.
	t.Setenv("OMNISTRATE_DRY_RUN", "true")

	cell := func(id, key, role string) map[string]any {
		return map[string]any{
			"accountConfigId": "ac-1", "accountID": "123456789012", "cloudProvider": "aws",
			"currentNumberOfDeployments": 0, "description": "test", "id": id, "isCustomDeployment": false,
			"key": key, "region": "us-east-1", "regionId": "region-1", "status": "RUNNING", "type": "HOSTED",
			"role": role,
		}
	}
	dataplane := cell("hc-dataplane", "dataplane-cell", "Dataplane")
	provisioner := cell("hc-provisioner", "provisioner-cell", "Provisioner")

	state := &provisionerCellsServer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/2022-09-01-00/user":
			require.NoError(t, json.NewEncoder(w).Encode(map[string]string{"id": "mock-user"}))
		case "/2022-09-01-00/fleet/host-clusters":
			state.listQueries = append(state.listQueries, r.URL.Query())
			cells := []any{dataplane}
			if r.URL.Query().Get("includeProvisionerClusters") == "true" {
				cells = append(cells, provisioner)
			}
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"hostClusters": cells, "token": ""}))
		case "/2022-09-01-00/fleet/host-cluster/hc-provisioner":
			require.NoError(t, json.NewEncoder(w).Encode(provisioner))
		case "/2022-09-01-00/fleet/access-requests":
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			state.accessRequestBodies = append(state.accessRequestBodies, string(body))
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"name":"internal","id":"2","message":"stop after lookup","fault":true,"temporary":false,"timeout":false}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"name":"not_found","id":"1","message":"host cluster not found","fault":false,"temporary":false,"timeout":false}`))
		}
	}))
	t.Cleanup(server.Close)
	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	t.Setenv("OMNISTRATE_HOST", serverURL.Host)
	t.Setenv("OMNISTRATE_HOST_SCHEME", serverURL.Scheme)
	// An unsigned local fixture, never a real credential or live authentication.
	token := "mock." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":4102444800}`)) + ".mock"
	require.NoError(t, config.CreateOrUpdateAuthConfig(config.AuthConfig{Token: token}))
	return state
}

// newTestCommand copies a deployment-cell command's flags so each run starts from defaults.
func newTestCommand(t *testing.T, prototype *cobra.Command, output string, args ...string) *cobra.Command {
	t.Helper()
	command := &cobra.Command{Use: prototype.Use, Args: prototype.Args, RunE: prototype.RunE, SilenceErrors: true, SilenceUsage: true}
	prototype.Flags().VisitAll(func(flag *pflag.Flag) {
		switch flag.Value.Type() {
		case "string":
			command.Flags().StringP(flag.Name, flag.Shorthand, flag.DefValue, flag.Usage)
		case "bool":
			command.Flags().BoolP(flag.Name, flag.Shorthand, false, flag.Usage)
		}
	})
	command.Flags().String(common.OutputFlag, output, "Output format")
	command.SetArgs(args)
	return command
}

func TestListIncludeProvisionerCellsFlag(t *testing.T) {
	for _, tc := range []struct {
		name            string
		args            []string
		wantProvisioner bool
	}{
		{"flag set", []string{"--include-provisioner-cells"}, true},
		{"flag absent", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := startProvisionerCellsServer(t)
			utils.LastPrintedString = ""

			require.NoError(t, newTestCommand(t, listCmd, "json", tc.args...).ExecuteContext(t.Context()))

			require.Len(t, server.listQueries, 1)
			if tc.wantProvisioner {
				require.Equal(t, "true", server.listQueries[0].Get("includeProvisionerClusters"))
				require.Contains(t, utils.LastPrintedString, "hc-provisioner")
			} else {
				require.False(t, server.listQueries[0].Has("includeProvisionerClusters"), "no parameter is sent without the flag")
				require.NotContains(t, utils.LastPrintedString, "hc-provisioner")
			}
		})
	}
}

func TestStatusFindsProvisionerCell(t *testing.T) {
	startProvisionerCellsServer(t)
	utils.LastPrintedString = ""

	require.NoError(t, newTestCommand(t, statusCmd, "json", "--id", "hc-provisioner").ExecuteContext(t.Context()))

	require.Contains(t, utils.LastPrintedString, "hc-provisioner")
}

func TestDescribeResolvesProvisionerCellKey(t *testing.T) {
	startProvisionerCellsServer(t)
	utils.LastPrintedString = ""

	require.NoError(t, newTestCommand(t, describeCmd, "json", "provisioner-cell").ExecuteContext(t.Context()))

	require.Contains(t, utils.LastPrintedString, "hc-provisioner")
}

func TestUpdateKubeConfigFindsProvisionerCell(t *testing.T) {
	server := startProvisionerCellsServer(t)

	err := newTestCommand(t, updateKubeConfigCmd, "table", "provisioner-cell",
		"--kubeconfig", t.TempDir()+"/kubeconfig").ExecuteContext(t.Context())

	require.Error(t, err, "the fixture stops the command at the access request")
	require.NotContains(t, err.Error(), "no deployment cell found")
	require.Len(t, server.accessRequestBodies, 1)
	require.Contains(t, server.accessRequestBodies[0], `"deploymentCellId":"hc-provisioner"`)
}
