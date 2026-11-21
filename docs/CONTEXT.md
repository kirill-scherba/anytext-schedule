# Context — anytext-tasks

## Current state

The module shows the schedule of one installation: tasks with their next run, the journal of runs, and
an editor for both new and existing tasks. It is an AnyText module (a separate process, docs/MODULES.md
in anytext-gui, version 0.4.15 and newer) and takes everything from the installation's own schedule at
`/api/mcp/scheduler` (0.1.0, 21.11.2026).

## Decisions

- 21.11.2026: no database and no timers of its own. The clock lives in the installation; a second one
  would be a second truth, and a task created on the screen must be the task the agent sees.
- 21.11.2026: the module reaches the installation through `ANYTEXT_SELF` (passed by `StartModule`),
  not by guessing the port and not through the MCP gateway: the schedule is the installation's own
  endpoint, on loopback, without a token.
- 21.11.2026: the typed answer is `structuredContent`; an older installation sends the same value as
  JSON in the text part, and the module reads that too, so installing the module does not require
  updating the application.
- 21.11.2026: `enabled` defaults to true on create. A task the screen made that cannot run is the
  failure of 11.11.2026 (eleven tasks born paused) repeating itself.
- 21.11.2026: the screen is one self-contained document — the lesson of the calendar module in the
  remote client the same day.
- 21.11.2026: decorative glyphs are not used in buttons. The fonts on this machine carry no ▶/⏸/✎, and
  a button full of boxes is worse than a word.

## Limits of this version

- No cron expressions: the repeat is a duration (`30m`, `24h`, `168h`), which is what the installation
  understands.
- The journal shows the installation's last fifteen runs in the list and twenty per request; there is
  no paging over an old journal.
- A task belongs to the installation that owns it; the screen cannot see another installation's
  schedule.
- Editing one task of another owner is not refused here: the installation's own rules decide.

## Recent changes

- 21.11.2026: 0.1.0 — list with statuses and relative times, the journal, the editor, filters, the
  twenty-second refresh. Added in anytext-gui: `ANYTEXT_SELF` for module processes,
  `structuredContent` in the schedule and documents endpoints, the `scheduler_runs` tool.
