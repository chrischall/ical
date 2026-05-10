---
title: "MCP Server"
weight: 5
---

`ical mcp` runs an MCP (Model Context Protocol) server over stdio so MCP-aware clients can drive macOS Calendar through ical.

## Quick start

```bash
ical mcp --print-config | pbcopy
```

Paste the snippet into `~/Library/Application Support/Claude/claude_desktop_config.json` (Claude Desktop), or the equivalent file for your client.

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--read-only` | off | Only register read tools (no create/update/delete/import). |
| `--log-file <path>` | stderr | Append structured JSON logs to a file. |
| `--print-config` | off | Print a JSON config snippet and exit without starting the server. |

## Tools

### Read

- **`list_events`** — events in a date range, with calendar/search/attendee filters.
- **`get_event`** — single event by ID.
- **`search_events`** — substring match in title/location/notes.
- **`today_events`**, **`upcoming_events`** — convenience shortcuts.
- **`list_calendars`** — every calendar including read-only ones.
- **`export_events`** — JSON/CSV/ICS payload returned as a string.

### Write

- **`create_event`** — full event creation including recurrence and alerts.
- **`update_event`** — partial updates; only fields you pass change.
- **`delete_event`** — single ID or batch via `event_ids`.
- **`create_calendar`**, **`update_calendar`**, **`delete_calendar`** — calendar CRUD.
- **`import_events`** — bulk-create from inline JSON or CSV (no filesystem access).

All write tools are suppressed when the server is started with `--read-only`.

## Permissions

The first time the server runs, macOS will prompt for Calendar access on behalf of the *parent process* (e.g., Claude Desktop). If the dialog doesn't appear or is denied, open **System Settings → Privacy & Security → Calendars** and enable the parent app.
