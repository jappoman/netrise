package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jappoman/netrise/internal/content"
	"github.com/jappoman/netrise/internal/game"
	"github.com/jappoman/netrise/internal/mathx"
)

const (
	panelMain = iota
	panelStatus
	panelEconomy
	panelTargets
	panelResearch
	panelAutomation
	panelLog
)

const (
	economyUpgrades = iota
	economyHardware
	economyInstalled
)

type workspaceLayout struct {
	rects   [7]panelRect
	footerY int
}

func (m Model) wideWorkspace() bool { return m.width >= 80 && m.height >= 24 }

// Every cell belongs to a bounded panel or a reserved footer row. The focused
// list expands on short terminals, retaining the other panels' title bars.
func (m Model) workspaceLayout() workspaceLayout {
	l := workspaceLayout{footerY: m.height - 3}
	sideWidth := max(26, m.width/3)
	bodyHeight := l.footerY
	logHeight := min(8, max(5, bodyHeight/4))
	l.rects[panelMain] = panelRect{sideWidth + 1, 0, m.width - sideWidth - 1, bodyHeight - logHeight - 1}
	l.rects[panelLog] = panelRect{sideWidth + 1, bodyHeight - logHeight, m.width - sideWidth - 1, logHeight}
	heights := [5]int{5, 3, 3, 3, 3}
	extra := bodyHeight - 4 - 17
	for i := 0; i < extra; i++ {
		p := 1 + i%4
		if i%3 == 0 && m.focusPanel >= panelEconomy && m.focusPanel <= panelAutomation {
			p = m.focusPanel - 1
		}
		heights[p]++
	}
	y := 0
	for i, h := range heights {
		l.rects[i+1] = panelRect{0, y, sideWidth, h}
		y += h + 1
	}
	return l
}

func (m Model) workspaceView() string {
	l := m.workspaceLayout()
	t := newPanelTheme(m.state.Faction)
	c := newPanelCanvas(m.width, m.height)
	for id := panelStatus; id <= panelAutomation; id++ {
		r := l.rects[id]
		title, rows, selected := m.workspaceList(id)
		start, end := listWindow(len(rows), selected, r.height-2)
		footer := ""
		if id != panelStatus {
			footer = listFooter(selected, len(rows))
		}
		if len(rows) == 0 {
			rows, start, end, selected = []string{"No entries."}, 0, 1, -1
		}
		if id == panelEconomy && m.state.Corp == nil && m.economyTab == economyInstalled {
			for i := range rows {
				rows[i] = t.muted.Render(rows[i])
			}
		}
		c.put(r, t.frame(title, r, rows[start:end], selected-start, m.focusPanel == id, footer))
	}
	title, body := m.workspaceDetail()
	r := l.rects[panelMain]
	lines := strings.Split(ansi.Wrap(body, r.width-2, ""), "\n")
	offset := min(max(0, m.mainOffset), max(0, len(lines)-(r.height-2)))
	footer := ""
	if len(lines) > r.height-2 {
		footer = fmt.Sprintf("%d-%d/%d  PgUp/PgDn", offset+1, min(len(lines), offset+r.height-2), len(lines))
	}
	c.put(r, t.frame("[0]─"+title, r, lines[offset:], -1, m.focusPanel == panelMain, footer))
	r = l.rects[panelLog]
	log := m.workspaceLogRows(r.width - 2)
	end := max(0, len(log)-m.logOffset)
	start := max(0, end-(r.height-2))
	c.put(r, t.frame("[6]─Command log", r, log[start:end], -1, m.focusPanel == panelLog, ""))
	hint := m.nextHint()
	if m.state.Faction == game.Corporation {
		hint = m.corpNextHint()
	}
	if m.screen == "battle" {
		hint = m.battleNextHint()
	}
	c.put(panelRect{0, l.footerY, m.width, 1}, t.muted.Render(fitCells("NEXT: "+hint, m.width)))
	status := m.status
	if status == "" {
		status = "NETRISE // " + strings.ToUpper(string(m.state.Faction)) + "   Select a panel with 0-6 or Tab."
	}
	statusStyle := t.muted
	if m.statusError {
		status, statusStyle = "ERROR: "+status, t.failure
	}
	c.put(panelRect{0, l.footerY + 1, m.width, 1}, statusStyle.Render(fitCells(status, m.width)))
	c.put(panelRect{0, l.footerY + 2, m.width, 1}, t.hint.Render(m.workspaceActionLine()))
	return strings.Join(c.rows, "\n")
}

// Bypass text reflow at the final render boundary: panels are already sized.
func (m Model) workspaceTerminalView() tea.View {
	v := tea.NewView(m.workspaceView())
	v.AltScreen, v.MouseMode = true, tea.MouseModeCellMotion
	return v
}

func (m Model) workspaceList(id int) (string, []string, int) {
	corp := m.state.Corp
	var rows []string
	switch id {
	case panelStatus:
		if corp != nil {
			margin := max(int64(0), m.engine.CorporationGrossRate(m.state)-m.engine.CorporationUpkeepRate(m.state))
			return "[1]─Status", []string{fmt.Sprintf("CAPITAL %s (+%d/s net)", corp.Capital, margin), fmt.Sprintf("COMPUTE %s (+2/s)", corp.Compute), fmt.Sprintf("ICE %d/%d  REP %d%%  EXP %d%%", corp.ICE, corp.ICECapacity, corp.ReputationBP/100, corp.ExposureBP/100)}, -1
		}
		return "[1]─Status", []string{fmt.Sprintf("CREDITS %s (%s)", m.state.Resources.Credits, m.workspaceCreditProduction()), fmt.Sprintf("COMPUTE %s (+%d/s)", m.state.Resources.Compute, m.engine.ComputeRate(m.state)), fmt.Sprintf("BOTS %d/%d DATA %s/%d", m.state.Resources.Bots, m.state.Resources.BotCapacity, m.state.Resources.Data, m.state.Resources.DataCapacity)}, -1
	case panelEconomy:
		if corp != nil {
			for _, a := range m.engine.Catalog.CorpAssets {
				rows = append(rows, fmt.Sprintf("%s  %d CAP", a.Name, a.CostCapital))
			}
			return "[2]─Assets", rows, m.selectedAsset
		}
		if m.economyTab == economyHardware {
			for _, g := range m.engine.Catalog.Generators {
				rows = append(rows, fmt.Sprintf("%s x%d  %d CR", g.Name, m.ownedHardware(g.ID), m.engine.GeneratorCost(m.state, g.ID)))
			}
			return m.workspaceEconomyTitle(), rows, m.selectedGenerator
		}
		if m.economyTab == economyInstalled {
			for _, entry := range m.workspaceInventory() {
				rows = append(rows, entry.label)
			}
			return m.workspaceEconomyTitle(), rows, m.selectedInstalled
		}
		for _, u := range m.workspaceUpgrades(false) {
			rows = append(rows, fmt.Sprintf("%s  %d CR", u.Name, u.Cost))
		}
		return m.workspaceEconomyTitle(), rows, m.selectedUpgrade
	case panelTargets:
		if corp != nil {
			for i, market := range m.engine.Catalog.CorpMarkets {
				state := fmt.Sprintf("%d CAP", market.CostCapital)
				if int64(i) < corp.MarketTier {
					state = "secured"
				}
				rows = append(rows, market.Name+"  "+state)
			}
			return "[3]─Markets", rows, m.selectedMarket
		}
		for _, target := range m.engine.Catalog.Targets {
			state := "locked"
			if targetAvailable(m.state, target) {
				state = "ready"
			}
			if remaining := targetCooldown(m.state, target.ID); remaining > 0 {
				state = fmt.Sprintf("wait %ds", remaining)
			}
			rows = append(rows, fmt.Sprintf("%-4s %-6s %s", target.ID, state, target.Name))
		}
		return "[3]─Targets", rows, m.selectedTarget
	case panelResearch:
		if corp != nil {
			for _, n := range m.engine.Catalog.CorpResearch {
				state := fmt.Sprintf("%s/%d", corp.Research, n.Threshold)
				if containsID(corp.CompletedResearch, n.ID) {
					state = "complete"
				}
				rows = append(rows, n.Name+"  "+state)
			}
			return "[4]─R&D", rows, m.selectedCorpResearch
		}
		for _, n := range m.workspaceResearchNodes() {
			state := fmt.Sprintf("%d data", m.engine.ResearchCost(m.state, n.CostData))
			if hasResearch(m.state, n.ID) {
				state = "complete"
			} else if !researchPrerequisitesMet(m.state, n.Prerequisites) {
				state = "locked"
			}
			rows = append(rows, n.Name+"  "+state)
		}
		return "[4]─Research", rows, m.selectedResearch
	case panelAutomation:
		if corp != nil {
			return "[5]─Policies", []string{"Maintenance  " + automationState(corp.MaintenanceAuto), "R&D  " + automationState(corp.ResearchAuto), fmt.Sprintf("Compute reserve  %d", corp.ComputeReserve)}, m.automationPolicy
		}
		for _, policy := range []string{"contracts", "fabrication", "recon"} {
			state, spent, budget := m.automationPolicyState(policy)
			rows = append(rows, fmt.Sprintf("%s  %s  %d/%d", policy, state, spent, budget))
		}
		return "[5]─Automation", rows, m.automationPolicy
	}
	return "", rows, 0
}

func (m Model) workspaceDetail() (string, string) {
	if m.screen == "battle" {
		return "Battle playback", cleanWorkspaceBody(m.battleView())
	}
	if m.screen == "result" {
		return "Operation result", cleanWorkspaceBody(m.resultView())
	}
	if m.screen == "preflight" {
		return "Preflight", cleanWorkspaceBody(m.preflightView())
	}
	if m.screen == "prestige" {
		return "Identity Burn", cleanWorkspaceBody(m.prestigeView())
	}
	if m.screen == "restructure" {
		return "Restructuring", cleanWorkspaceBody(m.restructureView())
	}
	if m.screen == "help" {
		return "Help", m.workspaceHelp()
	}
	if m.screen == "tutorial" {
		return "Progression guide", cleanWorkspaceBody(m.tutorialView())
	}
	if m.screen == "settings" {
		return "Settings", cleanWorkspaceBody(m.settingsView())
	}
	if m.screen == "archive" {
		return "Archive", strings.Join(m.workspaceLogRows(m.workspaceLayout().rects[panelMain].width-2), "\n")
	}
	if m.screen == "corp-report" {
		return "Economic report", cleanWorkspaceBody(m.corpReportView())
	}
	switch m.screen {
	case "upgrades", "hardware", "assets":
		return m.workspaceEconomyDetail()
	case "targets", "markets":
		return m.workspaceTargetDetail()
	case "research":
		return m.workspaceResearchDetail()
	case "automation":
		if m.state.Corp != nil {
			return "Corporation policies", cleanWorkspaceBody(m.corpMaintenanceView())
		}
		return "Automation", cleanWorkspaceBody(m.automationView())
	}
	return "Overview", m.workspaceOverview()
}

func (m Model) workspaceOverview() string {
	if c := m.state.Corp; c != nil {
		return fmt.Sprintf("NETRISE // CORPORATION\n\nBuild a profitable information business and protect its assets.\n\nCapital     %s\nGross       +%d/tick\nUpkeep      -%d/tick\nCompute     %s (+2/s)\nResearch    %s\nICE         %d/%d\nReputation  %d%%\nExposure    %d%%\n\nASSETS\n%s\n\n%s\n\n[b] hosting  [s] security  [a] archive  [i] buy ICE\n[d] R&D  [m] expand market  [v] economic report\n[r] repair  [p] restructuring\n\n%s", c.Capital, m.engine.CorporationGrossRate(m.state), m.engine.CorporationUpkeepRate(m.state), c.Compute, c.Research, c.ICE, c.ICECapacity, c.ReputationBP/100, c.ExposureBP/100, m.corpAssetDetails(), m.corpIncursionSummary(), m.offlineLine())
	}
	r := m.state.Resources
	return fmt.Sprintf("NETRISE // RUNNER\n\nBuild your network. Prepare a breach. Extract data.\n\nCredits   %s (%s)\nCompute   %s (+%d/s)\nBots      %d/%d\nDATA %s/%d\nHeat      %d%%\n\n[c] contract: +10 credits manually\nAutomatic credits: buy Autodialer in [2], then enable contracts in [5].\nPayments arrive in bursts and stop at the configured budget.\n[u] compiler: unlock fabrication for 75 credits\n[f] fabricate: 10 compute + 2 credits per bot\n[b] rig: increase compute production\n\nOPERATIONS\n%s\nFabrication: %s\n%s\n\n%s\n\n%s", r.Credits, m.workspaceCreditProduction(), r.Compute, m.engine.ComputeRate(m.state), r.Bots, r.BotCapacity, r.Data, r.DataCapacity, m.state.HeatBP/100, m.reconLine(), fabricationStatus(m.state), m.automationSummary(), m.progressionSummary(), m.offlineLine())
}

func (m Model) workspaceEconomyDetail() (string, string) {
	if m.state.Corp != nil {
		if m.selectedAsset >= len(m.engine.Catalog.CorpAssets) {
			return "Assets", "No assets in catalog."
		}
		a := m.engine.Catalog.CorpAssets[m.selectedAsset]
		return a.Name, fmt.Sprintf("BUILD ASSET\n\n%s\n\nCost          %d capital\nRevenue       +%d/tick\nUpkeep        -%d/tick\nIntegrity     %d\nICE capacity  +%d\n\nYou have %s capital.\n\n[enter] build selected asset\n[r] repair damaged asset\n\n%s", a.Name, a.CostCapital, a.CapitalPerTick, a.UpkeepPerTick, a.Integrity, a.ICECapacityBonus, m.state.Corp.Capital, m.corpAssetDetails())
	}
	if m.economyTab == economyHardware {
		if m.selectedGenerator >= len(m.engine.Catalog.Generators) {
			return "Hardware", "No hardware in catalog."
		}
		g := m.engine.Catalog.Generators[m.selectedGenerator]
		return g.Name, fmt.Sprintf("HARDWARE\n\n%s\n\nOwned         %d\nNext cost     %d credits\nPer unit:\nCompute       +%d/s\nBot capacity  +%d\nData capacity +%d\n\nYou have %s credits.\n\n[enter] buy another unit\nLeft/Right, [ / ] or H: switch tabs.\nOwned hardware is also tracked in Installed.", g.Name, m.ownedHardware(g.ID), m.engine.GeneratorCost(m.state, g.ID), g.ComputePerSecond, g.BotCapacity, g.DataCapacity, m.state.Resources.Credits)
	}
	if m.economyTab == economyInstalled {
		entries := m.workspaceInventory()
		if m.selectedInstalled >= len(entries) {
			return "Installed inventory", "No equipment or technologies acquired yet.\n\nPurchased upgrades, owned hardware and completed research appear here.\nLeft/Right, [ / ] or H: switch tabs."
		}
		e := entries[m.selectedInstalled]
		return "Installed inventory", e.body + "\n\nRead-only inventory. Effects are already active.\nLeft/Right, [ / ] or H: switch tabs."
	}
	upgrades := m.workspaceUpgrades(false)
	selected := m.selectedUpgrade
	if selected >= len(upgrades) {
		return "Upgrades", "No upgrades left to buy.\n\nOwned upgrades are in Installed.\nUse Left/Right, [ / ] or H to switch tabs."
	}
	u := upgrades[selected]
	state := "AVAILABLE"
	if hasUpgrade(m.state, u.ID) {
		state = "INSTALLED"
	} else if m.state.Resources.Credits < mathx.New(u.Cost) {
		state = fmt.Sprintf("NEED %d MORE CREDITS", u.Cost-m.state.Resources.Credits.Units())
	}
	effect := upgradeEffectText(u.Effects)
	if effect == "" {
		effect = u.Description
	}
	action := "[enter] purchase selected upgrade"
	return u.Name, fmt.Sprintf("UPGRADE\n\n%s\n\n%s\n\nCost    %d credits\nWallet  %s credits\nStatus  %s\n\nEffect\n%s\n\n%s\nLeft/Right, [ / ] or H: switch Upgrades / Hardware / Installed.", u.Name, u.Description, u.Cost, m.state.Resources.Credits, state, effect, action)
}

func (m Model) workspaceUpgrades(installed bool) []content.Upgrade {
	var upgrades []content.Upgrade
	for _, u := range m.engine.Catalog.Upgrades {
		if hasUpgrade(m.state, u.ID) == installed {
			upgrades = append(upgrades, u)
		}
	}
	return upgrades
}

func (m *Model) syncUpgradeSelection() {
	m.selectedUpgrade = min(max(0, m.selectedUpgrade), max(0, len(m.workspaceUpgrades(false))-1))
	m.selectedInstalled = min(max(0, m.selectedInstalled), max(0, len(m.workspaceInventory())-1))
	m.selectedResearch = min(max(0, m.selectedResearch), max(0, len(m.workspaceResearchNodes())-1))
}

// The compact fallback uses unfiltered catalog indices. Preserve the selected
// item, rather than its row number, when crossing the workspace size threshold.
func (m *Model) remapCatalogSelections(fromWorkspace bool) {
	upgrades, research := m.workspaceUpgrades(false), m.workspaceResearchNodes()
	var allUpgrades, shopUpgrades, allResearch, shopResearch []string
	for _, u := range m.engine.Catalog.Upgrades {
		allUpgrades = append(allUpgrades, u.ID)
	}
	for _, u := range upgrades {
		shopUpgrades = append(shopUpgrades, u.ID)
	}
	for _, n := range m.engine.Catalog.Research {
		allResearch = append(allResearch, n.ID)
	}
	for _, n := range research {
		shopResearch = append(shopResearch, n.ID)
	}
	remap := func(selected int, all, shop []string) int {
		from, to := all, shop
		if fromWorkspace {
			from, to = shop, all
		}
		if selected >= 0 && selected < len(from) {
			for i, id := range to {
				if id == from[selected] {
					return i
				}
			}
		}
		return 0
	}
	m.selectedUpgrade = remap(m.selectedUpgrade, allUpgrades, shopUpgrades)
	m.selectedResearch = remap(m.selectedResearch, allResearch, shopResearch)
}

type inventoryEntry struct{ label, body string }

func (m Model) ownedHardware(id string) int64 {
	for _, g := range m.state.Generators {
		if g.ID == id {
			return g.Count
		}
	}
	return 0
}

// Inventory is derived from the save state, never a second ownership ledger.
func (m Model) workspaceInventory() []inventoryEntry {
	var entries []inventoryEntry
	for _, u := range m.workspaceUpgrades(true) {
		body := fmt.Sprintf("INSTALLED UPGRADE\n\n%s\n\n%s", u.Name, u.Description)
		if effect := upgradeEffectText(u.Effects); effect != "" {
			body += "\n\nEffect\n" + effect
		}
		entries = append(entries, inventoryEntry{u.Name + " [upgrade]", body})
	}
	for _, g := range m.engine.Catalog.Generators {
		if count := m.ownedHardware(g.ID); count > 0 {
			entries = append(entries, inventoryEntry{fmt.Sprintf("%s x%d [HW]", g.Name, count), fmt.Sprintf("OWNED HARDWARE\n\n%s\n\nQuantity %d\nPer unit:\nCompute +%d/s\nBot capacity +%d\nData capacity +%d", g.Name, count, g.ComputePerSecond, g.BotCapacity, g.DataCapacity)})
		}
	}
	for _, n := range m.engine.Catalog.Research {
		if hasResearch(m.state, n.ID) {
			entries = append(entries, inventoryEntry{n.Name + " [tech]", fmt.Sprintf("COMPLETED TECHNOLOGY\n\n%s\n\n%s\n\nEffect\n%s", n.Name, n.Description, researchEffectText(n.Effects))})
		}
	}
	return entries
}

func (m Model) workspaceResearchNodes() []content.ResearchNode {
	var nodes []content.ResearchNode
	for _, n := range m.engine.Catalog.Research {
		if !hasResearch(m.state, n.ID) {
			nodes = append(nodes, n)
		}
	}
	return nodes
}

func (m Model) workspaceEconomyTitle() string {
	names := []string{"Upgrades", "Hardware", "Installed"}
	return "[2]─" + strings.Join([]string{names[m.economyTab], names[(m.economyTab+1)%3], names[(m.economyTab+2)%3]}, " | ")
}

func (m Model) workspaceCreditProduction() string {
	credits, interval := m.engine.ContractProduction(m.state)
	if credits == 0 {
		return "+0/s"
	}
	return fmt.Sprintf("+%d/%ds", credits, interval)
}

func (m Model) workspaceTargetDetail() (string, string) {
	if c := m.state.Corp; c != nil {
		if m.selectedMarket >= len(m.engine.Catalog.CorpMarkets) {
			return "Markets", "No markets in catalog."
		}
		market := m.engine.Catalog.CorpMarkets[m.selectedMarket]
		state := "LOCKED: secure earlier tiers first"
		if int64(m.selectedMarket) < c.MarketTier {
			state = "SECURED"
		} else if int64(m.selectedMarket) == c.MarketTier {
			state = "NEXT TIER"
		}
		return market.Name, fmt.Sprintf("MARKET EXPANSION\n\n%s\n\nCost           %d capital\nInfluence cost %d\nDemand         +%d%%\nInfluence gain %d\nValuation      +%d\nStatus         %s\n\nYour capital   %s\nYour influence %s\n\n[enter] secure next tier", market.Name, market.CostCapital, market.InfluenceCost, market.DemandBonusBP/100, market.InfluenceGain, market.ValuationGain, state, c.Capital, c.Influence)
	}
	if m.selectedTarget >= len(m.engine.Catalog.Targets) {
		return "Targets", "No targets in catalog."
	}
	target := m.engine.Catalog.Targets[m.selectedTarget]
	intel := targetIntel(m.state, target.ID)
	route := reachability(targetAvailable(m.state, target))
	if !targetAvailable(m.state, target) {
		route += " // requires access from " + target.RequiresTargetID
	}
	return target.Name, fmt.Sprintf("%s\n%s\n\nRoute      %s\nIntel      %d%% (%s)\nICE        %s\nReward     %s\nLayers     %d\nAccess     %s\nCooldown   %s\n\nRecon\n%s\n\n[i] recon  [enter] preflight\n\n%s", target.Name, target.Corporation, route, intel, intelConfidence(intel), targetICESummary(target, intel), targetLootSummary(target, intel), len(target.Layers), targetAccessLabel(m.state, target.ID), targetCooldownLabel(m.state, target.ID), targetReconStatus(m.state, target), m.targetsNextHint())
}

func (m Model) workspaceResearchDetail() (string, string) {
	if c := m.state.Corp; c != nil {
		if m.selectedCorpResearch >= len(m.engine.Catalog.CorpResearch) {
			return "R&D", "No technologies in catalog."
		}
		n := m.engine.Catalog.CorpResearch[m.selectedCorpResearch]
		return n.Name, fmt.Sprintf("CORPORATION R&D\n\n%s\n\n%s\n\nResearch %s/%d\n\n[d] study: 200 capital for 10 research\nTechnologies complete automatically at their threshold.\n\nAutomated R&D also consumes 1 compute per study.\n[5] configure R&D budget and compute reserve", n.Name, n.Description, c.Research, n.Threshold)
	}
	nodes := m.workspaceResearchNodes()
	if m.selectedResearch >= len(nodes) {
		return "Research", "No technologies left to research.\nCompleted technologies are in [2] Installed."
	}
	n := nodes[m.selectedResearch]
	prerequisites := missingResearchPrerequisites(m.state, n.Prerequisites)
	if prerequisites == "" {
		prerequisites = "all satisfied"
	}
	state := "AVAILABLE"
	cost := m.engine.ResearchCost(m.state, n.CostData)
	if hasResearch(m.state, n.ID) {
		state = "COMPLETE"
	} else if !researchPrerequisitesMet(m.state, n.Prerequisites) {
		state = "LOCKED"
	} else if m.state.Resources.Data < mathx.New(cost) {
		state = fmt.Sprintf("NEED %d MORE DATA", cost-m.state.Resources.Data.Units())
	}
	return n.Name, fmt.Sprintf("RESEARCH\n\n%s\n\n%s\n\nCost          %d data\nYou have      %s data\nPrerequisites %s\nStatus        %s\n\nEffect\n%s\n\n[enter] research selected node", n.Name, n.Description, cost, m.state.Resources.Data, prerequisites, state, researchEffectText(n.Effects))
}

func (m Model) workspaceLogRows(width int) []string {
	if len(m.state.EventLog) == 0 {
		return []string{"No events yet. Actions and operation results appear here."}
	}
	var rows []string
	for _, e := range m.state.EventLog {
		rows = append(rows, strings.Split(ansi.Wrap(fmt.Sprintf("T+%d %s: %s", e.Tick, e.Type, e.Message), width, ""), "\n")...)
	}
	return rows
}

func cleanWorkspaceBody(body string) string {
	lines := strings.Split(body, "\n")
	if len(lines) > 0 && strings.HasPrefix(lines[0], "NETRISE // ") {
		lines = lines[1:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func fabricationStatus(s game.State) string {
	if s.Fabrication == nil {
		return "idle"
	}
	return fmt.Sprintf("%d bot(s), %d tick(s)", s.Fabrication.Quantity, s.Fabrication.RemainingTicks)
}

func (m Model) workspaceHelp() string {
	return "PANELS\n\n[1] Status  [2] Upgrades/Assets  [3] Targets/Markets\n[4] Research  [5] Automation/Policies  [6] Command log\n[0] Main details\n\nTab / Shift+Tab move focus. Up/Down or j/k select an item.\nIn Runner panel [2], Left/Right, [ / ] or H switch tabs:\nUpgrades (shop), Hardware (repeatable), Installed (inventory).\nInstalled tracks owned upgrades, hardware and technologies.\nEnter buys the selected item or opens target preflight.\nInstalled is read-only; completed research leaves the shop.\nClick a panel or a list row to focus/select it.\nMouse wheel scrolls the panel under the pointer.\nPgUp/PgDn scroll long details and command log.\n\nStatus always shows current resources and production.\nCompute grows automatically; credits require Autodialer\nand enabled contracts in [5]. Payments stop at the budget.\nCorporation net capital rate is before optional policy spending.\n\nRunner: c contract, u compiler, f fabricate, b rig, i recon.\nCorporation: b hosting, s security, a archive, i ICE, d R&D.\n\nIn preflight: +/- commitment, 1/2/3 doctrine, Enter launch.\nIn battle: Space pause, 1/2/4 playback speed in main panel.\nRunner: r reinforce once, w withdraw.\nCorporation: e reserve ICE, x isolate asset.\n\nh progression guide | S accessibility | p prestige | q save and quit\n\nEsc returns to the selected panel."
}
