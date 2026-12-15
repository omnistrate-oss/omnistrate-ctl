package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	kustomizeTabAppLogs    = 0
	kustomizeTabInputVars  = 1
	kustomizeTabOutputVars = 2
	kustomizeNumTabs       = 3
)

var kustomizeTabNames = []string{"App Logs", "Deployment API parameters", "Deployment Output Parameters"}

func init() {
	if len(kustomizeTabNames) != kustomizeNumTabs {
		panic(fmt.Sprintf("kustomizeTabNames length %d does not match kustomizeNumTabs %d", len(kustomizeTabNames), kustomizeNumTabs))
	}
}

// kustomizeParamsMsg is sent when the Kustomize resource's input and output parameters have been fetched.
type kustomizeParamsMsg struct {
	inputParams  []OperatorInputParam
	outputParams []OperatorOutputParam
	inputErr     error
	outputErr    error
}

// kustomizeDetailModel is the detail view opened for a Kustomize resource in the plan DAG.
type kustomizeDetailModel struct {
	node      PlanDAGNode
	debugData DebugData
	activeTab int
	width     int
	height    int

	loading   bool
	inputErr  error
	outputErr error
	spinner   spinner.Model

	inputParams  []OperatorInputParam
	outputParams []OperatorOutputParam

	appLogs *appLogsState

	inputTree   []outputNode
	inputCursor int
	inputScroll int

	outputTree   []outputNode
	outputCursor int
	outputScroll int

	clipboardMsg string
}

func isKustomizeResourceType(resourceType string) bool {
	return strings.Contains(strings.ToLower(resourceType), "kustomize")
}

func newKustomizeDetailModel(node PlanDAGNode, data DebugData) kustomizeDetailModel {
	return kustomizeDetailModel{
		node:      node,
		debugData: data,
		activeTab: kustomizeTabAppLogs,
		loading:   true,
		spinner:   newResourceDetailSpinner(),
		appLogs:   newAppLogsState(appLogStreamsForResource(data, node)),
	}
}

func (m kustomizeDetailModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetchKustomizeParams(), m.appLogs.start())
}

func (m kustomizeDetailModel) fetchKustomizeParams() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()

		inputParams, inputErr := fetchInputParams(
			ctx, m.debugData.Token,
			m.debugData.ServiceID, m.node.ID,
			m.debugData.ProductTierID, m.debugData.TierVersion,
			m.debugData.InputParams,
		)

		outputParams, outputErr := fetchOutputParams(
			ctx, m.debugData.Token,
			m.debugData.ServiceID, m.node.ID,
			m.debugData.ProductTierID, m.debugData.TierVersion,
			m.debugData.ResultParams,
		)

		return kustomizeParamsMsg{
			inputParams:  inputParams,
			outputParams: outputParams,
			inputErr:     inputErr,
			outputErr:    outputErr,
		}
	}
}

func (m kustomizeDetailModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case spinner.TickMsg:
		if m.loading || (m.appLogs != nil && m.appLogs.streaming) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case kustomizeParamsMsg:
		m.loading = false
		m.inputErr = msg.inputErr
		m.outputErr = msg.outputErr
		m.inputParams = msg.inputParams
		m.outputParams = msg.outputParams
		m.inputTree = buildOperatorParamTree(m.inputParams)
		m.outputTree = buildOperatorOutputParamTree(m.outputParams)
		return m, nil

	case appLogLineMsg:
		return m, m.appLogs.handleLine(msg, m.bodyHeight(), m.contentWidth())
	case appLogStreamDoneMsg:
		m.appLogs.handleDone(msg)

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.appLogs.stop()
			return m, tea.Quit
		case "esc":
			m.appLogs.stop()
			return m, func() tea.Msg { return backToDagMsg{} }
		case "tab":
			m.activeTab = (m.activeTab + 1) % kustomizeNumTabs
		case "shift+tab":
			m.activeTab = (m.activeTab - 1 + kustomizeNumTabs) % kustomizeNumTabs
		case "up", "k":
			switch m.activeTab {
			case kustomizeTabAppLogs:
				m.appLogs.scrollUp()
			case kustomizeTabInputVars:
				m.inputCursor, m.inputScroll = moveResourceDetailTreeUp(m.inputTree, m.inputCursor, m.inputScroll, m.visibleRows())
			case kustomizeTabOutputVars:
				m.outputCursor, m.outputScroll = moveResourceDetailTreeUp(m.outputTree, m.outputCursor, m.outputScroll, m.visibleRows())
			}
		case "down", "j":
			switch m.activeTab {
			case kustomizeTabAppLogs:
				m.appLogs.scrollDown(m.bodyHeight(), m.contentWidth())
			case kustomizeTabInputVars:
				m.inputCursor, m.inputScroll = moveResourceDetailTreeDown(m.inputTree, m.inputCursor, m.inputScroll, m.visibleRows())
			case kustomizeTabOutputVars:
				m.outputCursor, m.outputScroll = moveResourceDetailTreeDown(m.outputTree, m.outputCursor, m.outputScroll, m.visibleRows())
			}
		case "enter":
			switch m.activeTab {
			case kustomizeTabInputVars:
				toggleResourceDetailTreeNode(m.inputTree, m.inputCursor)
			case kustomizeTabOutputVars:
				toggleResourceDetailTreeNode(m.outputTree, m.outputCursor)
			}
		case "right", "l":
			switch m.activeTab {
			case kustomizeTabAppLogs:
				return m, m.appLogs.selectNextPod()
			case kustomizeTabInputVars:
				expandResourceDetailTreeNode(m.inputTree, m.inputCursor)
			case kustomizeTabOutputVars:
				expandResourceDetailTreeNode(m.outputTree, m.outputCursor)
			}
		case "left", "h":
			switch m.activeTab {
			case kustomizeTabAppLogs:
				return m, m.appLogs.selectPreviousPod()
			case kustomizeTabInputVars:
				collapseResourceDetailTreeNode(m.inputTree, m.inputCursor)
			case kustomizeTabOutputVars:
				collapseResourceDetailTreeNode(m.outputTree, m.outputCursor)
			}
		case "pgup":
			if m.activeTab == kustomizeTabAppLogs {
				m.appLogs.pageUp(m.bodyHeight())
			}
		case "pgdown":
			if m.activeTab == kustomizeTabAppLogs {
				m.appLogs.pageDown(m.bodyHeight(), m.contentWidth())
			}
		case "f":
			if m.activeTab == kustomizeTabAppLogs {
				m.appLogs.toggleFollow(m.bodyHeight(), m.contentWidth())
			}
		case "y":
			if content := m.copyableContent(); content != "" {
				return m, copyToClipboardCmd(content)
			}
		}

	case clipboardResultMsg:
		if msg.err != nil {
			m.clipboardMsg = fmt.Sprintf("✗ %v", msg.err)
		} else {
			m.clipboardMsg = "✓ Copied to clipboard"
		}
		return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg { return clearClipboardMsg{} })
	case clearClipboardMsg:
		m.clipboardMsg = ""
	}
	return m, nil
}

func (m kustomizeDetailModel) View() string {
	if m.width == 0 || m.height == 0 {
		return "Loading..."
	}

	header := renderResourceDetailHeader(m.width, m.node)
	tabs := renderResourceDetailTabsWithBody(m.width, m.bodyHeight(), kustomizeTabNames, m.activeTab, m.tabContent())
	footer := m.renderFooter()

	return lipgloss.JoinVertical(lipgloss.Left, header, tabs, footer)
}

func (m kustomizeDetailModel) tabContent() string {
	switch m.activeTab {
	case kustomizeTabAppLogs:
		return renderAppLogsTab(m.appLogs, appLogsUnavailableMessage(m.debugData, m.node), m.spinner.View(), m.bodyHeight(), m.contentWidth())
	case kustomizeTabInputVars:
		return m.renderParamTreeTab(kustomizeTabNames[kustomizeTabInputVars], m.inputTree, m.inputCursor, m.inputScroll, m.inputErr)
	case kustomizeTabOutputVars:
		return m.renderParamTreeTab(kustomizeTabNames[kustomizeTabOutputVars], m.outputTree, m.outputCursor, m.outputScroll, m.outputErr)
	}
	return ""
}

func (m kustomizeDetailModel) renderParamTreeTab(title string, tree []outputNode, cursor, scroll int, fetchErr error) string {
	return renderResourceDetailParamTreeTab(title, tree, cursor, scroll, m.visibleRows(), m.contentWidth(), m.loading, m.spinner.View(), nil, fetchErr, false)
}

func (m kustomizeDetailModel) renderFooter() string {
	text := "tab/shift+tab: switch tabs  esc: back  q: quit"
	switch m.activeTab {
	case kustomizeTabAppLogs:
		text = appLogsFooterHelp(m.appLogs, true)
	case kustomizeTabInputVars:
		if len(m.inputTree) > 0 {
			text = "↑↓: navigate  y: copy  " + text
		}
	case kustomizeTabOutputVars:
		if len(m.outputTree) > 0 {
			text = "↑↓: navigate  y: copy  " + text
		}
	}
	return renderResourceDetailFooter(m.width, m.clipboardMsg, text)
}

func (m kustomizeDetailModel) copyableContent() string {
	var params any
	switch m.activeTab {
	case kustomizeTabAppLogs:
		return m.appLogs.copyText()
	case kustomizeTabInputVars:
		if len(m.inputParams) == 0 {
			return ""
		}
		params = m.inputParams
	case kustomizeTabOutputVars:
		if len(m.outputParams) == 0 {
			return ""
		}
		params = m.outputParams
	default:
		return ""
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (m kustomizeDetailModel) bodyHeight() int {
	return resourceDetailBodyHeight(m.height)
}

func (m kustomizeDetailModel) visibleRows() int {
	return resourceDetailVisibleRows(m.height)
}

func (m kustomizeDetailModel) contentWidth() int {
	return resourceDetailContentWidth(m.width)
}
