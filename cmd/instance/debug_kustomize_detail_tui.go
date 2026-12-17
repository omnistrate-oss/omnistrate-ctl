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
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	openapiclientv1 "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
)

const (
	kustomizeTabAppLogs    = 0
	kustomizeTabConfig     = 1
	kustomizeTabInputVars  = 2
	kustomizeTabOutputVars = 3
	kustomizeTabWfErrors   = 4
	kustomizeNumTabs       = 5
)

var kustomizeTabNames = []string{"App Logs", "Kustomize Config", "Deployment API parameters", "Deployment Output Parameters", "Workflow Events"}

func init() {
	if len(kustomizeTabNames) != kustomizeNumTabs {
		panic(fmt.Sprintf("kustomizeTabNames length %d does not match kustomizeNumTabs %d", len(kustomizeTabNames), kustomizeNumTabs))
	}
}

// kustomizeParamsMsg is sent when the Kustomize resource's configuration and its input and output
// parameters have been fetched.
type kustomizeParamsMsg struct {
	config       *KustomizeConfigInfo
	inputParams  []OperatorInputParam
	outputParams []OperatorOutputParam
	configErr    error
	inputErr     error
	outputErr    error
}

// KustomizeConfigInfo is the Kustomize source configured for the resource in the service plan version.
// It deliberately has no field for the Git access token, so the token can never be rendered or copied.
type KustomizeConfigInfo struct {
	RepositoryURL         string `json:"repositoryUrl,omitempty"`
	ReferenceName         string `json:"referenceName,omitempty"`
	CommitSHA             string `json:"commitSHA,omitempty"`
	KustomizePath         string `json:"kustomizePath,omitempty"`
	DisableReconciliation bool   `json:"disableReconciliation"`
}

// kustomizeConfigFromResource extracts the Kustomize source from a DescribeResource result, leaving out the
// Git access token. It returns nil when the resource has no Kustomize configuration.
func kustomizeConfigFromResource(resource *openapiclientv1.DescribeResourceResult) *KustomizeConfigInfo {
	if resource == nil {
		return nil
	}
	cfg, ok := resource.GetKustomizeConfigurationOk()
	if !ok || cfg == nil {
		return nil
	}
	info := &KustomizeConfigInfo{
		KustomizePath:         cfg.GetKustomizePath(),
		DisableReconciliation: cfg.GetDisableReconciliation(),
	}
	if git, ok := cfg.GetGitConfigurationOk(); ok && git != nil {
		info.RepositoryURL = git.GetRepositoryUrl()
		info.ReferenceName = git.GetReferenceName()
		info.CommitSHA = git.GetCommitSHA()
	}
	return info
}

// kustomizeDetailModel is the detail view opened for a Kustomize resource in the plan DAG.
type kustomizeDetailModel struct {
	node      PlanDAGNode
	debugData DebugData
	activeTab int
	width     int
	height    int

	loading   bool
	configErr error
	inputErr  error
	outputErr error
	spinner   spinner.Model

	config       *KustomizeConfigInfo
	inputParams  []OperatorInputParam
	outputParams []OperatorOutputParam

	appLogs *appLogsState

	inputTree   []outputNode
	inputCursor int
	inputScroll int

	outputTree   []outputNode
	outputCursor int
	outputScroll int

	wfErrors *workflowErrorsState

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
		wfErrors:  &workflowErrorsState{},
	}
}

func (m kustomizeDetailModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetchKustomizeParams(), m.appLogs.start())
}

func (m kustomizeDetailModel) fetchKustomizeParams() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()

		var config *KustomizeConfigInfo
		resource, configErr := dataaccess.DescribeResource(
			ctx, m.debugData.Token,
			m.debugData.ServiceID, m.node.ID,
			&m.debugData.ProductTierID, &m.debugData.TierVersion,
		)
		if configErr == nil {
			config = kustomizeConfigFromResource(resource)
		}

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
			config:       config,
			configErr:    configErr,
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
		if m.loading || m.wfErrors.refreshing || isWorkflowInProgress(m.getWfEvents()) || (m.appLogs != nil && m.appLogs.streaming) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case kustomizeParamsMsg:
		m.loading = false
		m.config = msg.config
		m.configErr = msg.configErr
		m.inputErr = msg.inputErr
		m.outputErr = msg.outputErr
		m.inputParams = msg.inputParams
		m.outputParams = msg.outputParams
		m.inputTree = buildOperatorParamTree(m.inputParams)
		m.outputTree = buildOperatorOutputParamTree(m.outputParams)
		return m, scheduleResourceWorkflowRefreshIfNeeded(m.debugData, m.node)

	case wfEventsRefreshTickMsg:
		return m, handleResourceWorkflowRefreshTick(m.debugData, m.node, m.wfErrors)
	case wfEventsRefreshMsg:
		return m, handleResourceWorkflowRefresh(m.debugData, m.node, m.wfErrors, msg)
	case wfCountdownTickMsg:
		return m, handleResourceWorkflowCountdown(m.debugData, m.node)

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
			if m.wfErrors.modalText != "" {
				m.closeWfEventModal()
				return m, nil
			}
			m.appLogs.stop()
			return m, func() tea.Msg { return backToDagMsg{} }
		case "tab":
			if m.wfErrors.modalText != "" {
				return m, nil
			}
			m.activeTab = (m.activeTab + 1) % kustomizeNumTabs
		case "shift+tab":
			if m.wfErrors.modalText != "" {
				return m, nil
			}
			m.activeTab = (m.activeTab - 1 + kustomizeNumTabs) % kustomizeNumTabs
		case "up", "k":
			if m.wfErrors.modalText != "" {
				if m.wfErrors.modalScroll > 0 {
					m.wfErrors.modalScroll--
				}
				return m, nil
			}
			switch m.activeTab {
			case kustomizeTabAppLogs:
				m.appLogs.scrollUp()
			case kustomizeTabInputVars:
				m.inputCursor, m.inputScroll = moveResourceDetailTreeUp(m.inputTree, m.inputCursor, m.inputScroll, m.visibleRows())
			case kustomizeTabOutputVars:
				m.outputCursor, m.outputScroll = moveResourceDetailTreeUp(m.outputTree, m.outputCursor, m.outputScroll, m.visibleRows())
			case kustomizeTabWfErrors:
				if m.wfErrors.cursor > 0 {
					m.wfErrors.cursor--
				}
			}
		case "down", "j":
			if m.wfErrors.modalText != "" {
				m.wfErrors.modalScroll++
				if maxScroll := wfEventModalMaxScroll(m.wfErrors, m.width, m.height); m.wfErrors.modalScroll > maxScroll {
					m.wfErrors.modalScroll = maxScroll
				}
				return m, nil
			}
			switch m.activeTab {
			case kustomizeTabAppLogs:
				m.appLogs.scrollDown(m.bodyHeight(), m.contentWidth())
			case kustomizeTabInputVars:
				m.inputCursor, m.inputScroll = moveResourceDetailTreeDown(m.inputTree, m.inputCursor, m.inputScroll, m.visibleRows())
			case kustomizeTabOutputVars:
				m.outputCursor, m.outputScroll = moveResourceDetailTreeDown(m.outputTree, m.outputCursor, m.outputScroll, m.visibleRows())
			case kustomizeTabWfErrors:
				if m.wfErrors.cursor < len(flattenWfEventItems(m.getWfEvents()))-1 {
					m.wfErrors.cursor++
				}
			}
		case "enter":
			switch m.activeTab {
			case kustomizeTabInputVars:
				toggleResourceDetailTreeNode(m.inputTree, m.inputCursor)
			case kustomizeTabOutputVars:
				toggleResourceDetailTreeNode(m.outputTree, m.outputCursor)
			case kustomizeTabWfErrors:
				m.openWfEventModal()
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
			switch m.activeTab {
			case kustomizeTabAppLogs:
				m.appLogs.pageUp(m.bodyHeight())
			case kustomizeTabWfErrors:
				m.wfErrors.cursor = max(m.wfErrors.cursor-m.visibleRows(), 0)
			}
		case "pgdown":
			switch m.activeTab {
			case kustomizeTabAppLogs:
				m.appLogs.pageDown(m.bodyHeight(), m.contentWidth())
			case kustomizeTabWfErrors:
				last := len(flattenWfEventItems(m.getWfEvents())) - 1
				m.wfErrors.cursor = max(min(m.wfErrors.cursor+m.visibleRows(), last), 0)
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

	if m.wfErrors.modalText != "" {
		return renderWfEventModal(m.wfErrors, m.width, m.height)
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
	case kustomizeTabConfig:
		return m.renderConfigTab()
	case kustomizeTabInputVars:
		return m.renderParamTreeTab(kustomizeTabNames[kustomizeTabInputVars], m.inputTree, m.inputCursor, m.inputScroll, m.inputErr)
	case kustomizeTabOutputVars:
		return m.renderParamTreeTab(kustomizeTabNames[kustomizeTabOutputVars], m.outputTree, m.outputCursor, m.outputScroll, m.outputErr)
	case kustomizeTabWfErrors:
		return renderResourceWorkflowEventsTab(m.debugData, m.node, m.wfErrors, m.bodyHeight(), m.contentWidth(), m.spinner.View())
	}
	return ""
}

func (m kustomizeDetailModel) renderConfigTab() string {
	if m.loading {
		return fmt.Sprintf("\n  %s Fetching kustomize config...", m.spinner.View())
	}
	if m.configErr != nil {
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
		return fmt.Sprintf("\n  %s\n", errStyle.Render(fmt.Sprintf("Error fetching kustomize config: %v", m.configErr)))
	}
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	if m.config == nil {
		return fmt.Sprintf("\n  %s\n", dimStyle.Render("No Kustomize configuration found for this resource."))
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("117"))
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	rowStyle := lipgloss.NewStyle().MaxWidth(max(m.contentWidth()-4, 1))

	notSet := dimStyle.Render("not set")
	value := func(v string) string {
		if v == "" {
			return notSet
		}
		return valStyle.Render(v)
	}
	commit := value(m.config.CommitSHA)
	if m.config.CommitSHA == "" {
		commit = dimStyle.Render("not pinned (uses the latest commit on the reference)")
	}
	reconciliation := valStyle.Render("enabled")
	if m.config.DisableReconciliation {
		reconciliation = valStyle.Render("disabled")
	}

	rows := []struct{ key, val string }{
		{"Repository URL", value(m.config.RepositoryURL)},
		{"Reference", value(m.config.ReferenceName)},
		{"Pinned commit", commit},
		{"Kustomize path", value(m.config.KustomizePath)},
		{"Drift reconciliation", reconciliation},
	}

	var b strings.Builder
	fmt.Fprintf(&b, "  %s\n", headerStyle.Render("Kustomize Config"))
	fmt.Fprintf(&b, "  %s\n\n", dimStyle.Render(fmt.Sprintf("As configured in plan version %s. This is not necessarily what is deployed.", m.debugData.TierVersion)))
	for _, row := range rows {
		fmt.Fprintf(&b, "  %s\n", rowStyle.Render(fmt.Sprintf("%s %s", keyStyle.Render(fmt.Sprintf("%-21s", row.key+":")), row.val)))
	}
	return b.String()
}

func (m kustomizeDetailModel) renderParamTreeTab(title string, tree []outputNode, cursor, scroll int, fetchErr error) string {
	return renderResourceDetailParamTreeTab(title, tree, cursor, scroll, m.visibleRows(), m.contentWidth(), m.loading, m.spinner.View(), nil, fetchErr, false)
}

func (m kustomizeDetailModel) renderFooter() string {
	text := "tab/shift+tab: switch tabs  esc: back  q: quit"
	switch m.activeTab {
	case kustomizeTabAppLogs:
		text = appLogsFooterHelp(m.appLogs, true)
	case kustomizeTabConfig:
		if m.config != nil {
			text = "y: copy  " + text
		}
	case kustomizeTabInputVars:
		if len(m.inputTree) > 0 {
			text = "↑↓: navigate  y: copy  " + text
		}
	case kustomizeTabOutputVars:
		if len(m.outputTree) > 0 {
			text = "↑↓: navigate  y: copy  " + text
		}
	case kustomizeTabWfErrors:
		text = "↑↓/pgup/pgdn: scroll  enter: details  y: copy  " + text
	}
	return renderResourceDetailFooter(m.width, m.clipboardMsg, text)
}

func (m kustomizeDetailModel) copyableContent() string {
	var params any
	switch m.activeTab {
	case kustomizeTabAppLogs:
		return m.appLogs.copyText()
	case kustomizeTabConfig:
		if m.config == nil {
			return ""
		}
		params = m.config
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
	case kustomizeTabWfErrors:
		return workflowEventsCopyText(m.getWfEvents())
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

func (m kustomizeDetailModel) getWfEvents() *ResourceWorkflowSteps {
	return getResourceWorkflowEvents(m.debugData, m.node)
}

// openWfEventModal opens the detail pop-up for the selected workflow event. Events are shown as recorded.
func (m kustomizeDetailModel) openWfEventModal() {
	items := flattenWfEventItems(m.getWfEvents())
	if m.wfErrors.cursor < 0 || m.wfErrors.cursor >= len(items) {
		return
	}
	if item := items[m.wfErrors.cursor]; item.event != nil {
		m.wfErrors.modalText = formatEventDetail(item.event)
		m.wfErrors.modalTitle = extractEventAction(item.event.Message)
		m.wfErrors.modalScroll = 0
	}
}

func (m kustomizeDetailModel) closeWfEventModal() {
	m.wfErrors.modalText = ""
	m.wfErrors.modalTitle = ""
	m.wfErrors.modalScroll = 0
}
