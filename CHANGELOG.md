# Changelog

### Unreleased

#### Features
* Added the **Concept space** execution engine (**Probabilistic concept space**, version **1**), selectable in the engine dropdown: a probabilistic concept graph (69 concepts, 135 relations) in which every concept — from *exist*, *object*, *not physical* and the geometric forms up to *panel*, *button*, *window*, *header* and the *applications button* — is defined only by its relations to other concepts and their probabilities (e.g. a window is with p 0.9 a rectangle and with p 0.07 a square, has a header with p 0.9 that is at the top with p 0.95, which has buttons with p 0.9, most likely three, at the right, the rightmost being close). The graph lives in an embedded SQLite graph database (`data/concept-space.db`) that also keeps everything learned per environment. Concepts are recognized **from raw pixels only, without OCR**: instrumented probers sample a few pixels where a concept is most probable (a full recognition reads about 1.6% of the screen), refine candidates by probing their edges and confirm them with a sequential probability ratio test that decides how much confirmation is enough; a requirement chain ordered by probability decides identification (hard requirements must be confirmed or the concept cannot be marked as existing, optional ones only shift the log-odds). Text is recognized as a run of glyph-like pixel clusters, and the identity of a label is a learned pixel prototype captured from confirmed instances and matched by normalized correlation. A background **sentinel** goroutine keeps probing the screen on a grid, reports entropy per screen square (not one number) and re-tunes its own interval (faster while things change, slower when stable); identified concepts persist through time and are only revalidated when entropy spikes. Everything is learned: evidence links that led to a successful action are reinforced and failed ones weakened, environment statistics (panel positions, most common shape) drift with observation, and probers are scored from runtime outcomes and against labeled screenshots (`go run ./cmd/concept-space-score -samples <dir>`). Requests are tokenized locally into an object concept and a goal ("open applications menu" → *applications button*, *click*), so the engine runs without any LLM credentials (engines can declare this through the new `OptionalLLM` contract; a model is only an optional fallback for requests the tokenizer cannot map); actions are verified against time expectations (a menu is expected below the button within 150–4000 ms). Settings → Execution engine shows the concept space live while that engine is selected: the request with its object and goal, every attempt (successful and failed branches), expected concepts with their time windows and sequential test state, the concepts existing on screen with probability, location and how long they have existed, the probability-ordered recognition chain with the evidence behind each requirement, the last observation with probed pixels and an entropy heatmap, probers with pixel reads, latencies and scores, the fluid probabilities, the concept graph, the full state of any selected concept and the episode history. New endpoints: `GET /concept-space/state`, `GET /concept-space/frame`, `GET /concept-space/graph`, `POST /concept-space/observe`.
* The selected model and execution engine are now saved per workspace (new `PUT /api/workspaces/{id}/selection`, `workspaces.selection` column, auto-migrated) and restored after a browser reload instead of falling back to the default model.
* Task state is shown in the card header as a label painted over a fat brush stroke in the state colour (an SVG swipe with ragged, displaced edges and bristle streaks, dark text on the paint): mint = running (only its dot pulses), sage green = completed, red = broken, grey = canceled, slate = queued. User-assist has its own tasteful gold (`#d4a94a`) across the task card border, chip, session border and connector line instead of sharing a state colour. Ctrl+J/K/H/L session navigation now lands on the widened last row (3 sessions: going down from the right column reaches the bottom session), and IPs in the connect-from-inventory dropdown are soft blue like the inventory.
* Task cards lost the glowing outline wave: a task is now a neutral card with a 3px state bar on its left (amber = running, mint = completed, red = broken, grey = canceled, soft blue = queued) and a state-coloured label; only a running task pulses, and only its bar. The selected session's glowing border wave became a static hairline with a faint ring. Primary buttons are a softer light grey instead of pure white, Send is 42px tall, inventory IPs are soft blue, and the chat-to-session line now starts at the middle of the chat panel's outer right edge and re-routes whenever the chat panel, a session or the stage changes size.
* The workspace interior moved to the same palette and control language: a graphite dotted canvas, hairline fieldsets with 13px legends, white **Connect**/**Send** (the action), neutral FPS segments and selectors at 11px, inputs on a darker surface, and the Status block as a left-aligned label/value list with tabular numerals. Gold, Tailwind green/red/blue were replaced by the shell's white / mint / muted red / soft blue across the toolbar, chat, session, settings, task and overlay styles.
* The Inventory view now uses the same palette and controls as the rails: white primary button instead of gold, plain count instead of a pill, muted red only on destructive hovers, and a softer highlight for temporary containers.
* Redesigned the side rails: the navigation rail is now a 56px icon rail (brand mark, Workspaces and Inventory icons with tooltips, account at the bottom) instead of a 200px text column, which gives 144px back to the work; the workspaces panel keeps its header and list and shares the rail's grid — the header line and the footer line run across both rails on the same pixel row (the hairline above the kill switch no longer sits 1px lower than the one above the account), the "Navigation" label and the upper-case tracked title are gone. Active rows use the same amber marker in both rails, counts are plain tabular numerals, the new-workspace input lost its glow, and focus rings are visible on every control.
* Made the execution engine pluggable: the agent loop now lives under `backend/internal/execution-engine/<engine>/v<N>/` behind a host contract that provides only the task text, session/screen access and LLM access, and enforces task-state and token/statistics reporting. The existing engine was extracted unchanged into `execution-engine/default/v1` (**Default** engine, version **1**) and is selected by default everywhere; a new engine dropdown sits to the left of the model dropdown in the chat section and is preserved per workspace.
* Added a **Kill switch** at the bottom of the Workspaces sidebar: after a confirmation dialog it cancels every queued, running, and paused task across all workspaces (including tasks only visible on the session servers) and reports how many were canceled, how many had already stopped, and how many failed.
* Added per-session video recording: a `Rec` button with a fat dot in each session header starts/stops recording the session stream at exactly the session's FPS (a 1 FPS session records at 1 FPS, no extra capture or network load). The dot turns into a pulsating red dot with the elapsed time while recording; finished videos are uploaded to the backend and saved as `data/artifacts/session-recording/<start-time>_<session-ip>.webm`.
* Added disposable Docker containers to the Inventory view ("+ Disposable container", Docker Compose only): starts a copy-on-write copy of the `backend` service in about a second and lists it as a highlighted `TEMP` row that can be connected in any workspace; **Destroy** removes the container, its data volume and the inventory entry. Backed by a new `docker-controller` sidecar that is the only service with access to the Docker socket. No setup: the shared token is generated on first start, and each copy starts with a copy of the backend's `config.json`. See `DOCKER_README.md`.
* Sessions now fill the workspace for any number of sessions: rows of equal height, and an incomplete last row is widened (5 sessions are 3 + 2 instead of 3 + 1 + 1).
* The chat-to-session line is routed through free space only (beside the grid, the top margin, the gaps between rows) and takes the shortest route that crosses no other session, instead of running around the outside of the grid and through neighbouring sessions.
* Free models are now marked with a **FREE** badge in the model picker (in the dropdown and next to the selected model). Only models that are free by their model ID get the badge (OpenRouter `:free` models); models whose "free tier" merely depends on the account's billing or plan — the same ID is billed on the paid tier — are treated as paid models and are not tagged. New OpenAI-compatible providers **Groq** (Llama 3.3 70B, Llama 3.1 8B, GPT-OSS 120B, Qwen3 32B) and **OpenRouter** (`:free` models) were added, and the catalog gained the current Gemini models `gemini-4-hydrogen`, `gemini-3.8-flash`, `gemini-4-neon` and `gemini-4-carbon`. Models you know are free for your account can be declared per provider in `config.json` via the `freeModels` array.
* The Default workspace now clears finished tasks (completed, broken, canceled) when the user logs in, keeping only tasks that are still queued or in progress.
* Models can be starred as favorites in the model picker (☆ next to each model); starred models are always listed at the top of the dropdown and the stars are saved per user on the backend.

#### Bugfixes
* After a browser reload the tasks list scrolls to the bottom (the newest task) when it has any, instead of staying at the top; tasks arriving later from the session server keep it there.
* The minimized workspace frame showed a flat warm near-black plate (`#0d0d0e`) that read as brown next to the cool graphite; it now carries the same dotted canvas as the expanded workspace.
* Task cards keep their creation order after a reload: tasks re-fetched from a session server are sorted by creation time (and renumbered) instead of being appended after the persisted ones, so an in-progress task no longer jumps to the top.
* The user-assist connector now ends on the outer edge of the **User Assist** badge (a real element now, instead of a pseudo-element on the legend); the badge, the chat textarea and Send carry the gold accent while assist is active, and the in-progress brush is yellow again (green = completed, red = broken, grey = canceled).
* Disposable containers no longer survive a `docker compose` restart: docker-controller purges every disposable container and its data volume on startup (only containers labelled `uagent.disposable=true`; nothing else is touched), and the backend removes the inventory rows that pointed at them.
* Transient LLM network failures no longer fail the whole task on the first try: DNS lookup failures (e.g. `lookup api.z.ai: server misbehaving`), dropped connections, timeouts, 429 and 5xx responses are now retried with backoff (1s, 3s, 8s) before the request is given up; request-shape errors (400/401/403/404) are still immediate.
* Every catalog model was checked against the provider's live API/docs: OpenRouter's catalog was stale (all 5 `:free` models, e.g. `google/gemini-2.0-flash-exp:free`, no longer exist and returned 404) and now lists the free models OpenRouter actually serves (`z-ai/glm-5.3:free`, NVIDIA Nemotron 3 Ultra / 3.5 Super-VL / 3.5 Lightning, `meta/muse-ember-1.1:free`, `google/gemma-4-31b-it:free`); Groq's deprecated `llama-3.3-70b-versatile`/`llama-3.1-8b-instant` were replaced by the models on Groq's docs page (`openai/gpt-oss-120b`, `openai/gpt-oss-20b`, `moonshotai/kimi-k2-instruct`, `qwen/qwen3.8-27b`). A development-time check (`UA_CHECK_LIVE_MODELS=1 [UA_CONFIG=path] go test -run TestCatalogModelsAreLive ./internal/config`) verifies the catalog and the models listed in a config file against the providers' live `/models` endpoints; the app itself never contacts providers to check model lists.

* Fixed models from catalog updates not showing up on existing installations: a `config.json` that listed `models`/`freeModels` for a provider (every auto-generated starter config did) replaced the built-in catalog, so new catalog models such as the free `gemini-4-hydrogen`/`gemini-3.8-flash` never appeared. Configured models are now **added** to the catalog instead of replacing it, and new starter configs only contain an API key slot per provider instead of a copy of the catalog.
* Fixed free Gemini models failing with `404 Not Found` from `generativelanguage.googleapis.com/v1beta/openai/chat/completions`: the catalog's free Gemini model was `gemini-2.5-flash`, which is deprecated and now only accessible to projects that used it before, so Google returns 404 for it. The base URL was correct (per Google's OpenAI compatibility docs); the catalog now ships the current free-tier models `gemini-4-hydrogen` and `gemini-3.8-flash` (plus `gemini-4-neon` and `gemini-4-carbon`), and the deprecated `gemini-2.5-flash`/`gemini-2.5-pro` were removed (they can still be added through `config.json`). Thinking levels now match the docs (`xhigh` for Gemini 4 Hydrogen/Neon), and a thinking level the selected model does not support (e.g. `none` for Gemini 4) is replaced by the model's lowest level instead of being rejected by the provider. If your `config.json` lists Gemini models explicitly, update its `providers.gemini.models`/`freeModels` accordingly.
* Fixed the model picker's **FREE** badge being clipped when a free model is selected: the badge now sits outside the truncating label and never shrinks, so it is always visible.
* Removed the non-existent `gemini-2.5-flash-lite` model from the catalog (it returned 404 from Gemini's OpenAI-compatible endpoint), and LLM request errors now include the model name so an invalid model is obvious.
* Updated all Go and npm dependencies.
* Made the action request resilient to provider/model incompatibilities: any streaming request failure is retried once with a maximally compatible request (no `response_format`/schema, no presence penalty, thinking disabled), and the real underlying error is now included in the task failure message instead of the generic "Failed to communicate with LLM".
* LLM JSON output now uses each provider's native JSON mode instead of always parsing JSON out of free-form text: verdict, subtask-plan, OCR-summary and action requests send `response_format` (`json_object`, and strict `json_schema` for object-shaped calls on OpenAI, Gemini and Anthropic), Anthropic uses strict `json_schema` only because its OpenAI-compatible endpoint rejects `json_object`, and MiniMax keeps the prompt-plus-extraction path because its API has no JSON mode. Every parser still accepts arrays, wrapped objects (`{"actions":[...]}`), fenced blocks and prose, so unsupported endpoints and older models keep working; endpoints that reject `response_format` are retried once without it.
* Fixed unusable action responses from the streaming action request (log showed `Extracted JSON strings: []` / "unexpected end of JSON input", or an empty code fence such as "```"): the action request now also sends a strict `json_schema` wrapper (`{"actions":[...]}`) to providers with structured output, and when the stream returns no JSON at all or the endpoint rejects `response_format`, the engine retries non-streaming with thinking disabled plus a corrective assistant/user exchange that shows the model its unusable answer and demands a bare JSON array. The parser also drops objects without an action code instead of executing an empty action.
* Streaming chat responses no longer drop the final content chunk when a provider sends `delta` and `finish_reason` in the same message, which could truncate the last part of a JSON action array.
* Fixed very slow subtask iteration: every screen observation spent an extra LLM round trip summarizing the OCR delta, so each iteration cost two model calls (and a subtask that never emitted `st` repeated that up to 12 times). The OCR delta is now summarized locally (added/removed/modified texts with positions), halving the LLM calls per iteration. A subtask also no longer waits for an explicit `st` when the model produced nothing actionable: an empty batch or a wait-only batch triggers verification, and a stop-only batch reuses the pre-action observation instead of recapturing the screen. The `w` action is now labeled `wait` (previously `nop`) and the prompt states that waits never complete a subtask. Action lookup is case-insensitive and accepts the common alternate names `stop`/`stop_iteration` for `st` and `nop` for `w`, so a model that answers with those names still completes the subtask instead of being treated as an unknown action.
* Fixed empty LLM verdict responses from reasoning models: verification and replanning requests now use a larger completion budget and retry once without thinking when the model returns empty content, instead of logging "no valid JSON object found in verdict response" and continuing without a verdict.
* Fixed execution-engine action parsing rejecting fractional numeric values from LLM responses (for example `"d":1.5` for a wait), which surfaced as a generic "Failed to communicate with LLM" failure on every provider. Numeric action fields are now decoded tolerantly and fractional wait durations are honored.
* Disposable containers only offered the providers configured through environment variables because their empty `/data` had no `config.json`; they now start with a copy of the backend's config.
* A disposable container could still be connected while it was already being destroyed; its row now turns grey and ignores input until the request finishes, and becomes usable again with an error message if destroying fails.
* Inventory errors from creating or destroying (shown with the add/edit form closed) were not displayed.
* Creating a disposable container failed with "Could not create container: docker-controller returned 500" after the `backend` image was rebuilt: the controller created copies from the image ID stored in the running backend container, which Docker had already replaced and removed. It now uses that ID only while the image still exists and otherwise falls back to the image reference the service was created from (the rebuilt image). The backend also did not read the controller's error body, so the real cause (`No such image`) was hidden behind a generic 500; the message is now shown.
* Removed the arbitrary cap of 8 disposable containers at once (and the `MAX_CONTAINERS`/`DISPOSABLE_MAX_CONTAINERS` setting): creation is no longer limited by the controller.
* Removed the hard-coded XFCE assumption from the agent prompts and docs: the environment line now reads `Linux desktop (X11, any desktop environment or window manager)` instead of `Ubuntu Linux, xfce4 desktop`, the README requirement is `Linux + X11` (any desktop environment or window manager, or a headless Xvfb display), and the headless-VM setup installs XFCE only as an optional example session.


### v0.3.1

#### Changes
* Redesigned the outer App Shell (left navigation sidebar, workspaces sidebar, and workspace preview stage) and Inventory view with a unified obsidian/graphite/gold visual system, SVG icons, item count badges, refined empty states, and improved card/form layouts.

#### Bugfixes
* Deleting a workspace now first cancels all of its queued, running, or paused tasks via each session's `/task-cancel` endpoint; the workspace is only deleted after every cancellation succeeds, otherwise the delete confirmation dialog stays open and shows an inline error.
* Preserved per-workspace LLM model/provider/thinking-level selection and task list scroll position across workspace switches (in both normal and user-assist modes).
* Fixed user-assist task card restoration and SVG connection lines (chat-to-session and user-assist badge-to-task) across workspace switches, zoom transitions, preview hover scaling, and task list scrolling.

### v0.3.0

#### Features
* Added single-file SQLite persistence (`useless-agent.db`) for user accounts, 7-day auth sessions, workspaces, sessions, tasks, per-workspace metrics/settings (FPS, token usage, network usage), and server inventory.
* Added dark-themed Login / Register page with salted `bcrypt` password hashing and 7-day persistent authentication (`localStorage` + `HttpOnly` cookie) for instant re-entry.
* Added outer App Shell with a persistent left sidebar (`Workspaces`, `Inventory`), a secondary Workspaces sidebar (`+ New workspace`, workspace list with session/active-task indicators, delete confirmation modal, and persisted last-selected workspace per user), and a zoomed-out workspace preview stage with rounded corners, hover zoom reaction, left-click expand, and `Alt+W` zoom toggle.
* Added automatic live task synchronization (`/execution-state`) on login, workspace activation, and session WebSocket connect to prevent hidden/runaway tasks.
* Added Inventory management view (add, edit, delete, filter, and quick-connect servers) plus a `+` quick-connect dropdown with filter input inside the workspace Connection bar.
* Prevented multiple workspaces from connecting to the same server IP simultaneously.

#### Bugfixes
* Fixed X11 `CaptureX11Screenshot` writing `0x00` padding byte as PNG alpha (making desktop backgrounds transparent) by setting opaque `A: 255`.
* Preserved per-workspace Settings open/closed state, selected Settings tab, FPS selection, token/network usage, and user-assist state (gold border + gold connection line) across workspace switches and zoom transitions.
* Fixed chat-to-session and user-assist SVG connection lines and session selection borders when zoomed out.
* Prevented workspace hotkeys from firing while typing in any input/filter field (while keeping `Esc` to blur/close).

### v0.2.0

#### Features
* Redesigned the Settings -> Execution Engine tab with React-rendered status task boxes at the top and a centered, auto-scrolling vertical timeline below (executed items above, active item highlighted at the vertical center pointer, and planned items muted below, with manual-scroll pause and `FOLLOW LIVE` resume).
* Added dual-stack IPv4 and IPv6 support across backend, frontend, and Docker (including mixed IPv4/IPv6 sessions and automatic IPv4 fallback when IPv6 is disabled).
* Added LLM provider support for Google Gemini, OpenAI, Anthropic, Qwen, and MiniMax.
* Added dynamic model and thinking level selection, displaying `model · effort` on task cards.
* Added optional JSON configuration file support (`config.example.json`).
* Added persistent storage for settings and state.

#### Bugfixes
* Fixed real-time Execution Engine updates and instant session switching: fixed stale WebSocket handler closures, scoped incoming events by session, aborted stale `/execution-state` fetches on session switch, and fixed backend `/execution-state` JSON serialization (`Context`/`CancelFunc`) with live subtask/action snapshots.
* Restored toast error notifications for failed connections: entering an unreachable IP (or opening a task-card session whose backend is unreachable) now shows a bottom-right "Cannot connect" alert once per session, alongside the existing red chat-box flash.
* Fixed premature main-goal completion caused by JSON array truncation in `BreakGoalIntoSubtasks`, and added explicit main-goal verification and replanning (`IsMainGoalAchieved`, `ReplanSubtasks`).
* Fixed out-of-order WebSocket task status updates and queue state races that could leave newly started tasks stuck in `in-the-queue` or `in-progress`.
* Omitted unsupported `presence_penalty` parameter for the Gemini provider.
* Removed fixed `max-height` on the frontend tasks container.
* Cleaned up stale `/tmp/.X2-lock` and `/tmp/.X11-unix/X2` files on container startup so `Xvfb` restarts reliably.

#### Changes
* Refactored the execution engine (`Engine`) to use callback-driven subtask/task verification (triggering verification only when `stopIteration` is signaled, removing arbitrary sleep delays), guaranteed terminal status reporting, and context-propagated LLM calls.
* Refactored action execution to a registry-based executor with a compact JSON action format to reduce token usage while keeping human-readable logs and UI updates.
* Preferred X11/EWMH API for window detection and hardened the visual fallback.
* Optimized Docker builds with multi-stage parallel backend builds, BuildKit cache mounts (`apt`, Go/CGO, `npm`), fixed Go module layer caching, and added `frontend/.dockerignore`.
* Updated Go, npm, and Docker dependencies.
* Cleaned up `README.md` and moved release notes into `CHANGELOG.md`.

### v0.0.3
* User-assist feature works.
* Faster task cancellation.
* Extract css and js from the html file.
* Fixed routing of the line which connects chat and session window.
* Fixed media buttons overlay resizing.
* Tasks destined to the same session now queued.
* Use more API of the environment where it's possible.
* Break main.go into separate packages.
* Other small fixes.

### v0.0.2

* Manage multiple sessions at once.
* Fullscreen & maximize control elements for the video stream. Hotkeys F and M.
* Added a button to the task card to reopen a session window.
* MVP of the user-assist feature, only UI for now.
* Smart scrolling for the tasks section.
* Many small UI bugfixes and improvements.

![](/assets/img/multi-session-feature.png)
<p align="center">Multi-session</p>

![](/assets/img/user-assist-feature.png)
<p align="center">User-assist</p>

### v0.0.1

* Added basic tasks management and status indication.
* Hotkeys support.
* UI update.
* Video stream FPS selector.

![](/assets/img/tasks-management.png)
