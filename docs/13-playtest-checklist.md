# NETRISE playtest checklist

This checklist is intentionally local and manual. It collects no telemetry and
does not require a network account. Record observations in a scratch note, not
inside save files.

## Build and launch

From the repository root:

```text
go run ./cmd/netrise validate-content
go run ./cmd/netrise playtest --faction runner --seed 17
go run ./cmd/netrise playtest --faction corp --seed 17
make smoke SEED=17 TICKS=600
./scripts/smoke.ps1 -Seed 17 -Ticks 600
./scripts/package-windows.ps1 -OutputDirectory ./tmp/package-output
bash ./scripts/package-unix.sh ./tmp/package-output
go run ./cmd/netrise --data-dir ./tmp/playtest-runner
go run ./cmd/netrise corp --data-dir ./tmp/playtest-corp
```

The `playtest` reports are deterministic JSON baselines for the scripted first
loop, including recon and battle checkpoint ticks. Use them to compare catalog
changes before and after a manual session; they are not a replacement for
observing the player-facing TUI.

Use separate data directories for the two factions. Delete those temporary
directories between fresh-run sessions; keep one copy when testing reopen and
offline reconciliation.

## Runner first loop

Start a fresh Runner campaign and note the time for each checkpoint:

1. Collect contracts until the overview explains the compiler purchase.
2. Open `[g]` Upgrades, buy `Secondhand Compiler`, and confirm the installed
   state remains after quitting and reopening.
3. Fabricate bots, open `[t]` Targets, inspect the ICE/reward uncertainty, and
   run recon before launching the first breach.
4. Use preflight to compare at least two doctrines or commitment levels; record
   why the chosen option is affordable and reachable.
5. Watch the battle playback, then inspect Result and Archive. Use `[up/down]`
   to browse older events and confirm the next action is explicit after both
   victory and withdrawal.
6. Enable one safe automation policy with a finite budget and verify it stops
   at the configured cap.

## Corporation first loop

Start a fresh Corporation campaign and note the time for each checkpoint:

1. Build `Transit Hosting`, then install `Security Desk` and inspect the ICE
   capacity increase.
2. Open the report and compare gross revenue, upkeep and operating margin.
3. Allow an active-play incursion to start. Deploy reserve ICE or isolate an
   asset, then inspect the Result and Archive screens.
4. Repair or recover a damaged asset and confirm the overview explains the
   recovery action.
5. Configure maintenance or R&D with a finite budget and verify it does not
   spend during offline time.

## Terminal and accessibility matrix

Run the short launch/quit flow on each available host:

- Linux Bash and Fish
- Windows Terminal with PowerShell and CMD
- macOS Terminal

Also repeat the overview and battle flow with:

```text
NO_COLOR=1
NETRISE_HIGH_CONTRAST=1
NETRISE_REDUCED_MOTION=1
NETRISE_ASCII=1
```

At 80×24, confirm the action rail, current objective, unavailable-action
reason and `NEXT:` hint remain visible. Open Upgrades and move through the
full list with `[up/down]`; the visible window should scroll without hiding
the action rail. Confirm the last row retains the focused panel's controls,
panel navigation, help and quit keys. At a smaller size, confirm the long
Target, Settings and Help lines wrap cleanly, the compact view remains usable,
and quitting still writes a valid save.

For the persistent panel layout, repeat at 80x24, 120x32 and a maximized
terminal without changing the terminal's reported size with `stty`:

- Verify all four corners and both vertical edges remain connected, including
  after a resize. The goal, status and action rows must remain visible.
- Use `2`, select the compiler and confirm the full row has a selection
  background while the active frame alone changes border color.
- Click a different visible row after scrolling and resizing; its details
  and purchase must match that exact row.
- Use `[`/`]` for the hardware tab, `3` for targets, `4` for research,
  `5` for budgets and `6` for the command log. Use `Tab` and `Shift+Tab`
  to confirm focus movement independently of item selection.
- Confirm buying locked research reports its prerequisite and does not buy
  a different available node. Opening preflight must not launch an attack.
- Finish a battle, inspect Result and use `q` to save and restore the terminal.
- Keep Upgrades focused for several seconds: Status compute must continue
  increasing with its displayed rate. Credits start at `+0/s`; buy Autodialer,
  enable contracts in `[5]` and verify the burst rate and budget stop.
- After purchases, check that owned upgrades and completed technologies leave
  their shop lists and appear in `[2]` Installed alongside hardware quantities.
  Buying again from the filtered shop must act on the newly selected item.
  Inventory Enter must not spend resources; reopen the save and inspect it again.
- Focus `[2]` and cycle all three tabs in both directions with Left/Right and
  brackets; H also cycles forward. Tab must still move between panels.
- Attempt an unaffordable purchase: `ERROR:` must be red and remain visible
  through background production, until a successful action replaces it.
  Verify a readable error prefix with `NO_COLOR` and red in high contrast.

## Feedback to record

For each session record only:

- time to first meaningful purchase, recon and breach/incursion;
- whether the next action was obvious without opening help;
- whether resource caps and risk estimates were understandable;
- whether automation removed repetitive work without removing decisions;
- whether any command felt unexpectedly unavailable or destructive;
- terminal size, shell, accessibility environment and faction.

The first balance pass should use these observations to adjust catalog data,
not simulation invariants or the Runner/Corporation asymmetry.
