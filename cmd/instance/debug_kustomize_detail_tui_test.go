package instance

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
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
	require.Equal(t, "Deployment API parameters", kustomizeTabNames[kustomizeTabInputVars])
	require.Equal(t, "Deployment Output Parameters", kustomizeTabNames[kustomizeTabOutputVars])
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
	model := kustomizeDetailModel{activeTab: kustomizeTabAppLogs}

	for i := 0; i < kustomizeNumTabs; i++ {
		require.Equal(t, i, model.activeTab)
		updatedAny, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
		model = updatedAny.(kustomizeDetailModel)
	}
	require.Equal(t, kustomizeTabAppLogs, model.activeTab)

	updatedAny, _ := model.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	model = updatedAny.(kustomizeDetailModel)
	require.Equal(t, kustomizeTabOutputVars, model.activeTab)
}

func TestKustomizeParamTabNavigationUpDown(t *testing.T) {
	model := kustomizeDetailModel{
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
	require.NotContains(t, view, "Workflow Events")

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
