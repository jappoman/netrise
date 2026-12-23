package tui

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jappoman/netrise/internal/game"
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
	leftWidth := 19
	rightWidth := 29
	centerWidth := width - leftWidth - rightWidth - 4
	if centerWidth < 42 {
		centerWidth = 42
	}
	contentHeight := height - 6
	if contentHeight < 12 {
		contentHeight = 12
	}

	resource := m.workspaceResourceRail(width, accent, secondary)
	navigation := workspaceBox("NAVIGATION", m.workspaceNavigation(), leftWidth, contentHeight, m.focusPanel == focusNavigation, secondary)
	main := workspaceBox(m.workspaceTitle(), m.workspaceMainBody(), centerWidth, contentHeight, m.focusPanel == focusMain, accent)
	inspector := workspaceBox("INSPECTOR", m.workspaceInspector(), rightWidth, contentHeight, m.focusPanel == focusInspector, secondary)
	columns := lipgloss.JoinHorizontal(lipgloss.Top, navigation, main, inspector)

	status := m.status
	if status == "" {
		status = "SYSTEM READY // deterministic simulation online"
	}
	actions := m.workspaceActions()
	footer := warning.Render("NEXT: ") + muted.Render(m.nextHint()) + "\n" + muted.Render(status) + "\n" + tuiRail("CLICK [key] ACTIONS   TAB focus   1 overview   2 operations   3 upgrades   4 research   5 automation   6 archive   ? help   q quit\n"+actions, width)
	return resource + "\n" + columns + "\n" + footer
}

func (m Model) workspaceResourceRail(width int, accent, secondary lipgloss.Style) string {
	if m.state.Faction == game.Corporation && m.state.Corp != nil {
		c := m.state.Corp
		return workspaceBox("NETRISE // CORPORATION", fmt.Sprintf("CAPITAL %s   COMPUTE %s   ICE %d/%d   REP %d%%   EXPOSURE %d%%   TICK %d", c.Capital, c.Compute, c.ICE, c.ICECapacity, c.ReputationBP/100, c.ExposureBP/100, m.state.LogicalTick), width, 3, false, accent)
	}
	return workspaceBox("NETRISE // RUNNER", fmt.Sprintf("CREDITS %s   COMPUTE %s (+%d/s)   BOTS %d/%d   DATA %s/%d   HEAT %d%%   TICK %d", m.state.Resources.Credits, m.state.Resources.Compute, m.engine.ComputeRate(m.state), m.state.Resources.Bots, m.state.Resources.BotCapacity, m.state.Resources.Data, m.state.Resources.DataCapacity, m.state.HeatBP/100, m.state.LogicalTick), width, 3, false, accent)
}

func (m Model) workspaceNavigation() string {
	items := []struct{ screen, label string }{{"overview", "Overview"}}
	if m.state.Faction == game.Corporation {
		items = append(items, struct{ screen, label string }{"corp-report", "Portfolio"}, struct{ screen, label string }{"battle", "Security"}, struct{ screen, label string }{"research", "Research"}, struct{ screen, label string }{"corp-report", "Markets"}, struct{ screen, label string }{"automation", "Policies"}, struct{ screen, label string }{"archive", "Archive"})
	} else {
		items = append(items, struct{ screen, label string }{"targets", "Operations"}, struct{ screen, label string }{"targets", "Targets"}, struct{ screen, label string }{"upgrades", "Upgrades"}, struct{ screen, label string }{"research", "Research"}, struct{ screen, label string }{"automation", "Automation"}, struct{ screen, label string }{"archive", "Archive"})
	}
	var b strings.Builder
	for _, item := range items {
		marker := "  "
		if item.screen == m.screen || (item.label == "Operations" && (m.screen == "preflight" || m.screen == "battle" || m.screen == "result")) {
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

func (m *Model) navigateWorkspace(key string) bool {
	if m.state.Faction == game.Corporation {
		switch key {
		case "1":
			m.screen = "overview"
		case "2":
			m.screen = "corp-report"
		case "3":
			m.screen = "battle"
		case "4":
			m.screen = "research"
		case "5":
			m.screen = "automation"
		case "6":
			m.screen = "archive"
		default:
			return false
		}
	} else {
		switch key {
		case "1":
			m.screen = "overview"
		case "2", "3":
			m.screen = "targets"
		case "4":
			m.screen = "upgrades"
		case "5":
			m.screen = "research"
		case "6":
			m.screen = "automation"
		default:
			return false
		}
	}
	return true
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
		return "TARGET INSPECTOR\n\nSelect a target in Operations.\n\nIntel replaces uncertainty with a better estimate of ICE and loot.\n\n[i] start recon\n[enter] preflight"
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
