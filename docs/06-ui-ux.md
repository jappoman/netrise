# 06. Native TUI design and UX

## Product requirement
The exact same TUI must work in a **real user's terminal** and later within a **bundled terminal window** launched by Steam. Do not implement two separate user interfaces or rely on Bash-specific behavior. Use Bubble Tea v2 + Lip Gloss with version-specific verified APIs.

## Core navigation
Top bar: faction emblem, campaign name, uptime, key notifications.
Primary tabs: `Overview`, `Operations`, `Assets`, `Research`, `Archive`, `Settings`.
Runner labels: `Targets`, `Rig`, `Intel`; Corp labels: `Portfolio`, `Security`, `Markets`.
Global: `Tab` switch panel, arrows/jk navigate, `Enter` confirm, `Esc` back, `?` help, `q` quit with safe save. Printable keys must not collide with active text input. Offer remapping later.

## Screen layouts
### Overview
- Runner: credits, compute/s, bots stock/cap, data, heat, active fabrication/recon, next unlock.
- Corp: capital/s, compute allocation, research/s, stationed/reserve ICE, reputation/exposure, contracts.
- Show both stock and rate; short explanations for caps/throttling.

### Target browser / Corp portfolio
- Target name, industry, known security range, loot estimate, route reachability, intelligence quality, cooldown.
- Hide confidential Corp internals from Runner unless legitimately revealed by recon.
- Corp: assets list, current protections, profit margins, sensitive data and possible security alerts.

### Preflight
- Target, bot commitment (slider via +/- or cursor and quick percentages), doctrine selection, intel confidence.
- Confirmation must show exact bots committed and a bounded risk estimate. Deny unaffordable actions clearly.

### Active battle
- Side-by-side combatants where terminal width allows; otherwise vertical.
- Prominent bars: attacking bots, ICE, layer integrity, trace.
- Timeline: limited events with UTC-free fictional timestamps or tick counter.
- Controls: `r` reinforce once, `w` withdraw, `space` pause, `1/2/4` playback speeds, `?` explain values.
- Explicit result screen including loot, survivors, net changes and explanation.
- Visual rendering must **never** determine game ticks.

### Research and automation
- Locked/unlocked/affordable states; show prerequisites and exact effects.
- Automation policies list budgets, thresholds, safe operation types, current state.

## Example screen (visual direction, not pixel-exact contract)
```text
┌ NETRISE // RUNNER TERMINAL ────────────────── 00:17:42 ┐
│ CREDITS 1.24K (+12/s)   COMPUTE 48/s   BOTS 220/400 │
│ HEAT 18%               DATA 320       GHOST KEYS 0 │
├ TARGET: KUROSAWA INDUSTRIES / ARCHIVE 03 ───────────┤
│ Intel: MODERATE  ICE: 400–520  Reward: 220–310 CR   │
│ Doctrine: STEALTH       Commitment: 160 bots (73%) │
│                                                        │
│ PERIMETER    [########.......] 53%                     │
│ RUNNER BOTS  136          DEFENDER ICE  410            │
│ Trace        [###............] 19%                     │
│ [t+18] Layer 01 counterattack: 4 bots lost              │
│ [t+19] Runner pressure: 12 integrity damage            │
│                                                        │
│ [SPACE] Pause  [R] Reinforce  [W] Withdraw  [?] Help   │
└────────────────────────────────────────────────────────┘
```

## Responsive behavior
- Preferred terminal at least 100x30; functional minimum target **80x24**.
- At 80x24 collapse secondary panels and show key values.
- Below 80x24 show a safe compact view with instructions, never panic.
- Handle resize events, SIGINT, terminal focus changes, Unicode width and Windows ANSI support.
- No hard dependency on Nerd Fonts, truecolor, mouse or braille glyphs. ASCII fallback where Unicode unsupported.

## Visual specification
Runner: phosphor green, muted teal, soot black, emergency red. Corp: amber, pale paper, charcoal, red security alerts. Noir retrofuture, deliberately restrained neon.
- Avoid continuously flashing visuals, audio surprises or fake destructive system warnings.
- Respect NO_COLOR and provide 16-color, high-contrast and reduced-motion modes.
- `NO_COLOR=1` disables styling; `NETRISE_HIGH_CONTRAST=1` switches the title
  rail to a bold white-on-black treatment, with `NO_COLOR` taking precedence.
- Do not overwrite real shell history, execute user shell or access clipboard by default.
- Clear distinction between fictional in-game commands and real CLI.
- Text must remain selectable where host permits; avoid high-frequency full-screen disruptive repaints.

## Information design
A player should answer at a glance: What is increasing? Why? What can I afford? What can I attack? What do I risk? What just happened?
- Numbers use compact suffixes in panels and full values on inspect (e.g. 12.4K / 12,400).
- Display uncertainty honestly (`estimated ICE 400–520`).
- Include event explanation: `Countermeasure: +20% ICE attrition`.
- Support pause and instant skip of lore typing. All important messages persist in Archive.

## Self-explanatory screens

Every player-facing screen must explain itself without requiring a manual or
prior memory of the controls. Keep a compact, persistent action rail visible
at the bottom or beside the primary content. It should show:

- the current objective or state (`NO ACTIVE BATTLE`, `FABRICATION RUNNING`);
- the actions currently available and their keys;
- the next useful action for a new or returning player;
- concise reasons for locked or unaffordable actions.

The rail is contextual, not a modal tutorial: it must remain visible while
the player can still inspect the main screen. Detailed explanations belong to
the `?` help view and must not obscure the simulation by default.

## Steam host decision record
Later evaluate embedded terminal host (e.g. a lightweight native window with VT emulator) versus OS terminal launcher. The terminal host must launch local game executable, propagate resize/keyboard input correctly, and not run arbitrary shell instructions. Investigate Steam Overlay, achievements and close behavior on each platform separately. **Do not build host during MVP.**

## Implemented panel rendering (2026-12-23)

The desktop terminal layout now follows the window rendering model inspected
in lazygit/lazydocker. Both upstream applications are written in Go and use
gocui. Relevant upstream source inspected at fixed revisions:

- [Lazydocker view setup](https://github.com/jesseduffield/lazydocker/blob/596fd59df6b088bb1e38c5bb08cd4fbf28b3ebfb/pkg/gui/views.go): rounded frame glyphs, separate default text colors, title prefixes and selected-row backgrounds.
- [Gocui frame and title drawing](https://github.com/jesseduffield/lazydocker/blob/596fd59df6b088bb1e38c5bb08cd4fbf28b3ebfb/vendor/github.com/jesseduffield/gocui/gui.go): content, frame edges, corners and title are distinct drawing passes.
- [Lazydocker arrangement](https://github.com/jesseduffield/lazydocker/blob/596fd59df6b088bb1e38c5bb08cd4fbf28b3ebfb/pkg/gui/arrangement.go): fixed-size and weighted windows, with the focused panel expanding on shorter terminals.
- [Lazygit view model](https://github.com/jesseduffield/lazygit/blob/091525175f7755090c19eec8d869d47d72cee5df/pkg/gocui/view.go): independent window bounds, cursor and scroll origin.

NETRISE implements these rendering and interaction patterns in its existing
Bubble Tea v2/Lip Gloss v2 adapter. No upstream implementation is vendored or
copied. Framework migration is unnecessary to achieve connected box-drawing
frames; the previous renderer's ASCII frame assembly and post-layout text
wrapping were the causes of the visual defects.

`internal/tui/panel.go` defines terminal-cell bounds, frame rendering, title
and list-footer placement, separate styles for content/borders/selection and
the bounded compositor. It uses Lip Gloss v2's total outer width/height
semantics. `workspace.go` allocates rectangles and reserves the final three
rows for goal, status and actions before sizing panels. `workspace_input.go`
uses those same rectangles for keyboard focus, row selection and mouse hits.
Completed frames never pass through the legacy text wrapping renderer.

At 80x24 and above, the persistent panels are:

- `[1]` Status;
- `[2]` Upgrades/Hardware/Installed for Runner or Assets for Corporation;
- `[3]` Targets or Markets;
- `[4]` Research or Corporation R&D;
- `[5]` Automation or Corporation Policies;
- `[0]` selected details, preflight, playback, results and reference views;
- `[6]` independently scrollable command log.

`Tab`/`Shift+Tab` cycle focus; digits focus their corresponding frame.
Arrows or `j/k` move the selected row, and `Enter` acts on that exact item.
Focus `[2]`, then use `Left`/`Right`, `H` or `[`/`]` to cycle its tabs.
Upgrades contains only unowned upgrades. Hardware supports repeat purchases
and displays owned quantities alongside the next unit price. Installed is a
read-only inventory of purchased upgrades, hardware quantities and completed
technologies, with effect details; its unselected rows use muted text.
Completed Runner technologies leave the Research purchase list as well.
`PgUp`/`PgDn` scroll long details or the command log. Mouse clicks and wheel
events use viewport coordinates, including scrolled lists after a resize.
During preflight, digits `1/2/3` select doctrines when the main panel is focused;
during battle, `1/2/4` select playback speed there. The action rail explains
those local meanings. Below 80x24, the existing compact display is retained.

Unicode rounded borders are the default. `NETRISE_ASCII=1` selects actual
ASCII frame glyphs rather than substituting question marks into Unicode
borders. `NO_COLOR=1` removes styling and retains a visible focus/selection
marker. High contrast supplies a white focus border and a white selected-row
background. Terminal background colors are inherited from the host.

Status permanently reserves three content rows for resource stocks and live
production, even while another panel is focused. Runner compute is automatic
from the start. Credits display `+0/s` until the Autodialer contract policy is
enabled, then the actual burst payout/cadence (normally `+10/4s`), and return
to zero when its finite budget is exhausted. This does not change balance.
Corporation net capital is gross minus upkeep, before optional policy spends.
Command/save failures use a red, bold `ERROR:` status, with a bright red
high-contrast variant and a textual marker under `NO_COLOR`. Background events
do not erase an outstanding error; the next successful user action clears it.
