package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jappoman/netrise/internal/game"
)

func (m *Model) focusWorkspace(id int) {
	m.focusPanel = id
	if id == panelMain || id == panelLog {
		return
	}
	m.detailPanel, m.mainOffset = id, 0
	switch id {
	case panelStatus:
		m.screen = "overview"
	case panelEconomy:
		m.screen = "upgrades"
		if m.economyTab == economyHardware {
			m.screen = "hardware"
		}
		if m.state.Corp != nil {
			m.screen = "assets"
		}
	case panelTargets:
		m.screen = "targets"
		if m.state.Corp != nil {
			m.screen = "markets"
		}
	case panelResearch:
		m.screen = "research"
	case panelAutomation:
		m.screen = "automation"
		m.syncCorporationPolicyValue()
	}
}

func (m *Model) updateWorkspaceKey(key string) tea.Cmd {
	if key == "q" || key == "ctrl+c" {
		m.saveNow()
		return tea.Quit
	}
	if key == "tab" || key == "shift+tab" {
		order := []int{panelStatus, panelEconomy, panelTargets, panelResearch, panelAutomation, panelMain, panelLog}
		index := 0
		for i, id := range order {
			if id == m.focusPanel {
				index = i
				break
			}
		}
		delta := 1
		if key == "shift+tab" {
			delta = len(order) - 1
		}
		m.focusWorkspace(order[(index+delta)%len(order)])
		return nil
	}
	// Doctrine and playback digits are local to the main panel. Elsewhere
	// numeric keys always match the panel numbers drawn in the border titles.
	if m.focusPanel == panelMain && m.screen == "battle" {
		if key == "1" || key == "2" || key == "4" {
			m.playbackSpeed = int64(key[0] - '0')
			return nil
		}
	}
	if m.focusPanel == panelMain && m.screen == "preflight" {
		switch key {
		case "1":
			m.doctrine = game.Balanced
			return nil
		case "2":
			m.doctrine = game.Stealth
			return nil
		case "3":
			m.doctrine = game.Overload
			return nil
		case "+", "right":
			m.commitmentPct = nextCommitment(m.commitmentPct)
			return nil
		case "-", "left":
			m.commitmentPct = previousCommitment(m.commitmentPct)
			return nil
		}
	}
	if len(key) == 1 && key[0] >= '0' && key[0] <= '6' {
		m.focusWorkspace(int(key[0] - '0'))
		return nil
	}
	if key == "space" && m.state.ActiveBattle != nil {
		m.paused = !m.paused
		m.setStatus(m.playbackStatus(), false)
		return nil
	}
	if key == "esc" {
		m.focusWorkspace(m.detailPanel)
		return nil
	}
	if key == "?" || key == "h" || key == "S" || key == "p" || key == "v" {
		screen := map[string]string{"?": "help", "h": "tutorial", "S": "settings", "p": "prestige", "v": "corp-report"}[key]
		if key == "p" && m.state.Corp != nil {
			screen = "restructure"
		}
		if key == "v" && m.state.Corp == nil {
			return nil
		}
		m.screen, m.focusPanel, m.mainOffset = screen, panelMain, 0
		return nil
	}
	if key == "g" && m.state.Corp == nil {
		m.economyTab = economyUpgrades
		m.focusWorkspace(panelEconomy)
		return nil
	}
	if key == "t" && m.state.Corp == nil {
		m.focusWorkspace(panelTargets)
		return nil
	}
	if key == "y" {
		m.focusWorkspace(panelResearch)
		return nil
	}
	if key == "A" {
		m.focusWorkspace(panelAutomation)
		return nil
	}
	if key == "o" {
		m.focusWorkspace(panelStatus)
		return nil
	}
	if key == "l" {
		m.focusPanel, m.screen, m.mainOffset = panelLog, "archive", 0
		return nil
	}
	if (key == "[" || key == "]" || key == "H" || key == "left" || key == "right") && m.focusPanel == panelEconomy && m.state.Corp == nil {
		delta := 1
		if key == "[" || key == "left" {
			delta = 2
		}
		m.economyTab = (m.economyTab + delta) % 3
		m.focusWorkspace(panelEconomy)
		return nil
	}
	if (key == "+" || key == "-" || key == "right" || key == "left") && m.focusPanel == panelAutomation {
		increase := key == "+" || key == "right"
		if m.state.Corp != nil && m.automationPolicy == 2 {
			if increase {
				m.automationBudget = nextComputeReserve(m.automationBudget)
			} else {
				m.automationBudget = previousComputeReserve(m.automationBudget)
			}
		} else if increase {
			m.automationBudget = nextAutomationBudget(m.automationBudget)
		} else {
			m.automationBudget = previousAutomationBudget(m.automationBudget)
		}
		return nil
	}
	if key == "up" || key == "k" || key == "down" || key == "j" || key == "pgup" || key == "pgdown" {
		delta := 1
		if key == "up" || key == "k" || key == "pgup" {
			delta = -1
		}
		if key == "pgup" || key == "pgdown" {
			delta *= 5
		}
		m.moveWorkspaceSelection(delta)
		return nil
	}
	if key == "right" {
		m.focusPanel = panelMain
		return nil
	}
	if key == "left" {
		m.focusWorkspace(m.detailPanel)
		return nil
	}
	if key == "enter" {
		m.activateWorkspaceSelection()
		return nil
	}
	command := game.Command{}
	corp := m.state.Corp != nil
	switch key {
	case "c":
		if !corp {
			command.Kind = game.CollectContract
		}
	case "u":
		if !corp {
			command = game.Command{Kind: game.BuyUpgrade, ID: "secondhand_compiler"}
		}
	case "f":
		if !corp {
			command = game.Command{Kind: game.QueueFabrication, Quantity: 1}
		}
	case "b":
		command = game.Command{Kind: game.BuyGenerator, ID: "salvaged_rig"}
		if corp {
			command = game.Command{Kind: game.CorpBuildAsset, ID: "transit_hosting"}
		}
	case "s":
		if corp {
			command = game.Command{Kind: game.CorpBuildAsset, ID: "security_desk"}
		}
	case "a":
		if corp {
			command = game.Command{Kind: game.CorpBuildAsset, ID: "archive_server"}
		} else {
			m.focusWorkspace(panelTargets)
			m.activateWorkspaceSelection()
		}
	case "i":
		if corp {
			command = game.Command{Kind: game.CorpBuyICE, Quantity: 1}
		} else if len(m.engine.Catalog.Targets) > 0 {
			command = game.Command{Kind: game.StartRecon, ID: m.engine.Catalog.Targets[m.selectedTarget].ID}
		}
	case "r":
		if corp {
			command = game.Command{Kind: game.CorpRepairAsset, ID: m.corpRepairTargetID(), Quantity: 10}
		} else {
			command = game.Command{Kind: game.ReinforceBattle, Quantity: 1}
		}
	case "w":
		if !corp {
			command.Kind = game.WithdrawBattle
		}
	case "e":
		if corp {
			command = game.Command{Kind: game.CorpDeployICE, Quantity: 1}
		}
	case "x":
		if corp {
			command = game.Command{Kind: game.CorpIsolateAsset, ID: m.corpIsolationTargetID()}
		}
	case "d":
		if corp {
			command.Kind = game.CorpRunResearch
		}
	case "m":
		if corp {
			command.Kind = game.CorpExpandMarket
		}
	case "M":
		if corp {
			command.Kind = game.CorpEnableMaintenance
		}
	}
	if command.Kind != "" {
		m.applyCommand(command)
		m.logOffset = 0
	}
	return nil
}

func (m *Model) moveWorkspaceSelection(delta int) {
	if m.focusPanel == panelMain {
		_, body := m.workspaceDetail()
		r := m.workspaceLayout().rects[panelMain]
		total := len(strings.Split(ansi.Wrap(body, r.width-2, ""), "\n"))
		m.mainOffset = min(max(0, m.mainOffset+delta), max(0, total-r.height+2))
		return
	}
	if m.focusPanel == panelLog {
		r := m.workspaceLayout().rects[panelLog]
		total := len(m.workspaceLogRows(r.width - 2))
		m.logOffset = min(max(0, m.logOffset-delta), max(0, total-r.height+2))
		return
	}
	_, rows, selected := m.workspaceList(m.focusPanel)
	selected = min(max(0, selected+delta), max(0, len(rows)-1))
	m.setWorkspaceSelection(m.focusPanel, selected)
	m.mainOffset = 0
}

func (m *Model) setWorkspaceSelection(id, selected int) {
	switch id {
	case panelEconomy:
		if m.state.Corp != nil {
			m.selectedAsset = selected
		} else if m.economyTab == economyHardware {
			m.selectedGenerator = selected
		} else if m.economyTab == economyInstalled {
			m.selectedInstalled = selected
		} else {
			m.selectedUpgrade = selected
		}
	case panelTargets:
		if m.state.Corp != nil {
			m.selectedMarket = selected
		} else {
			m.selectedTarget = selected
		}
	case panelResearch:
		if m.state.Corp != nil {
			m.selectedCorpResearch = selected
		} else {
			m.selectedResearch = selected
		}
	case panelAutomation:
		m.automationPolicy = selected
		m.syncCorporationPolicyValue()
	}
}

func (m *Model) activateWorkspaceSelection() {
	if m.focusPanel == panelMain {
		switch m.screen {
		case "preflight":
			if len(m.engine.Catalog.Targets) > 0 {
				m.applyCommand(game.Command{Kind: game.StartBattle, ID: m.engine.Catalog.Targets[m.selectedTarget].ID, Quantity: commitmentBots(m.state.Resources.Bots, m.commitmentPct), Doctrine: m.doctrine})
			}
		case "result":
			m.focusWorkspace(panelStatus)
		case "prestige":
			before := m.state.PrestigeCount
			m.applyCommand(game.Command{Kind: game.IdentityBurn})
			if m.state.PrestigeCount > before {
				m.focusWorkspace(panelStatus)
			}
		case "restructure":
			before := m.state.PrestigeCount
			m.applyCommand(game.Command{Kind: game.CorpRestructure})
			if m.state.PrestigeCount > before {
				m.focusWorkspace(panelStatus)
			}
		}
		return
	}
	_, rows, selected := m.workspaceList(m.focusPanel)
	if selected < 0 || selected >= len(rows) {
		return
	}
	switch m.focusPanel {
	case panelEconomy:
		if m.state.Corp != nil {
			m.applyCommand(game.Command{Kind: game.CorpBuildAsset, ID: m.engine.Catalog.CorpAssets[selected].ID})
		} else if m.economyTab == economyHardware {
			m.applyCommand(game.Command{Kind: game.BuyGenerator, ID: m.engine.Catalog.Generators[selected].ID})
		} else if m.economyTab == economyInstalled {
			m.setStatus("Installed inventory is read-only. Its effects are already active.", false)
		} else {
			m.applyCommand(game.Command{Kind: game.BuyUpgrade, ID: m.workspaceUpgrades(false)[selected].ID})
		}
	case panelTargets:
		if m.state.Corp != nil {
			if int64(selected) != m.state.Corp.MarketTier {
				m.setStatus("select the next market tier; secured or later tiers cannot be purchased", true)
				return
			}
			m.applyCommand(game.Command{Kind: game.CorpExpandMarket})
		} else if m.state.ActiveBattle != nil {
			m.screen, m.focusPanel = "battle", panelMain
		} else {
			m.screen, m.focusPanel, m.mainOffset = "preflight", panelMain, 0
		}
	case panelResearch:
		if m.state.Corp != nil {
			m.applyCommand(game.Command{Kind: game.CorpRunResearch})
		} else {
			m.applyCommand(game.Command{Kind: game.BuyResearch, ID: m.workspaceResearchNodes()[selected].ID})
		}
	case panelAutomation:
		m.enableSelectedAutomation()
	}
	if m.state.ActiveBattle != nil {
		m.focusPanel = panelMain
	}
}

type workspaceAction struct{ key, label string }

func (m Model) workspaceActions() []workspaceAction {
	a := []workspaceAction{{"tab", "panels"}, {"?", "help"}, {"q", "quit"}}
	if m.screen == "battle" && m.state.ActiveBattle != nil {
		a = append(a, workspaceAction{"space", "pause"}, workspaceAction{"1/2/4", "speed"})
		if m.state.Corp != nil {
			return append(a, workspaceAction{"e", "ICE"}, workspaceAction{"x", "isolate"})
		}
		return append(a, workspaceAction{"r", "reinforce"}, workspaceAction{"w", "withdraw"})
	}
	if m.screen == "preflight" {
		return append(a, workspaceAction{"+/-", "bots"}, workspaceAction{"1/2/3", "doctrine"}, workspaceAction{"enter", "launch"}, workspaceAction{"esc", "back"})
	}
	switch m.focusPanel {
	case panelStatus:
		if m.state.Corp != nil {
			a = append(a, workspaceAction{"b", "hosting"}, workspaceAction{"s", "security"}, workspaceAction{"i", "ICE"})
		} else {
			a = append(a, workspaceAction{"c", "contract"}, workspaceAction{"u", "compiler"}, workspaceAction{"f", "bot"})
		}
	case panelEconomy:
		a = append(a, workspaceAction{"up/down", "select"})
		if m.state.Corp != nil || m.economyTab != economyInstalled {
			a = append(a, workspaceAction{"enter", "buy"})
		}
		if m.state.Corp == nil {
			a = append(a, workspaceAction{"H", "tabs"})
		}
	case panelTargets:
		a = append(a, workspaceAction{"up/down", "select"}, workspaceAction{"enter", "open"})
		if m.state.Corp == nil {
			a = append(a, workspaceAction{"i", "recon"})
		}
	case panelResearch:
		a = append(a, workspaceAction{"up/down", "select"}, workspaceAction{"enter", "research"})
	case panelAutomation:
		a = append(a, workspaceAction{"up/down", "policy"}, workspaceAction{"+/-", "budget"}, workspaceAction{"enter", "enable"})
	default:
		a = append(a, workspaceAction{"pgup/pgdown", "scroll"}, workspaceAction{"esc", "back"})
	}
	return a
}

func (m Model) workspaceActionLine() string {
	line := ""
	for _, a := range m.workspaceActions() {
		next := fmt.Sprintf("[%s] %s  ", a.key, a.label)
		if ansi.StringWidth(line+next) > m.width {
			break
		}
		line += next
	}
	return fitCells(line, m.width)
}

func (m *Model) updateWorkspaceMouse(msg tea.MouseMsg) tea.Cmd {
	mouse := msg.Mouse()
	_, click := msg.(tea.MouseClickMsg)
	_, wheel := msg.(tea.MouseWheelMsg)
	if !click && !wheel {
		return nil
	}
	l := m.workspaceLayout()
	if click && mouse.Button == tea.MouseLeft && mouse.Y == l.footerY+2 {
		x := 0
		for _, a := range m.workspaceActions() {
			w := ansi.StringWidth(fmt.Sprintf("[%s] %s  ", a.key, a.label))
			if x+w > m.width {
				break
			}
			if mouse.X >= x && mouse.X < x+w {
				key := a.key
				if strings.Contains(key, "/") {
					key = strings.Split(key, "/")[0]
				}
				return m.updateWorkspaceKey(key)
			}
			x += w
		}
	}
	for id, r := range l.rects {
		if !r.contains(mouse.X, mouse.Y) {
			continue
		}
		// Calculate the visible row before focus expansion changes the bounds.
		_, rows, selected := m.workspaceList(id)
		start, _ := listWindow(len(rows), selected, r.height-2)
		m.focusWorkspace(id)
		if wheel {
			delta := 1
			if mouse.Button == tea.MouseWheelUp {
				delta = -1
			}
			m.moveWorkspaceSelection(delta)
		} else if mouse.Button == tea.MouseLeft && id >= panelEconomy && id <= panelAutomation && mouse.Y > r.y && mouse.Y < r.y+r.height-1 {
			index := start + mouse.Y - r.y - 1
			if index < len(rows) {
				m.setWorkspaceSelection(id, index)
			}
		}
		return nil
	}
	return nil
}
