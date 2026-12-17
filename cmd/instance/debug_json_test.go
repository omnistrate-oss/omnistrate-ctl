package instance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDebugDataJSONIncludesServiceAndEnvironment(t *testing.T) {
	require := require.New(t)

	data := DebugData{
		InstanceID:    "inst-1",
		ServiceID:     "svc-1",
		EnvironmentID: "env-1",
	}

	jsonBytes, err := json.Marshal(data)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("inst-1", decoded["instanceId"])
	require.Equal("svc-1", decoded["serviceId"])
	require.Equal("env-1", decoded["environmentId"])
	require.NotContains(decoded, "token", "token should be excluded from JSON")
}

func TestDebugDataJSONOmitsEmptyServiceAndEnvironment(t *testing.T) {
	require := require.New(t)

	data := DebugData{
		InstanceID: "inst-1",
	}

	jsonBytes, err := json.Marshal(data)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.NotContains(decoded, "serviceId", "empty serviceId should be omitted")
	require.NotContains(decoded, "environmentId", "empty environmentId should be omitted")
}

func TestPlanDAGJSONIncludesWorkflowSteps(t *testing.T) {
	require := require.New(t)

	plan := &PlanDAG{
		Nodes: map[string]PlanDAGNode{
			"r-1": {ID: "r-1", Key: "db", Name: "Database", Type: "terraform"},
		},
		Edges:    []PlanDAGEdge{{From: "r-1", To: "r-2"}},
		Levels:   [][]string{{"r-1"}, {"r-2"}},
		HasCycle: false,
		WorkflowStepsByKey: map[string]*ResourceWorkflowSteps{
			"db": {
				Steps: []WorkflowStepInfo{
					{
						Name:      "Bootstrap",
						Status:    "success",
						StartTime: "2024-01-01T00:00:00Z",
						EndTime:   "2024-01-01T00:01:00Z",
						Events: []dataaccess.DebugEvent{
							{EventTime: "2024-01-01T00:00:00Z", EventType: "started", Message: "Starting bootstrap"},
							{EventTime: "2024-01-01T00:01:00Z", EventType: "completed", Message: "Bootstrap completed"},
						},
					},
					{
						Name:        "Network",
						DisplayName: "Network Setup",
						Status:      "in-progress",
						StartTime:   "2024-01-01T00:01:00Z",
					},
				},
			},
		},
	}

	jsonBytes, err := json.Marshal(plan)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	// Verify workflowStepsByKey is present
	require.Contains(decoded, "workflowStepsByKey")
	stepsByKey, ok := decoded["workflowStepsByKey"].(map[string]interface{})
	require.True(ok, "workflowStepsByKey should be a map")

	// Verify db resource steps
	require.Contains(stepsByKey, "db")
	dbSteps, ok := stepsByKey["db"].(map[string]interface{})
	require.True(ok)

	steps, ok := dbSteps["steps"].([]interface{})
	require.True(ok, "steps should be an array")
	require.Len(steps, 2)

	// Verify first step
	bootstrapStep, ok := steps[0].(map[string]interface{})
	require.True(ok)
	require.Equal("Bootstrap", bootstrapStep["name"])
	require.Equal("success", bootstrapStep["status"])
	require.Equal("2024-01-01T00:00:00Z", bootstrapStep["startTime"])
	require.Equal("2024-01-01T00:01:00Z", bootstrapStep["endTime"])

	events, ok := bootstrapStep["events"].([]interface{})
	require.True(ok)
	require.Len(events, 2)

	// Verify second step has displayName
	networkStep, ok := steps[1].(map[string]interface{})
	require.True(ok)
	require.Equal("Network", networkStep["name"])
	require.Equal("Network Setup", networkStep["displayName"])
	require.Equal("in-progress", networkStep["status"])
}

func TestPlanDAGJSONOmitsEmptyWorkflowSteps(t *testing.T) {
	require := require.New(t)

	plan := &PlanDAG{
		Nodes:    map[string]PlanDAGNode{},
		Edges:    []PlanDAGEdge{},
		Levels:   [][]string{},
		HasCycle: false,
	}

	jsonBytes, err := json.Marshal(plan)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.NotContains(decoded, "workflowStepsByKey", "empty workflowStepsByKey should be omitted")
}

func TestWorkflowStepInfoJSONDepTimelines(t *testing.T) {
	require := require.New(t)

	step := WorkflowStepInfo{
		Name:        "Bootstrap",
		DisplayName: "Waiting for dependencies",
		Status:      "success",
		StartTime:   "2024-01-01T00:00:00Z",
		EndTime:     "2024-01-01T00:02:00Z",
		DepTimelines: []depTimeline{
			{Name: "network", Status: "completed", FinishedAt: "2024-01-01T00:01:00Z"},
			{Name: "storage", Status: "running", FinishedAt: ""},
		},
	}

	jsonBytes, err := json.Marshal(step)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("Waiting for dependencies", decoded["displayName"])

	deps, ok := decoded["depTimelines"].([]interface{})
	require.True(ok)
	require.Len(deps, 2)

	dep0, ok := deps[0].(map[string]interface{})
	require.True(ok)
	require.Equal("network", dep0["name"])
	require.Equal("completed", dep0["status"])
	require.Equal("2024-01-01T00:01:00Z", dep0["finishedAt"])

	dep1, ok := deps[1].(map[string]interface{})
	require.True(ok)
	require.Equal("storage", dep1["name"])
	require.Equal("running", dep1["status"])
	require.NotContains(dep1, "finishedAt", "empty finishedAt should be omitted")
}

func TestDebugDataJSONRoundTrip(t *testing.T) {
	require := require.New(t)

	original := DebugData{
		InstanceID:    "inst-123",
		ServiceID:     "svc-456",
		EnvironmentID: "env-789",
		Token:         "secret-token",
		PlanDAG: &PlanDAG{
			Nodes: map[string]PlanDAGNode{
				"r-1": {ID: "r-1", Key: "db", Name: "Database", Type: "terraform"},
			},
			Edges:    []PlanDAGEdge{{From: "r-1", To: "r-2"}},
			Levels:   [][]string{{"r-1"}, {"r-2"}},
			HasCycle: false,
			ProgressByKey: map[string]ResourceProgress{
				"db": {Percent: 50, Status: "running", CompletedSteps: 2, TotalSteps: 4},
			},
			BreakpointByKey: map[string]string{
				"db": "hit",
			},
			WorkflowStepsByKey: map[string]*ResourceWorkflowSteps{
				"db": {
					Steps: []WorkflowStepInfo{
						{
							Name:   "Bootstrap",
							Status: "success",
							Events: []dataaccess.DebugEvent{
								{EventTime: "2024-01-01T00:00:00Z", EventType: "completed", Message: "Done"},
							},
						},
					},
				},
			},
		},
		ResourceDebugInfo: map[string]*ResourceDebugInfo{
			"db": {
				ResourceID:   "r-1",
				ResourceKey:  "db",
				ResourceType: "terraform",
				TerraformProgress: &TerraformProgressData{
					TerraformName:  "tf-db",
					Status:         "completed",
					TotalResources: 3,
					Resources: []TerraformResourceDetail{
						{Address: "aws_instance.main", Type: "aws_instance", Name: "main", State: "ready"},
					},
				},
				TerraformHistory: []TerraformHistoryEntry{
					{Operation: "apply", Status: "completed", OperationID: "op-1"},
				},
				TerraformFiles: map[string]string{"main.tf": "resource \"aws_instance\" {}"},
				TerraformLogs:  map[string]string{"log/op-1-apply.log": "Apply complete!"},
			},
		},
	}

	jsonBytes, err := json.MarshalIndent(original, "", "  ")
	require.NoError(err)

	var roundTripped DebugData
	err = json.Unmarshal(jsonBytes, &roundTripped)
	require.NoError(err)

	require.Equal(original.InstanceID, roundTripped.InstanceID)
	require.Equal(original.ServiceID, roundTripped.ServiceID)
	require.Equal(original.EnvironmentID, roundTripped.EnvironmentID)
	require.Empty(roundTripped.Token, "token should not be in JSON")

	require.NotNil(roundTripped.PlanDAG)
	require.Len(roundTripped.PlanDAG.Nodes, 1)
	require.Equal("db", roundTripped.PlanDAG.Nodes["r-1"].Key)
	require.Len(roundTripped.PlanDAG.Edges, 1)
	require.False(roundTripped.PlanDAG.HasCycle)

	require.Contains(roundTripped.PlanDAG.ProgressByKey, "db")
	require.Equal(50, roundTripped.PlanDAG.ProgressByKey["db"].Percent)
	require.Equal("running", roundTripped.PlanDAG.ProgressByKey["db"].Status)

	require.Contains(roundTripped.PlanDAG.BreakpointByKey, "db")
	require.Equal("hit", roundTripped.PlanDAG.BreakpointByKey["db"])

	require.Contains(roundTripped.PlanDAG.WorkflowStepsByKey, "db")
	require.Len(roundTripped.PlanDAG.WorkflowStepsByKey["db"].Steps, 1)
	require.Equal("Bootstrap", roundTripped.PlanDAG.WorkflowStepsByKey["db"].Steps[0].Name)
	require.Equal("success", roundTripped.PlanDAG.WorkflowStepsByKey["db"].Steps[0].Status)
	require.Len(roundTripped.PlanDAG.WorkflowStepsByKey["db"].Steps[0].Events, 1)

	// Verify ResourceDebugInfo round-trips
	require.Contains(roundTripped.ResourceDebugInfo, "db")
	dbInfo := roundTripped.ResourceDebugInfo["db"]
	require.Equal("r-1", dbInfo.ResourceID)
	require.Equal("db", dbInfo.ResourceKey)
	require.Equal("terraform", dbInfo.ResourceType)

	require.NotNil(dbInfo.TerraformProgress)
	require.Equal("tf-db", dbInfo.TerraformProgress.TerraformName)
	require.Equal("completed", dbInfo.TerraformProgress.Status)
	require.Equal(3, dbInfo.TerraformProgress.TotalResources)
	require.Len(dbInfo.TerraformProgress.Resources, 1)
	require.Equal("aws_instance.main", dbInfo.TerraformProgress.Resources[0].Address)

	require.Len(dbInfo.TerraformHistory, 1)
	require.Equal("apply", dbInfo.TerraformHistory[0].Operation)

	require.Contains(dbInfo.TerraformFiles, "main.tf")
	require.Contains(dbInfo.TerraformLogs, "log/op-1-apply.log")
}

func TestDebugCommandStructure(t *testing.T) {
	require := require.New(t)

	require.Equal("debug [instance-id]", debugCmd.Use)
	require.Contains(debugCmd.Long, "--output=json")

	flag := debugCmd.Flags().Lookup("output")
	require.NotNil(flag)
	require.Equal("interactive", flag.DefValue)

	require.Nil(debugCmd.PersistentFlags().Lookup("reason"))
	require.NotNil(debugCmd.PersistentPreRunE)
}

func TestInstanceDebugAccessReasonIsAutomatic(t *testing.T) {
	require.Equal(t,
		"Debug instance instance-test using omnistrate-ctl",
		instanceDebugAccessReason("instance-test"))
}

func TestInstanceDebugTokenUsesCapturedRequesterIdentity(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.SetContext(context.WithValue(context.Background(), instanceDebugTokenContextKey{}, "requester-token"))

	token, err := instanceDebugToken(cmd)

	require.NoError(t, err)
	require.Equal(t, "requester-token", token)
}

func TestInstanceDebugTokenRequiresInitializedSession(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())

	_, err := instanceDebugToken(cmd)

	require.EqualError(t, err, "debug session authentication was not initialized")
}

func TestInstanceDebugFetchContextHasDeadline(t *testing.T) {
	ctx, cancel := instanceDebugFetchContext(context.Background(), time.Minute)
	defer cancel()

	deadline, ok := ctx.Deadline()

	require.True(t, ok)
	require.WithinDuration(t, time.Now().Add(time.Minute), deadline, time.Second)
}

func composeOnlyDebugFixture() (*PlanDAG, *openapiclientfleet.ResourceInstance) {
	planDAG := &PlanDAG{
		Nodes: map[string]PlanDAGNode{
			"r-compose": {ID: "r-compose", Key: "compose", Name: "Compose", Type: "DockerCompose"},
		},
	}
	return planDAG, &openapiclientfleet.ResourceInstance{ProductTierId: "tier-1", TierVersion: "v1"}
}

func TestCollectResourceDebugInfoErrors(t *testing.T) {
	apiErr := errors.New("internal server error")
	composeInput := []OperatorInputParam{{Key: "image", ResolvedValue: "redis:7"}}
	composeOutput := []OperatorOutputParam{{Key: "endpoint", ResolvedValue: "compose.example.com"}}

	tests := []struct {
		name               string
		debugErr           error
		cancelDuringOutput bool
		inputErr           error
		wantErrs           []error
		wantPlanErrors     []string
		wantComposeInput   []OperatorInputParam
	}{
		{
			name:             "optional enrichment failure stays non-fatal",
			inputErr:         errors.New("input params unavailable"),
			wantComposeInput: nil,
		},
		{
			name:             "api error returns partial data",
			debugErr:         apiErr,
			wantErrs:         []error{apiErr},
			wantPlanErrors:   []string{"failed to debug resource instance instance: internal server error"},
			wantComposeInput: composeInput,
		},
		{
			name:               "api error and later cancellation are both reported",
			debugErr:           apiErr,
			cancelDuringOutput: true,
			wantErrs:           []error{apiErr, context.Canceled},
			wantPlanErrors: []string{
				"failed to debug resource instance instance: internal server error",
				"resource debug collection interrupted: context canceled",
			},
			wantComposeInput: composeInput,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			planDAG, instanceData := composeOnlyDebugFixture()

			result, err := collectResourceDebugInfoWithFetchers(ctx, "token", "service", "environment", "instance", planDAG, instanceData, resourceDebugFetchers{
				debugResourceInstance: func(context.Context, string, string, string, string) (*openapiclientfleet.DebugResourceInstanceResult, error) {
					return nil, tt.debugErr
				},
				inputParams: func(context.Context, string, string, string, string, string, map[string]interface{}) ([]OperatorInputParam, error) {
					return composeInput, tt.inputErr
				},
				outputParams: func(context.Context, string, string, string, string, string, map[string]interface{}) ([]OperatorOutputParam, error) {
					if tt.cancelDuringOutput {
						cancel()
					}
					return composeOutput, nil
				},
			})

			if len(tt.wantErrs) == 0 {
				require.NoError(t, err)
			}
			for _, wantErr := range tt.wantErrs {
				require.ErrorIs(t, err, wantErr)
			}
			require.Equal(t, tt.wantPlanErrors, planDAG.Errors)
			require.Contains(t, result, "compose")
			require.Equal(t, tt.wantComposeInput, result["compose"].Compose.InputParams)
			require.Equal(t, composeOutput, result["compose"].Compose.OutputParams)
		})
	}
}

func TestCollectResourceDebugInfoDoesNotDuplicateTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	planDAG, instanceData := composeOnlyDebugFixture()

	_, err := collectResourceDebugInfoWithFetchers(ctx, "token", "service", "environment", "instance", planDAG, instanceData, resourceDebugFetchers{
		debugResourceInstance: func(ctx context.Context, _, _, _, _ string) (*openapiclientfleet.DebugResourceInstanceResult, error) {
			return nil, ctx.Err()
		},
		inputParams: func(context.Context, string, string, string, string, string, map[string]interface{}) ([]OperatorInputParam, error) {
			return nil, context.Canceled
		},
		outputParams: func(context.Context, string, string, string, string, string, map[string]interface{}) ([]OperatorOutputParam, error) {
			return nil, context.Canceled
		},
	})

	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []string{"failed to debug resource instance instance: context canceled"}, planDAG.Errors)
}

func TestWriteDebugJSONEmitsPartialPayloadAndReturnsError(t *testing.T) {
	collectErr := errors.New("failed to collect resource debug info")
	data := DebugData{
		InstanceID: "instance",
		PlanDAG:    &PlanDAG{Errors: []string{collectErr.Error()}},
	}
	var out bytes.Buffer

	err := writeDebugJSON(&out, data, collectErr)

	require.ErrorIs(t, err, collectErr)
	var decoded DebugData
	require.NoError(t, json.Unmarshal(out.Bytes(), &decoded))
	require.Equal(t, "instance", decoded.InstanceID)
	require.Equal(t, []string{collectErr.Error()}, decoded.PlanDAG.Errors)
}

func TestDeploymentCellIDsForDebug(t *testing.T) {
	dataplane := "hc-dataplane"
	controlPlane := "hc-control-plane"

	require.Equal(t, []string{"hc-dataplane", "hc-control-plane"}, deploymentCellIDsForDebug(
		&openapiclientfleet.ResourceInstance{
			DeploymentCellID:             &dataplane,
			ControlPlaneDeploymentCellID: &controlPlane,
		}))
	require.Equal(t, []string{"hc-dataplane"}, deploymentCellIDsForDebug(
		&openapiclientfleet.ResourceInstance{
			DeploymentCellID:             &dataplane,
			ControlPlaneDeploymentCellID: &dataplane,
		}))
	require.Empty(t, deploymentCellIDsForDebug(nil))
}

func TestResourceDebugInfoHelmJSON(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "r-helm-1",
		ResourceKey:  "web-server",
		ResourceType: "helm",
		Helm: &HelmData{
			ChartRepoName: "bitnami",
			ChartRepoURL:  "https://charts.bitnami.com/bitnami",
			ChartVersion:  "1.0.0",
			ChartValues:   map[string]interface{}{"replicaCount": float64(3)},
			InstallLog:    "Install complete",
			Namespace:     "default",
			ReleaseName:   "web-server",
		},
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("r-helm-1", decoded["resourceId"])
	require.Equal("web-server", decoded["resourceKey"])
	require.Equal("helm", decoded["resourceType"])

	helm, ok := decoded["helm"].(map[string]interface{})
	require.True(ok, "helm should be a map")
	require.Equal("bitnami", helm["chartRepoName"])
	require.Equal("https://charts.bitnami.com/bitnami", helm["chartRepoURL"])
	require.Equal("1.0.0", helm["chartVersion"])
	require.Equal("Install complete", helm["installLog"])
	require.Equal("default", helm["namespace"])
	require.Equal("web-server", helm["releaseName"])

	// Verify terraform fields are omitted
	require.NotContains(decoded, "terraformProgress")
	require.NotContains(decoded, "terraformHistory")
	require.NotContains(decoded, "terraformFiles")
	require.NotContains(decoded, "terraformLogs")
}

func TestResourceDebugInfoTerraformJSON(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "tf-r-1",
		ResourceKey:  "database",
		ResourceType: "terraform",
		TerraformProgress: &TerraformProgressData{
			TerraformName:   "tf-database",
			InstanceID:      "inst-1",
			ResourceID:      "tf-r-1",
			Status:          "in-progress",
			TotalResources:  5,
			FailedResources: 1,
			Resources: []TerraformResourceDetail{
				{Address: "aws_rds_instance.main", Type: "aws_rds_instance", Name: "main", State: "ready"},
				{Address: "aws_security_group.db", Type: "aws_security_group", Name: "db", State: "in-progress"},
			},
		},
		TerraformHistory: []TerraformHistoryEntry{
			{Operation: "plan", Status: "completed", OperationID: "op-1", StartedAt: "2024-01-01T00:00:00Z"},
			{Operation: "apply", Status: "failed", OperationID: "op-2", Error: "timeout"},
		},
		TerraformFiles: map[string]string{
			"main.tf":      "resource \"aws_rds_instance\" \"main\" {}",
			"variables.tf": "variable \"instance_class\" {}",
		},
		TerraformLogs: map[string]string{
			"log/op-2-apply.log": "Error: timeout waiting for resource",
		},
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded ResourceDebugInfo
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("tf-r-1", decoded.ResourceID)
	require.Equal("database", decoded.ResourceKey)
	require.Equal("terraform", decoded.ResourceType)
	require.Nil(decoded.Helm, "helm should be nil for terraform resource")

	require.NotNil(decoded.TerraformProgress)
	require.Equal("in-progress", decoded.TerraformProgress.Status)
	require.Equal(5, decoded.TerraformProgress.TotalResources)
	require.Equal(1, decoded.TerraformProgress.FailedResources)
	require.Len(decoded.TerraformProgress.Resources, 2)

	require.Len(decoded.TerraformHistory, 2)
	require.Equal("apply", decoded.TerraformHistory[1].Operation)
	require.Equal("timeout", decoded.TerraformHistory[1].Error)

	require.Len(decoded.TerraformFiles, 2)
	require.Contains(decoded.TerraformFiles, "main.tf")

	require.Len(decoded.TerraformLogs, 1)
	require.Contains(decoded.TerraformLogs, "log/op-2-apply.log")
}

func TestResourceDebugInfoOperatorJSON(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "r-op-1",
		ResourceKey:  "cnpg-db",
		ResourceType: "OperatorCRD",
		Operator: &OperatorData{
			InputParams: []OperatorInputParam{
				{Key: "replicas", DisplayName: "Replicas", Description: "Number of replicas", Type: "int", Required: true, Modifiable: true, DefaultValue: "3", ResolvedValue: "5"},
				{Key: "storage", DisplayName: "Storage Size", Description: "Storage in GB", Type: "string", Required: true},
			},
			OutputParams: []OperatorOutputParam{
				{Key: "endpoint", DisplayName: "Endpoint", Description: "Connection endpoint", Type: "string", ValueRef: "$var.endpoint", ResolvedValue: "db.example.com:5432"},
			},
			CRDOutputParams: []OperatorCRDOutputParam{
				{Key: "status", Value: ".status.conditions", ResolvedValue: "Ready"},
			},
		},
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("r-op-1", decoded["resourceId"])
	require.Equal("cnpg-db", decoded["resourceKey"])
	require.Equal("OperatorCRD", decoded["resourceType"])

	op, ok := decoded["operator"].(map[string]interface{})
	require.True(ok, "operator should be a map")

	inputParams, ok := op["inputParams"].([]interface{})
	require.True(ok, "inputParams should be an array")
	require.Len(inputParams, 2)

	param0, ok := inputParams[0].(map[string]interface{})
	require.True(ok)
	require.Equal("replicas", param0["key"])
	require.Equal("Replicas", param0["displayName"])
	require.Equal("int", param0["type"])
	require.Equal(true, param0["required"])
	require.Equal(true, param0["modifiable"])
	require.Equal("3", param0["defaultValue"])
	require.Equal("5", param0["resolvedValue"])

	outputParams, ok := op["outputParams"].([]interface{})
	require.True(ok, "outputParams should be an array")
	require.Len(outputParams, 1)
	out0, ok := outputParams[0].(map[string]interface{})
	require.True(ok)
	require.Equal("endpoint", out0["key"])
	require.Equal("$var.endpoint", out0["valueRef"])
	require.Equal("db.example.com:5432", out0["resolvedValue"])
	crdOutputParams, ok := op["crdOutputParams"].([]interface{})
	require.True(ok, "crdOutputParams should be an array")
	require.Len(crdOutputParams, 1)
	crd0, ok := crdOutputParams[0].(map[string]interface{})
	require.True(ok)
	require.Equal("status", crd0["key"])
	require.Equal(".status.conditions", crd0["value"])
	require.Equal("Ready", crd0["resolvedValue"])

	// Verify helm and terraform fields are omitted
	require.NotContains(decoded, "helm")
	require.NotContains(decoded, "terraformProgress")
	require.NotContains(decoded, "terraformHistory")
	require.NotContains(decoded, "terraformFiles")
	require.NotContains(decoded, "terraformLogs")
}

func TestResourceDebugInfoOmitsEmptyFields(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "cache",
		ResourceType: "other",
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("r-1", decoded["resourceId"])
	require.NotContains(decoded, "helm")
	require.NotContains(decoded, "operator")
	require.NotContains(decoded, "terraformProgress")
	require.NotContains(decoded, "terraformHistory")
	require.NotContains(decoded, "terraformFiles")
	require.NotContains(decoded, "terraformLogs")
}

func TestDebugDataJSONOmitsEmptyResourceDebugInfo(t *testing.T) {
	require := require.New(t)

	data := DebugData{
		InstanceID: "inst-1",
	}

	jsonBytes, err := json.Marshal(data)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.NotContains(decoded, "resourceDebugInfo", "empty resourceDebugInfo should be omitted")
}

func TestExtractTerraformProgressFromIndex(t *testing.T) {
	require := require.New(t)

	// Create a mock configmap index with state and progress configmaps
	index := &terraformConfigMapIndex{
		instanceID:     "inst-1",
		instanceSuffix: "inst-1",
		stateByResource: map[string]*corev1.ConfigMap{
			"tf-r-abc123": {
				Data: map[string]string{
					"history": `[{"operation":"apply","status":"completed","operationId":"op-1","startedAt":"2024-01-01T00:00:00Z","completedAt":"2024-01-01T00:05:00Z"}]`,
				},
			},
		},
		progress: []*corev1.ConfigMap{
			{
				Data: map[string]string{
					"progress": `{"terraformName":"tf-db","instanceID":"inst-1","resourceID":"r-abc123","status":"completed","startedAt":"2024-01-01T00:00:00Z","totalResources":2,"resources":[{"address":"aws_instance.main","state":"ready"}]}`,
				},
			},
		},
		planPreviewByResource: make(map[string][]planPreviewEntry),
	}

	progress, history := extractTerraformProgressFromIndex(index, "inst-1", "r-abc123")

	require.NotNil(progress)
	require.Equal("completed", progress.Status)
	require.Equal(2, progress.TotalResources)
	require.Len(progress.Resources, 1)
	require.Equal("aws_instance.main", progress.Resources[0].Address)

	require.Len(history, 1)
	require.Equal("apply", history[0].Operation)
	require.Equal("completed", history[0].Status)
}

func TestExtractTerraformProgressFromIndexNilIndex(t *testing.T) {
	progress, history := extractTerraformProgressFromIndex(nil, "inst-1", "r-1")
	require.Nil(t, progress)
	require.Nil(t, history)
}

func TestExtractTerraformProgressFromIndexNoMatch(t *testing.T) {
	index := &terraformConfigMapIndex{
		instanceID:            "inst-1",
		instanceSuffix:        "inst-1",
		stateByResource:       map[string]*corev1.ConfigMap{},
		progress:              []*corev1.ConfigMap{},
		planPreviewByResource: make(map[string][]planPreviewEntry),
	}

	progress, history := extractTerraformProgressFromIndex(index, "inst-1", "r-nonexistent")
	require.Nil(t, progress)
	require.Nil(t, history)
}

func TestExtractTerraformStateDataProgressOnly(t *testing.T) {
	require := require.New(t)

	// Resource has progress data but no history, no plan previews.
	// Should still return a result with progress (best-effort).
	index := &terraformConfigMapIndex{
		instanceID:      "inst-1",
		instanceSuffix:  "inst-1",
		stateByResource: map[string]*corev1.ConfigMap{},
		progress: []*corev1.ConfigMap{
			{
				Data: map[string]string{
					"progress": `{"terraformName":"tf-test","instanceID":"inst-1","resourceID":"r-abc123","status":"running","startedAt":"2026-01-01T00:00:00Z","totalResources":5,"inProgressResources":2}`,
				},
			},
		},
		planPreviewByResource: make(map[string][]planPreviewEntry),
	}

	stateData := extractTerraformStateData(index, "inst-1", "r-abc123")
	require.NotNil(stateData, "should return data when only progress exists")
	require.NotNil(stateData.Progress)
	require.Equal("tf-test", stateData.Progress.TerraformName)
	require.Equal("running", stateData.Progress.Status)
	require.Equal(5, stateData.Progress.TotalResources)
	require.Empty(stateData.History)
	require.Empty(stateData.PlanPreviews)
}

func TestExtractTerraformStateDataIncludesWorkspaceState(t *testing.T) {
	require := require.New(t)

	index := &terraformConfigMapIndex{
		instanceID:     "inst-1",
		instanceSuffix: "inst-1",
		stateByResource: map[string]*corev1.ConfigMap{
			"tf-r-abc123": {
				Data: map[string]string{
					"state": `{"operation":"output","status":"completed","startedAt":"2026-06-08T15:44:32Z","completedAt":"2026-06-08T15:44:33Z","operationId":"op-1","resourceVersion":"48.0","podName":"tf-executor-tf-test","terraformName":"tf-test","tfFilesPath":"/tmp/tf-r-abc123-inst-1-render/2.0-deadbeef"}`,
				},
			},
		},
		progress:              []*corev1.ConfigMap{},
		planPreviewByResource: make(map[string][]planPreviewEntry),
	}

	stateData := extractTerraformStateData(index, "inst-1", "r-abc123")
	require.NotNil(stateData)
	require.Equal("tf-executor-tf-test", stateData.PodName)
	require.Equal("/tmp/tf-r-abc123-inst-1-render/2.0-deadbeef", stateData.TerraformFilesPath)
	require.Equal("output", stateData.ExecutionState.Operation)
	require.Equal("completed", stateData.ExecutionState.Status)
	require.Equal("48.0", stateData.ExecutionState.ResourceVersion)
	require.Equal("tf-executor-tf-test", stateData.ExecutionState.PodName)
	require.Equal("/tmp/tf-r-abc123-inst-1-render/2.0-deadbeef", stateData.ExecutionState.TerraformFilesPath)
}

func TestExtractTerraformStateDataWithDedicatedPlanPreviewCMs(t *testing.T) {
	require := require.New(t)

	index := &terraformConfigMapIndex{
		instanceID:     "inst-1",
		instanceSuffix: "inst-1",
		stateByResource: map[string]*corev1.ConfigMap{
			"tf-r-abc123": {
				Data: map[string]string{
					"history": `[{"operation":"apply","status":"completed","operationId":"op-1"}]`,
				},
			},
		},
		progress: []*corev1.ConfigMap{},
		planPreviewByResource: map[string][]planPreviewEntry{
			"tf-r-abc123": {
				{
					cm: &corev1.ConfigMap{
						Data: map[string]string{
							"plan-preview": `{"format_version":"1.2","planned_values":{}}`,
						},
					},
					opSuffix: "op-1-hash123",
				},
				{
					cm: &corev1.ConfigMap{
						Data: map[string]string{
							"plan-preview-error": "Error: timeout waiting",
						},
					},
					opSuffix: "op-2-hash456",
				},
			},
		},
	}

	stateData := extractTerraformStateData(index, "inst-1", "r-abc123")
	require.NotNil(stateData)
	require.Len(stateData.History, 1)
	require.Len(stateData.PlanPreviews, 1)
	require.Equal(`{"format_version":"1.2","planned_values":{}}`, stateData.PlanPreviews["op-1-hash123"])
	require.Len(stateData.PreviewErrors, 1)
	require.Equal("Error: timeout waiting", stateData.PreviewErrors["op-2-hash456"])
}

func TestExtractTerraformStateDataPlanPreviewCMsOnlyNoStateCM(t *testing.T) {
	require := require.New(t)

	// No state configmap, but dedicated plan preview CMs exist
	index := &terraformConfigMapIndex{
		instanceID:      "inst-1",
		instanceSuffix:  "inst-1",
		stateByResource: map[string]*corev1.ConfigMap{},
		progress:        []*corev1.ConfigMap{},
		planPreviewByResource: map[string][]planPreviewEntry{
			"tf-r-abc123": {
				{
					cm: &corev1.ConfigMap{
						Data: map[string]string{
							"plan-preview": `{"planned_values":{"outputs":{}}}`,
						},
					},
					opSuffix: "myop-hash789",
				},
			},
		},
	}

	stateData := extractTerraformStateData(index, "inst-1", "r-abc123")
	require.NotNil(stateData, "should return state data when plan preview CMs exist even without state CM")
	require.Empty(stateData.History)
	require.Len(stateData.PlanPreviews, 1)
	require.Equal(`{"planned_values":{"outputs":{}}}`, stateData.PlanPreviews["myop-hash789"])
}

func TestExtractTerraformStateDataDedicatedCMOnly(t *testing.T) {
	require := require.New(t)

	// When dedicated tf-plan-* CMs exist, state CM plan preview keys are ignored.
	index := &terraformConfigMapIndex{
		instanceID:     "inst-1",
		instanceSuffix: "inst-1",
		stateByResource: map[string]*corev1.ConfigMap{
			"tf-r-abc123": {
				Data: map[string]string{
					"history":             `[{"operation":"apply","status":"completed","operationId":"op-1"}]`,
					"shared-plan-preview": `{"from":"state-cm"}`,
				},
			},
		},
		progress: []*corev1.ConfigMap{},
		planPreviewByResource: map[string][]planPreviewEntry{
			"tf-r-abc123": {
				{
					cm: &corev1.ConfigMap{
						Data: map[string]string{
							"plan-preview": `{"from":"dedicated-cm"}`,
						},
					},
					opSuffix: "shared",
				},
				{
					cm: &corev1.ConfigMap{
						Data: map[string]string{
							"plan-preview": `{"from":"dedicated-cm-2"}`,
						},
					},
					opSuffix: "unique-op",
				},
			},
		},
	}

	stateData := extractTerraformStateData(index, "inst-1", "r-abc123")
	require.NotNil(stateData)

	// Only dedicated CM previews — state CM is not consulted when dedicated CMs have data
	require.Len(stateData.PlanPreviews, 2)
	require.Equal(`{"from":"dedicated-cm"}`, stateData.PlanPreviews["shared"])
	require.Equal(`{"from":"dedicated-cm-2"}`, stateData.PlanPreviews["unique-op"])
}

func TestExtractTerraformStateDataStateCMFallback(t *testing.T) {
	require := require.New(t)

	// No dedicated CMs exist → fall back to state CM for plan previews.
	index := &terraformConfigMapIndex{
		instanceID:     "inst-1",
		instanceSuffix: "inst-1",
		stateByResource: map[string]*corev1.ConfigMap{
			"tf-r-abc123": {
				Data: map[string]string{
					"history":                 `[{"operation":"apply","status":"completed","operationId":"op-1"}]`,
					"state-only-plan-preview": `{"from":"state-cm-only"}`,
				},
			},
		},
		progress:              []*corev1.ConfigMap{},
		planPreviewByResource: map[string][]planPreviewEntry{},
	}

	stateData := extractTerraformStateData(index, "inst-1", "r-abc123")
	require.NotNil(stateData)

	// History is available from state CM
	require.Len(stateData.History, 1)
	// Plan preview falls back to state CM when no dedicated CMs found
	require.Len(stateData.PlanPreviews, 1)
	require.Equal(`{"from":"state-cm-only"}`, stateData.PlanPreviews["state-only"])
}

// TestExtractTerraformStateDataMultiResourceDedicatedCMs verifies that two separate
// resources each get their own plan preview from their respective dedicated tf-plan-* CMs.
// This mirrors the real-world scenario:
//
//	tf-plan-tf-r-wenitbo0ia-instance-y24o87zd1-7629a67a7ad45ef55fc4
//	tf-plan-tf-r-zpo5rklwsc-instance-y24o87zd1-a4b6ca139fecb81e1804
func TestExtractTerraformStateDataMultiResourceDedicatedCMs(t *testing.T) {
	require := require.New(t)

	// Build the index from ConfigMaps matching the user's exact CM names.
	// No state CMs, no progress CMs — only dedicated plan CMs.
	configMaps := []corev1.ConfigMap{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "tf-plan-tf-r-wenitbo0ia-instance-y24o87zd1-7629a67a7ad45ef55fc4"},
			Data: map[string]string{
				"plan-preview": `{"planned_values":{"root_module":{"resources":[{"address":"aws_instance.example"}]}}}`,
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: "tf-plan-tf-r-zpo5rklwsc-instance-y24o87zd1-a4b6ca139fecb81e1804"},
			Data: map[string]string{
				"plan-preview": `{"planned_values":{"root_module":{"resources":[{"address":"aws_rds.db"}]}}}`,
			},
		},
	}

	index := newTerraformConfigMapIndex("instance-y24o87zd1", configMaps)
	require.Len(index.planPreviewByResource, 2, "should index plan CMs for two different resources")

	// Resource 1: r-wenitbo0ia
	stateData1 := extractTerraformStateData(index, "instance-y24o87zd1", "r-wenitbo0ia")
	require.NotNil(stateData1, "resource r-wenitbo0ia should have plan preview data")
	require.Len(stateData1.PlanPreviews, 1)
	require.Contains(stateData1.PlanPreviews["7629a67a7ad45ef55fc4"], "aws_instance.example")

	// Resource 2: r-zpo5rklwsc
	stateData2 := extractTerraformStateData(index, "instance-y24o87zd1", "r-zpo5rklwsc")
	require.NotNil(stateData2, "resource r-zpo5rklwsc should have plan preview data")
	require.Len(stateData2.PlanPreviews, 1)
	require.Contains(stateData2.PlanPreviews["a4b6ca139fecb81e1804"], "aws_rds.db")

	// Neither resource should bleed into the other
	require.NotContains(stateData1.PlanPreviews["7629a67a7ad45ef55fc4"], "aws_rds.db")
	require.NotContains(stateData2.PlanPreviews["a4b6ca139fecb81e1804"], "aws_instance.example")
}

func TestResourceDebugInfoPlanPreviewJSON(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "tf-r-1",
		ResourceKey:  "database",
		ResourceType: "terraform",
		TerraformPlanPreview: map[string]string{
			"op-1": `{"format_version":"1.2","planned_values":{"outputs":{"db_endpoints":{"sensitive":false}}}}`,
		},
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("tf-r-1", decoded["resourceId"])
	require.Contains(decoded, "terraformPlanPreview")
	require.NotContains(decoded, "terraformPlanPreviewError")
}

func TestResourceDebugInfoPlanPreviewDiffJSON(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "tf-r-1",
		ResourceKey:  "database",
		ResourceType: "terraform",
		TerraformPlanPreview: map[string]string{
			"op-1": `{"format_version":"1.2","planned_values":{}}`,
		},
		TerraformPlanPreviewDiff: map[string]string{
			"op-1": "# aws_db_instance.main will be created",
		},
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Contains(decoded, "terraformPlanPreview")
	require.Contains(decoded, "terraformPlanPreviewDiff")
}

func TestResourceDebugInfoPlanPreviewErrorJSON(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "tf-r-1",
		ResourceKey:  "database",
		ResourceType: "terraform",
		TerraformPlanPreviewError: map[string]string{
			"op-1": "Error: Failed to refresh state",
		},
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("tf-r-1", decoded["resourceId"])
	require.NotContains(decoded, "terraformPlanPreview")
	require.Contains(decoded, "terraformPlanPreviewError")

	previewErr, ok := decoded["terraformPlanPreviewError"].(map[string]interface{})
	require.True(ok)
	require.Equal("Error: Failed to refresh state", previewErr["op-1"])
}

func TestResourceDebugInfoOmitsEmptyPlanPreview(t *testing.T) {
	require := require.New(t)

	info := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "cache",
		ResourceType: "other",
	}

	jsonBytes, err := json.Marshal(info)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.NotContains(decoded, "terraformPlanPreview")
	require.NotContains(decoded, "terraformPlanPreviewDiff")
	require.NotContains(decoded, "terraformPlanPreviewError")
}

func TestResourceDebugInfoHasDataWithOperator(t *testing.T) {
	require := require.New(t)

	// Operator data makes hasData() return true
	info := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "cnpg",
		ResourceType: "OperatorCRD",
		Operator: &OperatorData{
			InputParams: []OperatorInputParam{
				{Key: "replicas", Type: "int"},
			},
		},
	}
	require.True(info.hasData())

	// Operator with only output params also returns true
	info2 := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "cnpg",
		ResourceType: "OperatorCRD",
		Operator: &OperatorData{
			OutputParams: []OperatorOutputParam{
				{Key: "status", Description: "CRD status", Type: "string"},
			},
		},
	}
	require.True(info2.hasData())

	// Empty operator (no params) but non-nil still returns true
	info3 := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "cnpg",
		ResourceType: "OperatorCRD",
		Operator:     &OperatorData{},
	}
	require.True(info3.hasData())
}

func TestCollectComposeDebugInfoPopulatesComposeField(t *testing.T) {
	require := require.New(t)

	planDAG := &PlanDAG{
		Nodes: map[string]PlanDAGNode{
			"r-compose": {ID: "r-compose", Key: "compose", Name: "Compose", Type: "DockerCompose"},
			"r-api":     {ID: "r-api", Key: "api", Name: "API", Type: "Generic"},
		},
	}
	instanceData := &openapiclientfleet.ResourceInstance{
		ProductTierId: "tier-1",
		TierVersion:   "v1",
	}
	result := map[string]*ResourceDebugInfo{
		"compose": {ResourceID: "r-compose", ResourceKey: "compose", ResourceType: "DockerCompose"},
		"api":     {ResourceID: "r-api", ResourceKey: "api", ResourceType: "Generic"},
	}
	inputParams := map[string]interface{}{"image": "redis:7"}
	resultParams := map[string]interface{}{"endpoint": "compose.example.com"}

	collectComposeDebugInfoWithFetchers(
		context.Background(),
		"token",
		"service-1",
		planDAG,
		instanceData,
		inputParams,
		resultParams,
		result,
		func(ctx context.Context, token, serviceID, resourceID, productTierID, tierVersion string, params map[string]interface{}) ([]OperatorInputParam, error) {
			require.Equal("token", token)
			require.Equal("service-1", serviceID)
			require.Equal("r-compose", resourceID)
			require.Equal("tier-1", productTierID)
			require.Equal("v1", tierVersion)
			require.Equal(inputParams, params)
			return []OperatorInputParam{{Key: "image", ResolvedValue: "redis:7"}}, nil
		},
		func(ctx context.Context, token, serviceID, resourceID, productTierID, tierVersion string, params map[string]interface{}) ([]OperatorOutputParam, error) {
			require.Equal("token", token)
			require.Equal("service-1", serviceID)
			require.Equal("r-compose", resourceID)
			require.Equal("tier-1", productTierID)
			require.Equal("v1", tierVersion)
			require.Equal(resultParams, params)
			return []OperatorOutputParam{{Key: "endpoint", ResolvedValue: "compose.example.com"}}, nil
		},
	)

	require.NotNil(result["compose"].Compose)
	require.Len(result["compose"].Compose.InputParams, 1)
	require.Equal("image", result["compose"].Compose.InputParams[0].Key)
	require.Len(result["compose"].Compose.OutputParams, 1)
	require.Equal("endpoint", result["compose"].Compose.OutputParams[0].Key)
	require.Nil(result["api"].Compose)
}

func TestResourceDebugInfoHasDataWithPlanPreview(t *testing.T) {
	require := require.New(t)

	// Plan preview makes hasData() return true
	info := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "db",
		ResourceType: "terraform",
		TerraformPlanPreview: map[string]string{
			"op-1": `{"planned_values":{}}`,
		},
	}
	require.True(info.hasData())

	// Plan preview error also makes hasData() return true
	info2 := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "db",
		ResourceType: "terraform",
		TerraformPlanPreviewError: map[string]string{
			"op-1": "Error: timeout",
		},
	}
	require.True(info2.hasData())

	infoDiff := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "db",
		ResourceType: "terraform",
		TerraformPlanPreviewDiff: map[string]string{
			"op-1": "# aws_instance.web will be created",
		},
	}
	require.True(infoDiff.hasData())

	// Empty info still returns false
	info3 := ResourceDebugInfo{
		ResourceID:   "r-1",
		ResourceKey:  "db",
		ResourceType: "terraform",
	}
	require.False(info3.hasData())
}

func TestFindAllPlanPreviewsBasic(t *testing.T) {
	require := require.New(t)

	files := map[string]string{
		"op-1-plan-preview":       `{"format_version":"1.0","planned_values":{}}`,
		"op-2-plan-preview":       `{"format_version":"1.2","planned_values":{"outputs":{}}}`,
		"op-1-output.log":         `{"db_endpoints":{"value":"endpoint:3306"}}`,
		"history":                 `[{"operation":"diff","operationId":"op-1"},{"operation":"apply","operationId":"op-1"}]`,
		"op-3-plan-preview-error": "Error: Failed to refresh state",
	}

	previews, previewErrors := findAllPlanPreviews(files)
	require.Len(previews, 2)
	require.Equal(`{"format_version":"1.0","planned_values":{}}`, previews["op-1"])
	require.Equal(`{"format_version":"1.2","planned_values":{"outputs":{}}}`, previews["op-2"])
	require.Len(previewErrors, 1)
	require.Equal("Error: Failed to refresh state", previewErrors["op-3"])
}

func TestFindAllPlanPreviewsErrorOnly(t *testing.T) {
	require := require.New(t)

	files := map[string]string{
		"op-1-plan-preview":       `{"format_version":"1.0"}`,
		"op-2-plan-preview-error": "Error: Failed to refresh state",
	}

	previews, previewErrors := findAllPlanPreviews(files)
	require.Len(previews, 1)
	require.Equal(`{"format_version":"1.0"}`, previews["op-1"])
	require.Len(previewErrors, 1)
	require.Equal("Error: Failed to refresh state", previewErrors["op-2"])
}

func TestFindAllPlanPreviewsFallbackNoHistory(t *testing.T) {
	require := require.New(t)

	files := map[string]string{
		"abc123-plan-preview": `{"planned_values":{}}`,
	}

	previews, previewErrors := findAllPlanPreviews(files)
	require.Len(previews, 1)
	require.Equal(`{"planned_values":{}}`, previews["abc123"])
	require.Empty(previewErrors)
}

func TestFindAllPlanPreviewsFallbackErrorOnly(t *testing.T) {
	require := require.New(t)

	files := map[string]string{
		"abc123-plan-preview-error": "Error: something failed",
	}

	previews, previewErrors := findAllPlanPreviews(files)
	require.Empty(previews)
	require.Len(previewErrors, 1)
	require.Equal("Error: something failed", previewErrors["abc123"])
}

func TestFindAllPlanPreviewsEmpty(t *testing.T) {
	require := require.New(t)

	// No plan preview data at all
	files := map[string]string{
		"op-1-output.log": `{"db_endpoints":{}}`,
	}

	previews, previewErrors := findAllPlanPreviews(files)
	require.Empty(previews)
	require.Empty(previewErrors)
}

func TestFindAllPlanPreviewsNilFiles(t *testing.T) {
	previews, previewErrors := findAllPlanPreviews(nil)
	require.Empty(t, previews)
	require.Empty(t, previewErrors)
}

func TestFindAllPlanPreviewsSkipsEmptyValues(t *testing.T) {
	require := require.New(t)

	files := map[string]string{
		"op-1-plan-preview":       "",
		"op-2-plan-preview-error": "",
		"op-3-plan-preview":       `{"value":"real"}`,
	}

	previews, previewErrors := findAllPlanPreviews(files)
	require.Len(previews, 1)
	require.Equal(`{"value":"real"}`, previews["op-3"])
	require.Empty(previewErrors)
}

func TestDebugDataJSONRoundTripWithPlanPreview(t *testing.T) {
	require := require.New(t)

	original := DebugData{
		InstanceID:    "inst-123",
		ServiceID:     "svc-456",
		EnvironmentID: "env-789",
		ResourceDebugInfo: map[string]*ResourceDebugInfo{
			"db": {
				ResourceID:   "r-1",
				ResourceKey:  "db",
				ResourceType: "terraform",
				TerraformPlanPreview: map[string]string{
					"op-1": `{"format_version":"1.2","planned_values":{"outputs":{"db_endpoints":{"sensitive":false}}}}`,
				},
			},
			"cache": {
				ResourceID:   "r-2",
				ResourceKey:  "cache",
				ResourceType: "terraform",
				TerraformPlanPreviewError: map[string]string{
					"op-2": "Error: Failed to refresh state for resource",
				},
			},
		},
	}

	jsonBytes, err := json.MarshalIndent(original, "", "  ")
	require.NoError(err)

	var roundTripped DebugData
	err = json.Unmarshal(jsonBytes, &roundTripped)
	require.NoError(err)

	require.Contains(roundTripped.ResourceDebugInfo, "db")
	dbInfo := roundTripped.ResourceDebugInfo["db"]
	require.Len(dbInfo.TerraformPlanPreview, 1)
	require.Equal(`{"format_version":"1.2","planned_values":{"outputs":{"db_endpoints":{"sensitive":false}}}}`, dbInfo.TerraformPlanPreview["op-1"])
	require.Empty(dbInfo.TerraformPlanPreviewError)

	require.Contains(roundTripped.ResourceDebugInfo, "cache")
	cacheInfo := roundTripped.ResourceDebugInfo["cache"]
	require.Empty(cacheInfo.TerraformPlanPreview)
	require.Len(cacheInfo.TerraformPlanPreviewError, 1)
	require.Equal("Error: Failed to refresh state for resource", cacheInfo.TerraformPlanPreviewError["op-2"])
}

func TestDebugDataJSONRoundTripWithOperator(t *testing.T) {
	require := require.New(t)

	original := DebugData{
		InstanceID:    "inst-123",
		ServiceID:     "svc-456",
		EnvironmentID: "env-789",
		ProductTierID: "pt-abc",
		TierVersion:   "v2",
		ResourceDebugInfo: map[string]*ResourceDebugInfo{
			"cnpg": {
				ResourceID:   "r-op-1",
				ResourceKey:  "cnpg",
				ResourceType: "OperatorCRD",
				Operator: &OperatorData{
					InputParams: []OperatorInputParam{
						{Key: "replicas", DisplayName: "Replicas", Description: "Number of replicas", Type: "int", Required: true, Modifiable: true, DefaultValue: "3"},
						{Key: "storage", DisplayName: "Storage", Description: "Storage size", Type: "string", Required: true},
					},
					OutputParams: []OperatorOutputParam{
						{Key: "endpoint", DisplayName: "Endpoint", Description: "Connection endpoint", Type: "string", ValueRef: "$var.endpoint"},
					},
					CRDOutputParams: []OperatorCRDOutputParam{
						{Key: "status", Value: ".status.conditions"},
					},
				},
			},
		},
	}

	jsonBytes, err := json.MarshalIndent(original, "", "  ")
	require.NoError(err)

	var roundTripped DebugData
	err = json.Unmarshal(jsonBytes, &roundTripped)
	require.NoError(err)

	require.Equal("inst-123", roundTripped.InstanceID)
	require.Equal("pt-abc", roundTripped.ProductTierID)
	require.Equal("v2", roundTripped.TierVersion)

	require.Contains(roundTripped.ResourceDebugInfo, "cnpg")
	cnpgInfo := roundTripped.ResourceDebugInfo["cnpg"]
	require.Equal("r-op-1", cnpgInfo.ResourceID)
	require.Equal("OperatorCRD", cnpgInfo.ResourceType)
	require.Nil(cnpgInfo.Helm)

	require.NotNil(cnpgInfo.Operator)
	require.Len(cnpgInfo.Operator.InputParams, 2)
	require.Equal("replicas", cnpgInfo.Operator.InputParams[0].Key)
	require.Equal("3", cnpgInfo.Operator.InputParams[0].DefaultValue)
	require.True(cnpgInfo.Operator.InputParams[0].Required)
	require.True(cnpgInfo.Operator.InputParams[0].Modifiable)

	require.Len(cnpgInfo.Operator.OutputParams, 1)
	require.Equal("endpoint", cnpgInfo.Operator.OutputParams[0].Key)
	require.Equal("$var.endpoint", cnpgInfo.Operator.OutputParams[0].ValueRef)

	require.Len(cnpgInfo.Operator.CRDOutputParams, 1)
	require.Equal("status", cnpgInfo.Operator.CRDOutputParams[0].Key)
	require.Equal(".status.conditions", cnpgInfo.Operator.CRDOutputParams[0].Value)
}

func TestDebugDataJSONIncludesProductTierIDAndVersion(t *testing.T) {
	require := require.New(t)

	data := DebugData{
		InstanceID:    "inst-1",
		ServiceID:     "svc-1",
		EnvironmentID: "env-1",
		ProductTierID: "pt-abc",
		TierVersion:   "v3",
	}

	jsonBytes, err := json.Marshal(data)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.Equal("pt-abc", decoded["productTierId"])
	require.Equal("v3", decoded["tierVersion"])
}

func TestDebugDataJSONOmitsEmptyProductTierIDAndVersion(t *testing.T) {
	require := require.New(t)

	data := DebugData{
		InstanceID: "inst-1",
	}

	jsonBytes, err := json.Marshal(data)
	require.NoError(err)

	var decoded map[string]interface{}
	err = json.Unmarshal(jsonBytes, &decoded)
	require.NoError(err)

	require.NotContains(decoded, "productTierId", "empty productTierId should be omitted")
	require.NotContains(decoded, "tierVersion", "empty tierVersion should be omitted")
}

func TestCollectKustomizeDebugInfoPopulatesKustomizeField(t *testing.T) {
	require := require.New(t)

	planDAG := &PlanDAG{
		Nodes: map[string]PlanDAGNode{
			"r-kust": {ID: "r-kust", Key: "kustomizeRoot", Name: "kustomizeRoot", Type: "Kustomize"},
			"r-helm": {ID: "r-helm", Key: "licensingChart", Name: "licensingChart", Type: "HelmChart"},
		},
	}
	instanceData := &openapiclientfleet.ResourceInstance{
		ProductTierId: "tier-1",
		TierVersion:   "v1",
	}
	result := map[string]*ResourceDebugInfo{
		"kustomizeRoot":  {ResourceID: "r-kust", ResourceKey: "kustomizeRoot", ResourceType: "Kustomize"},
		"licensingChart": {ResourceID: "r-helm", ResourceKey: "licensingChart", ResourceType: "HelmChart"},
	}
	inputParams := map[string]interface{}{"username": "postgres"}
	resultParams := map[string]interface{}{"username": "postgres"}

	collectKustomizeDebugInfoWithFetchers(
		context.Background(), "token", "service-1", planDAG, instanceData, inputParams, resultParams, result,
		func(ctx context.Context, token, serviceID, resourceID, productTierID, tierVersion string, params map[string]interface{}) ([]OperatorInputParam, error) {
			require.Equal("r-kust", resourceID)
			require.Equal("tier-1", productTierID)
			require.Equal("v1", tierVersion)
			require.Equal(inputParams, params)
			return []OperatorInputParam{{Key: "username", ResolvedValue: "postgres"}}, nil
		},
		func(ctx context.Context, token, serviceID, resourceID, productTierID, tierVersion string, params map[string]interface{}) ([]OperatorOutputParam, error) {
			require.Equal("r-kust", resourceID)
			require.Equal(resultParams, params)
			return []OperatorOutputParam{{Key: "username", ResolvedValue: "postgres"}}, nil
		},
	)

	require.NotNil(result["kustomizeRoot"].Kustomize)
	require.Len(result["kustomizeRoot"].Kustomize.InputParams, 1)
	require.Len(result["kustomizeRoot"].Kustomize.OutputParams, 1)
	require.True(result["kustomizeRoot"].hasData())
	require.Nil(result["licensingChart"].Kustomize)
}

func TestCollectKustomizeDebugInfoSkipsOnFetchErrors(t *testing.T) {
	require := require.New(t)

	planDAG := &PlanDAG{
		Nodes: map[string]PlanDAGNode{
			"r-kust": {ID: "r-kust", Key: "kustomizeRoot", Type: "Kustomize"},
		},
	}
	result := map[string]*ResourceDebugInfo{
		"kustomizeRoot": {ResourceID: "r-kust", ResourceKey: "kustomizeRoot", ResourceType: "Kustomize"},
	}

	collectKustomizeDebugInfoWithFetchers(
		context.Background(), "token", "service-1", planDAG, &openapiclientfleet.ResourceInstance{}, nil, nil, result,
		func(context.Context, string, string, string, string, string, map[string]interface{}) ([]OperatorInputParam, error) {
			return nil, errors.New("boom")
		},
		func(context.Context, string, string, string, string, string, map[string]interface{}) ([]OperatorOutputParam, error) {
			return nil, errors.New("boom")
		},
	)

	require.Nil(result["kustomizeRoot"].Kustomize)
	require.False(result["kustomizeRoot"].hasData())
}
