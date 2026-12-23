package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jappoman/netrise/internal/content"
	"github.com/jappoman/netrise/internal/game"
	"github.com/jappoman/netrise/internal/mathx"
	"github.com/jappoman/netrise/internal/save"
	"github.com/jappoman/netrise/internal/sim"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type tickMsg struct{}
type tutorialStep struct {
	Title  string
	Action string
	Done   bool
}

type Model struct {
	state                game.State
	engine               *sim.Engine
	width, height        int
	dataDir              string
	status               string
	statusError          bool
	saveCounter          int64
	screen               string
	selectedTarget       int
	selectedUpgrade      int
	selectedResearch     int
	commitmentPct        int64
	automationPolicy     int
	automationBudget     int64
	doctrine             game.Doctrine
	paused               bool
	playbackSpeed        int64
	archiveOffset        int
	focusPanel           int
	detailPanel          int
	selectedAsset        int
	selectedMarket       int
	selectedGenerator    int
	selectedCorpResearch int
	economyTab           int
	selectedInstalled    int
	mainOffset           int
	logOffset            int
}

const (
	focusNavigation = panelStatus
	focusMain       = panelMain
	focusInspector  = panelLog
)

func New(s game.State, e *sim.Engine, dataDir string) Model {
	return Model{state: s, engine: e, dataDir: dataDir, screen: "overview", doctrine: game.Balanced, commitmentPct: 75, automationBudget: sim.DefaultAutomationBudget, playbackSpeed: 1, focusPanel: panelStatus, detailPanel: panelStatus}
}
func (m Model) Init() tea.Cmd { return tea.Tick(1e9, func(time.Time) tea.Msg { return tickMsg{} }) }
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.MouseMsg:
		if m.wideWorkspace() {
			cmd := m.updateWorkspaceMouse(v)
			return m, cmd
		}
		mouse := v.Mouse()
		if m.screen == "targets" && mouse.Button == tea.MouseLeft {
			row := (mouse.Y - 2) / 2
			if row >= 0 && row < len(m.engine.Catalog.Targets) {
				m.selectedTarget = row
				return m, nil
			}
		}
		if key, ok := m.mouseKey(v); ok {
			keyMsg := tea.Key{Text: key}
			switch key {
			case "up":
				keyMsg.Code = tea.KeyUp
			case "down":
				keyMsg.Code = tea.KeyDown
			case "space":
				keyMsg.Code = tea.KeySpace
			default:
				keyMsg.Code = rune(key[0])
			}
			return m.Update(tea.KeyPressMsg(keyMsg))
		}
		return m, nil
	case tea.KeyMsg:
		if v.String() == "q" || v.String() == "ctrl+c" {
			m.saveNow()
			return m, tea.Quit
		}
		if m.wideWorkspace() {
			cmd := m.updateWorkspaceKey(v.String())
			return m, cmd
		}
		if m.screen == "help" {
			if v.String() == "esc" || v.String() == "o" || v.String() == "?" {
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "battle" {
			switch v.String() {
			case "space":
				m.paused = !m.paused
				if m.paused {
					m.setStatus("battle playback paused", false)
					return m, nil
				}
				m.setStatus(fmt.Sprintf("battle playback resumed at %dx", m.playbackSpeed), false)
				return m, nil
			case "1", "2", "4":
				m.playbackSpeed = int64(v.String()[0] - '0')
				m.setStatus(fmt.Sprintf("playback speed %dx", m.playbackSpeed), false)
				return m, nil
			}
		}
		if v.String() == "?" {
			m.screen = "help"
			return m, nil
		}
		if v.String() == "tab" || v.String() == "shift+tab" {
			if v.String() == "tab" {
				m.focusPanel = (m.focusPanel + 1) % 3
			} else {
				m.focusPanel = (m.focusPanel + 2) % 3
			}
			return m, nil
		}
		if m.screen == "tutorial" {
			if v.String() == "esc" || v.String() == "o" || v.String() == "h" {
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "targets" {
			switch v.String() {
			case "up":
				if m.selectedTarget > 0 {
					m.selectedTarget--
				}
			case "down":
				if m.selectedTarget+1 < len(m.engine.Catalog.Targets) {
					m.selectedTarget++
				}
			case "enter":
				m.screen = "preflight"
			case "i":
				if len(m.engine.Catalog.Targets) > 0 {
					m.applyCommand(game.Command{Kind: game.StartRecon, ID: m.engine.Catalog.Targets[m.selectedTarget].ID})
				}
			case "esc", "o":
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "preflight" {
			switch v.String() {
			case "+", "right":
				m.commitmentPct = nextCommitment(m.commitmentPct)
			case "-", "left":
				m.commitmentPct = previousCommitment(m.commitmentPct)
			case "1":
				m.doctrine = game.Balanced
			case "2":
				m.doctrine = game.Stealth
			case "3":
				m.doctrine = game.Overload
			case "enter":
				if len(m.engine.Catalog.Targets) > 0 {
					target := m.engine.Catalog.Targets[m.selectedTarget]
					m.applyCommand(game.Command{Kind: game.StartBattle, ID: target.ID, Quantity: commitmentBots(m.state.Resources.Bots, m.commitmentPct), Doctrine: m.doctrine})
				}
			case "esc", "t":
				m.screen = "targets"
			}
			return m, nil
		}
		if m.screen == "research" {
			switch v.String() {
			case "up":
				if m.selectedResearch > 0 {
					m.selectedResearch--
				}
			case "down":
				if m.selectedResearch+1 < len(m.engine.Catalog.Research) {
					m.selectedResearch++
				}
			case "enter":
				if id := m.selectedResearchID(); id != "" {
					m.applyCommand(game.Command{Kind: game.BuyResearch, ID: id})
				}
			case "esc", "o":
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "upgrades" {
			switch v.String() {
			case "up":
				if m.selectedUpgrade > 0 {
					m.selectedUpgrade--
				}
			case "down":
				if m.selectedUpgrade+1 < len(m.engine.Catalog.Upgrades) {
					m.selectedUpgrade++
				}
			case "enter":
				if len(m.engine.Catalog.Upgrades) > 0 {
					m.applyCommand(game.Command{Kind: game.BuyUpgrade, ID: m.engine.Catalog.Upgrades[m.selectedUpgrade].ID})
				}
			case "esc", "o":
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "automation" {
			switch v.String() {
			case "up":
				if m.automationPolicy > 0 {
					m.automationPolicy--
					m.syncCorporationPolicyValue()
				}
			case "down":
				if m.automationPolicy < 2 {
					m.automationPolicy++
					m.syncCorporationPolicyValue()
				}
			case "+", "right":
				if m.state.Faction == game.Corporation && m.automationPolicy == 2 {
					m.automationBudget = nextComputeReserve(m.automationBudget)
				} else {
					m.automationBudget = nextAutomationBudget(m.automationBudget)
				}
			case "-", "left":
				if m.state.Faction == game.Corporation && m.automationPolicy == 2 {
					m.automationBudget = previousComputeReserve(m.automationBudget)
				} else {
					m.automationBudget = previousAutomationBudget(m.automationBudget)
				}
			case "enter":
				m.enableSelectedAutomation()
			case "esc", "o":
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "archive" {
			switch v.String() {
			case "up":
				if m.archiveOffset > 0 {
					m.archiveOffset--
				}
			case "down":
				maxOffset := archiveMaxOffset(len(m.state.EventLog))
				if m.archiveOffset < maxOffset {
					m.archiveOffset++
				}
			case "esc", "o":
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "settings" {
			if v.String() == "esc" || v.String() == "o" || v.String() == "S" {
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "prestige" {
			switch v.String() {
			case "enter":
				m.applyCommand(game.Command{Kind: game.IdentityBurn})
				if m.state.PrestigeCount > 0 {
					m.screen = "overview"
				}
			case "esc", "o":
				m.screen = "overview"
			}
			return m, nil
		}
		if m.screen == "restructure" {
			switch v.String() {
			case "enter":
				m.applyCommand(game.Command{Kind: game.CorpRestructure})
				if m.state.PrestigeCount > 0 {
					m.screen = "overview"
				}
			case "esc", "o":
				m.screen = "overview"
			}
			return m, nil
		}
		if v.String() == "t" {
			if m.state.Faction == game.Corporation {
				m.setStatus("targets are Runner operations; use [v] report or [A] policy", true)
				return m, nil
			}
			m.screen = "targets"
			return m, nil
		}
		if v.String() == "o" {
			m.screen = "overview"
			return m, nil
		}
		if v.String() == "y" {
			if m.state.Faction == game.Corporation {
				m.setStatus("research tree is a Runner operation; use [d] R&D or [v] report", true)
				return m, nil
			}
			m.screen = "research"
			return m, nil
		}
		if v.String() == "g" && m.state.Faction == game.Runner {
			m.screen = "upgrades"
			return m, nil
		}
		if v.String() == "l" {
			m.screen = "archive"
			m.archiveOffset = archiveMaxOffset(len(m.state.EventLog))
			return m, nil
		}
		if v.String() == "S" {
			m.screen = "settings"
			return m, nil
		}
		if v.String() == "h" {
			m.screen = "tutorial"
			return m, nil
		}
		if v.String() == "A" {
			m.screen = "automation"
			return m, nil
		}
		if v.String() == "v" && m.state.Faction == game.Corporation {
			m.screen = "corp-report"
			return m, nil
		}
		if v.String() == "p" {
			if m.state.Faction == game.Corporation {
				m.screen = "restructure"
			} else {
				m.screen = "prestige"
			}
			return m, nil
		}
		if m.screen == "result" && v.String() == "enter" {
			m.screen = "overview"
			return m, nil
		}
		var command game.Command
		switch v.String() {
		case "c":
			command = game.Command{Kind: game.CollectContract}
		case "b":
			if m.state.Faction == game.Corporation {
				command = game.Command{Kind: game.CorpBuildAsset, ID: "transit_hosting"}
			} else {
				command = game.Command{Kind: game.BuyGenerator, ID: "salvaged_rig"}
			}
		case "s":
			command = game.Command{Kind: game.CorpBuildAsset, ID: "security_desk"}
		case "a":
			if m.state.Faction == game.Corporation {
				command = game.Command{Kind: game.CorpBuildAsset, ID: "archive_server"}
			} else {
				command = game.Command{Kind: game.StartBattle, ID: "t_01", Quantity: attackCommitment(m.state.Resources.Bots), Doctrine: game.Balanced}
			}
		case "i":
			command = game.Command{Kind: game.CorpBuyICE, Quantity: 1}
		case "e":
			command = game.Command{Kind: game.CorpDeployICE, Quantity: 1}
		case "x":
			if m.state.Faction == game.Corporation {
				command = game.Command{Kind: game.CorpIsolateAsset, ID: m.corpIsolationTargetID()}
			}
		case "d":
			command = game.Command{Kind: game.CorpRunResearch}
		case "m":
			command = game.Command{Kind: game.CorpExpandMarket}
		case "M":
			command = game.Command{Kind: game.CorpEnableMaintenance}
		case "f":
			command = game.Command{Kind: game.QueueFabrication, Quantity: 1}
		case "u":
			command = game.Command{Kind: game.BuyUpgrade, ID: "secondhand_compiler"}
		case "r":
			if m.state.Faction == game.Corporation && m.state.ActiveBattle == nil {
				command = game.Command{Kind: game.CorpRepairAsset, ID: m.corpRepairTargetID(), Quantity: 10}
			} else {
				command = game.Command{Kind: game.ReinforceBattle, Quantity: 1}
			}
		case "w":
			command = game.Command{Kind: game.WithdrawBattle}
		case "C":
			command = game.Command{Kind: game.EnableAutomation, ID: "contracts"}
		case "F":
			command = game.Command{Kind: game.EnableAutomation, ID: "fabrication"}
		case "I":
			command = game.Command{Kind: game.EnableAutomation, ID: "recon", TargetID: "t_01"}
		}
		if command.Kind != "" && !(command.Kind == game.StartBattle && command.Quantity == 0) {
			m.applyCommand(command)
		}
	case tickMsg:
		if m.paused {
			return m, m.Init()
		}
		var events []game.Event
		hadBattle := m.state.ActiveBattle != nil
		if reducedMotion() && m.state.ActiveBattle != nil {
			remaining := m.state.ActiveBattle.TimeLimit - m.state.ActiveBattle.ElapsedTicks
			if remaining < 1 {
				remaining = 1
			}
			for step := int64(0); step < remaining && m.state.ActiveBattle != nil; step++ {
				var stepEvents []game.Event
				m.state, stepEvents, _ = m.engine.Apply(m.state, game.Command{Kind: game.AdvanceTicks, Ticks: 1})
				events = append(events, stepEvents...)
			}
		} else {
			ticks := m.playbackSpeed
			if ticks < 1 {
				ticks = 1
			}
			m.state, events, _ = m.engine.Apply(m.state, game.Command{Kind: game.AdvanceTicks, Ticks: ticks})
		}
		if len(events) > 0 && !m.statusError {
			m.setStatus(events[len(events)-1].Message, false)
		}
		if m.state.ActiveBattle != nil && (!m.wideWorkspace() || !hadBattle) {
			m.screen = "battle"
			if m.wideWorkspace() {
				m.focusPanel, m.mainOffset = panelMain, 0
			}
		}
		if m.state.ActiveBattle == nil && m.state.LastBattle != nil && (m.screen == "battle" || (m.wideWorkspace() && hadBattle)) {
			m.screen = "result"
			m.playbackSpeed = 1
			if m.wideWorkspace() {
				m.focusPanel, m.mainOffset = panelMain, 0
			}
		}
		m.saveCounter++
		if m.saveCounter%10 == 0 {
			m.saveNow()
		}
		return m, m.Init()
	case tea.WindowSizeMsg:
		wasWorkspace := m.wideWorkspace()
		m.width, m.height = v.Width, v.Height
		if wasWorkspace != m.wideWorkspace() {
			m.remapCatalogSelections(wasWorkspace)
		}
		if m.wideWorkspace() {
			m.syncUpgradeSelection()
		}
	}
	return m, nil
}
func (m Model) View() tea.View {
	if m.wideWorkspace() {
		return m.workspaceTerminalView()
	}
	if m.screen == "battle" {
		if m.compact() {
			return m.terminalView(m.compactBattleView())
		}
		return m.terminalView(m.battleView())
	}
	if m.compact() && m.screen == "overview" {
		return m.terminalView(m.compactView())
	}
	if m.screen == "targets" {
		return m.terminalView(m.overlayPanel("TARGETS // SELECT OPERATION", m.targetsView()))
	}
	if m.screen == "preflight" {
		return m.terminalView(m.overlayPanel("PREFLIGHT // REVIEW RISK", m.preflightView()))
	}
	if m.screen == "result" {
		return m.terminalView(m.overlayPanel("RESULT // OPERATION COMPLETE", m.resultView()))
	}
	if m.screen == "research" {
		return m.terminalView(m.overlayPanel("RESEARCH // NEXT CAPABILITY", m.researchView()))
	}
	if m.screen == "upgrades" {
		return m.terminalView(m.overlayPanel("UPGRADES // SPEND CREDITS", m.upgradesView()))
	}
	if m.screen == "automation" {
		if m.state.Faction == game.Corporation {
			return m.terminalView(m.overlayPanel("CORPORATION POLICIES", m.corpMaintenanceView()))
		}
		return m.terminalView(m.overlayPanel("AUTOMATION // SET BUDGET", m.automationView()))
	}
	if m.screen == "corp-report" {
		return m.terminalView(m.overlayPanel("CORPORATION REPORT", m.corpReportView()))
	}
	if m.screen == "archive" {
		return m.terminalView(m.overlayPanel("ARCHIVE // RECENT EVENTS", m.archiveView()))
	}
	if m.screen == "settings" {
		return m.terminalView(m.overlayPanel("SETTINGS // DISPLAY", m.settingsView()))
	}
	if m.screen == "prestige" {
		return m.terminalView(m.overlayPanel("IDENTITY BURN // RESET", m.prestigeView()))
	}
	if m.screen == "restructure" {
		return m.terminalView(m.overlayPanel("RESTRUCTURE // RESET", m.restructureView()))
	}
	if m.screen == "help" {
		return m.terminalView(m.overlayPanel("HELP // CONTROLS", m.helpView()))
	}
	if m.screen == "tutorial" {
		return m.terminalView(m.overlayPanel("PROGRESSION GUIDE", m.tutorialView()))
	}
	if m.state.Faction == game.Corporation {
		return m.terminalView(m.corpOverviewView())
	}
	return m.terminalView(m.runnerOverviewView())
}

func terminalView(content string, widths ...int) tea.View {
	width := 76
	if len(widths) > 0 && widths[0] > 0 && widths[0] < width {
		width = widths[0]
	}
	return renderTerminalView(content, width, 0)
}

func (m Model) terminalView(content string) tea.View {
	width := m.width
	if width <= 0 {
		width = 76
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	return renderTerminalView(content, width, height)
}

func renderTerminalView(content string, width, height int) tea.View {
	if os.Getenv("NETRISE_ASCII") != "" {
		content = strings.Map(func(r rune) rune {
			if r > 127 {
				return '?'
			}
			return r
		}, content)
	}
	content = wrapTerminalContent(content, width)
	content = strings.TrimRight(content, "\n")
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if padding := width - lipgloss.Width(line); padding > 0 {
			lines[i] = line + strings.Repeat(" ", padding)
		}
	}
	if height > 0 {
		for len(lines) < height {
			lines = append(lines, "")
		}
		content = strings.Join(lines, "\n")
	} else {
		content = strings.Join(lines, "\n")
	}
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.BackgroundColor = color.RGBA{R: 8, G: 12, B: 20, A: 255}
	return view
}

// windowView keeps secondary screens inside the same terminal shell. It is a
// deliberately plain ASCII window: the title bar, left/right frame and bottom
// action strip make it obvious that this is an in-place panel, not a new mode.
func (m Model) windowView(title, body string) string {
	width := 76
	if m.width > 0 && m.width < width {
		width = m.width
	}
	inner := width - 4
	if inner < 24 {
		inner = 24
	}
	// The old renderer already supplies the semantic NETRISE title. Move that
	// title into the window bar instead of adding another row to the screen.
	lines := strings.Split(body, "\n")
	if len(lines) > 0 && strings.HasPrefix(lines[0], "NETRISE // ") {
		lines = lines[1:]
		if len(lines) > 0 && lines[0] == "" {
			lines = lines[1:]
		}
	}
	body = strings.Join(lines, "\n")
	topTitle := "+--[ NETRISE // " + title + " ]"
	if len(topTitle) < inner+2 {
		topTitle += strings.Repeat("-", inner+2-len(topTitle))
	}
	if len(topTitle) > inner+4 {
		topTitle = topTitle[:inner+3]
	}
	topTitle += "+"
	lines = strings.Split(wrapTerminalContent(body, inner), "\n")
	var out strings.Builder
	out.WriteString(topTitle)
	out.WriteByte('\n')
	for _, line := range lines {
		out.WriteString("| ")
		out.WriteString(line)
		if padding := inner - len(line); padding > 0 {
			out.WriteString(strings.Repeat(" ", padding))
		}
		out.WriteString(" |\n")
	}
	// Keep the standard 80x24 layout usable. Tall terminals get the complete
	// bottom frame; dense screens retain their own inline action hint instead
	// of being pushed below the visible viewport.
	if m.height >= 28 || len(lines)+3 <= 24 {
		footer := "CLICK [key] ACTIONS  |  arrows: move  enter: apply  esc: close"
		if len(footer) > inner {
			footer = footer[:inner]
		}
		out.WriteString("| ")
		out.WriteString(footer)
		if padding := inner - len(footer); padding > 0 {
			out.WriteString(strings.Repeat(" ", padding))
		}
		out.WriteString(" |\n")
		out.WriteString("+")
		out.WriteString(strings.Repeat("-", inner+2))
		out.WriteString("+")
	}
	return out.String()
}

// overlayPanel keeps the overview alive underneath secondary work. This is
// the interaction model used by mature terminal tools: a focused window is
// opened in-place, rather than turning into a second text menu.
func (m Model) overlayPanel(title, body string) string {
	panel := m.windowView(title, body)
	if m.compact() {
		return panel
	}
	width := m.width
	if width <= 0 {
		width = 76
	}
	base := m.runnerOverviewView()
	if m.state.Faction == game.Corporation {
		base = m.corpOverviewView()
	}
	base = wrapTerminalContent(base, width)
	baseLines := strings.Split(strings.TrimRight(base, "\n"), "\n")
	panelLines := strings.Split(strings.TrimRight(panel, "\n"), "\n")
	panelWidth := 76
	if width < panelWidth {
		panelWidth = width
	}
	x := (width - panelWidth) / 2
	if x < 0 {
		x = 0
	}
	for len(baseLines) < len(panelLines) {
		baseLines = append(baseLines, "")
	}
	for y, panelLine := range panelLines {
		if y >= len(baseLines) {
			break
		}
		under := stripANSI(baseLines[y])
		if padding := width - len([]rune(under)); padding > 0 {
			under += strings.Repeat(" ", padding)
		}
		front := stripANSI(panelLine)
		if len([]rune(front)) > panelWidth {
			front = string([]rune(front)[:panelWidth])
		}
		underRunes := []rune(under)
		frontRunes := []rune(front)
		for len(underRunes) < width {
			underRunes = append(underRunes, ' ')
		}
		copy(underRunes[x:], frontRunes)
		baseLines[y] = string(underRunes)
	}
	return strings.Join(baseLines, "\n")
}

// mouseKey makes the visible action rail and list controls genuine controls,
// while routing the resulting action through the same keyboard command path.
// This keeps mouse and keyboard behavior identical and avoids a second input
// implementation in the TUI.
func (m Model) mouseKey(msg tea.MouseMsg) (string, bool) {
	mouse := msg.Mouse()
	if mouse.Button == tea.MouseWheelUp || mouse.Button == tea.MouseWheelDown {
		if mouse.Button == tea.MouseWheelUp {
			return "up", true
		}
		return "down", true
	}
	if mouse.Button != tea.MouseLeft {
		return "", false
	}
	content := m.View().Content
	content = stripANSI(content)
	lines := strings.Split(content, "\n")
	if mouse.Y < 0 || mouse.Y >= len(lines) {
		return "", false
	}
	line := lines[mouse.Y]
	return actionTokenAt(line, mouse.X)
}

func stripANSI(value string) string {
	var out strings.Builder
	inEscape := false
	for _, r := range value {
		if inEscape {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEscape = false
			}
			continue
		}
		if r == '\x1b' {
			inEscape = true
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func actionTokenAt(line string, x int) (string, bool) {
	if x < 0 {
		return "", false
	}
	for start := 0; start < len(line); {
		open := strings.IndexByte(line[start:], '[')
		if open < 0 {
			return "", false
		}
		open += start
		close := strings.IndexByte(line[open:], ']')
		if close < 0 {
			return "", false
		}
		close += open
		key := line[open+1 : close]
		if key != "" && x >= open {
			next := len(line)
			if following := strings.IndexByte(line[close+1:], '['); following >= 0 {
				next = close + 1 + following
			}
			if x < next {
				if strings.ContainsAny(key, "/,") {
					key = string(key[0])
				}
				if key == "space" {
					return " ", true
				}
				return key, true
			}
		}
		start = close + 1
	}
	return "", false
}

func wrapTerminalContent(content string, width int) string {
	if width <= 0 {
		return content
	}
	input := strings.Split(content, "\n")
	output := make([]string, 0, len(input))
	for _, line := range input {
		if line == "" || strings.Contains(line, "\x1b[") || lipgloss.Width(line) <= width {
			output = append(output, line)
			continue
		}
		words := strings.Fields(line)
		current := ""
		for _, word := range words {
			candidate := word
			if current != "" {
				candidate = current + " " + word
			}
			if current != "" && lipgloss.Width(candidate) > width {
				output = append(output, current)
				current = word
				continue
			}
			current = candidate
		}
		if current != "" {
			output = append(output, current)
		}
	}
	return strings.Join(output, "\n")
}

func terminalTitleStyle() lipgloss.Style {
	style := lipgloss.NewStyle()
	if os.Getenv("NO_COLOR") != "" {
		return style
	}
	if os.Getenv("NETRISE_HIGH_CONTRAST") != "" {
		return style.Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("0"))
	}
	return style.Bold(true).Foreground(lipgloss.Color("42"))
}

// The TUI deliberately uses a small visual vocabulary: one header rail, boxed
// panels and a persistent action rail. Keeping this here (instead of in the
// simulation) makes the monitor-like presentation reusable by every screen and
// keeps the engine completely unaware of terminals.
func tuiTheme() (lipgloss.Style, lipgloss.Style, lipgloss.Style, lipgloss.Style) {
	plain := os.Getenv("NO_COLOR") != ""
	accent := "42"
	secondary := "39"
	warning := "214"
	if os.Getenv("NETRISE_HIGH_CONTRAST") != "" {
		accent, secondary, warning = "15", "15", "15"
	}
	if plain {
		return lipgloss.NewStyle(), lipgloss.NewStyle(), lipgloss.NewStyle(), lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(accent)),
		lipgloss.NewStyle().Foreground(lipgloss.Color(secondary)),
		lipgloss.NewStyle().Foreground(lipgloss.Color(warning)),
		lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
}

func tuiPanel(title, body string, width int, accent lipgloss.Style) string {
	if width < 24 {
		width = 24
	}
	// ASCII borders are intentional: they survive legacy terminals and make
	// byte-width checks predictable on Windows consoles. Color and spacing carry
	// the hierarchy; Unicode is optional decoration, never a dependency.
	border := lipgloss.Border{Top: "-", Bottom: "-", Left: "|", Right: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+"}
	return accent.Border(border).BorderForeground(accent.GetForeground()).Width(width-2).Padding(0, 1).Render(title + "\n" + body)
}

func tuiBar(value, label string, width int) string {
	if width < 8 {
		return value
	}
	filled := width * 3 / 5
	if len(value) > 0 {
		filled = width * 2 / 3
	}
	if filled < 1 {
		filled = 1
	}
	return fmt.Sprintf("%-10s [%s%s] %s", label, strings.Repeat("#", filled), strings.Repeat(".", width-filled), value)
}

func tuiHeader(faction game.Faction, tick int64) string {
	accent, _, _, _ := tuiTheme()
	name := "RUNNER"
	if faction == game.Corporation {
		name = "CORPORATION"
	}
	// Keep secondary text unstyled so ANSI escape sequences cannot make the
	// header exceed the 80-column compatibility budget in legacy terminals.
	return accent.Render("NETRISE") + " // " + name + " OPS    " + fmt.Sprintf("T+%06d", tick)
}

func tuiRail(value string, width int) string {
	accent, _, _, muted := tuiTheme()
	return accent.Render("+- CLICK/KEY ACTIONS >") + " " + muted.Render(wrapActionRail(value, width-22))
}

func (m Model) compact() bool { return m.width > 0 && (m.width < 80 || m.height > 0 && m.height < 24) }

func (m Model) runnerOverviewView() string {
	accent, secondary, warning, muted := tuiTheme()
	width := m.width
	if width <= 0 {
		width = 100
	}
	panelWidth := (width - 5) / 2
	if panelWidth < 30 {
		panelWidth = 30
	}
	battle := "NO ACTIVE BATTLE"
	if m.state.ActiveBattle != nil {
		b := m.state.ActiveBattle
		battle = fmt.Sprintf("BATTLE %s\nLAYER %d | BOTS %d | INTEGRITY %d\nICE %d | TRACE %d%%", b.TargetID, b.LayerIndex+1, b.LiveBots, b.LayerIntegrity, b.DefenderICE, b.TraceBP/100)
	}
	resources := fmt.Sprintf("CREDITS   %s\nCOMPUTE   %s  (+%d/s)\nDATA %s/%d\nBOTS      %d / %d\nHEAT      %d%%", m.state.Resources.Credits, m.state.Resources.Compute, m.engine.ComputeRate(m.state), m.state.Resources.Data, m.state.Resources.DataCapacity, m.state.Resources.Bots, m.state.Resources.BotCapacity, m.state.HeatBP/100)
	resources += "\n" + tuiBar(fmt.Sprintf("%d/%d", m.state.Resources.Bots, m.state.Resources.BotCapacity), "BOT LOAD", panelWidth-18)
	activity := fmt.Sprintf("TICK      %d\n%s\n%s\n%s", m.state.LogicalTick, m.reconLine(), m.automationSummary(), m.offlineLine())
	upper := lipgloss.JoinHorizontal(lipgloss.Top, tuiPanel("ECONOMY", resources, panelWidth, secondary), " ", tuiPanel("ACTIVITY", activity, panelWidth, secondary))
	monitor := tuiPanel("OPERATIONS // LIVE MONITOR", battle+"\n"+m.progressionSummary(), width-2, accent)
	controls := "[c] contract  [b] rig  [u] compiler  [f] bot  [a] breach  [t] targets  [g] upgrades  [A] automation  [y] research  [h] guide  [l] archive  [S] settings  [p] prestige  [q] quit"
	if m.state.ActiveBattle != nil {
		controls = "[space] pause  [1/2/4] speed  [r] reinforce once  [w] withdraw  [q] quit"
	}
	status := m.status
	if status == "" {
		status = "SYSTEM READY // deterministic simulation online"
	}
	return tuiHeader(m.state.Faction, m.state.LogicalTick) + "\n" + upper + "\n" + monitor + "\n" + warning.Render("NEXT: ") + muted.Render(m.nextHint()) + "\n" + muted.Render(status) + "\n" + tuiRail(controls, width-2)
}

func (m Model) progressionSummary() string {
	steps := m.tutorialSteps()
	done := 0
	next := "keep improving the campaign"
	action := "open the progression guide with [h]"
	for _, step := range steps {
		if step.Done {
			done++
			continue
		}
		next = step.Title
		action = step.Action
		break
	}
	return fmt.Sprintf("PROGRESSION %d/%d\nNOW: %s\nDO: %s", done, len(steps), strings.ToUpper(next), action)
}

func (m Model) compactView() string {
	if m.state.Faction == game.Corporation && m.state.Corp != nil {
		controls := "[b] hosting [a] archive [s] security [i] ICE [d] R&D [m] market [M] upkeep [A] policy [r] repair [v] report [l] archive [S] settings [p] restructure [q] quit"
		if m.state.ActiveBattle != nil {
			controls = "[e] deploy ICE [x] isolate asset [q] quit"
		}
		controls = wrapActionRail(controls, m.width)
		return fmt.Sprintf("NETRISE // CORPORATION (COMPACT)\nCAPITAL %s  ICE %d/%d\n%s\n%s\nREP %d%%  EXPOSURE %d%%\nMARKET %s\nTICK %d\n%s\nNEXT: %s\n%s", m.state.Corp.Capital, m.state.Corp.ICE, m.state.Corp.ICECapacity, m.corpMaintenanceSummary(), m.corpIncursionSummary(), m.state.Corp.ReputationBP/100, m.state.Corp.ExposureBP/100, m.corpMarketSummary(), m.state.LogicalTick, compactBattle(m.state), m.corpNextHint(), controls)
	}
	controls := "[c] contract [b] rig [a] breach [t] targets [g] upgrades [A] automation [y] research [h] guide [l] archive [S] settings [p] prestige [q] quit"
	if m.state.ActiveBattle != nil {
		controls = "[r] reinforce [w] withdraw [q] quit"
	}
	controls = wrapActionRail(controls, m.width)
	return fmt.Sprintf("NETRISE // RUNNER (COMPACT)\nCREDITS %s  COMPUTE %s\nDATA %s/%d  BOTS %d/%d\nHEAT %d%%\nTICK %d\n%s\n%s\nNEXT: %s\n%s", m.state.Resources.Credits, m.state.Resources.Compute, m.state.Resources.Data, m.state.Resources.DataCapacity, m.state.Resources.Bots, m.state.Resources.BotCapacity, m.state.HeatBP/100, m.state.LogicalTick, compactBattle(m.state), m.reconLine(), m.nextHint(), controls)
}

func compactBattle(s game.State) string {
	if s.ActiveBattle == nil {
		return "NO ACTIVE BATTLE"
	}
	return fmt.Sprintf("BATTLE %s | bots %d | integrity %d | ICE %d", s.ActiveBattle.TargetID, s.ActiveBattle.LiveBots, s.ActiveBattle.LayerIntegrity, s.ActiveBattle.DefenderICE)
}

func (m Model) compactBattleView() string {
	if m.state.ActiveBattle == nil {
		return "NETRISE // BATTLE\n\nNo active battle.\n[o] overview\nNEXT: return to the overview and choose the next safe action."
	}
	b := m.state.ActiveBattle
	controls := "[space] pause  [1/2/4] speed  [r] reinforce  [w] withdraw  [q] quit"
	if m.state.Faction == game.Corporation {
		controls = "[space] pause  [1/2/4] speed  [e] deploy ICE  [x] isolate asset  [q] quit"
	}
	return fmt.Sprintf("NETRISE // BATTLE\n%s\nLAYER %d | BOTS %d | INTEGRITY %d\nICE %d | TRACE %d%% | TICK %d/%d\nPLAYBACK: %s\n%s\nNEXT: %s", battleTargetName(m.engine, b.TargetID), b.LayerIndex+1, b.LiveBots, b.LayerIntegrity, b.DefenderICE, b.TraceBP/100, b.ElapsedTicks, b.TimeLimit, m.playbackStatus(), controls, m.battleNextHint())
}

func (m Model) battleView() string {
	if m.state.ActiveBattle == nil {
		return "NETRISE // BATTLE PLAYBACK\n\nNo active battle.\n[o] overview\nNEXT: return to the overview and prepare a battle before watching playback."
	}
	b := m.state.ActiveBattle
	target := battleTargetName(m.engine, b.TargetID)
	layers := 0
	for _, candidate := range m.engine.Catalog.Targets {
		if candidate.ID == b.TargetID {
			layers = len(candidate.Layers)
			break
		}
	}
	lines := "NETRISE // BATTLE PLAYBACK\n\n"
	lines += fmt.Sprintf("TARGET: %s\nDOCTRINE: %s\nLAYER: %d/%d\nINTEGRITY: %d\nLIVE BOTS: %d/%d\nDEFENDER ICE: %d\nTRACE: %d%%\nELAPSED: %d/%d ticks\nHEAT: %d%%\n\n", target, b.Doctrine, b.LayerIndex+1, layers, b.LayerIntegrity, b.LiveBots, b.CommittedBots, b.DefenderICE, b.TraceBP/100, b.ElapsedTicks, b.TimeLimit, m.state.HeatBP/100)
	lines += "RECENT EVENTS:\n"
	events := recentBattleEvents(m.state.EventLog)
	if len(events) == 0 {
		lines += "  Battle counters are resolving.\n"
	}
	for _, event := range events {
		lines += fmt.Sprintf("  [t+%d] %s\n", event.Tick, event.Message)
	}
	controls := "[space] pause  [1/2/4] speed  [r] reinforce once  [w] withdraw  [q] quit"
	if m.state.Faction == game.Corporation {
		controls = "[space] pause  [1/2/4] speed  [e] deploy reserve ICE  [q] quit"
	}
	return lines + "\n" + controls + "\nPLAYBACK: " + m.playbackStatus() + "\nNEXT: " + m.battleNextHint()
}

func battleTargetName(engine *sim.Engine, id string) string {
	for _, target := range engine.Catalog.Targets {
		if target.ID == id {
			return target.Name
		}
	}
	return id
}

func recentBattleEvents(events []game.Event) []game.Event {
	filtered := make([]game.Event, 0, 6)
	for _, event := range events {
		switch event.Type {
		case "BattleStarted", "BattleReinforced", "LayerBreached", "BotsLost", "AssetIsolated", "AssetDamaged", "AssetDisabled", "BattleEnded":
			filtered = append(filtered, event)
		}
	}
	if len(filtered) > 6 {
		filtered = filtered[len(filtered)-6:]
	}
	return filtered
}

func (m Model) battleNextHint() string {
	if m.paused {
		return "playback paused; press [space] to resume"
	}
	if m.state.Faction == game.Corporation {
		return "watch exposure; press [e] for reserve ICE or [x] to isolate the highest-value asset"
	}
	return "watch layer integrity; reinforce once if needed or withdraw to save surviving bots"
}

func (m Model) playbackStatus() string {
	if m.paused {
		return "PAUSED"
	}
	return fmt.Sprintf("RUNNING at %dx", m.playbackSpeed)
}

func reducedMotion() bool { return os.Getenv("NETRISE_REDUCED_MOTION") != "" }

func (m Model) targetsView() string {
	lines := "NETRISE // TARGETS\n\nChoose a reachable asset, then press Enter for preflight.\n"
	for i, target := range m.engine.Catalog.Targets {
		marker := "  "
		if i == m.selectedTarget {
			marker = "> "
		}
		reach := "LOCKED"
		if targetAvailable(m.state, target) {
			reach = "REACHABLE"
		}
		if targetCooldown(m.state, target.ID) > 0 {
			reach = "COOLDOWN"
		}
		intel := targetIntel(m.state, target.ID)
		recon := targetReconStatus(m.state, target)
		lines += fmt.Sprintf("%s%-36s %-10s layers:%d\n  %s | intel:%d%% (%s) | ICE:%s | reward:%s | %s | %s\n", marker, target.Name, reach, len(target.Layers), target.Corporation, intel, intelConfidence(intel), targetICESummary(target, intel), targetLootSummary(target, intel), recon, targetAccessLabel(m.state, target.ID))
	}
	return lines + "\n[up/down] select  [i] recon  [enter] preflight  [esc] overview\nNEXT: " + m.targetsNextHint()
}

func (m Model) targetsNextHint() string {
	if containsID(m.state.CompletedTargets, "t_01") && !containsID(m.state.CompletedTargets, "t_02") {
		if m.state.Access["t_01"] > 0 {
			return "launch t_02 before temporary access expires."
		}
		return "access expired; replay t_01 to reopen the adjacent route."
	}
	return "unlock a route, then run recon to replace uncertainty with intel before launch."
}

func (m Model) preflightView() string {
	if len(m.engine.Catalog.Targets) == 0 {
		return "NETRISE // PREFLIGHT\n\nNo targets available.\n[esc] targets"
	}
	target := m.engine.Catalog.Targets[m.selectedTarget]
	intel := int64(0)
	if m.state.Intel != nil {
		intel = m.state.Intel[target.ID]
	}
	commitment := commitmentBots(m.state.Resources.Bots, m.commitmentPct)
	estimatedTicks, estimatedHeat := m.engine.EstimateBattle(m.state, target, m.doctrine, commitment)
	return fmt.Sprintf("NETRISE // PREFLIGHT\n\nTARGET: %s\nROUTE: %s\nINTEL: %d%% (%s)\nESTIMATED ICE: %s\nESTIMATED REWARD: %s\nACCESS: %s\nCOOLDOWN: %s\nLAYERS: %d\nCOMMITMENT: %d bots (%d%%)\nDOCTRINE: %s\nBASELINE: ~%d ticks / max heat %d%%\n\n[+/- or left/right] commitment  [1] balanced  [2] stealth  [3] overload\n[enter] launch  [esc] targets\nNEXT: reserve bots for intervention; review intel confidence, commitment, doctrine and baseline.", target.Name, reachability(targetAvailable(m.state, target)), intel, intelConfidence(intel), targetICESummary(target, intel), targetLootSummary(target, intel), targetAccessLabel(m.state, target.ID), targetCooldownLabel(m.state, target.ID), len(target.Layers), commitment, m.commitmentPct, m.doctrine, estimatedTicks, estimatedHeat/100)
}

func (m Model) reconLine() string {
	if m.state.Recon == nil {
		return "NO ACTIVE RECON"
	}
	return fmt.Sprintf("RECON %s | %d ticks remaining", m.state.Recon.TargetID, m.state.Recon.RemainingTicks)
}

func (m Model) automationSummary() string {
	a := m.state.Automation
	if !a.Contracts && !a.Fabrication && a.ReconTargetID == "" && a.ContractEarned == 0 && a.FabricationSpent == 0 && a.ReconSpent == 0 {
		if !hasUpgrade(m.state, "autodialer") {
			return "AUTOMATION: LOCKED // install Autodialer in [g] upgrades"
		}
		return "AUTOMATION: OFF (press [A] to configure)"
	}
	return fmt.Sprintf("AUTOMATION: contracts %d/%d | fabrication %d/%d | recon %d/%d", a.ContractEarned, effectiveBudget(a.ContractBudget), a.FabricationSpent, effectiveBudget(a.FabricationBudget), a.ReconSpent, effectiveBudget(a.ReconBudget))
}

func (m Model) corpMaintenanceSummary() string {
	if m.state.Corp == nil {
		return "MAINTENANCE: unavailable"
	}
	return fmt.Sprintf("MAINTENANCE: %s %d/%d capital", automationState(m.state.Corp.MaintenanceAuto), m.state.Corp.MaintenanceSpent, effectiveBudget(m.state.Corp.MaintenanceBudget))
}

func (m Model) corpIncursionSummary() string {
	if m.state.Corp == nil {
		return "NPC INCURSION BUDGET: unavailable"
	}
	total := m.state.Corp.IncursionBudget
	if total <= 0 {
		total = 24
	}
	remaining := total - m.state.Corp.IncursionSpent
	if remaining < 0 {
		remaining = 0
	}
	return fmt.Sprintf("NPC INCURSION BUDGET: %d/%d bot commitment remaining", remaining, total)
}

func (m Model) resultView() string {
	r := m.state.LastBattle
	if r == nil {
		return "NETRISE // RESULT\n\nNo completed battle.\n[o] overview\nNEXT: return to the overview and start an operation."
	}
	return fmt.Sprintf("NETRISE // RESULT\n\nTARGET: %s\nOUTCOME: %s\nREASON: %s\nDOCTRINE: %s\nBOTS: %d committed / %d survived / %d lost\nTRACE: %d%%\nHEAT: +%d%% (total %d%%)\nLOOT: %d credits / %d data\nACCESS: %s\nELAPSED: %d ticks\n\nNEXT: %s\n\n[enter] overview  [t] targets", battleTargetName(m.engine, r.TargetID), r.Outcome, battleOutcomeReason(r.Outcome), r.Doctrine, r.CommittedBots, r.Survivors, r.BotsLost, r.TraceBP/100, r.HeatAddedBP/100, r.HeatAfterBP/100, r.CreditsLooted, r.DataLooted, targetAccessLabel(m.state, r.TargetID), r.ElapsedTicks, resultNextHint(r.Outcome))
}

func battleOutcomeReason(outcome string) string {
	switch outcome {
	case "victory":
		return "all security layers breached and loot extracted"
	case "defeat":
		return "countermeasures eliminated the committed bots"
	case "withdrawn":
		return "the Runner withdrew before final resolution"
	case "timeout":
		return "the time limit expired; surviving bots returned"
	case "defended":
		return "the Corporation kept the asset secured"
	case "breach":
		return "the Corporation asset was exposed"
	case "isolated":
		return "the Corporation isolated the asset and contained the incursion"
	default:
		return "battle resolution completed"
	}
}

func resultNextHint(outcome string) string {
	if outcome == "victory" {
		return "review the archive, then inspect the next reachable target"
	}
	if outcome == "isolated" {
		return "review the isolated asset and repair it when integrity or revenue needs recovery"
	}
	return "review the result, recover resources and prepare the next attempt"
}

func (m Model) researchView() string {
	lines := fmt.Sprintf("NETRISE // RESEARCH\n\nDATA: %s / %d capacity\n\n", m.state.Resources.Data, m.state.Resources.DataCapacity)
	start, end := visibleListRange(len(m.engine.Catalog.Research), m.selectedResearch, m.height, 2, 9)
	if len(m.engine.Catalog.Research) > end-start {
		lines += fmt.Sprintf("SHOWING %d-%d/%d\n", start+1, end, len(m.engine.Catalog.Research))
	}
	for _, node := range m.engine.Catalog.Research[start:end] {
		marker := "  "
		if node.ID == m.selectedResearchIDForDisplay() {
			marker = "> "
		}
		state := "LOCKED"
		cost := m.engine.ResearchCost(m.state, node.CostData)
		if hasResearch(m.state, node.ID) {
			state = "COMPLETE"
		} else if researchPrerequisitesMet(m.state, node.Prerequisites) {
			if m.state.Resources.Data.Units() >= cost {
				state = fmt.Sprintf("AVAILABLE (%d data)", cost)
			} else {
				state = fmt.Sprintf("NEED %d DATA", cost-m.state.Resources.Data.Units())
			}
		} else if missing := missingResearchPrerequisites(m.state, node.Prerequisites); missing != "" {
			state = "LOCKED (requires " + missing + ")"
		}
		description := node.Description
		if effects := researchEffectText(node.Effects); effects != "" {
			description += " // " + effects
		}
		lines += fmt.Sprintf("%s%-22s %-18s %s\n  %s\n", marker, node.Name, node.ID, state, description)
	}
	return lines + "\n[up/down] select  [enter] buy selected node  [esc] overview\nNEXT: buy an AVAILABLE node when data and prerequisites are ready."
}

func missingResearchPrerequisites(s game.State, prerequisites []string) string {
	missing := make([]string, 0, len(prerequisites))
	for _, prerequisite := range prerequisites {
		if !hasResearch(s, prerequisite) {
			missing = append(missing, prerequisite)
		}
	}
	return strings.Join(missing, ", ")
}

func (m Model) upgradesView() string {
	lines := fmt.Sprintf("NETRISE // UPGRADES\n\nCREDITS: %s\nSelect an upgrade, review its effect and press Enter to purchase.\n", m.state.Resources.Credits)
	start, end := visibleListRange(len(m.engine.Catalog.Upgrades), m.selectedUpgrade, m.height, 2, 9)
	if len(m.engine.Catalog.Upgrades) > end-start {
		lines += fmt.Sprintf("SHOWING %d-%d/%d\n", start+1, end, len(m.engine.Catalog.Upgrades))
	}
	for i, upgrade := range m.engine.Catalog.Upgrades[start:end] {
		catalogIndex := start + i
		marker := "  "
		if catalogIndex == m.selectedUpgrade {
			marker = "> "
		}
		state := fmt.Sprintf("AVAILABLE (%d CR)", upgrade.Cost)
		if hasUpgrade(m.state, upgrade.ID) {
			state = "INSTALLED"
		} else if m.state.Resources.Credits < mathx.New(upgrade.Cost) {
			state = fmt.Sprintf("NEED %d CR", upgrade.Cost)
		}
		description := upgrade.Description
		if effects := upgradeEffectText(upgrade.Effects); effects != "" {
			description += " // " + effects
		}
		lines += fmt.Sprintf("%s%-22s %-18s\n  %s\n", marker, upgrade.Name, state, description)
	}
	return lines + "\n[up/down] select  [enter] purchase  [esc] overview\nNEXT: install only upgrades you can afford; installed upgrades cannot be repurchased."
}

func visibleListRange(total, selected, height, rowsPerItem, overhead int) (int, int) {
	if total <= 0 {
		return 0, 0
	}
	if selected < 0 {
		selected = 0
	}
	if selected >= total {
		selected = total - 1
	}
	if height <= 0 || rowsPerItem <= 0 {
		return 0, total
	}
	capacity := (height - overhead) / rowsPerItem
	if capacity < 1 || capacity >= total {
		return 0, total
	}
	start := selected - capacity/2
	if start < 0 {
		start = 0
	}
	if start+capacity > total {
		start = total - capacity
	}
	return start, start + capacity
}

func (m Model) automationView() string {
	policies := []string{"contracts", "fabrication", "recon"}
	lines := "NETRISE // AUTOMATION\n\nSelect a safe policy, choose a cumulative credit budget and press Enter.\n"
	for i, policy := range policies {
		marker := "  "
		if i == m.automationPolicy {
			marker = "> "
		}
		state, spent, budget := m.automationPolicyState(policy)
		lines += fmt.Sprintf("%s[%-12s] %-10s %d/%d credits\n", marker, strings.ToUpper(policy), state, spent, budget)
	}
	target := m.state.Automation.ReconTargetID
	if target == "" {
		target = "t_01"
	}
	return lines + fmt.Sprintf("\nSELECTED BUDGET: %d credits\nRECON TARGET: %s\n\n[up/down] policy  [+/- or left/right] budget\n[enter] enable/update  [esc] overview\nNEXT: budgets are cumulative; each policy stops automatically at its cap.", m.automationBudget, target)
}

func (m Model) corpMaintenanceView() string {
	if m.state.Corp == nil {
		return "NETRISE // MAINTENANCE\n\nCorporation state unavailable.\n[esc] overview\nNEXT: return to the overview and reopen the Corporation campaign."
	}
	policies := []string{"maintenance budget", "R&D budget", "compute reserve"}
	selected := policies[m.automationPolicy]
	selectedValue := fmt.Sprintf("%d capital", m.automationBudget)
	if m.automationPolicy == 2 {
		selectedValue = fmt.Sprintf("%d compute", m.automationBudget)
	}
	return fmt.Sprintf("NETRISE // CORPORATION POLICIES\n\n> maintenance: %s | %d/%d capital | reserve %d/%d ICE\n  R&D: %s | %d/%d capital\n  compute reserve: %d units\n\nSELECTED: %s\nVALUE: %s\n\n[up/down] policy  [+/- or left/right] value\n[enter] enable/update  [esc] overview\nNEXT: maintenance and R&D spend only during active play; compute reserve protects capacity for other systems.", automationState(m.state.Corp.MaintenanceAuto), m.state.Corp.MaintenanceSpent, effectiveBudget(m.state.Corp.MaintenanceBudget), m.state.Corp.MaintenanceReserve, m.state.Corp.ICECapacity, automationState(m.state.Corp.ResearchAuto), m.state.Corp.ResearchSpent, effectiveBudget(m.state.Corp.ResearchBudget), m.state.Corp.ComputeReserve, selected, selectedValue)
}

func (m Model) automationPolicyState(policy string) (string, int64, int64) {
	switch policy {
	case "contracts":
		if !hasUpgrade(m.state, "autodialer") {
			return "LOCKED", m.state.Automation.ContractEarned, effectiveBudget(m.state.Automation.ContractBudget)
		}
		return automationState(m.state.Automation.Contracts), m.state.Automation.ContractEarned, effectiveBudget(m.state.Automation.ContractBudget)
	case "fabrication":
		if !hasUpgrade(m.state, "packet_scheduler") {
			return "LOCKED", m.state.Automation.FabricationSpent, effectiveBudget(m.state.Automation.FabricationBudget)
		}
		return automationState(m.state.Automation.Fabrication), m.state.Automation.FabricationSpent, effectiveBudget(m.state.Automation.FabricationBudget)
	default:
		if !hasUpgrade(m.state, "signal_profiler") {
			return "LOCKED", m.state.Automation.ReconSpent, effectiveBudget(m.state.Automation.ReconBudget)
		}
		return automationState(m.state.Automation.ReconTargetID != ""), m.state.Automation.ReconSpent, effectiveBudget(m.state.Automation.ReconBudget)
	}
}

func (m *Model) enableSelectedAutomation() {
	if m.state.Faction == game.Corporation {
		switch m.automationPolicy {
		case 0:
			m.applyCommand(game.Command{Kind: game.CorpEnableMaintenance, Quantity: m.automationBudget})
		case 1:
			m.applyCommand(game.Command{Kind: game.CorpConfigurePolicy, ID: "research", Quantity: m.automationBudget})
		case 2:
			m.applyCommand(game.Command{Kind: game.CorpConfigurePolicy, ID: "compute_reserve", Quantity: m.automationBudget})
		}
		return
	}
	policy := []string{"contracts", "fabrication", "recon"}[m.automationPolicy]
	targetID := ""
	if policy == "recon" {
		targetID = m.state.Automation.ReconTargetID
		if targetID == "" {
			targetID = "t_01"
		}
	}
	command := game.Command{Kind: game.EnableAutomation, ID: policy, Quantity: m.automationBudget, TargetID: targetID}
	m.applyCommand(command)
}

func (m *Model) syncCorporationPolicyValue() {
	if m.state.Corp == nil {
		return
	}
	switch m.automationPolicy {
	case 0:
		m.automationBudget = effectiveBudget(m.state.Corp.MaintenanceBudget)
	case 1:
		m.automationBudget = effectiveBudget(m.state.Corp.ResearchBudget)
	case 2:
		m.automationBudget = m.state.Corp.ComputeReserve
	}
}

func automationState(enabled bool) string {
	if enabled {
		return "ON"
	}
	return "OFF"
}

func effectiveBudget(budget int64) int64 {
	if budget <= 0 {
		return sim.DefaultAutomationBudget
	}
	return budget
}

func nextAutomationBudget(budget int64) int64 {
	for _, option := range []int64{100, 500, 1000, 5000} {
		if option > budget {
			return option
		}
	}
	return 5000
}

func previousAutomationBudget(budget int64) int64 {
	options := []int64{100, 500, 1000, 5000}
	for i := len(options) - 1; i >= 0; i-- {
		if options[i] < budget {
			return options[i]
		}
	}
	return 100
}

func nextComputeReserve(value int64) int64 {
	for _, option := range []int64{0, 1, 2, 5, 10} {
		if option > value {
			return option
		}
	}
	return 10
}

func previousComputeReserve(value int64) int64 {
	options := []int64{0, 1, 2, 5, 10}
	for i := len(options) - 1; i >= 0; i-- {
		if options[i] < value {
			return options[i]
		}
	}
	return 0
}

func researchEffectText(effects content.ResearchEffects) string {
	var parts []string
	if effects.ComputePerSecondBonus > 0 {
		parts = append(parts, fmt.Sprintf("+%d compute/s", effects.ComputePerSecondBonus))
	}
	if effects.AttackBonusPercent > 0 {
		parts = append(parts, fmt.Sprintf("+%d%% breach power", effects.AttackBonusPercent))
	}
	if effects.StealthHeatReductionPercent > 0 {
		parts = append(parts, fmt.Sprintf("-%d%% stealth heat", effects.StealthHeatReductionPercent))
	}
	if effects.AutomationIntervalReduction > 0 {
		parts = append(parts, fmt.Sprintf("automation every %ds faster", effects.AutomationIntervalReduction))
	}
	return strings.Join(parts, ", ")
}

func upgradeEffectText(effects content.UpgradeEffects) string {
	var parts []string
	if effects.ComputePerSecondBonus > 0 {
		parts = append(parts, fmt.Sprintf("+%d compute/s", effects.ComputePerSecondBonus))
	}
	if effects.HeatReductionPercent > 0 {
		parts = append(parts, fmt.Sprintf("-%d%% battle heat", effects.HeatReductionPercent))
	}
	if effects.StealthAttackBonusPercent > 0 {
		parts = append(parts, fmt.Sprintf("+%d%% stealth power", effects.StealthAttackBonusPercent))
	}
	if effects.BotCapacityBonus > 0 {
		parts = append(parts, fmt.Sprintf("+%d bot capacity", effects.BotCapacityBonus))
	}
	if effects.FabricationTicksReduction > 0 {
		parts = append(parts, fmt.Sprintf("-%ds fabrication", effects.FabricationTicksReduction))
	}
	if effects.ReconTicksReduction > 0 {
		parts = append(parts, fmt.Sprintf("-%ds recon", effects.ReconTicksReduction))
	}
	if effects.ResearchDiscountPercent > 0 {
		parts = append(parts, fmt.Sprintf("-%d%% research data", effects.ResearchDiscountPercent))
	}
	return strings.Join(parts, ", ")
}

func (m Model) archiveView() string {
	lines := "NETRISE // EVENT ARCHIVE\n\n"
	start := m.archiveOffset
	maxOffset := archiveMaxOffset(len(m.state.EventLog))
	if start < 0 {
		start = 0
	}
	if start > maxOffset {
		start = maxOffset
	}
	end := start + 12
	if end > len(m.state.EventLog) {
		end = len(m.state.EventLog)
	}
	if len(m.state.EventLog) > 12 {
		lines += fmt.Sprintf("SHOWING %d-%d/%d\n", start+1, end, len(m.state.EventLog))
	}
	for _, event := range m.state.EventLog[start:end] {
		lines += fmt.Sprintf("[t+%d] %s: %s\n", event.Tick, event.Type, event.Message)
	}
	if len(m.state.EventLog) == 0 {
		lines += "No events recorded yet.\n"
	}
	return lines + "\n[up/down] browse  [esc] overview\nNEXT: inspect the archive window, then return to the campaign overview."
}

func archiveMaxOffset(total int) int {
	if total <= 12 {
		return 0
	}
	return total - 12
}

func (m Model) settingsView() string {
	return fmt.Sprintf("NETRISE // SETTINGS\n\nACCESSIBILITY\nNO_COLOR: %s\nHIGH CONTRAST: %s\nREDUCED MOTION: %s\nASCII FALLBACK: %s\n\nThese display preferences are read from the environment when NETRISE starts.\nSet NO_COLOR=1, NETRISE_HIGH_CONTRAST=1, NETRISE_REDUCED_MOTION=1, or NETRISE_ASCII=1 before launching.\nThe simulation remains deterministic and keyboard-only in every mode.\n\n[S/esc] overview\nNEXT: choose a display mode before relaunching, then continue from the campaign overview.", settingStatus("NO_COLOR"), settingStatus("NETRISE_HIGH_CONTRAST"), settingStatus("NETRISE_REDUCED_MOTION"), settingStatus("NETRISE_ASCII"))
}

func settingStatus(name string) string {
	if os.Getenv(name) != "" {
		return "ON"
	}
	return "OFF"
}

func (m Model) helpView() string {
	if m.state.Faction == game.Corporation {
		return "NETRISE // HELP\n\nOBJECTIVE: grow a resilient information business.\n[b] hosting  [a] archive  [s] security desk (+3 ICE capacity)  [i] buy ICE\n[d] R&D  [m] expand market  [M] upkeep  [A] policy  [v] report\n[e] deploy reserve ICE or [x] isolate the highest-value asset during an incursion\n[r] repair the highest-damage asset (1 capital per integrity)\n[h] progression guide  [l] event archive  [S] settings  [p] restructuring  [q] save and quit\n\nRevenue and incursions advance only during active play. The overview shows the finite NPC incursion budget.\n[esc] return\nNEXT: press [esc] to return to the campaign overview and follow its action rail."
	}
	return "NETRISE // HELP\n\nOBJECTIVE: prepare, breach, extract and automate.\n[c] contract  [b] rig  [u] compiler  [f] fabricate  [a] breach\n[t] targets  [g] upgrades  [A] automation  [i] recon  [y] research  [h] guide  [l] archive  [S] settings\n[p] Identity Burn  [r] reinforce  [w] withdraw\n[q] save and quit\n\nBattles are deterministic and resolve on 1-second ticks.\n[esc] return\nNEXT: press [esc] to return to the campaign overview and follow its action rail."
}

func (m Model) tutorialView() string {
	steps := m.tutorialSteps()
	current := len(steps)
	for i, step := range steps {
		if !step.Done {
			current = i
			break
		}
	}
	lines := "NETRISE // PROGRESSION GUIDE\n\n"
	if current == len(steps) {
		lines += "LOOP ESTABLISHED: keep improving the campaign or open the prestige screen.\n\n"
	}
	for i, step := range steps {
		marker := "[ ]"
		state := "LOCKED"
		if step.Done {
			marker, state = "[x]", "DONE"
		} else if i == current {
			marker, state = ">", "NEXT"
		}
		lines += fmt.Sprintf("%s %d. %-28s %-6s\n    %s\n", marker, i+1, step.Title, state, step.Action)
	}
	return lines + "\n[h/esc] overview  [?] help\nNEXT: complete the first NEXT item; the guide updates from the live campaign state."
}

func (m Model) tutorialSteps() []tutorialStep {
	if m.state.Faction == game.Corporation {
		return []tutorialStep{
			{Title: "Build a second client asset", Action: "press [b] to add Transit Hosting", Done: m.state.Corp != nil && len(m.state.Corp.Assets) >= 2},
			{Title: "Invest in security", Action: "press [s] to install a Security Desk (+3 ICE capacity)", Done: m.corpHasAsset("security_desk")},
			{Title: "Expand the archive business", Action: "press [a] to build an Archive Server", Done: m.corpHasAsset("archive_server")},
			{Title: "Fill the reserve ICE rack", Action: "press [i] until ICE reaches capacity", Done: m.state.Corp != nil && m.state.Corp.ICE >= m.state.Corp.ICECapacity},
			{Title: "Survive an active-play incursion", Action: "advance active play and review the battle playback", Done: m.state.LastBattle != nil},
			{Title: "Enable automated maintenance", Action: "press [M] after investing in R&D", Done: m.state.Corp != nil && m.state.Corp.MaintenanceAuto},
		}
	}
	return []tutorialStep{
		{Title: "Install the bot compiler", Action: "collect contracts with [c], then buy it in [g] upgrades", Done: hasUpgrade(m.state, "secondhand_compiler")},
		{Title: "Bring compute online", Action: "press [b] to buy a Salvaged Rig", Done: hasGenerator(m.state, "salvaged_rig")},
		{Title: "Fabricate your first bot", Action: "press [f] when compute and credits are available", Done: m.state.Resources.Bots > 0},
		{Title: "Replace uncertainty with intel", Action: "open [t], select t_01 and press [i] for recon", Done: targetIntel(m.state, "t_01") >= 45},
		{Title: "Complete the first breach", Action: "open [t], review preflight and press [enter] to launch", Done: containsID(m.state.CompletedTargets, "t_01")},
		{Title: "Use temporary access", Action: "open [t] and launch t_02 before the access window expires", Done: containsID(m.state.CompletedTargets, "t_02")},
		{Title: "Fund the next capability", Action: "open [y] research and buy an available node", Done: len(m.state.Research) > 0},
		{Title: "Automate safe contracts", Action: "buy Autodialer in [g], then configure [A] with a budget", Done: hasUpgrade(m.state, "autodialer") && m.state.Automation.Contracts},
	}
}

func (m Model) corpHasAsset(id string) bool {
	if m.state.Corp == nil {
		return false
	}
	for _, asset := range m.state.Corp.Assets {
		if asset.ID == id {
			return true
		}
	}
	return false
}

func containsID(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func (m Model) prestigeView() string {
	reward := m.engine.IdentityBurnReward(m.state)
	status := "LOCKED // extract at least 10,000 data"
	if reward > 0 {
		status = "READY // [enter] confirms Identity Burn"
	}
	nextKeys := sim.AddNonNegativeSaturated(m.state.GhostKeys, reward)
	return fmt.Sprintf("NETRISE // IDENTITY BURN\n\nTHIS RUN DATA: %d\nGHOST KEYS GAINED: %d\nGHOST KEYS: %d -> %d\nSTATUS: %s\n\nLOST NOW: %s credits | %d bots | %d rig types | %d intel targets | %d research | %d routes | %d%% heat\nKEPT: %d Ghost Keys | prestige count %d -> %d\nNEXT RUN: %s starter credits | %d bot capacity | data/heat/routes reset\n\n[enter] confirm reset  [esc] cancel\nNEXT: confirm only when READY; otherwise keep building this run.\n%s", m.state.RunExtractedData, reward, m.state.GhostKeys, nextKeys, status, m.state.Resources.Credits, m.state.Resources.Bots, len(m.state.Generators), len(m.state.Intel), len(m.state.Research), len(m.state.CompletedTargets), m.state.HeatBP/100, nextKeys, m.state.PrestigeCount, sim.AddNonNegativeSaturated(m.state.PrestigeCount, 1), mathx.New(sim.RunnerStarterCredits(nextKeys)), sim.RunnerBotCapacity(nextKeys), m.status)
}

func (m Model) corpOverviewView() string {
	corp := m.state.Corp
	if corp == nil {
		return "NETRISE // CORPORATION\n\nCampaign state unavailable.\n[q] quit\nNEXT: quit and reopen the Corporation campaign save."
	}
	_, secondary, warning, muted := tuiTheme()
	width := m.width
	if width <= 0 {
		width = 100
	}
	panelWidth := (width - 5) / 2
	if panelWidth < 30 {
		panelWidth = 30
	}
	battle := "NO ACTIVE INCURSION"
	if m.state.ActiveBattle != nil {
		b := m.state.ActiveBattle
		battle = fmt.Sprintf("INCURSION %s\nBOTS %d | INTEGRITY %d\nICE %d | TRACE %d%%", b.TargetID, b.LiveBots, b.LayerIntegrity, b.DefenderICE, b.TraceBP/100)
	}
	resources := fmt.Sprintf("CAPITAL   %s  (+%d/tick)\nCOMPUTE   %s\nRESEARCH  %s\nICE       %d / %d\nREPUTATION %d%%\nEXPOSURE   %d%%", corp.Capital, m.engine.CorporationGrossRate(m.state), corp.Compute, corp.Research, corp.ICE, corp.ICECapacity, corp.ReputationBP/100, corp.ExposureBP/100)
	resources += "\n" + tuiBar(fmt.Sprintf("%d/%d", corp.ICE, corp.ICECapacity), "ICE LOAD", panelWidth-18)
	portfolio := fmt.Sprintf("MARKET    %s\nASSETS    %s\nDETAIL    %s\n%s\n%s", m.corpMarketSummary(), m.corpAssetSummary(), m.corpAssetDetails(), m.corpMaintenanceSummary(), m.corpIncursionSummary())
	upper := lipgloss.JoinHorizontal(lipgloss.Top, tuiPanel("CORPORATE ECONOMY", resources, panelWidth, secondary), " ", tuiPanel("PORTFOLIO // STATUS", portfolio, panelWidth, secondary))
	controls := "[b] hosting  [a] archive  [s] security  [i] ICE  [d] R&D  [m] market  [M] upkeep  [A] policy  [r] repair  [v] report  [l] archive  [p] restructure  [q] quit"
	if m.state.ActiveBattle != nil {
		controls = "[space] pause  [1/2/4] speed  [e] deploy reserve ICE  [x] isolate asset  [q] quit"
	}
	status := m.status
	if status == "" {
		status = "SYSTEM READY // corporate operations online"
	}
	legacyStatus := ""
	// Preserve a concise machine/readability line for small integrations that
	// inspect the overview without a terminal width message yet.
	if m.width == 0 {
		legacyStatus = fmt.Sprintf("\nASSETS %s\n%s\nMARKET %s", m.corpAssetSummary(), m.corpIncursionSummary(), m.corpMarketSummary())
	}
	return tuiHeader(m.state.Faction, m.state.LogicalTick) + "\n" + upper + "\n" + tuiPanel("SECURITY // LIVE MONITOR", battle+"\n"+m.offlineLine(), width-2, warning) + legacyStatus + "\n" + warning.Render("NEXT: ") + muted.Render(m.corpNextHint()) + "\n" + muted.Render(status) + "\n" + tuiRail(controls, width-2)
}

func wrapActionRail(value string, widths ...int) string {
	width := 76
	if len(widths) > 0 && widths[0] > 0 && widths[0] < width {
		width = widths[0]
	}
	words := strings.Fields(value)
	if len(words) == 0 {
		return ""
	}
	lines := []string{words[0]}
	for _, word := range words[1:] {
		last := len(lines) - 1
		if len(lines[last])+1+len(word) <= width {
			lines[last] += " " + word
			continue
		}
		lines = append(lines, word)
	}
	return strings.Join(lines, "\n")
}

func (m Model) corpReportView() string {
	corp := m.state.Corp
	if corp == nil {
		return "NETRISE // CORPORATION REPORT\n\nCorporation state unavailable.\n[esc] overview\nNEXT: return to the overview and reopen the Corporation campaign."
	}
	gross := m.engine.CorporationGrossRate(m.state)
	upkeep := m.engine.CorporationUpkeepRate(m.state)
	net := gross - upkeep
	if net < 0 {
		net = 0
	}
	projectedCapital := sim.AddNonNegativeSaturated(corp.Capital.Units(), gross)
	projectedCapital = subtractNonNegative(projectedCapital, upkeep)
	projectedCompute := sim.AddNonNegativeSaturated(corp.Compute.Units(), 2)
	projectedRND := "off"
	if corp.ResearchAuto && !sim.BudgetWouldExceed(corp.ResearchSpent, 200, effectiveBudget(corp.ResearchBudget)) && corp.Capital >= mathx.New(200) && corp.Compute.Units() > corp.ComputeReserve {
		projectedCapital = subtractNonNegative(projectedCapital, 200)
		projectedCompute = subtractNonNegative(projectedCompute, 1)
		projectedRND = "-200 capital / -1 compute"
	}
	projectedMaintenance := "off"
	if corp.MaintenanceAuto && corp.ICE < corp.MaintenanceReserve && !sim.BudgetWouldExceed(corp.MaintenanceSpent, 10, effectiveBudget(corp.MaintenanceBudget)) && corp.Capital >= mathx.New(10) {
		projectedCapital = subtractNonNegative(projectedCapital, 10)
		projectedMaintenance = "-10 capital / +1 ICE"
	}
	return fmt.Sprintf("NETRISE // CORPORATION REPORT\nCAPITAL: %s\nGROSS REVENUE: +%d/tick\nUPKEEP: -%d/tick\nOPERATING MARGIN: +%d/tick\nDEMAND: %d%%\nREPUTATION: %d%%  EXPOSURE: %d%%\nREVENUE FACTOR: %d%%\nCOMPUTE: %s (+2/tick)\nRESEARCH: %s\nTECHNOLOGIES: %s\nMARKET: %s\nASSET STATUS: %s\nR&D POLICY: %s\nMAINTENANCE: %s\nICE RESERVE: %d/%d\n%s\nNEXT TICK PROJECTION\nCAPITAL: %d\nCOMPUTE: %d\nR&D: %s\nMAINTENANCE: %s\n[v/esc] overview  [A] policy configuration\nNEXT: review projection, then return or adjust [A] policy.", corp.Capital, gross, upkeep, net, corp.DemandBP/100, corp.ReputationBP/100, corp.ExposureBP/100, m.engine.CorporationRevenueFactor(m.state), corp.Compute, corp.Research, m.corpTechnologySummary(), m.corpReportMarketSummary(), m.corpAssetDetails(), automationState(corp.ResearchAuto), automationState(corp.MaintenanceAuto), corp.ICE, corp.MaintenanceReserve, m.corpIncursionSummary(), projectedCapital, projectedCompute, projectedRND, projectedMaintenance)
}

func (m Model) corpReportMarketSummary() string {
	if m.state.Corp == nil || len(m.engine.Catalog.CorpMarkets) == 0 {
		return "no catalogued tiers"
	}
	if m.state.Corp.MarketTier >= int64(len(m.engine.Catalog.CorpMarkets)) {
		return fmt.Sprintf("%d/%d complete", m.state.Corp.MarketTier, len(m.engine.Catalog.CorpMarkets))
	}
	next := m.engine.Catalog.CorpMarkets[m.state.Corp.MarketTier]
	return fmt.Sprintf("%d/%d -> %s", m.state.Corp.MarketTier, len(m.engine.Catalog.CorpMarkets), next.Name)
}

func subtractNonNegative(value, decrement int64) int64 {
	if value <= 0 || decrement <= 0 {
		if value < 0 {
			return 0
		}
		return value
	}
	if decrement >= value {
		return 0
	}
	return value - decrement
}

func (m Model) offlineLine() string {
	if m.state.OfflineSummary == nil || m.state.OfflineSummary.Ticks == 0 {
		return ""
	}
	summary := m.state.OfflineSummary
	suffix := ""
	if summary.Capped {
		suffix = " / capped at 8h"
	}
	if m.state.Faction == game.Corporation {
		return fmt.Sprintf("OFFLINE: %d safe ticks / +%s capital%s", summary.Ticks, summary.CapitalProduced, suffix)
	}
	return fmt.Sprintf("OFFLINE: %d safe ticks / +%s compute%s", summary.Ticks, summary.ComputeProduced, suffix)
}

func (m Model) restructureView() string {
	reward := int64(0)
	if m.state.Corp != nil {
		reward = integerSqrtPreview(m.state.Corp.RunValuation / 1000)
	}
	patents := int64(0)
	if m.state.Corp != nil {
		patents = m.state.Corp.PatentShares
	}
	status := "LOCKED // reach 1,000 valuation"
	if reward > 0 {
		status = "READY // [enter] confirms Restructuring"
	}
	nextPatents := sim.AddNonNegativeSaturated(patents, reward)
	capital := "unavailable"
	assets := 0
	ice := int64(0)
	demand := int64(0)
	exposure := int64(0)
	if m.state.Corp != nil {
		capital = m.state.Corp.Capital.String()
		assets = len(m.state.Corp.Assets)
		ice = m.state.Corp.ICE
		demand = m.state.Corp.DemandBP / 100
		exposure = m.state.Corp.ExposureBP / 100
	}
	return fmt.Sprintf("NETRISE // RESTRUCTURING\n\nCURRENT VALUATION: %d\nPATENT SHARES GAINED: %d\nPATENT SHARES: %d -> %d\nSTATUS: %s\n\nLOST NOW: %s capital | %d assets | %d ICE | %d%% demand | %d%% exposure\nKEPT: %d Patent Shares | prestige count %d -> %d\nNEXT COMPANY: %s starting capital | %d ICE capacity | assets reset\n\n[enter] confirm reset  [esc] cancel\nNEXT: confirm only when READY; otherwise keep growing the Corporation.\n%s", corpValuation(m.state), reward, patents, nextPatents, status, capital, assets, ice, demand, exposure, nextPatents, m.state.PrestigeCount, sim.AddNonNegativeSaturated(m.state.PrestigeCount, 1), mathx.New(sim.CorporationStarterCapital(nextPatents)), sim.CorporationICECapacity(nextPatents), m.status)
}

func corpValuation(s game.State) int64 {
	if s.Corp == nil {
		return 0
	}
	return s.Corp.RunValuation
}
func integerSqrtPreview(value int64) int64 {
	if value <= 0 {
		return 0
	}
	var low, high int64 = 1, value
	for low <= high {
		mid := low + (high-low)/2
		if mid <= value/mid {
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	return high
}

func (m Model) corpTechnologySummary() string {
	if m.state.Corp == nil || len(m.state.Corp.CompletedResearch) == 0 {
		return "none"
	}
	names := make([]string, 0, len(m.state.Corp.CompletedResearch))
	for _, id := range m.state.Corp.CompletedResearch {
		name := id
		for _, node := range m.engine.Catalog.CorpResearch {
			if node.ID == id {
				name = node.Name
				break
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

func (m Model) nextResearchID() string {
	for _, node := range m.engine.Catalog.Research {
		if !hasResearch(m.state, node.ID) && researchPrerequisitesMet(m.state, node.Prerequisites) && m.state.Resources.Data >= mathx.New(node.CostData) {
			return node.ID
		}
	}
	return ""
}

func (m Model) selectedResearchIDForDisplay() string {
	if m.selectedResearch >= 0 && m.selectedResearch < len(m.engine.Catalog.Research) {
		return m.engine.Catalog.Research[m.selectedResearch].ID
	}
	return ""
}

func (m Model) selectedResearchID() string {
	if id := m.selectedResearchIDForDisplay(); id != "" {
		node := m.engine.Catalog.Research[m.selectedResearch]
		if !hasResearch(m.state, id) && researchPrerequisitesMet(m.state, node.Prerequisites) && m.state.Resources.Data >= mathx.New(m.engine.ResearchCost(m.state, node.CostData)) {
			return id
		}
	}
	return m.nextResearchID()
}

func hasResearch(s game.State, id string) bool { return containsString(s.Research, id) }

func researchPrerequisitesMet(s game.State, prerequisites []string) bool {
	return len(prerequisites) == 0 || allContained(s.Research, prerequisites)
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func allContained(values, wanted []string) bool {
	for _, id := range wanted {
		if !containsString(values, id) {
			return false
		}
	}
	return true
}

func reachability(reachable bool) string {
	if reachable {
		return "reachable"
	}
	return "locked"
}

func targetAvailable(s game.State, target content.Target) bool {
	if target.Reachable {
		return true
	}
	if s.Access != nil {
		if remaining, ok := s.Access[target.RequiresTargetID]; ok {
			return remaining > 0
		}
		for _, id := range s.CompletedTargets {
			if id == target.RequiresTargetID {
				return true
			}
		}
		return false
	}
	for _, id := range s.CompletedTargets {
		if id == target.RequiresTargetID {
			return true
		}
	}
	return false
}

func targetAccessLabel(s game.State, id string) string {
	if remaining := s.Access[id]; remaining > 0 {
		return fmt.Sprintf("access:%d ticks", remaining)
	}
	return "access:none"
}

func targetIntel(s game.State, id string) int64 {
	if s.Intel == nil {
		return 0
	}
	return s.Intel[id]
}

func intelConfidence(intel int64) string {
	switch {
	case intel >= 100:
		return "full"
	case intel >= 50:
		return "strong"
	case intel > 0:
		return "partial"
	default:
		return "unknown"
	}
}

func targetICESummary(target content.Target, intel int64) string {
	total := int64(0)
	for _, layer := range target.Layers {
		if layer.ICE > 0 {
			total = sim.AddNonNegativeSaturated(total, layer.ICE)
		}
	}
	return estimateRange(total, intel)
}

func targetLootSummary(target content.Target, intel int64) string {
	return fmt.Sprintf("%s CR / %s data", estimateRange(target.LootCredits, intel), estimateRange(target.LootData, intel))
}

func estimateRange(total, intel int64) string {
	if total <= 0 {
		return "0"
	}
	if intel < 0 {
		intel = 0
	}
	if intel > 100 {
		intel = 100
	}
	uncertaintyBP := (100 - intel) * 25
	low := saturatingProduct(total, 10000-uncertaintyBP) / 10000
	highProduct := saturatingProduct(total, 10000+uncertaintyBP)
	high := highProduct / 10000
	if highProduct%10000 != 0 && high < int64(^uint64(0)>>1) {
		high++
	}
	if low < 1 {
		low = 1
	}
	if high < low {
		high = low
	}
	if low == high {
		return fmt.Sprintf("%d", low)
	}
	return fmt.Sprintf("%d-%d", low, high)
}

func saturatingProduct(a, b int64) int64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	maxInt := int64(^uint64(0) >> 1)
	if a > maxInt/b {
		return maxInt
	}
	return a * b
}

func targetReconStatus(s game.State, target content.Target) string {
	if remaining := targetCooldown(s, target.ID); remaining > 0 {
		return fmt.Sprintf("cooldown active: %d ticks", remaining)
	}
	intel := targetIntel(s, target.ID)
	if !targetAvailable(s, target) {
		if target.RequiresTargetID != "" {
			return "requires " + target.RequiresTargetID
		}
		return "route locked"
	}
	if intel >= 100 {
		return "intel complete"
	}
	if s.Recon != nil {
		if s.Recon.TargetID == target.ID {
			return fmt.Sprintf("recon active: %d ticks", s.Recon.RemainingTicks)
		}
		return "recon occupied"
	}
	return fmt.Sprintf("recon ready: %d CR / %d ticks [i]", target.ReconCost, target.ReconTicks)
}

func targetCooldown(s game.State, id string) int64 {
	return s.TargetCooldowns[id]
}

func targetCooldownLabel(s game.State, id string) string {
	if remaining := targetCooldown(s, id); remaining > 0 {
		return fmt.Sprintf("%d ticks", remaining)
	}
	return "ready"
}

func (m *Model) applyCommand(command game.Command) {
	hadBattle := m.state.ActiveBattle != nil
	var events []game.Event
	var err error
	m.state, events, err = m.engine.Apply(m.state, command)
	if err != nil {
		m.setStatus(err.Error(), true)
	} else if len(events) > 0 {
		m.setStatus(events[len(events)-1].Message, false)
	}
	if m.wideWorkspace() {
		m.syncUpgradeSelection()
	}
	if m.state.ActiveBattle != nil {
		m.screen = "battle"
	} else if hadBattle && m.state.LastBattle != nil {
		m.screen = "result"
		m.paused, m.playbackSpeed = false, 1
	}
	if m.wideWorkspace() && ((m.state.ActiveBattle != nil && !hadBattle) || (hadBattle && m.state.ActiveBattle == nil)) {
		m.focusPanel, m.mainOffset = panelMain, 0
	}
	m.saveNow()
}

func (m Model) nextHint() string {
	if m.state.ActiveBattle != nil {
		return "watch the counters; press [w] to withdraw"
	}
	if m.state.Recon != nil {
		return "recon is running; wait for intel before opening preflight"
	}
	if !hasUpgrade(m.state, "secondhand_compiler") {
		return "collect credits, then press [u] to install the compiler (75 CR)"
	}
	if !hasGenerator(m.state, "salvaged_rig") {
		return "press [b] to buy a Salvaged Rig (50 CR)"
	}
	if m.state.Resources.Bots == 0 {
		return "press [f] when you have 10 compute and 2 credits"
	}
	if containsID(m.state.CompletedTargets, "t_01") && !containsID(m.state.CompletedTargets, "t_02") {
		if m.state.Access["t_01"] > 0 {
			return "open [t] and launch t_02 before temporary access expires"
		}
		return "open [t] to inspect adjacent routes and renew access"
	}
	return "press [a] to launch the tutorial breach with all bots"
}

func (m Model) corpNextHint() string {
	if m.state.ActiveBattle != nil {
		return "review the intrusion; press [e] for reserve ICE or [x] to isolate the highest-value asset"
	}
	if m.state.Corp == nil {
		return "campaign state unavailable"
	}
	for _, asset := range m.state.Corp.Assets {
		if asset.IsolatedUntilTick > m.state.LogicalTick {
			return fmt.Sprintf("%s is isolated; resume in %d ticks", asset.Name, asset.IsolatedUntilTick-m.state.LogicalTick)
		}
		if !asset.Operational {
			if m.corpAssetDamage(asset) > 0 {
				return fmt.Sprintf("press [r] to repair %s before the next incursion", asset.Name)
			}
			return "capital is recovering; keep active play running to reactivate disabled services"
		}
	}
	if target := m.corpRepairTargetID(); target != "" {
		for _, asset := range m.state.Corp.Assets {
			if asset.ID == target {
				return fmt.Sprintf("press [r] to repair %s before the next incursion", asset.Name)
			}
		}
	}
	if len(m.state.Corp.Assets) < 2 {
		return "press [b] to build Transit Hosting, then invest in security"
	}
	if !m.corpHasAsset("security_desk") {
		return "press [s] to install a Security Desk before expanding further"
	}
	if !m.corpHasAsset("archive_server") {
		return "press [a] to build an Archive Server and grow recurring revenue"
	}
	if m.state.Corp.ICE < m.state.Corp.ICECapacity {
		return "restock reserve ICE before the next emergency audit"
	}
	if market := m.corpMarketNext(); market != nil {
		if market.InfluenceCost > 0 {
			return fmt.Sprintf("press [m] to secure %s for %d capital and %d influence", market.Name, market.CostCapital, market.InfluenceCost)
		}
		return fmt.Sprintf("press [m] to secure %s for %d capital", market.Name, market.CostCapital)
	}
	if reward := integerSqrtPreview(m.state.Corp.RunValuation / 1000); reward > 0 {
		return fmt.Sprintf("press [p] to Restructure and retain %d Patent Shares", reward)
	}
	return "maintain capital and watch the next active-play intrusion"
}

func (m Model) corpMarketNext() *content.CorpMarketExpansion {
	if m.state.Corp == nil || m.state.Corp.MarketTier < 0 || m.state.Corp.MarketTier >= int64(len(m.engine.Catalog.CorpMarkets)) {
		return nil
	}
	return &m.engine.Catalog.CorpMarkets[m.state.Corp.MarketTier]
}

func (m Model) corpMarketSummary() string {
	if m.state.Corp == nil {
		return "0/0"
	}
	if len(m.engine.Catalog.CorpMarkets) == 0 {
		return "0/0 catalogued"
	}
	if m.state.Corp.MarketTier >= int64(len(m.engine.Catalog.CorpMarkets)) {
		return fmt.Sprintf("%d/%d complete", m.state.Corp.MarketTier, len(m.engine.Catalog.CorpMarkets))
	}
	next := m.corpMarketNext()
	shortfall := make([]string, 0, 2)
	if m.state.Corp.Capital.Units() < next.CostCapital {
		shortfall = append(shortfall, fmt.Sprintf("need %d capital", next.CostCapital-m.state.Corp.Capital.Units()))
	}
	if m.state.Corp.Influence.Units() < next.InfluenceCost {
		shortfall = append(shortfall, fmt.Sprintf("need %d influence", next.InfluenceCost-m.state.Corp.Influence.Units()))
	}
	requirements := ""
	if len(shortfall) > 0 {
		requirements = " | " + strings.Join(shortfall, ", ")
	}
	if next.InfluenceCost > 0 {
		return fmt.Sprintf("%d/%d | next %s (%d capital, %d influence, +%d%% demand)%s", m.state.Corp.MarketTier, len(m.engine.Catalog.CorpMarkets), next.Name, next.CostCapital, next.InfluenceCost, next.DemandBonusBP/100, requirements)
	}
	return fmt.Sprintf("%d/%d | next %s (%d capital, +%d%% demand)%s", m.state.Corp.MarketTier, len(m.engine.Catalog.CorpMarkets), next.Name, next.CostCapital, next.DemandBonusBP/100, requirements)
}

func (m Model) corpAssetSummary() string {
	if m.state.Corp == nil {
		return "0/0 operational"
	}
	operational := 0
	for _, asset := range m.state.Corp.Assets {
		if asset.Operational {
			operational++
		}
	}
	damaged := 0
	for _, asset := range m.state.Corp.Assets {
		if m.corpAssetDamage(asset) > 0 {
			damaged++
		}
	}
	if damaged > 0 {
		return fmt.Sprintf("%d/%d operational | %d damaged", operational, len(m.state.Corp.Assets), damaged)
	}
	return fmt.Sprintf("%d/%d operational", operational, len(m.state.Corp.Assets))
}

func (m Model) corpAssetDamage(asset game.CorpAsset) int64 {
	maxIntegrity := asset.MaxIntegrity
	if maxIntegrity <= 0 {
		maxIntegrity = asset.Integrity
	}
	if maxIntegrity <= asset.Integrity {
		return 0
	}
	return maxIntegrity - asset.Integrity
}

func (m Model) corpAssetDetails() string {
	if m.state.Corp == nil || len(m.state.Corp.Assets) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(m.state.Corp.Assets))
	for _, asset := range m.state.Corp.Assets {
		maxIntegrity := asset.MaxIntegrity
		if maxIntegrity <= 0 {
			maxIntegrity = asset.Integrity
		}
		state := "ON"
		if !asset.Operational {
			state = "OFF"
		}
		parts = append(parts, fmt.Sprintf("%s %d/%d %s", asset.Name, asset.Integrity, maxIntegrity, state))
	}
	return strings.Join(parts, " | ")
}

func (m Model) corpIsolationTargetID() string {
	if m.state.Corp == nil {
		return ""
	}
	selected := ""
	bestRate := int64(-1)
	for _, asset := range m.state.Corp.Assets {
		if asset.Operational && asset.IsolatedUntilTick <= m.state.LogicalTick && asset.CapitalPerTick > bestRate {
			selected = asset.ID
			bestRate = asset.CapitalPerTick
		}
	}
	return selected
}

func (m Model) corpRepairTargetID() string {
	if m.state.Corp == nil {
		return ""
	}
	selected := ""
	maxDamage := int64(0)
	for _, asset := range m.state.Corp.Assets {
		damage := m.corpAssetDamage(asset)
		if damage > maxDamage {
			selected = asset.ID
			maxDamage = damage
		}
	}
	return selected
}

func hasUpgrade(s game.State, id string) bool {
	for _, upgrade := range s.Upgrades {
		if upgrade == id {
			return true
		}
	}
	return false
}

func hasGenerator(s game.State, id string) bool {
	for _, generator := range s.Generators {
		if generator.ID == id && generator.Count > 0 {
			return true
		}
	}
	return false
}

func attackCommitment(bots int64) int64 {
	return commitmentBots(bots, 75)
}

func commitmentBots(bots, percent int64) int64 {
	if bots <= 0 {
		return 0
	}
	if percent < 25 {
		percent = 25
	}
	if percent > 100 {
		percent = 100
	}
	committed := (bots/100)*percent + ((bots%100)*percent)/100
	if committed < 1 {
		return 1
	}
	return committed
}

func nextCommitment(percent int64) int64 {
	for _, option := range []int64{25, 50, 75, 100} {
		if option > percent {
			return option
		}
	}
	return 100
}

func previousCommitment(percent int64) int64 {
	for i := len([]int64{25, 50, 75, 100}) - 1; i >= 0; i-- {
		option := []int64{25, 50, 75, 100}[i]
		if option < percent {
			return option
		}
	}
	return 25
}

func (m *Model) saveNow() {
	if m.dataDir == "" {
		return
	}
	m.state.SavedAtUTC = time.Now().UTC().Format(time.RFC3339Nano)
	if err := save.Write(m.dataDir, m.state); err != nil {
		m.setStatus("save error: "+err.Error(), true)
	}
}

func (m *Model) setStatus(message string, isError bool) {
	m.status, m.statusError = message, isError
}

// SavePath is kept here so callers can use the same path policy in diagnostics.
func SavePath(dir string) string { return filepath.Join(dir, "runner.json") }
