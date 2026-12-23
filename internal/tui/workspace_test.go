package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jappoman/netrise/internal/content"
	"github.com/jappoman/netrise/internal/game"
	"github.com/jappoman/netrise/internal/mathx"
	"github.com/jappoman/netrise/internal/save"
	"github.com/jappoman/netrise/internal/sim"
)

func workspaceCatalog(t *testing.T) content.Catalog {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "assets", "content", "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := content.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func workspaceKey(t *testing.T, m Model, key string) Model {
	t.Helper()
	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: key}))
	return updated.(Model)
}

func TestWorkspacePurchasesMoveToReadOnlyInventory(t *testing.T) {
	catalog := workspaceCatalog(t)
	s := sim.NewState(17)
	s.Resources.Credits, s.Resources.Data = mathx.New(10000), mathx.New(100)
	m := New(s, sim.New(catalog, 17), "")
	m.width, m.height = 120, 32
	m = workspaceKey(t, m, "2")
	// Removing the first entry must not make the next purchase use a stale
	// catalog index (or attempt to purchase the installed upgrade again).
	for i := 0; i < 2; i++ {
		m = workspaceKey(t, m, "enter")
		if !hasUpgrade(m.state, catalog.Upgrades[i].ID) {
			t.Fatal("wrong upgrade purchased after filtering")
		}
		_, rows, _ := m.workspaceList(panelEconomy)
		if strings.Contains(strings.Join(rows, "\n"), catalog.Upgrades[i].Name) {
			t.Fatal("installed upgrade remains purchasable")
		}
	}
	m = workspaceKey(t, m, "right")
	for i := 0; i < 2; i++ {
		m = workspaceKey(t, m, "enter")
	}
	if m.ownedHardware(catalog.Generators[0].ID) != 2 {
		t.Fatal("repeatable hardware purchase failed")
	}
	m = workspaceKey(t, m, "4")
	m = workspaceKey(t, m, "enter")
	if !hasResearch(m.state, catalog.Research[0].ID) {
		t.Fatal("research failed")
	}
	_, rows, _ := m.workspaceList(panelResearch)
	if strings.Contains(strings.Join(rows, "\n"), catalog.Research[0].Name) {
		t.Fatal("completed technology remains purchasable")
	}
	m = workspaceKey(t, m, "enter")
	if !hasResearch(m.state, catalog.Research[1].ID) {
		t.Fatal("filtered research bought the wrong technology")
	}
	m = workspaceKey(t, m, "2")
	m = workspaceKey(t, m, "H")
	if m.economyTab != economyInstalled {
		t.Fatal("H did not switch Hardware to Installed")
	}
	_, rows, _ = m.workspaceList(panelEconomy)
	list := strings.Join(rows, "\n")
	for _, want := range []string{catalog.Upgrades[0].Name, catalog.Upgrades[1].Name, catalog.Generators[0].Name + " x2", catalog.Research[0].Name, catalog.Research[1].Name} {
		if !strings.Contains(list, want) {
			t.Fatalf("inventory missing %q", want)
		}
	}
	before, _ := json.Marshal(m.state)
	for range rows {
		_, detail := m.workspaceDetail()
		if !strings.Contains(detail, "Read-only inventory") {
			t.Fatal("inventory detail does not explain ownership")
		}
		m = workspaceKey(t, m, "enter")
		m = workspaceKey(t, m, "down")
	}
	after, _ := json.Marshal(m.state)
	if string(before) != string(after) {
		t.Fatal("inventory inspection changed simulation state")
	}
	if strings.Contains(m.workspaceActionLine(), "buy") {
		t.Fatal("inventory advertises a purchase action")
	}
	m.dataDir = t.TempDir()
	m.saveNow()
	restored, err := save.Read(m.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	reopened := New(restored, sim.New(catalog, 17), "")
	if !reflect.DeepEqual(m.workspaceInventory(), reopened.workspaceInventory()) {
		t.Fatal("save/reopen lost inventory quantities or effects")
	}
}

func TestWorkspaceEconomyTabsCycleAndEmptyInventoryIsSafe(t *testing.T) {
	m := New(sim.NewState(17), sim.New(workspaceCatalog(t), 17), "")
	m.width, m.height = 80, 24
	m = workspaceKey(t, m, "2")
	for _, step := range []struct {
		key string
		tab int
	}{{"left", economyInstalled}, {"]", economyUpgrades}, {"right", economyHardware}, {"H", economyInstalled}, {"[", economyHardware}} {
		m = workspaceKey(t, m, step.key)
		if m.economyTab != step.tab || m.focusPanel != panelEconomy {
			t.Fatalf("%s did not cycle within the panel", step.key)
		}
	}
	m = workspaceKey(t, m, "right")
	m = workspaceKey(t, m, "enter")
	_, detail := m.workspaceDetail()
	if !strings.Contains(detail, "No equipment") {
		t.Fatal("empty inventory has no explanation")
	}
	// Saved ownership also populates the inventory, without new purchase events.
	for _, u := range m.engine.Catalog.Upgrades {
		m.state.Upgrades = append(m.state.Upgrades, u.ID)
	}
	m.selectedUpgrade = 999
	m.syncUpgradeSelection()
	m = workspaceKey(t, m, "right")
	m = workspaceKey(t, m, "enter")
	_, detail = m.workspaceDetail()
	if !strings.Contains(detail, "No upgrades left") || m.selectedUpgrade != 0 {
		t.Fatal("exhausted shop selection is unsafe")
	}
}

func TestWorkspaceLiveProductionWhileInspectingUpgrades(t *testing.T) {
	m := New(sim.NewState(17), sim.New(workspaceCatalog(t), 17), "")
	m.width, m.height = 120, 32
	m = workspaceKey(t, m, "2")
	before := m.state.Resources.Compute
	updated, cmd := m.Update(tickMsg{})
	m = updated.(Model)
	if cmd == nil || m.state.Resources.Compute != before+mathx.New(2) {
		t.Fatal("passive compute heartbeat stopped")
	}
	_, rows, _ := m.workspaceList(panelStatus)
	if !strings.Contains(strings.Join(rows, "\n"), fmt.Sprintf("COMPUTE %s (+2/s)", m.state.Resources.Compute)) || m.screen != "upgrades" {
		t.Fatal("live compute is not visible while shopping")
	}
	if m.workspaceCreditProduction() != "+0/s" || m.state.Resources.Credits != mathx.New(25) {
		t.Fatal("unearned passive credits advertised")
	}
	m.state.Resources.Credits = mathx.New(1000)
	m.applyCommand(game.Command{Kind: game.BuyUpgrade, ID: "autodialer"})
	m.applyCommand(game.Command{Kind: game.EnableAutomation, ID: "contracts", Quantity: 15})
	if m.workspaceCreditProduction() != "+10/4s" {
		t.Fatal("contract cadence missing")
	}
	before = m.state.Resources.Credits
	for i := 0; i < 8; i++ {
		updated, _ = m.Update(tickMsg{})
		m = updated.(Model)
	}
	if m.state.Resources.Credits != before+mathx.New(15) || m.workspaceCreditProduction() != "+0/s" {
		t.Fatal("budget exhaustion not reflected in live production")
	}
	m.applyCommand(game.Command{Kind: game.BuyGenerator, ID: "salvaged_rig"})
	_, rows, _ = m.workspaceList(panelStatus)
	if !strings.Contains(strings.Join(rows, "\n"), fmt.Sprintf("(+%d/s)", m.engine.ComputeRate(m.state))) || m.engine.ComputeRate(m.state) <= 2 {
		t.Fatal("hardware production increase not shown")
	}
}

func TestWorkspaceErrorSeverityAndColor(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("NETRISE_HIGH_CONTRAST", "")
	m := New(sim.NewState(17), sim.New(workspaceCatalog(t), 17), "")
	m.width, m.height = 120, 32
	m = workspaceKey(t, m, "2")
	m = workspaceKey(t, m, "enter")
	if !m.statusError {
		t.Fatal("rejected purchase has no error severity")
	}
	lines := strings.Split(m.View().Content, "\n")
	errorLine := lines[m.height-2]
	if !strings.Contains(ansi.Strip(errorLine), "ERROR: insufficient_credits") || !strings.Contains(errorLine, "38;2;243;139;168") {
		t.Fatalf("error not rendered red: %q", errorLine)
	}
	t.Setenv("NETRISE_HIGH_CONTRAST", "1")
	errorLine = strings.Split(m.View().Content, "\n")[m.height-2]
	if !strings.Contains(errorLine, "91m") {
		t.Fatalf("high-contrast error is not red: %q", errorLine)
	}
	m.state.Automation.Contracts, m.state.Automation.ContractBudget = true, 100
	m.state.LogicalTick = 3
	updated, _ := m.Update(tickMsg{})
	m = updated.(Model)
	if !m.statusError || !strings.Contains(m.status, "insufficient_credits") {
		t.Fatal("background production erased the error")
	}
	t.Setenv("NO_COLOR", "1")
	errorLine = strings.Split(m.View().Content, "\n")[m.height-2]
	if strings.Contains(errorLine, "\x1b") || !strings.Contains(errorLine, "ERROR:") {
		t.Fatal("NO_COLOR loses accessible error severity")
	}
	m = workspaceKey(t, m, "c")
	if m.statusError || strings.Contains(m.status, "insufficient_credits") {
		t.Fatal("successful user action retained stale error")
	}
}

func TestWorkspaceFilteredSelectionSurvivesCompactResize(t *testing.T) {
	s := sim.NewState(17)
	s.Upgrades = []string{"secondhand_compiler"}
	s.Research = []string{"hardware_01"}
	m := New(s, sim.New(workspaceCatalog(t), 17), "")
	m.width, m.height = 120, 32
	m.selectedUpgrade, m.selectedResearch = 2, 1
	wantUpgrade, wantResearch := m.workspaceUpgrades(false)[2].ID, m.workspaceResearchNodes()[1].ID
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	m = updated.(Model)
	if m.engine.Catalog.Upgrades[m.selectedUpgrade].ID != wantUpgrade || m.engine.Catalog.Research[m.selectedResearch].ID != wantResearch {
		t.Fatal("compact resize changed selected catalog items")
	}
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updated.(Model)
	if m.workspaceUpgrades(false)[m.selectedUpgrade].ID != wantUpgrade || m.workspaceResearchNodes()[m.selectedResearch].ID != wantResearch {
		t.Fatal("workspace resize changed selected catalog items")
	}
}

func TestPanelFrameHasContinuousEdgesInTerminalCells(t *testing.T) {
	for _, plain := range []bool{false, true} {
		for _, ascii := range []bool{false, true} {
			t.Run(fmt.Sprintf("plain=%v/ascii=%v", plain, ascii), func(t *testing.T) {
				t.Setenv("NO_COLOR", "")
				t.Setenv("NETRISE_ASCII", "")
				if plain {
					t.Setenv("NO_COLOR", "1")
				}
				if ascii {
					t.Setenv("NETRISE_ASCII", "1")
				}
				theme := newPanelTheme(game.Runner)
				r := panelRect{width: 37, height: 8}
				body := []string{lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Render("界面 / café / e\u0301 / 👩‍💻"), strings.Repeat("Very long content ", 8)}
				frame := theme.frame("[2]─A long title 界面", r, body, 1, true, "2 of 12")
				rows := strings.Split(ansi.Strip(frame), "\n")
				if len(rows) != r.height {
					t.Fatalf("frame height %d, want %d", len(rows), r.height)
				}
				for i, row := range rows {
					if ansi.StringWidth(row) != r.width {
						t.Fatalf("row %d width=%d, want %d: %q", i, ansi.StringWidth(row), r.width, row)
					}
					if i > 0 && i < r.height-1 && (ansi.Cut(row, 0, 1) != theme.border.Left || ansi.Cut(row, r.width-1, r.width) != theme.border.Right) {
						t.Fatalf("broken edges at row %d: %s", i, row)
					}
				}
				if !strings.HasPrefix(rows[0], theme.border.TopLeft) || !strings.HasSuffix(rows[0], theme.border.TopRight) || !strings.HasPrefix(rows[r.height-1], theme.border.BottomLeft) || !strings.HasSuffix(rows[r.height-1], theme.border.BottomRight) {
					t.Fatal("open frame corners")
				}
				if plain && strings.Contains(frame, "\x1b") {
					t.Fatal("NO_COLOR retained ANSI styles")
				}
				if ascii && strings.IndexFunc(frame, func(r rune) bool { return r > 127 }) >= 0 {
					t.Fatal("ASCII mode retained Unicode glyphs")
				}
			})
		}
	}
}

func TestWorkspaceGeometryAndFooterAtEverySupportedSize(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	catalog := workspaceCatalog(t)
	for _, faction := range []game.Faction{game.Runner, game.Corporation} {
		state := sim.NewState(17)
		if faction == game.Corporation {
			state = sim.NewCorporationState(17)
		}
		for _, size := range [][2]int{{80, 24}, {100, 28}, {120, 32}, {180, 56}, {280, 80}} {
			for focus := panelMain; focus <= panelLog; focus++ {
				m := New(state, sim.New(catalog, 17), "")
				m.width, m.height = size[0], size[1]
				m.focusWorkspace(focus)
				before, _ := json.Marshal(m.state)
				view := m.View().Content
				after, _ := json.Marshal(m.state)
				if string(before) != string(after) {
					t.Fatal("render mutated simulation state")
				}
				rows := strings.Split(view, "\n")
				if len(rows) != m.height {
					t.Fatalf("%s %v focus %d height %d, want %d", faction, size, focus, len(rows), m.height)
				}
				for y, row := range rows {
					if ansi.StringWidth(row) != m.width {
						t.Fatalf("%s %v row %d width %d", faction, size, y, ansi.StringWidth(row))
					}
				}
				layout := m.workspaceLayout()
				for _, r := range layout.rects {
					if r.x+r.width > m.width || r.y+r.height > layout.footerY {
						t.Fatalf("panel outside viewport: %#v", r)
					}
					for y := r.y + 1; y < r.y+r.height-1; y++ {
						if ansi.Cut(rows[y], r.x, r.x+1) != "│" || ansi.Cut(rows[y], r.x+r.width-1, r.x+r.width) != "│" {
							t.Fatalf("broken vertical frame at %v row %d: %s", r, y, rows[y])
						}
					}
					if ansi.Cut(rows[r.y], r.x, r.x+1) != "╭" || ansi.Cut(rows[r.y+r.height-1], r.x+r.width-1, r.x+r.width) != "╯" {
						t.Fatal("clipped panel corner")
					}
				}
				if !strings.Contains(rows[m.height-1], "[q] quit") || !strings.HasPrefix(rows[m.height-3], "NEXT:") {
					t.Fatal("footer guidance was clipped")
				}
			}
		}
	}
}

func TestWorkspaceSelectionAndMouseUseSameViewportAfterResize(t *testing.T) {
	catalog := workspaceCatalog(t)
	m := New(sim.NewState(17), sim.New(catalog, 17), "")
	m.width, m.height = 120, 32
	m = workspaceKey(t, m, "2")
	for i := 0; i < 8; i++ {
		m = workspaceKey(t, m, "down")
	}
	_, detail := m.workspaceDetail()
	if !strings.Contains(detail, catalog.Upgrades[8].Name) {
		t.Fatal("detail did not follow selection")
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updated.(Model)
	r := m.workspaceLayout().rects[panelEconomy]
	_, rows, selected := m.workspaceList(panelEconomy)
	start, _ := listWindow(len(rows), selected, r.height-2)
	updated, _ = m.Update(tea.MouseClickMsg{X: r.x + 3, Y: r.y + 1, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.selectedUpgrade != start {
		t.Fatalf("mouse selected %d, want visible row %d", m.selectedUpgrade, start)
	}
	before := m.state.Resources.Credits
	updated, _ = m.Update(tea.MouseReleaseMsg{X: r.x + 3, Y: r.y + 1, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.state.Resources.Credits != before {
		t.Fatal("mouse release purchased an item")
	}
	m = workspaceKey(t, m, "1")
	before = m.state.Resources.Credits
	line := m.workspaceActionLine()
	x := strings.Index(line, "[c] contract")
	updated, _ = m.Update(tea.MouseClickMsg{X: x + 1, Y: m.height - 1, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.state.Resources.Credits != before+mathx.New(10) {
		t.Fatal("clickable contract footer did not dispatch engine command")
	}
}

func TestWorkspaceRunnerFirstLoopUsesActualCommands(t *testing.T) {
	catalog := workspaceCatalog(t)
	m := New(sim.NewState(17), sim.New(catalog, 17), "")
	m.width, m.height = 120, 32
	for i := 0; i < 5; i++ {
		m = workspaceKey(t, m, "c")
	}
	m = workspaceKey(t, m, "2")
	m = workspaceKey(t, m, "enter")
	if !hasUpgrade(m.state, "secondhand_compiler") || m.state.Resources.Credits != 0 {
		t.Fatal("selected compiler purchase failed")
	}
	for i := 0; i < 5; i++ {
		m = workspaceKey(t, m, "c")
	}
	updated, _ := m.Update(tickMsg{})
	m = updated.(Model)
	// Fabrication and recon share the same authoritative tick path as play.
	m.state, _, _ = m.engine.Apply(m.state, game.Command{Kind: game.AdvanceTicks, Ticks: 60})
	for i := 0; i < 10; i++ {
		m = workspaceKey(t, m, "f")
		for tick := 0; tick < 3; tick++ {
			updated, _ = m.Update(tickMsg{})
			m = updated.(Model)
		}
	}
	if m.state.Resources.Bots != 10 {
		t.Fatalf("fabrication yielded %d bots", m.state.Resources.Bots)
	}
	m = workspaceKey(t, m, "3")
	m = workspaceKey(t, m, "enter")
	if m.screen != "preflight" || m.state.ActiveBattle != nil {
		t.Fatal("opening preflight launched a battle")
	}
	m = workspaceKey(t, m, "+")
	m = workspaceKey(t, m, "1")
	m = workspaceKey(t, m, "enter")
	if m.state.ActiveBattle == nil || m.state.ActiveBattle.CommittedBots != 10 {
		t.Fatal("preflight commitment was not launched")
	}
	for step := 0; step < 90 && m.state.ActiveBattle != nil; step++ {
		updated, _ = m.Update(tickMsg{})
		m = updated.(Model)
	}
	if m.screen != "result" || m.state.LastBattle == nil || m.state.LastBattle.Outcome != "victory" {
		t.Fatalf("first loop did not finish in victory: %#v", m.state.LastBattle)
	}
}

func TestWorkspaceLockedResearchDoesNotBuyAnotherNode(t *testing.T) {
	catalog := workspaceCatalog(t)
	state := sim.NewState(17)
	state.Resources.Data = mathx.New(50)
	m := New(state, sim.New(catalog, 17), "")
	m.width, m.height = 120, 32
	m = workspaceKey(t, m, "4")
	m = workspaceKey(t, m, "down")
	m = workspaceKey(t, m, "enter")
	if len(m.state.Research) != 0 || m.state.Resources.Data != mathx.New(50) || !strings.Contains(m.status, "research_locked") {
		t.Fatalf("locked selection bought a different research node: %v", m.status)
	}
}

func TestWorkspaceCorporationPanelsAndPolicies(t *testing.T) {
	catalog := workspaceCatalog(t)
	m := New(sim.NewCorporationState(17), sim.New(catalog, 17), "")
	m.width, m.height = 120, 32
	m = workspaceKey(t, m, "2")
	m = workspaceKey(t, m, "enter")
	if !m.corpHasAsset("transit_hosting") {
		t.Fatal("asset list failed to build selected hosting")
	}
	m = workspaceKey(t, m, "5")
	m = workspaceKey(t, m, "enter")
	if !m.state.Corp.MaintenanceAuto {
		t.Fatal("policy list failed to enable maintenance")
	}
	m = workspaceKey(t, m, "4")
	_, detail := m.workspaceDetail()
	if !strings.Contains(detail, "CORPORATION R&D") || strings.Contains(detail, "Cold-Soldered") {
		t.Fatal("Corporation opened Runner research")
	}
	m = workspaceKey(t, m, "3")
	m = workspaceKey(t, m, "down")
	before, _ := json.Marshal(m.state)
	m = workspaceKey(t, m, "enter")
	after, _ := json.Marshal(m.state)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("purchasing a later market tier mutated state")
	}
}
