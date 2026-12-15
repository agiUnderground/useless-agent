# Execution engines

Everything between the chat **Send** button and the LLM API is an execution
engine. The host (`internal/task`) owns the task queue, the websocket/UI state
and the reporting contract; the engine owns the actual agent loop.

## Layout

```
execution-engine/
  engine.go        # contract: Engine, Task, Info, Host capabilities, Reporter
  registry.go      # global name/version registry and default selection
  default/
    v1/            # the Default engine, version 1
      engine.go    # observe -> plan -> act -> verify -> replan loop
      llm.go       # prompts, action schema parsing and LLM calls
```

Each engine gets its own directory. Every engine directory **must** contain
version directories (`v0`, `v1`, `v2`, ...) and the implementation lives inside
the version directory. The registry key is `<name>/<version>`; the UI shows the
name and version.

## Engine inputs

An engine receives exactly three things from the host:

1. **Task** – the main task text plus the selected provider/model/thinking level.
2. **Session access** – screenshots, cursor position, window list and the task
   artifact directory (`Dependencies.Session`).
3. **LLM access** – a chat client for any configured provider/model
   (`Dependencies.LLM`).

Everything else is engine-internal: how it processes observations, which prompts
it adds, whether it uses actions at all, which action format it negotiates with
the model, how it loops, verifies and replans, and how it parses responses.

## Enforced outputs

Engines do not touch the task manager or websocket layer directly. They report
through `Dependencies.Reporter`:

* task state (`completed`, `broken`, `canceled`, ...);
* subtask/action progress events for the live UI;
* statistics such as token usage (`AddTokens`).

The host enforces the terminal-state contract: if an engine returns, panics, or
exits without reporting a terminal status, the task is marked `broken`.

## Adding a new engine

1. Create `execution-engine/<name>/v1/` with a package implementing
   `executionengine.Engine` (`Info()` and `Run(ctx, task, deps)`).
2. Call `executionengine.Register(New())` from the package `init()` (or import
   the package with a blank import from `internal/task`).
3. Set `Info.IsDefault` only on the engine that should be selected when the user
   has not chosen one.

The frontend discovers engines from `GET /execution-engines` and shows them in
the dropdown to the left of the model selector.
