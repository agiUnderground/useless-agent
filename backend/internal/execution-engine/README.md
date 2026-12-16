# Execution engines

Everything between the chat **Send** button and the LLM API is an execution
engine. The host (`internal/task`) owns the task queue, the websocket/UI state
and the reporting contract; the engine owns the actual agent loop.

## Layout

```
execution-engine/
  engine.go        # contract: Engine, Task, Info, Host capabilities, Reporter, OptionalLLM
  registry.go      # global name/version registry and default selection
  default/
    v1/            # the Default engine, version 1
      engine.go    # observe -> plan -> act -> verify -> replan loop
      llm.go       # prompts, action schema parsing and LLM calls
  concept-space/
    v1/            # the Concept space engine (Probabilistic concept space), version 1
      concept.go   # concepts, probabilistic relations, requirement chains
      seed.go      # the seeded concept space: fundamental and desktop concepts
      store*.go    # the graph database (embedded SQLite): catalog, learned weights, prototypes, scores
      prober*.go   # raw-pixel probers with an instrumented, counted pixel reader
      probe.go     # sparse sampling utilities and sequential confirmation tests
      sentinel.go  # background entropy probing (per screen square, self-tuning)
      eval.go      # probability-ordered requirement chain and log-odds recognition
      engine.go    # resolve -> observe -> recognize -> act -> verify -> learn
      resolve.go   # local request tokenizer (object concept + goal), optional LLM fallback
      scoring.go   # prober benchmark harness for labeled screenshots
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

## Engines without an LLM

An engine that can run without provider credentials implements
`executionengine.OptionalLLM` (`LLMOptional() bool`); the host then skips
its credential check for tasks on that engine. The Concept space engine does
this: it tokenizes the request locally into an object concept and a goal and
uses a model only as a fallback for requests it cannot map.

## Adding a new engine

1. Create `execution-engine/<name>/v1/` with a package implementing
   `executionengine.Engine` (`Info()` and `Run(ctx, task, deps)`).
2. Call `executionengine.Register(New())` from the package `init()` (or import
   the package with a blank import from `internal/task`).
3. Set `Info.IsDefault` only on the engine that should be selected when the user
   has not chosen one.

The frontend discovers engines from `GET /execution-engines` and shows them in
the dropdown to the left of the model selector.
