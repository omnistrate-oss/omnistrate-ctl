package instance

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	openapiclientv1 "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
	"github.com/stretchr/testify/require"
)

func newTestKustomizeDAG(data DebugData) dagModel {
	return dagModel{
		debugData: data,
		plan: &PlanDAG{
			Nodes: map[string]PlanDAGNode{
				"r-kustomize": {ID: "r-kustomize", Key: "web", Name: "web", Type: "Kustomize"},
			},
			Levels: [][]string{{"r-kustomize"}},
		},
		selectableNodes: []string{"r-kustomize"},
		cursorIndex:     0,
		width:           100,
		height:          30,
	}
}

func TestKustomizeTabNames(t *testing.T) {
	require.Equal(t, kustomizeNumTabs, len(kustomizeTabNames))
	require.Equal(t, "App Logs", kustomizeTabNames[kustomizeTabAppLogs])
	require.Equal(t, "Kustomize Config", kustomizeTabNames[kustomizeTabConfig])
	require.Equal(t, "Deployment API parameters", kustomizeTabNames[kustomizeTabInputVars])
	require.Equal(t, "Deployment Output Parameters", kustomizeTabNames[kustomizeTabOutputVars])
	require.Equal(t, "Workflow Events", kustomizeTabNames[kustomizeTabWfErrors])
}

func TestIsKustomizeResourceType(t *testing.T) {
	require.True(t, isKustomizeResourceType("Kustomize"))
	require.True(t, isKustomizeResourceType("kustomize"))
	require.False(t, isKustomizeResourceType("HelmChart"))
	require.False(t, isKustomizeResourceType(""))
}

func TestKustomizeNodeOpensKustomizeDetail(t *testing.T) {
	tests := []struct {
		name string
		data DebugData
	}{
		{name: "without app log streams", data: DebugData{}},
		{name: "with app log streams", data: DebugData{
			AppLogStreams: map[string][]dataaccess.LogsStream{
				"web": {{PodName: "web-0", Namespace: "instance-test", ContainerName: "web"}},
			},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated, cmd := newTestKustomizeDAG(tt.data).openNodeDetail()
			updatedModel := updated.(dagModel)

			require.True(t, updatedModel.inDetail)
			detail, ok := updatedModel.detailModel.(kustomizeDetailModel)
			require.True(t, ok, "expected kustomize detail model, got %T", updatedModel.detailModel)
			require.Equal(t, kustomizeTabAppLogs, detail.activeTab)
			require.True(t, detail.loading)
			require.NotNil(t, cmd)
		})
	}
}

func TestKustomizeParamsMsgBuildsTrees(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Type: "Kustomize"}, DebugData{})

	updatedAny, _ := m.Update(kustomizeParamsMsg{
		inputParams: []OperatorInputParam{
			{Key: "replicas", DisplayName: "Replicas", Type: "Float64", ResolvedValue: "3"},
		},
		outputParams: []OperatorOutputParam{
			{Key: "endpoint", DisplayName: "Endpoint", ResolvedValue: "https://web.example.com"},
		},
	})
	updated := updatedAny.(kustomizeDetailModel)

	require.False(t, updated.loading)
	require.NotEmpty(t, updated.inputTree)
	require.NotEmpty(t, updated.outputTree)
	require.NoError(t, updated.inputErr)
	require.NoError(t, updated.outputErr)
}

func TestKustomizeTabCyclesAllTabs(t *testing.T) {
	model := kustomizeDetailModel{activeTab: kustomizeTabAppLogs, wfErrors: &workflowErrorsState{}}

	for i := 0; i < kustomizeNumTabs; i++ {
		require.Equal(t, i, model.activeTab)
		updatedAny, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
		model = updatedAny.(kustomizeDetailModel)
	}
	require.Equal(t, kustomizeTabAppLogs, model.activeTab)

	updatedAny, _ := model.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	model = updatedAny.(kustomizeDetailModel)
	require.Equal(t, kustomizeTabWfErrors, model.activeTab)
}

func TestKustomizeParamTabNavigationUpDown(t *testing.T) {
	model := kustomizeDetailModel{
		wfErrors:  &workflowErrorsState{},
		activeTab: kustomizeTabInputVars,
		width:     80,
		height:    20,
		inputTree: buildOperatorParamTree([]OperatorInputParam{
			{Key: "a", DisplayName: "A", Type: "String", ResolvedValue: "val-a"},
			{Key: "b", DisplayName: "B", Type: "String", ResolvedValue: "val-b"},
		}),
		outputTree: buildOperatorOutputParamTree([]OperatorOutputParam{
			{Key: "x", DisplayName: "X"},
			{Key: "y", DisplayName: "Y"},
		}),
	}

	updatedAny, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updatedAny.(kustomizeDetailModel)
	require.Equal(t, 1, model.inputCursor)
	require.Equal(t, 0, model.outputCursor)

	model.activeTab = kustomizeTabOutputVars
	updatedAny, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updatedAny.(kustomizeDetailModel)
	require.Equal(t, 1, model.outputCursor)

	updatedAny, _ = model.Update(tea.KeyMsg{Type: tea.KeyUp})
	model = updatedAny.(kustomizeDetailModel)
	require.Equal(t, 0, model.outputCursor)
	require.Equal(t, 1, model.inputCursor)
}

func TestKustomizeViewRendersParamTabs(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Name: "web", Type: "Kustomize"}, DebugData{})
	m.width = 140
	m.height = 30
	updatedAny, _ := m.Update(kustomizeParamsMsg{
		inputParams:  []OperatorInputParam{{Key: "replicas", DisplayName: "Replicas", Type: "Float64", ResolvedValue: "3"}},
		outputParams: []OperatorOutputParam{{Key: "endpoint", DisplayName: "Endpoint", ResolvedValue: "https://web.example.com"}},
	})
	m = updatedAny.(kustomizeDetailModel)

	view := m.View()
	require.Contains(t, view, "App Logs")
	require.Contains(t, view, "Deployment API parameters")
	require.Contains(t, view, "Deployment Output Parameters")
	require.Contains(t, view, "[Kustomize]")
	require.Contains(t, view, "Workflow Events")

	m.activeTab = kustomizeTabInputVars
	view = m.View()
	require.Contains(t, view, "replicas")
	require.Contains(t, view, "↑↓: navigate")

	m.activeTab = kustomizeTabOutputVars
	view = m.View()
	require.Contains(t, view, "endpoint")
	require.Contains(t, view, "https://web.example.com")
}

func TestKustomizeParamTabsShowFetchErrorsAndEmptyState(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Type: "Kustomize"}, DebugData{})
	m.width = 140
	m.height = 30
	updatedAny, _ := m.Update(kustomizeParamsMsg{inputErr: errors.New("request failed")})
	m = updatedAny.(kustomizeDetailModel)

	m.activeTab = kustomizeTabInputVars
	view := m.View()
	require.Contains(t, view, "Error fetching deployment api parameters")
	require.Contains(t, view, "request failed")
	require.NotContains(t, view, "↑↓: navigate")

	m.activeTab = kustomizeTabOutputVars
	view = m.View()
	require.Contains(t, view, "No deployment output parameters available")
}

func TestKustomizeCopyableContent(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Type: "Kustomize"}, DebugData{})
	m.inputParams = []OperatorInputParam{{Key: "replicas", Type: "Float64"}}
	m.outputParams = []OperatorOutputParam{{Key: "endpoint"}}

	m.activeTab = kustomizeTabInputVars
	require.Contains(t, m.copyableContent(), "replicas")

	m.activeTab = kustomizeTabOutputVars
	require.Contains(t, m.copyableContent(), "endpoint")

	m.outputParams = nil
	require.Empty(t, m.copyableContent())
}

func TestKustomizeEscReturnsToDag(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Type: "Kustomize"}, DebugData{})

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	require.NotNil(t, cmd)
	_, ok := cmd().(backToDagMsg)
	require.True(t, ok)
}

const testKustomizeRenderEventMessage = `{"action":"GenerateKustomizeCRDs","actionStatus":"Completed","kustomizeCRDsTemplate":["apiVersion: v1\nkind: Secret\nmetadata:\n  name: db-creds\nstringData:\n  password: hunter2\n","apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n"]}`

func newTestKustomizeWfModel() kustomizeDetailModel {
	node := PlanDAGNode{ID: "r-kustomize", Key: "web", Name: "web", Type: "Kustomize"}
	data := DebugData{PlanDAG: &PlanDAG{WorkflowStepsByKey: map[string]*ResourceWorkflowSteps{
		"web": {Steps: []WorkflowStepInfo{
			{
				Name:      "Deployment",
				Status:    "failed",
				StartTime: "2026-12-01T00:00:00Z",
				EndTime:   "2026-12-01T00:05:00Z",
				Events: []dataaccess.DebugEvent{
					{EventTime: "2026-12-01T00:00:10Z", EventType: "Debug", Message: testKustomizeRenderEventMessage},
					{EventTime: "2026-12-01T00:05:00Z", EventType: "Failed", Message: "workflow failed. Reason: waiting for applications to be ready"},
				},
			},
		}},
	}}}
	m := newKustomizeDetailModel(node, data)
	m.width = 140
	m.height = 40
	m.loading = false
	m.activeTab = kustomizeTabWfErrors
	return m
}

func kustomizeEventCursor(t *testing.T, m kustomizeDetailModel, message string) int {
	t.Helper()
	for i, item := range flattenWfEventItems(m.getWfEvents()) {
		if item.event != nil && item.event.Message == message {
			return i
		}
	}
	t.Fatalf("event %q not found", message)
	return -1
}

func TestKustomizeWorkflowEventsTabRenders(t *testing.T) {
	m := newTestKustomizeWfModel()
	view := m.View()
	require.Contains(t, view, "Workflow Events")
	require.Contains(t, view, "Deployment")
	require.Contains(t, view, "enter: details")
}

func TestKustomizeWorkflowEventsCursorMoves(t *testing.T) {
	m := newTestKustomizeWfModel()
	items := flattenWfEventItems(m.getWfEvents())
	require.Greater(t, len(items), 1)

	for i := 0; i < len(items)+3; i++ {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = updated.(kustomizeDetailModel)
	}
	require.Equal(t, len(items)-1, m.wfErrors.cursor)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = updated.(kustomizeDetailModel)
	require.Equal(t, 0, m.wfErrors.cursor)

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = updated.(kustomizeDetailModel)
	require.Equal(t, len(items)-1, m.wfErrors.cursor)
}

func TestKustomizeWorkflowEventModalShowsEventAsIs(t *testing.T) {
	m := newTestKustomizeWfModel()
	m.wfErrors.cursor = kustomizeEventCursor(t, m, testKustomizeRenderEventMessage)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(kustomizeDetailModel)
	require.NotEmpty(t, m.wfErrors.modalText)
	require.Contains(t, m.wfErrors.modalText, "Rendered manifests:")
	require.Contains(t, m.wfErrors.modalText, "kind: Secret\nmetadata:\n  name: db-creds")
	require.Contains(t, m.wfErrors.modalText, "password: hunter2")

	// Tab switching is ignored while the pop-up is open.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(kustomizeDetailModel)
	require.Equal(t, kustomizeTabWfErrors, m.activeTab)

	// The first esc closes the pop-up and stays in the detail view.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(kustomizeDetailModel)
	require.Empty(t, m.wfErrors.modalText)
	require.Nil(t, cmd)

	// The second esc returns to the plan graph.
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	require.NotNil(t, cmd)
	require.IsType(t, backToDagMsg{}, cmd())
}

func TestKustomizeWorkflowEventsCopyIncludesAllEvents(t *testing.T) {
	m := newTestKustomizeWfModel()
	content := m.copyableContent()
	require.Contains(t, content, "kustomizeCRDsTemplate")
	require.Contains(t, content, "workflow failed. Reason: waiting for applications to be ready")
}

func TestKustomizeWorkflowEventsEmptyState(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Name: "web", Type: "Kustomize"}, DebugData{})
	m.width = 140
	m.height = 30
	m.activeTab = kustomizeTabWfErrors
	require.NotPanics(t, func() { _ = m.View() })

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(kustomizeDetailModel)
	require.Empty(t, m.wfErrors.modalText)
	require.Empty(t, m.copyableContent())
}

func testKustomizeResource(token string) *openapiclientv1.DescribeResourceResult {
	git := openapiclientv1.NewGitConfiguration("refs/heads/master", "https://github.com/example/specs.git")
	git.SetAccessToken(token)
	git.SetUserName("deploy-bot")
	cfg := openapiclientv1.NewKustomizeConfiguration("/e2e/original/kustomize")
	cfg.SetGitConfiguration(*git)
	return &openapiclientv1.DescribeResourceResult{KustomizeConfiguration: cfg}
}

func TestKustomizeConfigFromResource(t *testing.T) {
	require.Nil(t, kustomizeConfigFromResource(nil))
	require.Nil(t, kustomizeConfigFromResource(&openapiclientv1.DescribeResourceResult{}))

	resource := testKustomizeResource("super-secret-token")
	resource.KustomizeConfiguration.GitConfiguration.SetCommitSHA("abc123")
	resource.KustomizeConfiguration.SetDisableReconciliation(true)

	info := kustomizeConfigFromResource(resource)
	require.Equal(t, &KustomizeConfigInfo{
		RepositoryURL:         "https://github.com/example/specs.git",
		ReferenceName:         "refs/heads/master",
		CommitSHA:             "abc123",
		KustomizePath:         "/e2e/original/kustomize",
		DisableReconciliation: true,
	}, info)
}

func TestKustomizeConfigTabRendersConfigWithoutToken(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Type: "Kustomize"}, DebugData{TierVersion: "1.0"})
	m.width = 140
	m.height = 30
	updatedAny, _ := m.Update(kustomizeParamsMsg{config: kustomizeConfigFromResource(testKustomizeResource("super-secret-token"))})
	m = updatedAny.(kustomizeDetailModel)
	m.activeTab = kustomizeTabConfig

	view := m.View()
	require.Contains(t, view, "https://github.com/example/specs.git")
	require.Contains(t, view, "refs/heads/master")
	require.Contains(t, view, "not pinned")
	require.Contains(t, view, "/e2e/original/kustomize")
	require.Contains(t, view, "Drift reconciliation")
	require.Contains(t, view, "plan version 1.0")
	require.Contains(t, view, "y: copy")
	require.NotContains(t, view, "super-secret-token")

	copied := m.copyableContent()
	require.Contains(t, copied, "kustomizePath")
	require.NotContains(t, copied, "super-secret-token")
	require.NotContains(t, copied, "accessToken")
}

func TestKustomizeConfigTabErrorAndEmptyStates(t *testing.T) {
	m := newKustomizeDetailModel(PlanDAGNode{ID: "r1", Key: "web", Type: "Kustomize"}, DebugData{})
	m.width = 140
	m.height = 30
	m.activeTab = kustomizeTabConfig
	require.Contains(t, m.View(), "Fetching kustomize config")

	updatedAny, _ := m.Update(kustomizeParamsMsg{configErr: errors.New("describe failed")})
	m = updatedAny.(kustomizeDetailModel)
	require.Contains(t, m.View(), "Error fetching kustomize config: describe failed")
	require.Empty(t, m.copyableContent())

	updatedAny, _ = m.Update(kustomizeParamsMsg{})
	m = updatedAny.(kustomizeDetailModel)
	require.Contains(t, m.View(), "No Kustomize configuration found")
	require.NotContains(t, m.View(), "y: copy")
}
