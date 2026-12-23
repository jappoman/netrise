package tui

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jappoman/netrise/internal/game"
	"github.com/jappoman/netrise/internal/mathx"
	"strings"
)

// wideWorkspace is the lazygit/lazydocker-like shell. The compact renderer is
// intentionally retained for small terminals because a three-column layout is
// less usable than a focused single pane below the 80x24 target.
func (m Model) wideWorkspace() bool {
	return m.width >= 100 && m.height >= 28
}

func (m Model) workspaceView() string {
	width, height := m.width, m.height
	if width <= 0 {
		width = 110
	}
	if height <= 0 {
		height = 32
	}

	accent, secondary, warning, muted := tuiTheme()
	leftWidth := width / 3
	if leftWidth < 34 {
		leftWidth = 34
	}
	rightWidth := width - leftWidth - 1
	contentHeight := height - 3
	if contentHeight < 18 {
		contentHeight = 18
	}
	logHeight := 7
	mainHeight := contentHeight - logHeight
	if mainHeight < 10 {
		mainHeight = 10
	}

	leftTop := (mainHeight * 42) / 100
	leftMiddle := (mainHeight * 38) / 100
	leftBottom := mainHeight - leftTop - leftMiddle
	left := lipgloss.JoinVertical(lipgloss.Left,
		workspaceBox("[1]-STATUS", m.workspaceStatusPanel(), leftWidth, leftTop, m.focusPanel == focusNavigation, secondary),
		workspaceBox("[2]-QUEUE", m.workspaceQueuePanel(), leftWidth, leftMiddle, false, secondary),
		workspaceBox("[3]-SELECTED", m.workspaceSelectedPanel(), leftWidth, leftBottom, false, secondary),
	)
	right := lipgloss.JoinVertical(lipgloss.Left,
		workspaceBox("[0]-"+m.workspaceTitle(), m.workspaceMainBody(), rightWidth, mainHeight, m.focusPanel == focusMain, accent),
		workspaceBox("COMMAND LOG", m.workspaceLogPanel(), rightWidth, logHeight, m.focusPanel == focusInspector, secondary),
	)
	columns := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)

	status := m.status
	if status == "" {
		status = "SYSTEM READY // deterministic simulation online"
	}
	actions := m.workspaceActions()
	footer := warning.Render("NEXT: ") + muted.Render(m.nextHint()) + "\n" + muted.Render(status) + "\n" + tuiRail("CLICK [key] ACTIONS   TAB focus   1 overview   2 operations   3 upgrades   4 research   5 automation   6 archive   ? help   q quit\n"+actions, width)
	return columns + "\n" + footer
}

func (m Model) workspaceStatusPanel() string {
	if m.state.Faction == game.Corporation && m.state.Corp != nil {
		c := m.state.Corp
		return fmt.Sprintf("CAPITAL   %s\nRATE      +%d/tick\nCOMPUTE   %s\nICE       %d/%d\nRESEARCH  %s\nREP       %d%%\nEXPOSURE  %d%%\n\nNEXT\n%s", c.Capital, m.engine.CorporationGrossRate(m.state), c.Compute, c.ICE, c.ICECapacity, c.Research, c.ReputationBP/100, c.ExposureBP/100, m.corpNextHint())
	}
	return fmt.Sprintf("CREDITS   %s\nRATE      +%d/s compute\nCOMPUTE   %s\nBOTS      %d/%d\nDATA      %s/%d\nHEAT      %d%%\n\nNEXT\n%s", m.state.Resources.Credits, m.engine.ComputeRate(m.state), m.state.Resources.Compute, m.state.Resources.Bots, m.state.Resources.BotCapacity, m.state.Resources.Data, m.state.Resources.DataCapacity, m.state.HeatBP/100, m.nextHint())
}

func (m Model) workspaceQueuePanel() string {
	if m.state.Faction == game.Corporation {
		return fmt.Sprintf("ASSETS\n%s\n\n%s\n%s", m.corpAssetSummary(), m.corpMaintenanceSummary(), m.corpIncursionSummary())
	}
	return fmt.Sprintf("RECON\n%s\n\nFABRICATION\n%s\n\nAUTOMATION\n%s", m.reconLine(), fabricationStatus(m.state), m.automationSummary())
}

func fabricationStatus(s game.State) string {
	if s.Fabrication == nil {
		return "idle"
	}
	return fmt.Sprintf("%d bot(s), %d tick(s)", s.Fabrication.Quantity, s.Fabrication.RemainingTicks)
}

func (m Model) workspaceSelectedPanel() string {
	if m.state.Faction == game.Corporation {
		if m.state.ActiveBattle != nil {
			return fmt.Sprintf("INCURSION\n%s\nBOTS %d\nICE %d\nINTEGRITY %d", m.state.ActiveBattle.TargetID, m.state.ActiveBattle.LiveBots, m.state.ActiveBattle.DefenderICE, m.state.ActiveBattle.LayerIntegrity)
		}
		return fmt.Sprintf("MARKET\n%s\n\n%s", m.corpMarketSummary(), m.corpAssetDetails())
	}
	if m.screen == "targets" || m.screen == "preflight" {
		return m.workspaceInspector()
	}
	if m.screen == "upgrades" && len(m.engine.Catalog.Upgrades) > 0 {
		return m.workspaceInspector()
	}
	return fmt.Sprintf("RUNNER\n%s\n\n%s", m.automationSummary(), m.reconLine())
}

func (m Model) workspaceLogPanel() string {
	if len(m.state.EventLog) == 0 {
		return "No events yet.\n\nActions and simulation events will appear here."
	}
	events := recentEvents(m.state.EventLog, 5)
	var b strings.Builder
	for _, event := range events {
		b.WriteString(fmt.Sprintf("T+%d  %-18s %s\n", event.Tick, event.Type, event.Message))
	}
	return strings.TrimRight(b.String(), "\n")
}

func recentEvents(events []game.Event, limit int) []game.Event {
	if limit <= 0 || len(events) <= limit {
		return events
	}
	return events[len(events)-limit:]
}

func (m Model) workspaceResourceRail(width int, accent, secondary lipgloss.Style) string {
	if m.state.Faction == game.Corporation && m.state.Corp != nil {
		c := m.state.Corp
		return workspaceBox("NETRISE // CORPORATION", fmt.Sprintf("CAPITAL %s   COMPUTE %s   ICE %d/%d   REP %d%%   EXPOSURE %d%%   TICK %d", c.Capital, c.Compute, c.ICE, c.ICECapacity, c.ReputationBP/100, c.ExposureBP/100, m.state.LogicalTick), width, 3, false, accent)
	}
	return workspaceBox("NETRISE // RUNNER", fmt.Sprintf("CREDITS %s   COMPUTE %s (+%d/s)   BOTS %d/%d   DATA %s/%d   HEAT %d%%   TICK %d", m.state.Resources.Credits, m.state.Resources.Compute, m.engine.ComputeRate(m.state), m.state.Resources.Bots, m.state.Resources.BotCapacity, m.state.Resources.Data, m.state.Resources.DataCapacity, m.state.HeatBP/100, m.state.LogicalTick), width, 3, false, accent)
}

func (m Model) workspaceNavigation() string {
	items := m.workspaceNavEntries()
	var b strings.Builder
	for i, item := range items {
		marker := "  "
		if i == m.navIndex {
			marker = "> "
		}
		b.WriteString(marker + item.label + "\n")
	}
	b.WriteString("\n")
	b.WriteString("h  Progression guide\n")
	b.WriteString("l  Event archive\n")
	b.WriteString("?  Help\n")
	return b.String()
}

type workspaceNavEntry struct{ screen, label string }

func (m Model) workspaceNavEntries() []workspaceNavEntry {
	if m.state.Faction == game.Corporation {
		return []workspaceNavEntry{{"overview", "Overview"}, {"corp-report", "Portfolio"}, {"battle", "Security"}, {"research", "Research"}, {"corp-report", "Markets"}, {"automation", "Policies"}, {"archive", "Archive"}}
	}
	return []workspaceNavEntry{{"overview", "Overview"}, {"targets", "Operations"}, {"targets", "Targets"}, {"upgrades", "Upgrades"}, {"research", "Research"}, {"automation", "Automation"}, {"archive", "Archive"}}
}

func (m *Model) navigateWorkspace(key string) {
	items := m.workspaceNavEntries()
	if len(items) == 0 {
		return
	}
	switch key {
	case "up":
		m.navIndex = (m.navIndex + len(items) - 1) % len(items)
	case "down":
		m.navIndex = (m.navIndex + 1) % len(items)
	case "enter":
		m.screen = items[m.navIndex].screen
		return
	case "1", "2", "3", "4", "5", "6":
		index := int(key[0] - '1')
		if index >= len(items) {
			return
		}
		m.navIndex = index
		m.screen = items[index].screen
	default:
		return
	}
	// Navigation movement previews the selected destination, matching the
	// focused-list behavior of lazygit and lazydocker.
	m.screen = items[m.navIndex].screen
	if items[m.navIndex].label == "Operations" || items[m.navIndex].label == "Targets" {
		m.screen = "targets"
	}
	if items[m.navIndex].label == "Security" {
		m.screen = "corp-report"
	}
}
func (m Model) workspaceTitle() string {
	switch m.screen {
	case "overview":
		return "OVERVIEW"
	case "targets", "preflight", "battle", "result":
		return "OPERATIONS"
	case "upgrades":
		return "UPGRADES"
	case "research":
		return "RESEARCH"
	case "automation":
		return "AUTOMATION"
	case "corp-report":
		return "CORPORATION REPORT"
	case "archive":
		return "EVENT ARCHIVE"
	case "help":
		return "HELP"
	case "tutorial":
		return "PROGRESSION GUIDE"
	default:
		return strings.ToUpper(m.screen)
	}
}

func (m Model) workspaceMainBody() string {
	var body string
	switch m.screen {
	case "overview":
		if m.state.Faction == game.Corporation {
			body = m.workspaceCorpOverview()
			break
		}
		body = m.workspaceRunnerOverview()
	case "targets":
		body = m.targetsView()
	case "preflight":
		body = m.preflightView()
	case "battle":
		body = m.battleView()
	case "result":
		body = m.resultView()
	case "upgrades":
		body = m.upgradesView()
	case "research":
		body = m.researchView()
	case "automation":
		if m.state.Faction == game.Corporation {
			body = m.corpMaintenanceView()
			break
		}
		body = m.automationView()
	case "corp-report":
		body = m.corpReportView()
	case "archive":
		body = m.archiveView()
	case "help":
		body = m.helpView()
	case "tutorial":
		body = m.tutorialView()
	case "prestige":
		body = m.prestigeView()
	case "restructure":
		body = m.restructureView()
	default:
		body = "No view selected.\n\nUse the navigation panel to choose a view."
	}
	return cleanWorkspaceBody(body)
}

func cleanWorkspaceBody(body string) string {
	lines := strings.Split(body, "\n")
	if len(lines) > 0 && strings.HasPrefix(lines[0], "NETRISE // ") {
		lines = lines[1:]
		if len(lines) > 0 && lines[0] == "" {
			lines = lines[1:]
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) workspaceRunnerOverview() string {
	return fmt.Sprintf("ECONOMY\n\nCREDITS       %s\nCOMPUTE       %s (+%d/s)\nBOTS          %d / %d\nDATA          %s / %d\nHEAT          %d%%\n\nOPERATIONS\n%s\n\nPROGRESSION\n%s", m.state.Resources.Credits, m.state.Resources.Compute, m.engine.ComputeRate(m.state), m.state.Resources.Bots, m.state.Resources.BotCapacity, m.state.Resources.Data, m.state.Resources.DataCapacity, m.state.HeatBP/100, m.reconLine()+"\n"+m.automationSummary(), m.progressionSummary())
}

func (m Model) workspaceCorpOverview() string {
	return fmt.Sprintf("PORTFOLIO\n\nCAPITAL       %s\nCAPITAL/TICK  +%d\nCOMPUTE       %s\nICE           %d / %d\nREPUTATION    %d%%\nEXPOSURE      %d%%\n\nASSETS\n%s\n\nPROGRESSION\n%s", m.state.Corp.Capital, m.engine.CorporationGrossRate(m.state), m.state.Corp.Compute, m.state.Corp.ICE, m.state.Corp.ICECapacity, m.state.Corp.ReputationBP/100, m.state.Corp.ExposureBP/100, m.corpAssetSummary(), m.corpNextHint())
}

func (m Model) workspaceInspector() string {
	if m.state.Faction == game.Corporation {
		if m.state.ActiveBattle != nil {
			return fmt.Sprintf("ACTIVE INCURSION\n\nTARGET: %s\nBOTS: %d\nICE: %d\nINTEGRITY: %d\n\n[e] deploy reserve ICE\n[x] isolate asset\n\nThe next decision is shown in the action bar.", m.state.ActiveBattle.TargetID, m.state.ActiveBattle.LiveBots, m.state.ActiveBattle.DefenderICE, m.state.ActiveBattle.LayerIntegrity)
		}
		return fmt.Sprintf("CORPORATE STATUS\n\n%s\n\nNEXT MARKET\n%s\n\nMAINTENANCE\n%s", m.corpAssetDetails(), m.corpMarketSummary(), m.corpMaintenanceSummary())
	}
	if m.state.ActiveBattle != nil {
		return fmt.Sprintf("ACTIVE BREACH\n\nTARGET: %s\nLAYER: %d\nBOTS: %d\nICE: %d\nTRACE: %d%%\n\n[space] pause\n[1/2/4] speed\n[r] reinforce\n[w] withdraw", m.state.ActiveBattle.TargetID, m.state.ActiveBattle.LayerIndex+1, m.state.ActiveBattle.LiveBots, m.state.ActiveBattle.DefenderICE, m.state.ActiveBattle.TraceBP/100)
	}
	if m.screen == "targets" || m.screen == "preflight" {
		if len(m.engine.Catalog.Targets) == 0 {
			return "TARGET INSPECTOR\n\nNo targets in catalog."
		}
		t := m.engine.Catalog.Targets[m.selectedTarget]
		intel := targetIntel(m.state, t.ID)
		return fmt.Sprintf("TARGET INSPECTOR\n\n%s\n%s\n\nINTEL: %d%% (%s)\nICE: %s\nLOOT: %s\nACCESS: %s\nCOOLDOWN: %s\n\n[i] recon\n[enter] preflight", t.Name, t.Corporation, intel, intelConfidence(intel), targetICESummary(t, intel), targetLootSummary(t, intel), targetAccessLabel(m.state, t.ID), targetCooldownLabel(m.state, t.ID))
	}
	if m.screen == "upgrades" && len(m.engine.Catalog.Upgrades) > 0 {
		u := m.engine.Catalog.Upgrades[m.selectedUpgrade]
		effect := upgradeEffectText(u.Effects)
		if effect == "" {
			effect = "No numeric modifier; unlocks a new operation."
		}
		state := "AVAILABLE"
		if hasUpgrade(m.state, u.ID) {
			state = "INSTALLED"
		} else if m.state.Resources.Credits < mathx.New(u.Cost) {
			state = fmt.Sprintf("NEED %d CR", u.Cost)
		}
		return fmt.Sprintf("UPGRADE INSPECTOR\n\n%s\n%s\n\nCOST: %d credits\nSTATUS: %s\nEFFECT: %s\n\n[enter] purchase\n[up/down] select", u.Name, u.Description, u.Cost, state, effect)
	}
	if m.screen == "research" && len(m.engine.Catalog.Research) > 0 {
		n := m.engine.Catalog.Research[0]
		if id := m.selectedResearchIDForDisplay(); id != "" {
			for _, candidate := range m.engine.Catalog.Research {
				if candidate.ID == id {
					n = candidate
					break
				}
			}
		}
		return fmt.Sprintf("RESEARCH INSPECTOR\n\n%s\n%s\n\nCOST: %d data\nPREREQUISITES: %s\nEFFECT: %s\n\n[enter] buy available node", n.Name, n.Description, m.engine.ResearchCost(m.state, n.CostData), strings.Join(n.Prerequisites, ", "), researchEffectText(n.Effects))
	}
	return fmt.Sprintf("RUNNER STATUS\n\n%s\n\nNEXT\n%s\n\nUse the navigation panel to keep the overview visible while inspecting an operation.", m.automationSummary(), m.nextHint())
}

func (m Model) workspaceActions() string {
	if m.state.ActiveBattle != nil {
		if m.state.Faction == game.Corporation {
			return "[e] deploy ICE   [x] isolate asset   [q] quit"
		}
		return "[space] pause   [1/2/4] speed   [r] reinforce once   [w] withdraw   [q] quit"
	}
	if m.state.Faction == game.Corporation {
		return "[b] hosting   [s] security   [a] archive   [i] ICE   [d] R&D   [m] market   [A] policy   [q] quit"
	}
	return "[c] contract   [b] rig   [u] compiler   [f] bot   [a] breach   [t] targets   [g] upgrades   [q] quit"
}

func workspaceBox(title, body string, width, height int, focused bool, style lipgloss.Style) string {
	if width < 18 {
		width = 18
	}
	if height < 3 {
		height = 3
	}
	innerWidth := width - 4
	innerHeight := height - 2
	if focused {
		title = "* " + title
	}
	lines := strings.Split(wrapTerminalContent(stripANSI(body), innerWidth), "\n")
	if len(lines) > innerHeight {
		lines = lines[:innerHeight]
	}
	for len(lines) < innerHeight {
		lines = append(lines, "")
	}
	var b strings.Builder
	b.WriteString("+-- " + title + " " + strings.Repeat("-", maxInt(0, width-len(title)-6)) + "+\n")
	for _, line := range lines {
		if len([]rune(line)) > innerWidth {
			line = string([]rune(line)[:innerWidth])
		}
		b.WriteString("| " + line + strings.Repeat(" ", maxInt(0, innerWidth-len([]rune(line)))) + " |\n")
	}
	b.WriteString("+" + strings.Repeat("-", width-2) + "+")
	return style.Render(b.String())
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
