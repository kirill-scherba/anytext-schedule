# anytext-schedule — the schedule module of AnyText

A screen over the installation's own clock: what is scheduled, when it will run, what came out last
time, and the buttons to run, pause, edit or delete a task. The tasks themselves live inside AnyText —
an agent creates them with `scheduler_create`, a person works with them here (`/api/mcp/scheduler`).

```
person ──► AnyText (proxy /api/module/tasks/) ──► anytext-tasks :7850 ──► installation itself
                                                        │                 /api/mcp/scheduler
                                                        └── tasks, runs   (JSON-RPC, structuredContent)
```

## What it needs

- AnyText 0.4.15 or newer: a module process is started with `ANYTEXT_SELF`, the address of its own
  installation, and the schedule endpoint answers with `structuredContent`.
- Nothing else: no MCP server, no token, no second database. An older installation still works — the
  schedule has always sent its answer as JSON in the text part, and the module reads that too.

## Build and install

```bash
CGO_ENABLED=0 go build -o ~/.local/bin/anytext-tasks .

curl -s -X POST http://127.0.0.1:7787/api/command -H 'Content-Type: application/json' -d '{
  "command":"modules.install",
  "args":{"id":"tasks","name":"Задачи","names":{"ru":"Задачи","en":"Tasks"},"version":"0.1.0",
          "addr":"127.0.0.1:7850",
          "command":["'"$HOME"'/.local/bin/anytext-tasks","-addr","127.0.0.1:7850"],
          "auto_start":true}}'

curl -s http://127.0.0.1:7787/api/module/tasks/health   # {"status":"ok"}
```

The window shows it under the puzzle button; the screens are at `/api/module/tasks/ui/`.

## The screen

| Part | What it does |
|---|---|
| tasks | each task: name, status, when it runs next (relative and absolute), repeat, runs, agent and model, the action, the last result |
| buttons | «Запустить» runs now, «Пауза»/«Продолжить» switches the task, «Изменить» opens the editor, `×` deletes |
| filters | all, active, paused, failed |
| journal | the last runs of the installation: when, task, status, duration, result |
| editor | title, what to do, the first run, the repeat (15 min … a week, or a Go duration of your own), agent, model, enabled |

Long actions and results are clamped to a few lines and open on a click. The screen refreshes itself
every twenty seconds unless the tab is hidden or a person is editing — a clock is worth watching.

The screen is **one self-contained document** (styles and script inside the page): a module's frame is
filled through the relay, and a `<link>` or a `<script src>` from that frame carries no account token.
This is item 4 of the "what works" checklist in `docs/MODULES.md` of `anytext-gui`.

## API

| Request | Answer |
|---|---|
| `GET /health` | `{"status":"ok"}` |
| `GET /api/status` | module version, installation address, whether the clock answers, and why not |
| `GET /api/tasks` | `{owner, tasks, runs}` — the tail of the journal comes with the list |
| `GET /api/runs?id=…&limit=…` | the journal of one task (or of all of them) |
| `POST /api/tasks` | create; `enabled` defaults to true — a task the screen made must run |
| `PATCH /api/tasks?id=…` | change only the fields sent; `"every": ""` means a one-off |
| `POST /api/tasks/toggle?id=…&enabled=true\|false` | pause or resume |
| `POST /api/tasks/run?id=…` | run now |
| `DELETE /api/tasks?id=…` | delete; the journal stays |

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `-addr` | `127.0.0.1:7850` | where the module listens (loopback only) |
| `-install` | `$ANYTEXT_SELF` | the installation, `http://127.0.0.1:7787` when nothing is set |

## Tests

```bash
go vet ./... && go test ./...
```

A fake installation answers the schedule tools, so the tests need neither a running AnyText nor a
license: reading `structuredContent`, the fallback to JSON in the text part, the shapes of a task and a
repeat, partial updates, the four write paths, and the page's self-containment.
