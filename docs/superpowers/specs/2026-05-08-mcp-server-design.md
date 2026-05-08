# ical MCP Server Mode — Design

**Date:** 2026-05-08
**Status:** Draft, pending implementation plan
**Author:** Chris Hall (`chrischall/ical` fork)
**Upstream:** `BRO3886/ical`

## Goal

Add a Model Context Protocol (MCP) server mode to `ical` so Claude Desktop, Claude Code, Codex, and other MCP-aware clients can drive the user's macOS Calendar through the same EventKit-backed engine the CLI already uses. One binary, no extra processes, no new dependencies on AppleScript or external services.

The deliverable is a new entry point — `ical mcp` — that runs an MCP server over stdio for the lifetime of the process and exposes the full set of calendar capabilities currently available via the CLI. A `--print-config` helper flag emits a ready-to-paste JSON snippet for client config files.

## Non-Goals

- HTTP, SSE, or WebSocket transports (stdio only for v1).
- A separate daemon, launchd plist, or background service. The server starts on demand from the calling client and exits when stdin closes.
- Auth, multi-tenant access, or sandboxing. The server runs as the user, with the same EventKit permissions the CLI already requires.
- Writing or modifying client config files on the user's behalf. The `--print-config` flag emits JSON to stdout for the user to paste; we never touch `claude_desktop_config.json` or its peers.

## Invocation

`ical mcp` is a new top-level cobra subcommand registered alongside `list`, `add`, etc. Without flags it starts the stdio MCP server and runs until stdin closes.

Flags on the subcommand:

- `--read-only` — disables every tool that mutates state (create, update, delete, import, calendar create/update/delete). Read tools remain.
- `--log-file <path>` — append diagnostic logs to this file. Without it, logs go to stderr.
- `--print-config` — print a ready-to-paste JSON config snippet to stdout and exit 0 *without* starting the server. The snippet uses `os.Executable()` to fill in the absolute path of the running binary. Output is the standard `mcpServers` shape understood by Claude Desktop, Claude Code, Codex, and most other MCP clients.

Persistent root flags `--no-color` and `-o / --output` are silently ignored when the server is running (no TTY, stdout reserved for JSON-RPC). The background update check is skipped automatically for `ical mcp` (same code path that already excludes `--output json` and piped stdout).

A typical client config — exactly what `--print-config` emits:

```json
{
  "mcpServers": {
    "ical": {
      "command": "/Users/you/go/bin/ical",
      "args": ["mcp"]
    }
  }
}
```

Users pipe to `pbcopy` or merge into their existing config:

```bash
ical mcp --print-config | pbcopy
```

## Transport & Library

- **Transport:** stdio. The official SDK's `StdioTransport` reads JSON-RPC from `os.Stdin` and writes to `os.Stdout`. Anything else the server prints to stdout will corrupt the channel — *all* logging must go to stderr or a file.
- **Library:** `github.com/modelcontextprotocol/go-sdk` (current latest: v1.6.0). This is the official Go MCP SDK from the MCP project. Chosen over `mark3labs/mcp-go` because the user prefers the official SDK and it tracks protocol changes first-hand.

## Tool Surface

Full parity with current CLI verbs — the user picked "full," so calendar CRUD and import/export are included. Tool names follow `snake_case`, descriptions are written for an LLM caller.

### Read tools

| Tool | Maps to CLI | Notes |
|---|---|---|
| `list_events` | `ical list` | Args: `from`, `to` (date strings, NL or ISO), `calendar` (string or array), `exclude_calendar` (array), `calendar_id`, `search`, `attendee`, `exclude_recurring` (bool), `sort_by` (start/title/calendar). Returns sorted events. |
| `get_event` | `ical show` | Args: `event_id` (full or partial UUID prefix). Returns single event detail. |
| `search_events` | `ical search` | Args: `query`, `from`, `to`. |
| `today_events` | `ical today` | No args. |
| `upcoming_events` | `ical upcoming` | Args: `days` (default 7). |
| `list_calendars` | `ical calendars list` | No args. Returns calendars with name, identifier, source, type, color, isReadOnly. |
| `export_events` | `ical export` | Args: same range/filter args as `list_events`, plus `format` (`json`/`csv`/`ics`). Returns the serialized payload as a string in the tool result. No filesystem write. |

### Write tools (suppressed under `--read-only`)

| Tool | Maps to CLI | Notes |
|---|---|---|
| `create_event` | `ical add` | Args: `title` (required), `start`, `end`, `all_day`, `calendar`, `location`, `notes`, `url`, `alerts` (array of natural-language offsets like `"15m"`, `"1h"`), `no_alerts` (bool — sets `SuppressDefaultAlarms`), `recurrence` (object: `frequency`, `interval`, `count`, `until`, `by_day`, etc.), `attendee_emails` (array — string only, EventKit limitation). Returns created event. |
| `update_event` | `ical update` | Args: `event_id` plus any subset of the create fields. Partial updates — unspecified fields untouched. |
| `delete_event` | `ical delete` | Args: `event_id` (string) or `event_ids` (array). No interactive confirmation — caller is responsible for asking the user. |
| `create_calendar` | `ical calendars create` | Args: `name`, `source` (optional), `color` (optional). |
| `update_calendar` | `ical calendars update` | Args: `calendar_id`, plus optional `name`, `color`. |
| `delete_calendar` | `ical calendars delete` | Args: `calendar_id`. Read-only calendars (subscribed/birthday) reject. |
| `import_events` | `ical import` | Args: `format` (`json`/`csv`), `data` (string with the file contents inline), `calendar` (target). No filesystem path — caller passes the payload. |

The "alerts as natural-language offset" + "recurrence as structured object" shapes mirror what the existing `cmd/ical/commands/add.go` interactive form accepts, so reused helpers (`parseRepeatDays`, `buildRecurrenceRule`) port over with minimal change.

## Architecture

```
ical/
├── cmd/ical/commands/
│   └── mcp.go               # NEW — `ical mcp` subcommand, flags, --print-config,
│                            #   calls mcp.Run(ctx, opts)
└── internal/
    ├── calclient/           # NEW — narrow interface over go-eventkit (test seam)
    │   ├── client.go        # Client interface + New() returning real impl
    │   └── fake.go          # in-memory fake for tests (build tag _test)
    ├── calfilter/           # NEW — pure filter helpers moved from cmd/ical/commands
    │   ├── filter.go        # filterExcludedCalendars, filterRecurring, etc.
    │   └── filter_test.go   # tests moved from list_test.go
    └── mcp/                 # NEW — MCP server entry point and tool handlers
        ├── server.go        # NewServer(opts), Run(ctx) — wires StdioTransport
        ├── tools_events.go  # list/get/search/today/upcoming/export/create/update/delete
        ├── tools_calendars.go
        ├── tools_import.go
        ├── convert.go       # calendar.Event ⇄ JSON shape; reuses internal/export
        ├── args.go          # arg structs + go-sdk schema annotations
        └── server_test.go   # in-process JSON-RPC round-trip tests
```

### Calendar client interface (extraction)

Today, every cobra command calls `calendar.New()` directly. To make MCP tool handlers testable without a real EventKit (which can't run in CI / on Linux), extract a narrow interface:

```go
// internal/calclient/client.go
package calclient

type Client interface {
    List(ctx context.Context, opts ...calendar.ListOption) ([]calendar.Event, error)
    Get(ctx context.Context, id string) (calendar.Event, error)
    Create(ctx context.Context, in calendar.CreateEventInput) (calendar.Event, error)
    Update(ctx context.Context, in calendar.UpdateEventInput) (calendar.Event, error)
    Delete(ctx context.Context, id string) error
    Calendars(ctx context.Context) ([]calendar.Calendar, error)
    CreateCalendar(ctx context.Context, in calendar.CreateCalendarInput) (calendar.Calendar, error)
    UpdateCalendar(ctx context.Context, in calendar.UpdateCalendarInput) (calendar.Calendar, error)
    DeleteCalendar(ctx context.Context, id string) error
}
```

`calclient.New()` returns the real `go-eventkit` client. Cobra commands keep working unchanged (they get the real client). Tests inject a fake. This is the only structural refactor in scope.

### Tool handler shape

Each handler is a thin adapter over `calclient.Client`. Pseudocode:

```go
func (s *Server) listEvents(ctx context.Context, req *mcp.CallToolRequest, args ListEventsArgs) (*mcp.CallToolResult, ListEventsResult, error) {
    from, to, err := parseRange(args.From, args.To) // dateparser
    if err != nil { return errResult(err) }
    opts := buildListOptions(args)                  // shared with CLI
    events, err := s.cal.List(ctx, opts...)
    if err != nil { return errResult(err) }
    events = applyClientFilters(events, args)       // exclude_recurring, etc.
    return ok(ListEventsResult{Events: toJSONEvents(events)})
}
```

Filter helpers (`filterExcludedCalendars`, `filterRecurring`, `attendeeMatches`, `normalizeCalendarName`) are already pure and live in `cmd/ical/commands/list.go`. Move them to `internal/calfilter/` so both packages can import without circular deps. (Tests come along.)

### Date parsing

Reuse `go-eventkit/dateparser` exactly like the CLI does. NL and ISO both work. A nil/empty `from` defaults to "today", a nil/empty `to` defaults to "today + 7 days" — same defaults the CLI's `list` uses, documented in tool descriptions.

`endOfDayIfMidnight()` semantics also port over: a `to` that parses to midnight is bumped to 23:59:59 of that day, so "from 2026-05-08 to 2026-05-09" is inclusive of the 9th.

## Output Format

Every tool returns a structured result. The go-sdk supports both unstructured `Content` blocks and structured outputs; we use **structured** for everything so callers get typed JSON without parsing prose.

Event JSON shape matches `internal/export/json.go` (same field names, same date format — RFC 3339). Reusing it guarantees the MCP output can be round-tripped through `import_events`.

## Errors

Errors are returned via the SDK's standard error path — `*mcp.CallToolResult{IsError: true, Content: [...]}` with a structured payload:

```json
{
  "code": "permission_denied | not_found | invalid_args | read_only | upstream",
  "message": "human-readable, safe to show the user"
}
```

Permission denial gets a special-cased message: *"ical needs Calendar access. Open System Settings → Privacy & Security → Calendars and enable ical."* This is the single most common failure mode and worth catching by string match on go-eventkit's error before falling through to the generic upstream code.

## Logging

- Default: stderr, structured (one JSON object per line). Levels: `debug`, `info`, `warn`, `error`.
- `--log-file <path>`: append to file in same format.
- Each request logs: tool name, arg keys (not values — privacy), duration, outcome.
- **stdout is sacred.** No `fmt.Println`, no panics that escape to stdout, nothing. The `mcp` subcommand's RunE redirects `log.Default()` to stderr before any other code runs. `--print-config` is the only path that intentionally writes to stdout — and it never starts the server.

## Read-Only Mode

`--read-only` is honored at server-init time: write tools simply aren't registered with the SDK. Clients see the reduced tool list cleanly and can't even attempt a write call. This is preferred over runtime checks because it prevents accidental tool drift if a future bug forgets to gate a handler.

## Cancellation & Lifetime

- The MCP run loop ties to `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`. SIGINT/SIGTERM trigger graceful shutdown.
- Long-running tool calls (e.g., a `list_events` over a multi-year range) check `ctx.Done()` between EventKit pages where the underlying API allows; otherwise they run to completion. Tool descriptions warn callers to keep ranges bounded.
- When stdin closes (parent client exited), the SDK's transport returns and `Run` exits 0.

## Testing

Three layers, in order of cost:

1. **Pure-Go unit tests** — for `convert.go` (event ↔ JSON), `args.go` (validation), `internal/calfilter/*` (the moved filter helpers). Already covered for filters; convert/args are new.
2. **Tool handler tests with a fake `calclient.Client`** — one test per tool covering the happy path plus the most likely error (invalid args, not found, permission denied). No EventKit, runs on any platform in CI.
3. **In-process JSON-RPC round-trip tests** — start an `mcp.Server` against a fake client, send `tools/list` and `tools/call` over an in-memory pipe (the official SDK ships a helper for this), assert responses. Verifies wire-format compatibility without spawning a subprocess.

Manual smoke test as a release gate: connect Claude Desktop, run `list_events` and `create_event` against a throwaway test calendar, verify behavior.

## Documentation

- `README.md` gets a new "MCP server" section: `ical mcp --print-config | pbcopy`, where to paste it, a list of tools.
- `website/content/docs/` gets a new `mcp.md` page with the same content plus a longer tool reference.
- `CLAUDE.md` "Architecture Rules" gains: *"`ical mcp` is a separate command surface. All tool handlers go through `internal/calclient.Client`, never `calendar.New()` directly. Stdout in MCP server mode is reserved for the JSON-RPC channel — log to stderr or a file. `--print-config` is the only path that prints to stdout from `ical mcp`."*

## Risks & Open Questions

- **EventKit permission UX in MCP mode.** First-run will pop a system dialog from a process spawned by Claude Desktop. The user may not realize where the prompt came from. The permission-denied error message above mitigates this; we may also want a one-time `ical mcp doctor`-style command later, out of scope for v1.
- **go-eventkit API surface.** `calclient.Client` assumes the methods listed exist with those signatures. The implementation step verifies against `v0.7.0` and adjusts. If go-eventkit lacks something (e.g., `CreateCalendarInput` shape), the spec's calendar-CRUD tools may need partial rework, but no such gap is known today.
- **Tool description quality.** LLM tool selection lives or dies by descriptions. Each tool's description gets a sentence on purpose, an example invocation, and a note on date semantics. Reviewed as part of implementation, not later.

## Out of Scope (parking lot)

- HTTP/SSE transport.
- Resources / prompts / sampling APIs (only tools for v1).
- A `tail -f`-able event subscription tool.
- Permissions onboarding helper.
- Writing client config files directly (we print only — users paste). Bundling MCP-client setup into `ical skills install` stays out.
