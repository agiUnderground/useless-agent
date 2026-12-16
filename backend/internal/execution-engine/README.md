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

## Concept space (Probabilistic concept space)

Everything in this engine is derived from raw pixels — no OCR, no
window-manager hints. Concepts are recognized by probers that read pixels
through a counted reader (`Pixels`): they sample where a concept is most
probable, refine candidates by probing their edges and stop as soon as a
sequential probability ratio test confirms or refutes them. A concept is
identified when its probability-ordered requirement chain leaves no hard
requirement unconfirmed and the posterior clears the threshold; the identity
of a label is a learned pixel prototype, not a word. A sentinel goroutine
probes the screen continuously, reports entropy per screen square and keeps
concepts alive through time until an entropy spike forces revalidation.
Probers are scored from runtime outcomes and with
`go run ./cmd/concept-space-score -samples <dir>` against labeled
screenshots (`labels.json`). The live state is served under
`/concept-space/*` and shown in Settings → Execution engine. Everything
learned is stored in `<data-dir>/concept-space.db` and survives restarts.

Requests are tokenized locally into an object concept and a goal ("close a
menu" → `desktop.menu` + `act.close`). The engine performs no action that is
specific to a concept: a goal that is not a primitive action is reached
through `means` edges of the graph (`act.close —means→ act.key {scope:
desktop.menu, key: esc}`), tried most-probable first and verified against
`expect` edges within their time windows (`gone: true` means the concept must
have disappeared). Add a concept, its relations and a way to recognize it,
and the engine can act on it; nothing else is needed.

### Reaching what is not on screen

A concept that is absent is reached through an instance of a concept that
represents it (`icon —represents→ program`, `launcher —represents→ program`)
with the ways the graph offers (`act.open —means→ act.click {scope: program,
target: desktop.launcher}`). Which icon *is* a given program is knowledge
about the environment: the engine learns it from examples (teaching) or from
its own confirmed experience, and refuses to guess. Teaching is storing the
pixel pattern of a labeled rectangle as a concept's prototype:

* in the UI: drag a box around a concept on the observation;
* `data/concept-space/samples/` (PNG files plus `labels.json`, the scoring
  format) — imported when the environment is first seen, or on demand;
* `go run ./cmd/concept-space-teach -samples <dir>` (`-capture <png>` saves
  the current screen to label).

Ways written for a concept apply to anything that has it as a major part
(`program —has-part→ window`), but only while that part exists: a way that
acts through a window is refused when the program has no window, instead of
sending a window's keystroke to whatever has focus. A request may also name
what an action should produce rather than what it is done to ("right click
context menu"), resolved through `expect` edges to the concept it is
expected from.

### Learning from a demonstration

When no representative is known, the engine refuses to guess and asks the
user to open the target once. While that request is pending (two minutes)
the sentinel watches: a new window appearing while the cursor rests on a
candidate launcher or icon teaches the engine that this candidate is the
target and that the window is the target's window. Candidates are raw
prober evidence (dock items, icons), not only identified instances.
