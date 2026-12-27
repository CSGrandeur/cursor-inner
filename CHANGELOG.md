# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.7.9] - 2026-12-27

### Changed

- Antigravity account quotas now show both the 5-hour rolling window and the 7-day weekly window side by side for Gemini and Claude, each with its remaining percentage and reset time, and exhausted quotas are shown as 0% instead of being left blank.

## [0.7.8] - 2026-12-25

### Changed

- Custom-model errors (quota exhaustion, API key rejection, rate limits, context overflow, and upstream failures) now appear in Cursor's native error card instead of plain text in the chat stream, showing localized quota reset times and quick action buttons to open Model Settings, switch provider plans, switch models, or retry.

### Fixed

- Quota-exhaustion errors from model providers (such as monthly token-plan limits) no longer trigger pointless repeated retries or show up as generic 429 rate-limit messages, and now fall back to configured backup models immediately.

## [0.7.7] - 2026-12-23

### Changed

- In **Official only** mode, connections to mainland China public IP addresses now go direct by default unless targeting an official service, avoiding unnecessary proxy traffic for domestic servers.

### Fixed

- Fixed Antigravity account switching on Antigravity 2.42+ when a newer unified sign-in session is active: switching now transitions cleanly to the selected account, reports the active account accurately, shuts down leftover native background processes before reopening, and requests the updated OAuth scope when adding new accounts.
- Fixed **Open Grok** on Windows not bringing up a visible window when Grok was already running minimized or hidden in the background.

## [0.7.6] - 2026-12-14

### Fixed

- Kept Cursor 3.34+ agent sessions routed through the configured proxy instead of bypassing it directly and hitting region-restriction errors (`This model provider is not supported in your region`).
- Covered Cursor's standalone background agent host under Windows Strict mode, leak checks, and clean takeover shutdown without affecting WSL sessions.
- Prevented trailing checkpoint acknowledgements right after a custom-model turn completes from being forwarded to Cursor's official servers.

## [0.7.5] - 2026-12-08

### Changed

- Official-only proxy scope now also covers newer Cursor domains (`cursor.so`, `cursor-marketplace.com`, `cursorusercontent.com`, and `anysphere-binaries.s3.us-east-1.amazonaws.com`) and applies consistently to Codex when switching proxy scope.
- Updated default context/output limits and reasoning controls for Qwen4 Max (including automatic non-thinking output capping to prevent range errors), DeepSeek V4 on Anthropic-compatible endpoints (thinking toggle and unsigned thinking block replay), Gemini 3/4, and MiniMax-M4.
- Antigravity account quota display now recognizes Google AI Plus (`PLUS`) subscriptions.

### Fixed

- Fixed large outbound telemetry or metadata requests over 1 MB being truncated when custom model IDs were scrubbed.
- Kept long-running custom-model sessions active past 6 hours instead of evicting them mid-turn, and prevented timed-out local runs from falling back to official servers.
- Triggered automatic context compression when gateways report overflow via error codes or request-body byte limits instead of failing the turn.
- Synced Antigravity 2.x's fallback OAuth token file alongside existing credentials during account switches and rollbacks.
- Fixed Windows TCP connection table inspection offsets used for local proxy verification.

## [0.7.4] - 2026-12-06

### Added

- Added **Take over Gemini** on **Network** and **Open Gemini** in the top bar to launch and route Google Gemini Desktop under the configured proxy, including quit confirmation and next-launch session restore.

### Changed

- Official-only proxy scope now also covers `accounts.youtube.com` for Google sign-in session checks.

## [0.7.3] - 2026-12-03

### Changed

- Account rows in the **Accounts** tab now use a clean neutral layout without colored side stripes or background gradients.
- **Refresh all** and batch imports now run sequentially with spaced intervals, reuse unexpired access tokens during quota checks, wait for previous app connections to finish closing before reopening on switch, and warn before rapid back-to-back switches.
- Official-only proxy scope now also covers `g.co`, `gvt2.com`, and regional `accounts.google.*` sign-in hosts.

### Fixed

- Switching from a custom model back to an official model—including in forked chats and earlier chats where a custom model read images—no longer fails with a server error.
- Clicking **Refresh**, **Refresh all**, or other account actions in **Accounts** now updates quotas, tiers, and active status immediately without requiring a browser page reload.
- Switching Antigravity accounts on Windows + WSL now resolves `.gemini` directories linked onto mounted WSL volumes, updates Antigravity 2.x's stored last-login email, and rolls back local credentials if writing into WSL fails so host and WSL never stay on different accounts.

## [0.7.2] - 2026-12-01

### Changed

- Official-only proxy scope now also covers `gvt1.com`, so Google download and redirector hosts used by Antigravity and related clients go through the configured proxy instead of being treated as non-official.
- Settings and README now note that HTTP proxies cannot intercept STUN/TURN on port 3478. Those sessions fail or WebRTC is unavailable unless you turn on official-only TUN; TUN remains off by default.

### Fixed

- Custom-model turns with large or compacted tool outputs no longer leave stale pending-execution state behind after finishing, preventing idle chat resumes from unexpectedly continuing the turn, repeating `(Paused: an editor execution has no confirmed terminal result...)`, or blocking follow-up messages and model switches in that conversation.
- Loading and checkpointing local conversation history now reads only the blobs referenced by that conversation instead of scanning the entire blob directory, avoiding multi-second turn and startup delays on large history stores.
- A second local update that starts while the previous process is still draining no longer clears the handover record, so a failed follow-up attempt does not drop takeover or close Cursor.

## [0.7.1] - 2026-11-20

### Fixed

- Restarting Grok Bot under takeover now keeps the user's `SAND_LOCAL_EXEC_ROOT` (reading a newly set user-environment value without requiring a tray restart) and, when that directory exists, starts the app with it as the working directory so local Read/Write tools are not refused as outside the allowed root.
- After a custom-model turn that ran tools, switching to an official model in the same chat no longer fails with an internal error, and already recorded tool results are kept.
- After switching from an official model back to a custom one, the custom endpoint no longer rejects the chat when official tool identifiers are longer than it allows. History already saved in the conversation is left unchanged.

## [0.7.0] - 2026-11-18

### Added

- A dedicated **Accounts** tab manages saved accounts for both **Cursor** and **Antigravity**, with subtabs automatically sorted so whichever IDE you used most recently appears first. Each supports browser sign-in, pasted tokens/cookies or batch JSON import, importing the currently active IDE session, local backup export, subscription tier and quota display, and one-click switching (closing the running IDE, writing credentials—including Windows WSL setups and builds without `state.vscdb`—and reopening it under active takeover settings).

### Changed

- Rewrote the Chinese and English READMEs with updated architecture diagrams and dual-view screenshots to highlight all three core pillars equally: per-process proxy takeover without a system TUN (for Codex, Antigravity including WSL, Cursor, and Grok), Cursor and Antigravity multi-account switching, and custom model routing inside Cursor.
- Tiered-reasoning Qwen models now include the `high` effort level, send an explicit disable setting when reasoning is turned off, and default `qwen-latest-series-*` context limits to 1M tokens when left blank.

### Fixed

- Active editor tools no longer time out while their execution heartbeats continue. Interrupted or disconnected tool calls retain ordered results for recovery instead of silently losing them or rerunning an unconfirmed action.
- Non-default Cursor install locations on Windows are remembered from running instances and resolved via Windows app registration so launching and account-switch restarts find Cursor reliably.
- Outbound proxy bridge connections keep active byte counters and progress tracking responsive across long-lived streams without logging closed-stream noise early.

## [0.6.5] - 2026-11-17

### Fixed

- Adding a model to a group, or editing any existing model, could fail with “Cannot parse the request”. Saving an edit no longer clears the cache key and the fallback list either.

## [0.6.4] - 2026-11-17

### Changed

- Model family detection now checks model names before shared gateway domains and adds GLM-5 / GLM-5.2 context and output defaults.

### Fixed

- Official-only proxy scope now covers `grok.bot`, and TUN mode routes Antigravity Remote WebRTC TURN media subnets through the proxy.
- `openai-responses` models now receive user and tool images instead of dropping them.
- Anthropic models no longer fail with HTTP 400 when summarizing conversations that contain tool calls, and Gemini OpenAI-compatible endpoints preserve `thought_signature` across multi-step tool turns.
- Conversations automatically recover when a gateway rejects stale reasoning signatures, deduplicate repeated tool call IDs across turns, and keep their configured model when background tasks finish after a hot update or restart.
- Clipping large multi-byte UTF-8 tool outputs no longer splits characters, and unreachable LAN or non-official direct targets are no longer misreported as proxy failures on the console.
- Local IPv6 (`[::1]`), `*.localhost`, Docker host aliases, and active private LAN/WSL addresses now bypass the local proxy reliably in Node, Playwright, and Python tools launched from Antigravity or WSL.
- Plain-HTTP WebSocket (`ws://`) connections now upgrade properly when routed through the local proxy, and unreachable or non-HTTP local targets return `502 Bad Gateway` instead of an empty reset.

## [0.6.3] - 2026-11-15

### Fixed

- Official-only proxy scope now also covers Google's `.google` sites, `google.dev`, and `withgoogle.com`, so more Antigravity and Google pages load instead of timing out.

## [0.6.2] - 2026-11-14

### Fixed

- Official-only proxy scope now covers all `*.goog` and `*.google.com` hosts so Antigravity Remote and Google pages in Antigravity's built-in browser load instead of timing out.
- Internal protocol and diagnostic notes stay in `inner.log` instead of cluttering the console window.

## [0.6.1] - 2026-11-13

### Changed

- Official-only proxy scope now includes Antigravity.
- Taking over Antigravity also covers its WSL mode, without changing system or WSL settings. TUN mode can do the same when you turn it on.
- Settings-page tips for these options were updated to match.

### Fixed

- Leftover changes that older builds made to Antigravity official files are restored automatically.
- Turning on TUN no longer flashes a black console window.
- The local proxy no longer treats itself as a remote target, which could disconnect Antigravity Remote.
- Stopping Antigravity takeover no longer closes WSL by mistake.

## [0.6.0] - 2026-11-12

### Added

- Model groups on the Models tab. Models from one provider share a group's endpoint URL, type, API key and proxy/reasoning defaults; each member keeps its own model name and limits, and any field can still be overridden per model (a flipped switch gets a reset back to the group). Group headers collapse to a summary of name, endpoint and key, and offer add-model / edit / delete for the group. A group can hold several plans (name + type + URL + key sets, for switching token plans on one platform); the group header gets a plan selector and members follow the active plan without changing their ids, so Cursor's selection and fallback references survive a switch. Deleting a group keeps its models as standalone with their current values. The add/edit form can pick an existing group, stay standalone, or create a group inline.

### Changed

- README (zh/en) rewritten as a user-facing overview: the traffic diagram is back to the designed SVG artwork (light/dark) instead of a code block, the broken badge URLs in the Chinese README are fixed, and implementation notes were removed from the feature list. Screenshots re-shot to include model groups.

### Fixed

- The periodic leak check (dev builds) no longer starts PowerShell at all. Hiding the window still allocated a console (a black flash) 30 seconds after takeover and every 30 minutes; the check now runs fully in-process: TCP tables via GetExtendedTcpTable, the process list via the toolhelp snapshot, official-IP resolution via DoH plus local DNS, and certificate / CONNECT route probes via Go TLS. A source gate forbids any subprocess entry in the leak check.

- Agent conversation checkpoints no longer drop MCP or other non-built-in tool results, and they reuse earlier turns by matching the user message instead of the list index. After history was compacted or reordered, the old index match could attach an empty turn to a later one and the client would hide that turn's content. Reuse now also requires every step blob to be byte-identical: matching only the user text and step count could attach an older turn with different content (repeated "continue" messages, trimmed history), hiding the newer output on the next message. Turns whose old step blobs are missing are rebuilt instead of reused half-empty.

- When an upstream SSE `response.failed` labels the event `type`/`code` as `server_error` but the message still carries a vendor code such as `InternalError.Algo.DataInspectionFailed`, inner now keeps the vendor code on `APIError.Code` (the envelope stays in `Type`). The pause notice and `model_error` logs show that nested code instead of only `server_error`. `model.jsonl` no longer cuts the error summary at the 120-byte traffic-log limit, so `request_id未知` and the vendor code remain readable. The same request also records count-only deltas (`delta_messages` / `delta_runes` / `delta_bytes`) against the previous model call in the turn. The pause text is shorter but still says work was kept, that a new instruction or a model switch is needed, and that this is not a transport or length-truncation failure. Inner still cannot name the triggering span or stop the vendor from rejecting a request.

- Cold-starting a process that was already in takeover (for example after a watch was stopped and the main process was killed) called first-time `Enable()`, which picked a new MITM port, rewrote Cursor proxy settings, and terminated Cursor. Startup now classifies an existing `takeover.on` plus a loopback proxy address as a resume: it `Adopt`s the previous address, does not rewrite settings, and does not end Cursor. If the mark is present but the original address cannot be determined, startup errors instead of falling back to `Enable`. Official self-update / dev-swap handover was already using `Adopt` and is unchanged. A new explicit `interrupt_busy` / `-InterruptBusy` option skips waiting for a custom-model turn to go idle and still uses the same-port handover; it must only be used when the user allows interrupting an in-flight turn. It does not terminate Cursor. Hand-killing PIDs and then starting without a handover plan remains unsupported.

- Vendor content-inspection failures (`DataInspectionFailed`, `content_filter`, and related spellings, including SSE `response.failed` labelled `server_error`) ended the Cursor turn as an error, so the client could redraw the whole turn as a raw failure or `Operation interrupted.` and hide work that was already streamed or tooled. Those errors are now recognized as a non-retryable review rejection (not a transport error, cancel, or length truncation), the turn pauses with a Chinese notice, completed tool results and the conversation checkpoint are kept, and the user can send a new instruction or switch models to continue. The same request is not retried, context is not rewritten to bypass review, the length-truncation continue path is not used, and models are not auto-switched. Inner still cannot name the triggering span or promise that nothing unflushed was lost. This does not stop the vendor from rejecting a request.

- OpenAI Responses used to replay prior-turn thinking with a made-up item id `rs_prev` and only kept the last `encrypted_content` blob. Official item ids are now stored with the ciphertext in the existing `ReasoningSignature` field (a tagged JSON envelope, including multiple items). Older persisted signatures that have no real id are not turned into a guessed reasoning item: the visible thinking text stays on the message, and no reasoning input is sent. After this build has written the new envelope, rolling back mid-conversation to an older binary would treat that JSON as a raw blob.

- Responses streams that end with `response.incomplete` (for example `incomplete_details.reason=max_output_tokens`) were not marked truncated, so the existing “finish in smaller steps” path did not run, and usage on that event was ignored if `response.completed` never arrived. Those events now set `Truncated`, keep complete tool calls, and drop only an incomplete trailing argument list. `content_filter` is not treated as a length truncation. Object-typed SSE `arguments` and a possible `reasoning.summary=auto` field were reviewed and left unchanged: the former is still only diagnosed, and the latter was not added to production requests without vendor-specific evidence.

- Official model errors shown in Cursor and in `model_error` / turn logs were cut at 80 bytes when they were not `APIError`s, so a Qwen4 inspection failure appeared as `Input text d`. Responses SSE events also kept only `error.message` and dropped `code`, `type` and `request_id`. HTTP JSON and SSE `error` / `response.failed` events are now passed as structured errors: status, upstream code/type/message, and a vendor `request_id` from the body or official response headers (`X-Request-Id`, `X-DashScope-Request-Id`, `Request-Id`, `X-OpenAI-Request-Id`). If the vendor does not return one, the text says `request_id未知` and no id is invented. Display and detail are capped at 500 runes on a rune boundary, with secret redaction. Logs add a safe request digest (provider, effort, role/message/tool counts, content rune length, inner request id, elapsed) and do not record prompts, tool bodies, API keys or Authorization headers. A Responses event that cannot be parsed (for example object-typed `arguments`) logs a redacted `arguments_not_string` hint without the payload. These logs still cannot name a content-filter hit that the vendor does not return.

- Official OpenAI Responses requests only set `reasoning.effort` from a probe override, so a Cursor-selected thinking level never reached the model. Production `Chat()` now passes through the session's `m.Effort`. A stale High or Max left on Qwen4 from the old generic menu is not sent; the documented default `xhigh` is used instead and logged.

- OpenAI Responses production tool requests used the Chat Completions nested `function` wrapper. For `qwen4-max-preview` that made the model return empty Write/Read arguments (`{}`). Production Responses now uses the official flat tool schema; the parser was not dropping string arguments.

- The Models-tab capability test starts with a short basic-generation request, then probes tools, reasoning, images, cache and speed under isolated sub-timeouts inside a 90-second total budget. A hung first stage no longer spends the whole parent context and records later stages as false failures with `duration_ms=0`. Timeouts, canceled tests, empty tool results and parse errors are recorded as "not determined" / a test exception, not as "unsupported". Only an explicit 400/rejected parameter is described as the endpoint rejecting this test method. Previously confirmed capabilities are not overwritten by a later unknown result. Probe requests cap `max_output_tokens` at 8192 (thinking plus output share this budget on Qwen4; official minimum is 16) and do not send a hand-filled 256000. The speed test still uses 2048. Closing the page or pressing Cancel cancels the in-flight probe.

### Changed

- The Cursor effort picker is built per model from a documented family policy, or from optional `effort_levels` / `default_effort` on the model config (old JSON stays valid; a settings-page save keeps these fields). Qwen4 uses the official `low` / `medium` / `xhigh` set with default Extra High. Unknown models keep the previous generic `low` / `medium` / `high` / `xhigh` / `max` list and High default. Sets for other families are not invented. Capability-test probes still send `reasoning.effort=low` only on the probe path.

- When `qwen4-max-preview` leaves the window and max output empty, the local default is now 1,000,000 / 393,216 (Ali Model Studio / Qwen Cloud text-generation docs, 2026-11-11; thinking plus output combined). Other Qwen4 names stay 1M/64K. Values you entered yourself are not overwritten.
- Capability-test Responses requests for official Qwen4/Qwen3.8 probes use `tool_choice=required` when a single probe tool is present, `reasoning.effort=low` to get a faster first token, and omit `include` / `thinking_budget`. Those probe-only fields are not sent on production Chat/Responses requests (`include: reasoning.encrypted_content` is unchanged).
- OpenAI Responses production requests now send tools in the official flat schema `{type,name,description,parameters}` instead of the Chat Completions `function` wrapper. A `qwen4-max-preview` live capture showed the wrapped form made the model return `arguments: "{}"` for Write/Read; the flat form produced complete `path` and `contents`. Chat Completions requests are unchanged. DeepSeek and other Responses models receive the same official schema. A remaining parser risk (object-typed `arguments` events are ignored) is documented by a test and was not changed.

## [0.5.29] - 2026-11-10

### Changed

- Custom-model turns no longer pause at a fixed 45-minute wall clock. A turn that is still making progress can keep going; user cancel, network/request timeouts, the step limit, tool-loop detection, repeated invalid arguments, and a silent editor remain in place. The pause-and-checkpoint path is unchanged if a time budget is set (for tests or a later setting).
- Kimi / Moonshot 未自填上下文窗口时，按变体套用本地上限（对齐 qwen-code）：Kimi K3 一代 1M/128K，k3-256k 仍 256K，K2.5 输出 32K，其余 Kimi 默认 256K。探测模型时写入；已手填的窗口与输出不被覆盖。
- Qwen4 系列未自填窗口时按 1M/64K 套用（与 qwen-code 前瞻默认一致）。

### Added

- Top bar Open Antigravity launches Google Antigravity with its official icon (extracted from Antigravity.exe). The Network tab can take over Antigravity the same way as Grok and Codex.

### Fixed

- The Windows wrapper that starts Antigravity's language_server is compiled from source at build time; a prebuilt exe is no longer stored in the tree.
- After a cancelled custom-model turn, a later RunRequest that still carries an older, shorter ConversationState and the previous user message no longer rolls back the longer on-disk history or re-appends that earlier user text as the latest instruction. A genuine client rewind with a new question still replaces history. Sending the same text again on the current history, including a repeated "continue", is still appended.
- Tool results carrying an original-request header stay with the live run that issued them instead of being diverted to an older finished session. Real resume requests can still replay in-memory or on-disk checkpoints; heartbeats and tool I/O never adopt a finished session.
- Shell cards without a description now summarize parsed executable commands rather than only the first word of a script. Local wait timeouts no longer emit resultless completion cards or claim that an unacknowledged abort stopped the command.
- 本机代理端口短暂连不上（例如在 v2rayN 里手动切节点/重载，或其它闪断）时，经代理拨号会短重试约 1 秒，并立刻复查代理是否在听，减轻 Grok Bot 官方桥被单次拒连打断、随后服务端报本机 temporarily unreachable 的情况。代理已判定为等待/不可用时不会空耗重试；失败时仍只等代理，绝不直连。

## [0.5.28] - 2026-10-29

### Added

- The custom-model system prompt now has a short <production_safety> note: do not change real databases or run destructive rollbacks without clear authorization; irreversible steps wait for confirmation.

### Fixed

- Cancelled turns and upstream model errors no longer end the checkpoint with "Operation interrupted.". Cancel closes with "已停止"; upstream failures keep the Explain text (for example a 503 RESOURCE_EXHAUSTED), so Cursor's redraw shows why the turn stopped. Intentional pauses still end with the pause note.
- After a hot swap or process restart, resuming a finished custom-model chat no longer shows "Error resuming chat: A background task finished, but the chat couldn't resume." The finished-run table used to live only in memory, so Cursor's post-turn resume (and background-task wake) hit an empty Hub and either forwarded to the official servers or replayed an empty state. Finished request ids are now saved under conversations/runs/ and rebuilt from the on-disk checkpoint on resume.
- A turn that pauses on purpose (the 45-minute turn budget, the step limit, repeated tool calls, or repeated invalid arguments) no longer shows up as "Operation interrupted.". The saved conversation ended with that phrase, and Cursor redraws the turn from it; it now ends with the pause note, so you can see why it stopped and reply "continue".
- A model request whose endpoint sends no response headers for four minutes is retried instead of waiting for the endpoint's own timeout. A stuck request used to cost ten minutes before the gateway answered 504, while the retry succeeded in seconds.
- On Windows, startup no longer walks the whole conversations folder to tighten permissions the OS ignores. With a large history that walk made the console stay blank longer and longer; it is now a no-op on Windows.

## [0.5.27] - 2026-10-27

### Fixed

- The upstream model list ("探测模型") is no longer clipped by the settings card. Its popover is anchored to the model field and opens within the viewport, flipping upward when there is no room below, so it stays fully visible. The card's entry animation used to keep a transform after it finished, which made the popover position against the card and get cut off.
- The model name field in the add form is wider. In English the Discover models button left room for only one or two characters.
- Custom models of the Responses type no longer break parallel tool calls. Argument chunks were all written into the first call, and each call was registered twice: two parallel calls became four, one with two JSON objects glued together and one with no arguments, and a single call ran twice. Chunks are now matched to their call by output index and item id.
- Thinking from Responses endpoints that stream `reasoning_text` (not only reasoning summaries) is shown again.
- The speed test on the Models tab works for Responses endpoints. It read the stream as Chat Completions and always reported 0 tokens and 0.0 tok/s.
- The cache check sends a prefix of about 2,000 tokens. Some providers do not cache shorter prompts, so the old short prefix reported "not hit" even when caching worked in real chats.
- Replies from Responses endpoints no longer appear twice. The full text in the final output item was appended again after it had already streamed.
- After an update hands over to the new version, the next chat turn now runs on the new version right away. The old process used to keep serving connections Cursor reuses (kept-alive tunnels and pooled agent connections) for up to ten minutes. It now closes them as soon as no turn is running on them; turns already in progress finish where they started.
- When a tool keeps receiving invalid arguments, the turn now pauses with a note instead of ending in an error. An error made Cursor show the whole turn as "Operation interrupted." and hid what had already streamed.

## [0.5.26] - 2026-10-27

### Added

- Custom models can now arrange to pick a chat up later, like Cursor's own models. The system prompt explains that a background Shell command wakes the chat when it finishes, that remote or detached jobs do not, and how to wait for them (a local `sleep`, or a loop that polls the remote job, started with `block_until_ms: 0`). The model is told not to promise a later report unless such a command is running.
- The Shell tool offers `notify_on_output`, and a matching line wakes the custom model while the command keeps running, as it does for Cursor's models.

### Fixed

- `notify_on_output.debounce_ms` is converted to the seconds Cursor expects (minimum 5). It was passed through as-is, so 5000 ms became 5000 seconds.
- A background task that finished right after you stopped a turn no longer starts a new turn with an empty history. The new turn now waits until the stopped turn has saved the conversation.

## [0.5.25] - 2026-10-26

### Changed

- Model discovery results on the Models tab are no longer a raw stacked list that stretches the add-model form. After **Discover models / 探测模型**, matches open as a compact absolute popover of pill chips (max-height scroll, hover and selected states, close / Esc / click-outside). Loading, empty, and error states reuse the same popover. Clicking a chip still fills the model name (and display name when empty).

### Added

- Upstream model discovery on the Models tab (same idea as cursor-byok): `POST /api/models/discover` takes `{type,base_url,api_key,use_proxy,id?}`, calls the provider's `/v1/models` (with OpenAI-compatible path variants and Anthropic pagination), and returns `{models:[id…]}`. The settings form has a **Discover models / 探测模型** control next to the model name field to fill a pickable list. When editing, an empty key reuses the saved key only if the host is unchanged. API keys are never echoed. The earlier mistaken public `GET /v1/models` (listing already-configured local models) was removed.


### Fixed

- Long polling with the same Read (or other tool) interleaved with Shell/sleep is no longer paused as a loop. Hard-stop now only triggers on **8 consecutive identical** tool calls (same name and arguments), or on a strict A-B-A-B oscillation of the same tool name with different arguments (3 full cycles; Read+Shell polling is not treated as oscillation). The previous whole-turn cumulative count of the same fingerprint was removed because it false-paused legitimate wait-and-recheck turns. Soft warn on the 3rd consecutive identical call (reminder attached to the tool result) is unchanged. Oscillation pauses use a separate notice that says the turn was alternating, not repeating in a row.
- Custom-model chats can be renamed and auto-titled again. Manual rename for conversations answered locally returns an empty success for `UpdateConversationMetadata` (same idea as cursor-byok) instead of forwarding an id Cursor servers do not know. Auto-title (`NameTab`) with a leaked custom model id is derived locally from the first user message instead of scrubbing the id and forwarding it.

## [0.5.24] - 2026-10-24

### Fixed

- Subagent chat bubbles no longer show raw `system_reminder` tags. When Cursor puts a subagent reminder in a separate field, the bubble keeps the user's own words; the reminder still reaches the custom model.

## [0.5.23] - 2026-10-23

### Fixed

- After you used a custom model in a chat, switching back to a Cursor built-in model no longer fails with a Server error. The leak guard used to treat a custom model id that still appeared in earlier messages as a custom-model turn and reject the official request; official models are forwarded as usual even when that leftover id is in the body.

## [0.5.22] - 2026-10-23

### Fixed

- Custom models now show the same Context Usage panel as Cursor's built-in models: a segmented color bar and View Report, instead of a plain used/max line. Categories (system prompt, tools, rules, skills, MCP, subagents, summarized conversation, conversation) are estimated from the current turn and fitted to the reported token total.
- When a custom model repeats the same tool call with the same arguments, or keeps using Computer Use several times in a row, a short reminder is attached to that tool's result asking it to prefer the terminal and file tools when they fit, and to use Computer Use for the GUI. The turn is only paused after many repeats in a row. Computer Use stays available; nothing is stripped from the tool list, and no extra system-prompt rule is added.

## [0.5.21] - 2026-10-23

### Fixed

- Sending a new instruction in a custom-model chat no longer makes the model reason about the previous user message. If you stop a turn before any assistant reply is written, cursor-inner now closes that turn in history instead of leaving a bare user message; the next instruction is no longer stacked directly on top of the old one. Resuming a finished local chat after a background task also adopts the new resume action, so the previous user message is not inserted again.
- After a background tool finishes, resuming a custom-model chat no longer shows "Error resuming chat". When Cursor sent the resume stream slightly before the matching resume request, cursor-inner used to wait 30 seconds, time out, and hand the resume to Cursor's servers, which then failed for custom models. The resume is now attached to the finished local chat right away.
- When cursor-inner starts before your proxy software (for example at Windows sign-in, before v2rayN), it no longer reports the proxy as unusable or the update check as failed. The status bar shows "Waiting for proxy…" while it keeps checking (every few seconds at first, then less often). As soon as the proxy is up, the Grok Bot and Codex takeover is applied and the update check runs, with no restart needed. If the proxy has still not started after about two minutes, cursor-inner shows "Proxy not running" and asks you to start your proxy software; it still connects automatically once you do. Official traffic never goes direct while waiting.
- The same applies when your proxy software stops while cursor-inner is running (for example v2rayN restarting or exiting): within a few seconds the status bar goes back to "Waiting for proxy…" instead of showing errors, short interruptions of a second or two are ignored, and once the proxy is back the Grok Bot and Codex takeover is restored automatically. If the proxy stays away for about two minutes, cursor-inner shows "Proxy not running" and asks you to start your proxy software. Official traffic never goes direct in the meantime.
- Custom models work again after the Cursor 3.26 update. cursor-inner prefers the usual chat path, and when Cursor still uses its newer request type (for example right after switching versions, before Cursor has restarted), that path is answered locally with your custom model. Text, thinking and tool calls stream as usual, and tools such as the terminal, file editing and web fetch receive their full parameter descriptions. A rejected API key, an invalid request, a chat that is too long for the model, or an exhausted quota each stop the turn with a clear explanation instead of "Reconnecting..." forever; temporary problems are still retried a few times. Stopping a reply also stops the request to the model right away. After switching to this version, restart Cursor once. Set the environment variable `CURSOR_INNER_LOCAL_LOOP=off` to end such newer-path turns with a message instead of answering them.
- When a backup model takes over (or you switch models mid-chat), it no longer receives the previous model's signed reasoning (Anthropic thinking signatures, Responses encrypted reasoning). The other model rejects those blocks, and because they stay in the history every later turn would fail too. cursor-inner now records which endpoint and model produced each piece of signed reasoning, keeps it for that same model (also across checkpoints), and drops only the signature for any other model; the plain reasoning text is kept.
- Grok Bot's agent store (`agent-stores.s3.us-east-1.amazonaws.com`), the sign-in assets host `workoscdn.com` and Cursor's remote-server download host `cursor.blob.core.windows.net` are now official endpoints and always use the proxy under "Official only", TUN, strict mode and the leak check. Only these exact hosts are added; other S3 buckets, other Azure Blob accounts and other subdomains are not.
- Under "Official only", the exact official hosts above now also use the proxy when cursor-inner decides the route from the first bytes of a connection (Grok Bot's bridge and other proxied apps). Before, they were only matched by TUN, strict mode and the leak check, so Grok Bot's agent store still went direct.
- Cursor 3.26 can talk to its own separate backends at `cursor.spacex.com` and `cursor-staging.spacex.com` (for example `api.cursor.spacex.com`). These are now official endpoints, so they always use the proxy under "Official only", strict mode and the leak check. Other `spacex.com` hosts are not treated as official.
- A conversation that was compacted keeps its summary in Cursor's conversation state on later turns and after a restart; previously the next turn wrote a checkpoint without it.
- When a reply starts repeating itself and is cut short, the chat now says why it stopped and that replying "continue" picks up from there, instead of ending abruptly.
- Shortened tool output, clipped text and short error messages no longer cut a Chinese character or emoji in half, which used to send garbled text to the model.
- A failed update no longer shows the full temporary download address from GitHub, including its signed query string, in the settings page, console, tray notification or log. The page, console and tray now say only what went wrong and what to do (for example, check the network or proxy and check for updates again); the log keeps the host and path, without the query, for diagnosis. Download failures caused by the network are now reported as network problems.

### Internal

- Optional diagnostics hooks: more detailed proxy-bridge connection logging (time to first byte, how each connection ended, a per-minute summary of slow or failed hosts, and a proxy health probe) and a size cap for the log file while running, enabled only by builds that register them. Normal builds log exactly as before. Header values, cookies, tokens and request or response contents are never logged.

## [0.5.20] - 2026-10-21

### Changed

- A long turn is no longer paused after 200 tool steps. The step limit is now 1000, and a 45-minute time budget takes over the job of stopping a runaway turn. Both pauses still end the turn normally with a checkpoint and a notice that says why it stopped, so what was already done stays visible and replying "continue" resumes.
- The context window and max output fields, and the two matching table headers, now have a ? that opens a small help card: a title, a one-line summary, a few short rows and a footnote, instead of a wall of text. It explains what the number means, how an empty value behaves, that the smaller of the model limit and Cursor's choice wins, and that Test can fill it in.

### Fixed

- The context usage popover in Cursor shows the real window for custom models. Catalog entries now carry the default and maximum context size, the same two numbers the built-in models have; without them Cursor fell back to 256K, so a model configured with a 1M window still showed "/ 256K" next to the used tokens.
- Hot swap and self-update no longer wait the full 12 minutes for an idle model turn when a finished chat is still open in Cursor. Only a turn that is actually running counts as busy now.
- A resume that arrives with a new request id is matched to the finished run of the same chat, so the chat no longer shows "Error resuming chat"; a resume never replays an older turn once a newer one has started.
- The fallback field takes the names of other models in the list instead of internal ids, which the page never showed. Names with spaces work, ids saved by older versions are still accepted and shown as names when editing, and a name that is not in the list is reported instead of being silently dropped.
- Update notes on the Update tab are shown as headings and bullet lists instead of raw Markdown (`### Fixed`, `- …`).
- On the Network tab the labels “接管 Cursor” and “接管 Codex” are no longer cut off with an ellipsis, and the endpoint column in the model list is wider.
- When takeover does not come up in time, the message now also says what to do: reopen Cursor with Open Cursor, then check the logs.

## [0.5.19] - 2026-10-20

### Fixed

- Updating from a build whose file was deleted while it was running (for example, launched from a download folder that was later cleaned up) failed with "备份当前程序失败: ... The system cannot find the file specified." The updater now skips the backup when there is no old file and installs the new version at the same path; if the folder itself is gone, it says so instead. If you are on an older build and hit this, replace it with this release manually once; later updates work normally.

## [0.5.18] - 2026-10-19

### Changed

- The test button keeps its width while a test runs and shows a spinner. A progress strip under the model list now shows the stages being probed (tool calls, reasoning, image input, cache, speed), a progress bar, elapsed time and live output tokens, instead of only a "Testing…" label on the button.
- Copying a model now carries its API key into the add form as well; the field stays masked until you reveal it.
- The API key in the model list now has its own label and click-to-copy target next to the endpoint type. It used to trail the truncated URL, where it looked like the end of the address.
- Internal: the updater can now install a local build through the same verified hot handover (pre-check, wait for an idle model turn, health check, rollback). This is used only by development tooling; the released app does not expose it.
- The context size menu for a custom model no longer lists sizes the model cannot hold. A model with a 128K context window now shows 128K instead of also offering 200K, 356K, 500K, 800K and 1M, which were silently cut back to 128K. If a size above the model's own limit still arrives (older clients send 200K on their own), the turn log records the requested size next to the size that was used.

### Fixed

- A turn that repeats the same tool call no longer ends with an error the client renders as "Operation interrupted," which hid the thinking, edits and answer already shown. It now ends with a short pause message, keeps the steps above and saves a checkpoint; reply "continue" to go on.
- An endpoint that rejects the reasoning effort level Cursor sends now gets one retry with that field removed, so the turn continues at the endpoint's own default level instead of failing with a 400. The rejected level is not sent again for that endpoint and model. The retry only triggers when the error names the reasoning effort field next to a value or enum complaint.
- A background task finishing no longer leaves the chat with "Error resuming chat: A background task finished, but the chat couldn't resume." When the finished result arrives for a run that has already ended, it is kept for that run instead of being sent on to the server (which answers such a local run with an error). The following resume now continues the turn with the task result and replies, instead of only replaying the old state and ending.
- A resume that does not repeat the model name is still recognised as one of this app's own runs. It used to be treated as a server-side run, which the server rejects for a custom model, and the chat showed the same resume error.
- Automatic compaction no longer throws away the conversation when the model returns an empty or blank summary. The history is kept as it was, a warning is logged, and the turn continues (the request is shortened only if the context really overflows).
- The context estimate used to decide on automatic compaction no longer counts the last reply twice, so a long conversation compacts less often.
- The API key field on the settings page no longer shows two reveal buttons in Edge: the browser's own icon is hidden, and only the page's eye button remains.
- A turn stopped because the model kept repeating the same tool call no longer ends as an error ("Operation interrupted." in Cursor, which also hid the thinking, edits and text already shown). It now pauses like the step limit does: a short notice is added ("Paused: the same tool call … repeated 5 times"), the checkpoint is written, and the turn ends normally, so everything already shown stays.
- Conversations with several MCP servers no longer fail on an endpoint that requires tool names to be unique (DeepSeek's official API answers "Tool names must be unique." and rejects the whole turn). When two servers expose a tool with the same name, the first keeps the plain name and the others are offered under their server-prefixed name, which still calls the right server; built-in tools always keep theirs. As a last resort a repeated definition is dropped before the request is sent.
- DeepSeek V4.1 Flash and V4 Pro are recognised by name: testing a model whose context window and output limit are left empty now fills in 1,000,000 and 256,000 instead of the 128K/8K defaults used for older DeepSeek models.
- DeepSeek streams may stay quiet for up to five minutes before the request is treated as stalled (other providers keep 120/150 seconds), which covers long thinking turns at the highest effort over a 1M-token conversation.

## [0.5.17] - 2026-10-16

### Added

- Each custom model has two more optional limits on the settings page: max images per request and total image size (MB). Defaults are 20 images and 24 MB.

### Changed

- Images the model reads are shrunk on the way in (long edge 1568 px, about 256 KB) instead of being sent at full size with every later request. An image that cannot be shrunk is replaced by a short note.
- When a request goes over the image limits, the oldest images returned by tools are replaced by a short note in batches of 8; the newest 3 are always kept, and images you pasted yourself are never removed. Removing in batches keeps the start of the request stable between batches, so the prompt cache keeps working.
- The status bar and tab dots on the settings page no longer show a state that is still being worked out as an error. Takeover now has three states: in progress (starting up, handing over to a new version, confirming), active, and failed. In progress shows a muted hollow dot and plain text such as "Taking over…" or "Switching to the new version…", with no red; red is only for a definite failure (an error was reported, or takeover is still not in place after a short grace period or timeout). The same rule applies to the network tab dot, the proxy status and the update badge (an update in progress is neutral).
- The settings page keeps asking the backend while something is undetermined (every ~0.8 s) and stops once it is settled; afterwards it refreshes slowly so a change that happens later (TUN, catalog notes) shows up without reloading. If the backend is briefly unreachable (a handover) it shows "Reconnecting…" and only turns red after a minute.

### Fixed

- A long conversation with many images could make the model reply with nothing and fail with "模型没有返回内容" after a retry, every time. The identical request is no longer sent again; instead the oldest batch of images is left out and the request is tried once more. If it still comes back empty, the message now says "上游空回复，可能上下文过大，已尝试压缩". An empty reply is also logged with its finish reason, token usage and the first 4 KB of what the server sent (never the API key or the request).
- Custom models no longer fail with "模型没有返回内容" after a background task finishes or when Cursor resumes a conversation that had already finished. Finished background shells and subagents are now passed to the model with their status, title, output file and details. A resume only continues work that was actually left unfinished; otherwise the turn ends quietly. Plans, notifications and question answers are passed on as input as well.
- These turns now get the same workspace, rules and MCP tools as a normal message instead of only the built-in tools.
- Each custom-model turn now logs one `turn_action` line: which kind of request Cursor sent, whether it had a user message, the mode, whether the run environment and MCP tools were present, the message count and the last message's role, and why the mode or tools fell back to defaults. Only field names, counts, ids and lengths are logged, never what you typed or any keys.
- Right after a self-update hot handover the settings page could show a red "Takeover problem" and a red dot on the network tab until it was reloaded. The page reloads as soon as it sees the new version and used to read the status exactly once, sometimes before the new process had taken over; it now shows "Taking over…" and settles by itself.
- If the backend was not ready for a moment when the settings page loaded (for example right after a handover), the Update tab could be hidden for good. It is now hidden only when the backend says there is no updater.

## [0.5.16] - 2026-10-15

### Added

- With `--debug` or `--verbose`, the Grok / Codex proxy bridge logs one line per connection (target host:port, route taken, dial time, duration, bytes each way, which side closed first and why) and one summary line per minute (active connections, connections waiting to be closed, this process's CLOSE_WAIT count on Windows, proxy dial failures). Headers, tokens, bodies and proxy credentials are never logged, and nothing is written in a normal run.

### Changed

- inner.log is no longer emptied when cursor-inner starts: new lines are appended, and at the next start a file over 5 MB is rotated to inner.log.1. Records from before a restart (disconnects, failed updates) can now be looked up afterwards.

### Fixed

- The Grok / Codex proxy bridge no longer leaks connections. Through a socks5 proxy a client closing a tunnel was never passed on, so silent long-lived connections stayed open forever and CLOSE_WAIT sockets piled up. Once one direction of a tunnel ends, the bridge now closes both ends after at most 10 seconds.
- Self-update no longer fails at the hot-handoff step with "Access is denied." when cursor-inner was started inside a Windows job object that does not allow child processes to break away (some IDE/agent terminals, task runners, sandboxes). The handoff now retries without breakaway; the new process then stays in that job, so it ends together with the old one if the launching tool closes the job.
- When the new version cannot be started, the error now names every launch attempt (program, flags, error code), and inner.log records whether cursor-inner runs inside a job and what the job allows.

## [0.5.15] - 2026-10-14

### Added

- Quitting from the tray or the settings page first asks for confirmation and lists the programs that will be closed with it (Cursor, and the Grok Bot / Codex that cursor-inner took over), with a "Don't ask again" option. Ctrl+C, logging off and shutting down quit without asking.
- The next time cursor-inner starts, the settings page (and a tray notification) offers a one-click Restore for the Grok Bot / Codex closed on the last quit. They are reopened through the proxy according to the current takeover settings; if no reliable proxy is available, Restore reports an error and never starts them with a direct connection.

### Fixed

- Quitting cursor-inner now closes the Grok Bot and Codex it took over, instead of leaving them running with a proxy that no longer exists. Only processes carrying this instance's proxy settings are closed: a Grok Bot or Codex you started yourself, a debug instance, or another instance with a different data directory is left alone, and they are never reopened without the proxy.
- If cursor-inner is force-killed or crashes, its watchdog now closes the taken-over Grok Bot / Codex as well and offers Restore on the next start.
- Undoing the Cursor takeover during logoff or shutdown no longer fails with 0xc0000142: Cursor is now ended in-process instead of by starting `taskkill`.

## [0.5.14] - 2026-10-14

### Added

- After adding a model, the settings page explains that a running Cursor picks it up on its next model list fetch (about every 5 minutes while focused, about 30 minutes otherwise) and how to see it right away: Refresh model list in Cursor Settings → Models, or Reload Window. cursor-inner already serves the new model on the very next fetch.

### Changed

- The proxy scope now defaults to official-only: only Cursor, Grok, x.ai, OpenAI and Codex endpoints go through the proxy, and everything else (campus, intranet and other non-official sites) connects directly, the same as if cursor-inner were not running. A configuration that explicitly saved "global" keeps it. Official endpoints are still never resolved locally and never fall back to a direct connection.
- The selected option of every segmented control on the settings page is now a solid accent-colored fill with white text, in both light and dark themes.

### Fixed

- A turn no longer hangs at "Taking longer than expected" for 10 minutes when a new message is sent while a question card is waiting for an answer. The question is marked skipped and the turn continues with the new message.
- An upstream stream that sends only keepalive comments and no data now times out after 150 seconds of no data and is retried at most once, so Cursor gets a clear error within about 5 minutes instead of waiting indefinitely.
- An upstream reply that finishes successfully with no content and no tool calls is retried once and then reported as an error. A non-streaming empty JSON reply no longer shows up in Cursor as an empty message.
- An unknown command-line argument, or `--help` / `-h`, now prints usage and exits (status 2 for unknown arguments, 0 for help) instead of starting normally and taking over Cursor, Grok Bot and Codex.
- Log keywords for diagnosing these cases: `upstream_data_idle`, `upstream_timeout`, `upstream_empty`.

## [0.5.13] - 2026-10-14

### Changed

- In both proxy scopes (global and official-only), connections to reserved IPv4 ranges (0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.0.0.0/24, 192.168.0.0/16), and host names that resolve only to those ranges, now go direct, so campus, LAN and WSL services are no longer sent through the proxy. Official endpoints are never resolved locally and always use the proxy, so DNS rebinding cannot pull them off it; the TUN fake-ip range 198.18.0.0/15 still counts as official. Grok Bot's NO_PROXY and bypass list gain the new ranges.
- On Windows, every child process cursor-inner starts goes through one set of spawn helpers, and a source check forbids starting processes any other way. The update self-check no longer flashes a console window.

### Fixed

- Saving a proxy address written without a scheme (for example `127.0.0.1:1080`) no longer fails with "first path segment in URL cannot contain colon". The self-loop check now only reads host and port; the scheme is still detected automatically (socks5 or http), and Grok Bot and Codex get the detected scheme instead of assuming http.
- The "Start at login" switch no longer flips back off right after being turned on. The logon task was created, but Windows omits the default `<Enabled>true</Enabled>` when exporting it, and the read-back took that as disabled.

## [0.5.12] - 2026-10-14

### Added

- When Cursor's official server answers a forwarded request with 401 (not logged in), the log records the request path and request id, so a turn that Cursor abandoned with "Authentication error" can be traced to the rejected request.

### Fixed

- A custom model turn no longer keeps calling tools for minutes after Cursor has given up on it (for example after an "Authentication error"). When the editor answers none of two tool calls in a row, including a whole batch of parallel tools, the turn ends with a short note asking you to send the message again.
- Switching to a custom model after built-in model turns no longer fails the whole turn with "root content is not a Cursor content array" when a tool result in the saved conversation is an object rather than text.
- Long custom model tasks no longer stop with an error after 50 tool steps. The limit is now 200 steps per turn; when it is reached the turn ends normally with a note, and replying "continue" picks up where it stopped.
- Custom models that call `GetDynamicTools` or `CallDynamicTool` now reach the configured MCP tools instead of failing with "tool is not available".
- Built-in models could stop after a step or two while cursor-inner was running. Heartbeats of every run were answered locally, including runs handled by the official server, so the server treated the client as gone. Only heartbeats of runs answered locally are now answered locally; all others are forwarded unchanged. The local websocket handshake is now used only when the official server answers the upgrade with 401, so rate limits and server errors reach Cursor as-is, and a slow official handshake is no longer answered twice.
- With Grok takeover on, opening Grok from its own shortcut could make the window flash and disappear without being reopened through the proxy. Ending the old Grok processes sometimes reported "Access is denied" for helper processes that were already exiting, and the restart was skipped silently. Such processes are now waited for briefly and Grok is reopened as soon as none is left running.
- A custom model run that Cursor resumes about 90 seconds after the turn ends is no longer sent to the model a second time. The second call produced a different reply without the thinking content and could replace the answer already shown in the chat. Resumes now answer from the finished run and leave the reply unchanged.
- Switching from a built-in model to a custom model no longer re-wraps the earlier conversation as new tagged messages. Cursor hands the history over as prepended user messages; they used to get a fresh timestamp and `<user_query>` tags, which then showed up as a pile of tags in the rebuilt transcript. History now stays as the original text; only the new message gets the harness wrapper.
- When Cursor is not logged in to its official account, a new Agents connection used to be handed the official server's 401 and the chat showed "Authentication error" even though the custom model answered locally. The connection now switches to a local websocket handshake when the official server refuses the upgrade and custom models are configured, and the run is answered locally.
- After a custom model run finishes, Cursor re-sends the same run and keeps a five-second heartbeat; both used to be forwarded to the official server. When the official account was unavailable the client kept showing "Thinking" and ended with "Error resuming chat". Resumes now replay the finished run's final state (blobs plus checkpoint) and heartbeats are answered locally, so a finished task stays finished.

## [0.5.11] - 2026-10-13

### Fixed

- With takeover on, a console window no longer flashes every few seconds. 0.5.7 hid the window but still started PowerShell twice every 5 seconds to look for Grok and Codex. cursor-inner now reads the process list and command lines itself and starts nothing.
- Restarting Grok or Codex ends the old process tree directly instead of through `taskkill`. Finding Grok, Codex or Cursor no longer runs `where` or PowerShell.

## [0.5.10] - 2026-10-13

### Fixed

- Checking for updates no longer says an update source is unavailable when another source already answered. That line appears only when every source failed.
- Update checks only look at the GitHub release. There is no other public release to query.

## [0.5.9] - 2026-10-13

### Fixed

- A custom model id in Cursor's own metrics, stats or index traffic is no longer shown as a terminal warning. Metrics and stats still have the id replaced before forwarding. Code index uploads are forwarded unchanged, so file contents are left intact.

## [0.5.8] - 2026-10-13

### Fixed

- Cursor's metrics reports and codebase index updates no longer warn that a custom model was sent to the official service. The model id in those requests is replaced before they are forwarded.

## [0.5.7] - 2026-10-12

### Fixed

- Checking whether Grok or Codex is already using the proxy no longer flashes a console window every few seconds.

## [0.5.6] - 2026-10-12

### Fixed

- The chat transcript shows the text you typed. The timestamp and `user_query` tags are sent only to the model, and no longer appear in the message list.
- Messages sent while a tool is still running stay in the order they arrived. After you tell the model to stop, an earlier message does not start the work again.
- In one Agents chat, switching back to a custom model after an official model has answered stays on your model. The official turn is still forwarded as-is. Previously the rest of that connection was handed to Cursor, and the next custom-model turn came back as AI Model Not Found.

## [0.5.5] - 2026-10-12

### Fixed

- Closing cursor-inner no longer takes down WSL. On Windows it ended Cursor with `taskkill /F /T`, and `/T` also killed `wsl.exe` that Cursor had started for Remote WSL. Several windows then called `wsl.exe` again at once, and the WSL service stopped answering (`Wsl/Service/E_UNEXPECTED`). Cursor itself is still closed; the WSL processes are left alone.
- The unused hosts-file redirect cannot be turned back on. Writing Cursor host names into the system hosts file and listening on port 443 loops on a mirrored WSL network and hangs the WSL service. That path now refuses to run unless a test points it at its own hosts file and a port other than 443.

## [0.5.4] - 2026-10-12

### Added

- Settings switch Take over Codex, on when `takeover_codex` is missing. On Windows a running Codex desktop app is restarted with the configured proxy (`--proxy-server` for the window, `HTTPS_PROXY` / `ALL_PROXY` / `WS_PROXY` on that process for the app-server). It is not started if it is not already running, and a Codex CLI started in a terminal is left alone. Checked on a Microsoft Store install: the window is `ChatGPT.exe`, the app-server is a child `codex.exe`, and with a SOCKS proxy both use the local HTTP bridge. Turning the switch off restarts the window without those arguments.
- Self-update progress bar in the terminal and on the settings page, both fed by one progress source so the numbers always match. The terminal shows a single in-place line with a bar, percentage, downloaded/total size, speed, time left and the network path, plus a timestamped status line at each step (check → manifest signature → download → sha256 → self-test → hot handover, route switches and failures). It works in the Windows classic console, Windows Terminal and Unix terminals; when the output is not a terminal it prints a plain line every 10% or 15 s instead. Ordinary log lines are printed above the live line without breaking it, and the progress itself never goes into `inner.log`. The settings page shows a step list and a real progress bar pushed over Server-Sent Events (`GET /api/update/events`, with polling as a fallback); after the hot handover it reconnects, reloads and says "Updated from A to B". Checked on 2026-10-11 in an isolated `--classic-console --debug` Windows instance against a local signed release throttled to 96 KB/s with a 1 MB/s proxy: default network → also trying proxy → switched to proxy and resumed → 15.5 MB in 20.6 s → sha256 → self-test → handover; a tampered package stopped at "Verify" and the old version kept running.
- Windows notification-area icon and background mode. The icon shows the state (normal, orange dot for warnings, blue dot while updating) and a tooltip with the version and update progress; a click opens the settings page and the right-click menu has Open settings, Show/Hide console window, Check for updates and Quit. New settings under General: "Run in background" (off by default; start without a console window, icon only; the console can be shown from the menu and stays a classic console window) and "Notifications" (on by default; balloons when an update finishes or fails and when a request for a custom model may have gone to the official service; clicking one opens the matching settings tab). During a hot handover there is only ever one icon: the new process adds its icon only after the handover is confirmed, and the old one removes its icon while draining; in background mode the new process also starts without a console. The icon is recreated when Explorer restarts. macOS and Linux are unchanged.
- Settings page tabs: Models (default), Network, General and Update, so the model list is no longer pushed down by network and update settings. The tab is kept in the URL (`#models`, `#network`, `#update`, `#general`) and survives reloads and hot handovers; tabs support arrow keys, Home and End. A narrow status bar at the top shows version, takeover, proxy, TUN (when on) and update state, and small dots on the tabs point to where a problem is. Each setting keeps a one-line description, with details behind a "?" (hover, focus or click; Esc closes).

### Changed

- Official-only routing follows the hostname. OpenAI's own domains (`openai.com`, `chatgpt.com`, `oaistatic.com`, `oaiusercontent.com`, `oaistatsig.com`) go through the proxy with the Cursor and Grok names. A TLS SNI or HTTP Host on that list does too. When the first bytes have no hostname (SSH, no SNI, no Host), the dialed name is used, so a host that is not on the list connects directly. A public IP still has no name and goes through the proxy. Waiting out the first bytes does not change a name that is already known. Custom models still use their own proxy switch.
- Settings page: Open Codex uses the app icon; custom models are marked Cursor only; the network tab puts the proxy above the takeover switches; the Update tab is last.
- The terminal now prints self-update progress line by line by default (one line per step, one every 10% or 15 s while downloading); the full bar lives on the settings page. `CURSOR_INNER_LIVE_PROGRESS=1` brings back the in-place progress line.
- Tray "Check for updates" now checks in the background and opens the Update tab instead of showing native confirmation dialogs.
- Release workflow: pin the GitHub Actions runner to `ubuntu-24.04` instead of `ubuntu-latest`, matching the image used by the last successful release (run 38146445808 / Ubuntu2404), so the scheduled `ubuntu-latest` cutover around 2026-10-19 does not change the build environment without notice.

### Fixed

- Grok Bot no longer restarts every few seconds when another cursor-inner is running with Grok takeover off. That copy was clearing the proxy arguments the main one had just applied, and the main one put them back. A data directory only removes those arguments after it has applied them itself.
- Custom models in Cursor's Agents window. The client now waits for a server hello on the agent websocket before it sends the run, so the local model id was forwarded to the official service and rejected (`AI Model Not Found`). The hello is completed first. The pooled connection stays open until the user sends, and a custom model is answered locally. Reply frames on that socket start at sequence 0; starting at 1 was dropped as out of order, so the window stayed on Reconnecting. A resume of that same run stays on the local model. Forwarding it made the official service answer `AI Model Not Found` again after the reply was already on screen.
- Windows: the console close-button hook only reacts to cursor-inner's own console window; before, closing another classic console window could be caught as well.
- Self-update download: when the parallel route tried for a slow download failed straight away (for example the proxy refused the connection), it was restarted every second for the rest of the download, flooding the log. A route that fails is now tried once.
- `inner.log` after a hot handover: the old process opened the log without append mode, so its last lines could overwrite the start of the new process's first line. Both processes now append.

## [0.5.3] - 2026-10-11

### Added

- Proxy scope on the settings page: "Global" (default, unchanged behaviour) or "Official only". With Official only, Cursor and Grok Bot send only official endpoints (grok.com, x.ai, spacexai.com, cursor.com, cursor.sh, cursorapi.com, cursor-cdn.com, cursorvm.com, anysphere.co) through the proxy and connect directly to everything else. Cursor's local proxy chooses the route on every dial; Grok Bot always goes through the loopback proxy bridge, which does the same split. Official domains, the TUN fake-ip ranges, hard-coded public IPs and the DoH resolvers used for official names always use the proxy; loopback and LAN/WSL ranges are direct; other domains are decided from the client's TLS SNI or HTTP Host, and a missing SNI or unknown protocol goes through the proxy. A failed direct connection is never retried through the proxy and an official connection never falls back to direct. Switching is immediate; only a plain HTTP proxy needs one automatic Grok Bot restart. TUN and Strict mode rules are the same in both scopes. Custom models' "Use proxy" switch is unchanged. Checked on 2026-10-11 with an isolated instance and a logging upstream proxy: in Global, a third-party HTTPS site, `api.x.ai` and a bare IP all reached the upstream proxy from both the Cursor and Grok paths; in Official only, the third-party host was connected directly by cursor-inner and never reached the proxy, while `api.x.ai`, the bare IP and `cloudflare-dns.com` still did.
- `scripts/grok-leak-check.ps1` probes the routes: through each local proxy address Grok Bot and Cursor use, it connects to an official and a third-party host and checks which new connections cursor-inner opens. An official host reached directly is FAIL in either scope; a third-party host must use the proxy with Global and connect directly with Official only. The scope is read from `config.json` or given with `-Scope`; `-Via`, `-ProbeOfficial`, `-ProbeThirdParty`, `-RouteOnly` and `-NoRouteProbe` control the probe.

### Changed

- The settings page shows download speed, time left and the network path in use while an update downloads, for example "Downloading 42% · 1.3 MB/s · about 9 s left · manifest GitHub · proxy · package Gitee · signature verified". The update line now says "manifest …" and "package …" instead of "from …" and "package from …", which read as two conflicting sources.
- A `--debug` instance no longer closes or restarts the running Grok Bot when its proxy or takeover settings change; it only prepares its own proxy bridge.

### Fixed

- Self-update downloads no longer stay on a slow network path. Before, the package was downloaded only over the path that answered the update check, with no fallback, no resume and no stall timeout: when the default network was slow but kept sending data, the update simply waited. Now the download measures its speed over a sliding 8 s window. If, after a 4 s warm-up, the estimated time left is over 45 s, the same file is also requested over the other path (the configured proxy, or the default network) from the current offset with an HTTP Range request. The two run side by side for 6 s, and the new path is kept only if it was at least 1.5 times faster. A path that sends nothing for 20 s (including no response headers) or drops the connection is resumed from the last written byte, preferring the other path, up to 4 times. A server without Range support is downloaded again from the start. Each address gives up after 15 minutes. However many paths were used, the finished file is re-read and checked byte for byte against the size and sha256 in the signed manifest. If a file pieced together from two paths does not match, each path is tried again on its own, so one bad path cannot spoil a good one. Measured on 2026-10-11 against the real v0.5.2 release (14.9 MB Linux package) with the default path limited to 64 KB/s: 0.4.0 took 232.5 s; the new code switched to the proxy after about 7 s and finished in 11.7 s.
- After a self-update handover, the new process appends to `inner.log` instead of truncating it, so the old process's record of the download, verification and handover is kept.
- Rejecting or undoing an `apply_patch` or `Write` that created a file (an `Add File`, the new path of a `Move to`, or a `Write` to a missing path) now deletes the new file in Cursor instead of leaving an empty 0-byte file. The edit card for a file that did not exist before no longer carries an empty "before" content, which Cursor took as "restore this file to empty". Checked in an isolated Cursor window on 2026-10-11, together with CRLF line endings, which stay CRLF after StrReplace, multi-file `apply_patch` and `Write`.

## [0.5.2] - 2026-10-11

Self-update from GitHub did not work in 0.4.0 and 0.5.1. **If you are on 0.5.1, download 0.5.2 manually once** (0.5.1 cannot update itself and its settings page wrongly says the update manifest failed signature verification). 0.4.0 can update itself to 0.5.2.

### Fixed

- Self-update from GitHub: `releases/latest/download/manifest.json` redirects to `releases/download/vX.Y.Z/manifest.json` and then to a signed CDN address on another host. The client built the signature and package addresses from that CDN address, so 0.5.1 fetched the manifest itself as its "signature" and reported a bad signature, and 0.4.0 got an error status for the package. Sibling files are now resolved against the last address on the original host (`releases/download/vX.Y.Z/`), without query parameters, which also pins signature and package to the version of the manifest. A new end-to-end test reproduces GitHub's two-hop redirect to a CDN that ignores extra parameters.
- The signed manifest now lists each package's GitHub download address, so 0.4.0 (which only uses listed addresses when present) can download the package. Newer clients try each update source's own release directory first and the listed address after it; the content is always checked against the signed sha256.

## [0.5.1] - 2026-10-11

First published release of these changes. The `v0.5.0` tag was never released: its release build stopped at the new signed-manifest self-check (see Fixed).

### Added

- Self-update now has a second update source: a Gitee mirror of the releases, checked in parallel with GitHub. The client finds Gitee's latest release through its API (`/api/v5/repos/…/releases/latest`; the tag must be a version number) and reads `manifest.json` from that release. Both sources must pass the same signature check. The highest verified version wins, and when both offer the same version the faster one is used. If a package download fails or does not match the signed sha256, the other source is tried. Every request still goes over the default network first and falls back to the configured proxy; manifest, signature and package all use whichever path worked. The settings page shows the source, the network path and "signature verified", plus a line for any source that was ignored and why. The release workflow mirrors the tag and the self-update files to Gitee when a `GITEE_TOKEN` secret is set (`scripts/gitee_release.sh`, idempotent, manifest uploaded last). Without the secret the step is skipped and the GitHub release is unaffected.

- apply_patch now handles multi-file patches, `*** Delete File:` and `*** Move to:` (rename, with or without edits), matching Codex semantics: operations run in patch order, Add overwrites an existing file, and the model gets `Success. Updated the following files:` with `A` / `M` / `D` lines. Unlike Codex, every file to update or delete is read first and the whole patch is computed in memory; if any hunk does not match or a target is missing, nothing is written and the model is told no files were changed. Each file gets its own edit or delete card in Cursor. If Cursor rejects a write midway, the result lists what was already applied and what was not. A single-file Delete patch becomes a plain Delete.
- apply_patch hunks use the `@@` context line to disambiguate: when the hunk's lines occur more than once in the file, matching is retried after the unique line containing that context.

- WebSearch recognizes search engines' bot-check pages instead of silently treating them as "no results": Baidu's security verification redirect (`wappass.baidu.com/static/captcha/…`, title 百度安全验证, also when sent as a 503 with `Location`), DuckDuckGo's HTML anomaly challenge (HTTP 202), and generic captcha / antispider pages by URL path and title. The check only runs on pages that yielded no results, so a query that itself contains words like "captcha" is not misread. An engine that served such a page is skipped for 15 minutes. Engines are now queried in parallel, so one slow or unreachable engine no longer adds its timeout to every search. When the primary engines together give fewer than 3 results, Brave Search is queried as a fallback. The model's tool result ends with a short "Not used:" line naming each skipped engine and why; if nothing usable came back, the search is an error listing every engine's reason and suggesting WebFetch on a known URL.
- WebSearch ranks results by how many of the query words they contain and no longer lets off-topic results crowd out good ones. Measured on 2026-10-11 with 20 real technical queries (English and Chinese, with version numbers and product names) through the proxy: cookie-less Bing returned 10 results for every query but matched only the first word (Go 1.25 release notes → Google, the Wikipedia page for the board game Go; Kubernetes 1.31 sidecar containers → Dutch tyre shops), whatever the UA, market, `form`, cookie jar, `cn.bing.com` or RSS endpoint. Because Bing always filled the list, the Brave fallback never ran. Now a result counts as relevant when it covers at least 60% of the query terms (words and version numbers matched as whole words, so "go" does not match "Google"; Chinese matched by character bigrams). Relevant results come first, and once there are 3 of them, results covering under half the terms are dropped. Brave is queried when there are fewer than 3 relevant results instead of fewer than 3 results. An engine whose results are all off-topic is named in the "Not used:" line, and if every result is off-topic the model is told so. DuckDuckGo now uses its lite page, which served results for all 20 queries through the proxy while the HTML page often returned its bot challenge. Result on the same 20 queries through the proxy: relevant results in the top 5 went from 39 to 100 out of 100 (before, Bing's off-topic results took about 3 of the top 5 slots of every search), at about 1.9 s per search, the same as before once Baidu is in its cooldown.
- WebSearch no longer waits on engines it cannot use: an engine that times out or refuses the connection (common for DuckDuckGo and Brave without a proxy) is skipped for 5 minutes, an HTTP 429 rate limit (Brave starts after a few searches in a row) for 5 minutes, and the per-engine timeout is now 8 s instead of 15 s. Without a proxy, a search took 15 s every time; now the first one takes up to about 16 s and the rest about 0.5 s.

### Security

- Update manifests are now always signed and verified with ed25519 (fail closed). The release public key is compiled into every build from `internal/selfupdate/trust.go` (key id `eb68418a53240b13`) instead of being injected by a build variable, so a build where the variable was forgotten no longer silently skips verification. A manifest that is unsigned, fails verification, is signed by an unknown key, names another product, or is past its optional `expires` time is rejected. Nothing is downloaded, and the settings page and tray say which case it was, in plain words, and that the current version keeps running. `manifest.json.sig` is now `{"signatures":[{"keyid","sig"}]}`, so a manifest can be signed by an old and a new key during key rotation, and `trust.go` can list several keys. The old bare-base64 signature is still accepted. Each package is checked against the size and sha256 in the signed manifest, and the new binary must report the manifest's version before it is swapped in. The highest verified version is recorded in `<data>/update/trust.json`. A source that later offers an older signed manifest while that newer version is still not installed is treated as a replay and ignored. A build with no built-in key (e.g. a fork that removed it) still reports new versions but refuses to install them and points to the Releases page. The release workflow refuses to publish without the `UPDATE_SIGNING_KEY` secret, and before publishing it verifies the signed manifest against the compiled-in key and every package's size and sha256. v0.4.0 has no key built in and ignores the signature, so it can still update to the first signed release on its own.

### Fixed

- Release pipeline: the bare Linux/macOS executables were deleted together with their staging directory, so the update manifest only listed Windows (already the case in 0.4.0) and Linux/macOS copies could not self-update. They are now kept next to `manifest.json`, and the release self-check requires every platform.
- Files edited by Cursor-executed tools (StrReplace, Write, EditNotebook, apply_patch) are now remembered for the turn, so after context compaction the model is reminded to re-read them before editing again. Previously only locally answered tools were recorded, so the reminder relied on the files the summary happened to name.

## [0.4.0] - 2026-10-11

### Added

- Qwen family: inline reasoning tags (`<think>…</think>` / `<thinking>…</thinking>`) streamed inside `content` (common on vLLM/Ollama serving Qwen3 and QwQ) are now split out of the visible answer into the thinking channel, buffered safely across stream chunks. This keeps chain-of-thought out of the reply and out of the text tool-call parser. A no-op for endpoints that already use `reasoning_content`.

- Settings page: the model capability probe now opens a clean, aligned result panel (tool calls native/text, reasoning, image input, cache hit, speed) with consistent ok / degraded / unsupported icons and a short explanation for degraded items, in Chinese and English — e.g. a model that fell back to text tool mode reads "Native tool calls not supported; using text tool mode". The model list also shows a small "text tool" badge for such models, and the speed badge reopens the panel.

- The real-model eval runner (`cmd/qweneval`) and the offline multi-turn eval now check fuzzy edits *behaviorally*: the edited file plus a probe test are compiled and run with `go test` (new `internal/behav` helper), so any correct empty-slice guard passes and a guard that still panics fails with the toolchain reason surfaced in the note — instead of matching one hard-coded string.

- Text tool mode for endpoints that do not accept native/function tool calls (e.g. vLLM started without `--enable-auto-tool-choice` / `--tool-call-parser`): on a 400 whose message mentions those flags, cursor-inner remembers it per endpoint+model, stops sending `tools`/`tool_choice`, writes the tool specs into the system prompt as `<tool_call>{json}</tool_call>` blocks that the existing text tool-call rescue parser reads back, and retries once immediately. It is also a `text_tool_mode` capability that the capability probe can set and that a session honours from saved capabilities. Verified on a vLLM OpenAI-compatible gateway: a Qwen3-VL model that returned 0/3 because it rejected native tools now scores 2/3 through text tool mode.
- Upstream `error.message` is now surfaced (whitespace-collapsed, secret-redacted, capped at ~200 characters) in the model error log and the harness/eval notes, instead of a bare "请求被拒绝" / "request rejected", so a rejected request says why.
- Qwen3 with reasoning off now also sends `chat_template_kwargs: {"enable_thinking": false}` next to the top-level `enable_thinking: false`, because vLLM only honours the former. Verified on the gateway: qwen3-32b stopped emitting hidden reasoning, dropping a representative task from ~2533 output tokens / ~61s to ~100 output tokens / a few seconds.

- Self-update with hot handover. The settings page checks once at startup (and on demand) for a new release, shows the changelog, and offers an "Update" button; the tray menu gains "Check for updates" with a confirmation dialog. Each release ships a `manifest.json` (version, notes, per-platform file name, size, sha256), optionally signed with ed25519 (`manifest.json.sig`); when a public key is built in, unsigned or tampered manifests are rejected. The check tries the default network path first and, if that fails or times out and a proxy is configured, retries through the proxy; the path that succeeded is used for the download and logged. The download is verified against the manifest size and sha256, then the new binary is pre-flighted (`--version`) before anything changes. The update waits while a custom-model turn is running. The running executable is renamed aside (`.old`) and replaced atomically; the new process is started independently, takes over the same local ports (Cursor proxy, Grok bridge, settings page) and the takeover state without rewriting Cursor settings or restarting Grok or Cursor, and is health-checked by the old process. On any failure the old process kills the new one, restores its executable, rebinds the same ports and keeps serving; it never falls back to direct connections. After a successful handover the old process finishes in-flight connections, then exits without undoing the takeover.
- Settings page gains an "Open logs" button (`POST /api/logs`) that opens the log folder (`<data>/logs` when present, otherwise `<data>`), plus a "Leak check" button (`POST /api/leakcheck`) that triggers the in-process proxy-leak check when a checker is hooked in (builds without one report it is not enabled). A new `logx.AddSink` hook lets extra recorders mirror every log record; by default no sink is registered and logging stays minimal.
- Optional verbose behavior logging — full HTTP/WS capture, custom-model harness traces, and an events log, split into `grok/` and `cursor/` folders under `<data>/logs/` with redacted headers, capped bodies, size-based rotation and explicit-offset (local +08:00) timestamps — is enabled only by builds that register the extra recorders; default builds stay minimal and write just `<data>/inner.log`. Secrets are never logged (redaction is unit-tested), and Grok launch logs strip any proxy credentials. Such builds also run the proxy-leak check in process (shortly after takeover, periodically, and on demand from the settings page), writing results to their `grok/` events log with official-endpoint direct connections flagged as errors.
- apply_patch support: an `apply_patch` tool call or a Codex-style `apply_patch <<'EOF'` Shell command is turned into a single-file edit. Update hunks use the same tolerant matching as StrReplace; Add File writes a new file. Multi-file, Delete and Move patches get a clear message asking the model to split them or use the matching tool.
- Grok takeover with a proxy that needs a username and password, or with a socks proxy: Grok Bot cannot use these itself, so cursor-inner runs a loopback-only HTTP CONNECT bridge and dials through your configured proxy, including its authentication. If the upstream proxy fails, the bridge answers 502 and never connects directly. The bridge port is derived from the proxy address, so it stays the same across restarts. While cursor-inner is not running, such a Grok Bot cannot connect at all instead of going direct.
- Best-in-class Qwen family support, informed by a study of qwen-code (QwenLM, Apache-2.0; credited in THIRD_PARTY_NOTICES): the tool-call rescue parser now also reads the `<invoke name="..."><parameter name="...">` dialect alongside `<function=...><parameter=...>`, decodes XML entities (`&lt;` `&gt;` `&amp;` ...) in XML tool arguments so edit/write payloads match the file, and skips tool-call-shaped text sitting inside Markdown code fences (format examples the model echoes). Qwen defaults are raised to a 256K context / 32K output window, QwQ is detected as the Qwen family, Qwen3 hybrid-thinking chat requests (excluding always-thinking QwQ) carry an `enable_thinking` flag mirroring the reasoning toggle, and the Qwen model note now warns against printing tool-call tags, fencing arguments, or XML-escaping code. Rescue eval rose from 17/21 to 21/21.
- Grok proxy takeover now bypasses LAN/WSL private ranges for direct connections: `--proxy-bypass-list` and `NO_PROXY`/`no_proxy` add `<local>`, `*.local`, `wsl.localhost`, the machine hostname, and the RFC1918/link-local/ULA ranges (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 169.254.0.0/16, fc00::/7, fe80::/10) alongside loopback, so local services, the LAN and WSL stay reachable without the proxy. The TUN fake-ip range (198.18.0.0/15) and the official domains are never bypassed and no catch-all wildcard is used; the TUN keeps include-only routing (only the fake-ip range and real DNS enter it, never the private ranges), so the two mechanisms stay consistent. New tests assert the private ranges are bypassed while official domains and the fake-ip range never are.
- Loop detection hardened, informed by a study of qwen-code's loopDetectionService: repeated-tool-call stopping now counts *consecutive* identical calls (warn at 3, stop at 5 — kept below DashScope's server-side repeat threshold so the client breaks the loop before the server rejects the conversation with a 400) with a cumulative backstop (stop at 8 identical calls overall) that still catches A/B oscillation, so productive repeats interleaved with other work are no longer falsely stopped. A new streamed-content repetition guard ends a reply early when the model chants the same text, skipping punctuation-only runs (Markdown tables, rules) to avoid false positives. Measured on the harness evals: loop detection 4/5 → 5/5, plus a new content-loop eval (6/6) and a new compaction regression eval (5/5).
- Deeper Qwen family hardening, continuing the qwen-code study (QwenLM, Apache-2.0): OpenAI-compatible chat requests to Qwen now send `parallel_tool_calls` (when tools are present) and, for Qwen3 hybrid-thinking with an explicit effort, a `thinking_budget` (low 1024 / medium 8192 / high 24576) alongside `enable_thinking`; `stream_options.include_usage` is already always set. Context/output windows are now resolved per Qwen variant (qwen3-coder-plus/flash and qwen3.x → 1M/64K, qwen3-coder → 256K/64K, qwen3-max and qwen2.5 → 256K/32K, QwQ → 128K/32K) instead of one blanket default, and are only applied when the user has not set their own. DashScope error bodies are now classified by their `code`/`message` (Throttling → retryable rate-limit even on a 400, Arrearage/quota → non-retryable auth, DataInspection/content-filter → non-retryable, "Range of input length" → context-overflow so the harness compacts and retries, InternalError → retryable server). The streaming accumulator now splits Ollama's index-less multi-tool-call deltas (same index, different call id) into separate calls instead of concatenating their arguments. Qwen-VL image input already uses the `image_url` data-URI form. New unit/eval cases cover each behavior.
- New developer CLI `cmd/qweneval`: runs the multi-turn harness task suite against any OpenAI-compatible or Anthropic endpoint using real model calls and prints a pass/fail scorecard (turns, tool calls, token usage). Endpoint, key and model come from `QWEN_EVAL_*` environment variables (with optional proxy, reasoning/effort and JSON output), so no secret is committed; it is ready to run against DashScope or a local Qwen (Ollama/vLLM).
- Per-family model notes in the system prompt (DeepSeek, Qwen, Kimi, GLM, other open models, Gemini, GPT); none for Claude.
- `scripts/grok-leak-check.ps1` checks Grok Bot and Cursor: the official domain list is resolved at run time with DoH through the proxy, plus TLS certificate and reverse DNS checks. Direct connections to official endpoints (grok, x.ai, Cursor, cursorvm) are FAIL; third-party ones are INFO.
- Optional Strict mode (settings page button with a UAC prompt, or `scripts/strict-egress.ps1`): Windows Firewall blocks Grok Bot.exe and Cursor.exe from connecting directly to the resolved official IPs. A scheduled task refreshes them at startup and every 30 minutes, and keeps the old rules if resolving fails. Third-party direct connections are left alone. Blocking is by IP, so other sites sharing a CDN IP are also blocked for direct connections from these two apps.
- Investigated the remaining direct connections to official endpoints and could not force them through the proxy from outside the apps. With `cursor.general.disableHttp2` on (set by Cursor takeover) Cursor's main API traffic already goes through the proxy; the leftover direct `api3.cursor.sh` connection is Cursor's metrics/telemetry client, and Grok's leftover `us*.cursorvm.com` connection is its cloud-agent gateway probe. Both are hardcoded HTTP/2 clients with no proxy support, running in isolated Electron Node processes: a bundled UI extension loads into a different extension host than the one that makes these calls, and `NODE_OPTIONS=--require` is stripped by Electron's `nodeOptions` fuse, so neither a `tls.connect` shim nor `HTTPS_PROXY`/`NODE_USE_ENV_PROXY` reaches them (verified against test instances). Routing them would require patching the vendor bundles. Strict mode (the official-IP firewall from the previous change) stays the zero-leak guarantee for these two.
- Optional TUN mode (settings page button with a UAC prompt): cursor-inner manages a minimal bundled sing-box TUN that captures only the official domains (grok, x.ai, Cursor, cursorvm, etc.) at the network layer and forwards them to your configured proxy, so even the apps' hardcoded HTTP/2 and the leftover `api3.cursor.sh` / `cursorvm` connections are proxied with no leaks. All other traffic is untouched: only the fake-ip range and your real DNS servers are routed into the TUN, so every other domain keeps resolving through your real DNS to real IPs and connects directly (LAN, WSL and v2rayN unaffected). Admin rights are requested only after you confirm, via UAC. If you decline, UAC fails, sing-box fails to start, or the TUN dies, cursor-inner keeps working with the normal proxy takeover (env, flags, bridge), shows a "TUN off, official endpoints may leak" status, and still offers Strict mode: it never blocks startup or breaks networking. The config is generated by `internal/tunnel` and validated against sing-box 1.14.3; the binary is downloaded (sha256-checked) into the cursor-inner data dir on first use.
- Tool-call rescue understands the native text formats of Hermes / Qwen2.5 (`<tool_call>{json}</tool_call>`), Qwen3-Coder (`<function=…><parameter=…>`), GLM (`<arg_key>/<arg_value>`), Kimi K2 (`<|tool_call_begin|>functions.X:0…`) and DeepSeek V3 / V3.1 (`<｜tool▁call▁begin｜>…`), plus nested inline JSON. XML parameter values are typed from the tool schema. The local rescue eval went from 4/17 to 17/17.
- When a fallback model takes over, the conversation shows a one-line notice naming both models. The notice is not added to the model history.
- Anthropic streaming responses report cache reads: prompt tokens now include cached and cache-creation input, so the console cache-hit percentage matches the OpenAI figure.
- Grok takeover adds `--force-webrtc-ip-handling-policy=disable_non_proxied_udp`, so WebRTC cannot send UDP around the HTTP proxy. A Grok Bot started by an older version is restarted once to pick it up.
- A regression test (`TestProxyEnvForcesCONNECTThroughProxy`) proves Grok takeover env still sends HTTPS through the configured proxy when the process inherited `NO_PROXY=*`, which is the failure mode under system PAC.
- Capability probe on Test: tool round-trip, reasoning (auto-off on 400), image input, cache hit, plus the existing speed numbers. Results can fill reasoning / context / max-output defaults. Family profile table covers deepseek, qwen, kimi, glm, gemini, gpt, claude (and mimo).
- Per-model fallback chain (other saved model ids). Before any text has streamed, auth / persistent 5xx / rate-limit timeout / context overflow switches to the next model. Shown in the add/edit form.
- OpenAI Responses API endpoint type (`openai-responses`), including encrypted reasoning replay via `include=reasoning.encrypted_content`.
- Optional `prompt_cache_key` on each model (sent on OpenAI Chat / Responses). Cache-hit % stays on the console end line; the test hover shows a caps summary.
- Optional models.dev metadata defaults (context / max output / reasoning), cached under the config directory and fetched through the outbound proxy when possible.
- A local eval suite that runs against a mock provider.

### Changed

- Open Grok with takeover on refuses to start Grok Bot when no usable proxy can be worked out, instead of starting it without a proxy.
- StrReplace keeps a CRLF file CRLF (Write too, when it replaces a CRLF file), converts indentation between tabs and spaces level by level, and on a miss also retries with Read line-number prefixes removed, extra trailing blank lines dropped, and curly quotes straightened, before trying the fuzzy match. A miss on a large file no longer spends seconds in character-level diffs. The local edit eval went from 6/13 to 13/13.
- Quitting cursor-inner no longer restarts Grok Bot without its proxy arguments. Grok Bot keeps using your configured proxy, which does not depend on cursor-inner running. To remove the proxy, turn off Take over Grok. A proxy address that is temporarily invalid while you edit it also leaves Grok Bot unchanged instead of switching it to a direct connection.
- When Grok takeover starts Grok Bot, `NO_PROXY`/`no_proxy` and `--proxy-bypass-list` are loopback only. Process and system `no_proxy` are no longer merged in: under v2rayN PAC mode those inherited entries made undici dial origins directly, so cloud features could fail with a misleading usage-exhausted error while global mode still worked. The launch also sets `GRPC_PROXY`/`grpc_proxy`, always passes an explicit loopback-only `--proxy-bypass-list`, and treats `--no-proxy-server`, `--proxy-auto-detect`, `--proxy-pac-url`, or a `direct://` proxy fallback as not routed so an older process is restarted. README documents how to verify egress with PAC mode.
- A `--debug` instance with its own data directory uses the proxy from your normal settings when its own config has none, so official traffic does not go out directly. Only the proxy setting is copied, read-only. The console header shows the outbound as `代理 <address>`, or `直连` when no proxy is configured anywhere.
- The console window title and the settings page title show the version, for example `cursor-inner v0.3.7`.
- StrReplace: after an exact miss, try whitespace/indent-insensitive match, then a unique high-similarity fuzzy block.
- Assistant text that embeds `<tool_call>`, DSML tool markup, or JSON fences is rescued into real tool calls; tool names are fuzzy-matched to the catalog.
- Identical tool name+arguments three times warns the model; the fourth stops the turn.
- Compaction summaries use fixed sections (Goal / Done / Files / Decisions / Next) and ask the model to re-read edited files afterwards.

### Fixed

- Existing conversation history files and folders from earlier versions are tightened to owner-only on startup.
- The settings page API only accepts loopback `Host` headers and refuses mutating requests whose `Origin` or `Sec-Fetch-Site` is cross-site. This blocks DNS-rebinding and cross-site requests from web pages, for example ones that add a model or quit the program. Responses also send `X-Frame-Options: DENY` and `nosniff`.
- A saved API key is no longer reused for a different server. Editing a model with an empty key field and a new host now asks for the key again, and Test on such a draft does not send the stored key.
- An IPv6 proxy address keeps its brackets when it is handed to Grok Bot.
- New conversation history files are written readable by the owner only.
- Reasoning echo rules are driven by the family profile table instead of a separate hard-coded list.

## [0.3.7] - 2026-10-10

### Changed

- Open Cursor and Open Grok in the settings page top bar show the apps' own icons instead of drawn marks.

## [0.3.6] - 2026-10-10

### Changed

- The README notes that Open Cursor and Open Grok sit in the settings page top bar with their app icons.
- A source comment no longer points at a file that is not in this repository.

## [0.3.5] - 2026-10-09

### Added

- The settings page has an Open Grok button next to Open Cursor, each with a small inline app mark. On Windows it finds Grok Bot from a running process, the App Paths / uninstall registry, or the usual per-user and Program Files locations. If Grok takeover is on, the process is started with the same proxy arguments and environment SyncGrok uses (`NODE_USE_ENV_PROXY=1`, `--use-env-proxy`, `--proxy-server`, `--disable-quic`). A running Grok Bot is not started a second time.

### Fixed

- On Windows, taking over Grok Bot also sets `NODE_USE_ENV_PROXY=1` and passes `--use-env-proxy`, so the Electron main-process undici client (including auth poll) uses the configured HTTP proxy instead of dialing the origin on port 443 directly. A process that still has only the older proxy arguments is restarted once so the new environment applies. Login-return processes still do not force a restart when an already-routed process is present.

## [0.3.4] - 2026-10-09

### Changed

- The settings page tightens the Cursor / Grok / proxy copy, lets long explanations wrap to two lines, and softens the page background and motion without adding a UI toolkit.

### Fixed

- On Windows, editing the system hosts file no longer creates a temporary file in `drivers\etc` and then replaces the original. That replacement is denied even for an elevated process. The existing file is updated in place. If it is still denied, the message says whether the process is elevated. This path stays in `procfwd` for cleanup and future use; current takeover does not call it.
- The system hosts file is not modified, and local port 443 is not used to redirect Cursor host names. Cursor keeps using its own proxy setting, which forwards through the configured proxy.
- The settings page has separate switches for taking over Cursor and Grok Bot. Both default to on. Cursor's proxy is a settings file, so turning that switch on or off closes a running Cursor and leaves it for you to open again. Grok Bot's proxy is a launch argument, so turning that switch on or off closes a running Grok Bot and opens it again with the current choice. Grok Bot is not started if it is not already running. While Grok takeover is on and a proxy is configured, that process uses the proxy as an HTTP proxy on the same host and port, with Quic disabled.
- While Grok takeover is on, a Grok Bot that already has the proxy arguments is left running. A second Grok Bot process without those arguments, such as the one opened from the login page, does not close the first. Closing it drops the login poll, so the browser can say it is done while the window stays on the sign-in screen.
- Analytics, nudge, and similar telemetry requests that still carry a local custom-model id are scrubbed with a same-length placeholder before they leave for Cursor. The selected model is remembered locally first, so Cmd+K can keep using it.

## [0.3.2] - 2026-10-09

### Added

- A saved custom model can be edited. Copy fills the add form, and that form has a clear button. The endpoint column shows the type above the URL; clicking the type copies the URL. Clicking a model name copies it, and hovering a truncated name shows the full text. Every column heading explains itself on hover.

### Changed

- The settings page keeps each control in its own column. A model row is one line.

### Fixed

- A WebSocket on a Cursor host is forwarded with its upgrade headers intact. Stripping them turned the request into a plain GET, and the client retried it continuously. The Agents window speaks this WebSocket. A custom model on it is answered locally; an official model is forwarded unchanged.
- One proxy address is enough. A bare host:port is detected as socks5 or http. An address that already says `socks5://` or `http://` is used as written.
- A browser call aimed at a `file://` URL fails immediately. The browser only opens `http://` and `https://` pages. Local files stay on the file-reading tools. The “Navigated to” label is the requested address, not a successful open.
- A shell command is no longer killed after 24 hours. The foreground wait is capped at 10 minutes, then the command keeps running in the background. A subagent wait is also capped at 10 minutes, and a question wait at 10 minutes. When the cap is reached, the model is told and the turn continues. A tool that stays silent otherwise is stopped after 60 seconds.
- Reading a PNG, JPEG, GIF, or WebP now sends the image to the model with the tool result. This covers Read, MCP tool images, MCP resource blobs, and GenerateImage. The image stays on that result for later turns. Earlier images are dropped only when the conversation is compacted.
- The system prompt no longer includes the date or git status. Git status is attached only to the new user message, so an edit does not invalidate the cached prefix of the rules and the earlier turns.
- While takeover is on and the configured proxy is enabled, Cursor child processes that connect directly to `api3.cursor.sh`, `api4.cursor.sh`, `repo42.cursor.sh`, and the `gcpp.cursor.sh` hosts now leave through that proxy. The protocol is left unchanged. This needs permission to edit the system hosts file and to listen on local port 443. On exit, those hosts entries are removed before the port closes. If they cannot be removed, the port stays open so the names do not go dead.
- A custom-model turn that has not streamed any text or thinking for a few seconds now opens a thinking indicator. Cursor otherwise shows “Taking longer than expected” after about 15 seconds of silence. Heartbeats do not clear that message. The indicator is not sent back to the model.
- A turn that stops on an error, including the 50-step tool limit, still sends the conversation checkpoint. The next turn can see the edits from the stopped turn.
- On Windows, clicking the address in the classic console opened by a double-click opens the settings page.
- On Windows, clicking the console window's close button hides it to the notification area. The process keeps running, and Cursor stays open.

## [0.3.1] - 2026-10-08

### Changed

- Build output uses the release asset name. `VERSION=v0.3.1 ./build.sh windows` writes `cursor-inner-v0.3.1-windows-amd64.exe`.

### Fixed

- The settings page keeps context-window fields inside the panel, keeps the last-test heading on one line, and shows each section as one line of explanation plus one status line.

## [0.3.0] - 2026-10-08

### Added

- The settings page has an Open Cursor button.
- A message sent while a custom-model tool is running joins the current turn after that tool finishes. The next model call sees it. Tools from the same model step that have not started are skipped.

### Fixed

- On Windows, the console close button hides cursor-inner to the notification area. The process keeps running until Quit is chosen from the icon menu or the settings page.

## [0.2.0] - 2026-10-08

### Added

- Custom models in Agent mode can read, search, edit and delete files, run shell commands, edit notebooks, search or open the web after approval, call MCP tools, ask questions, switch mode, present a plan, start a subagent, and generate images once an image endpoint is saved.
- Thinking text is sent back on later turns for DeepSeek, Kimi and MiMo. Other OpenAI-compatible endpoints do not receive that field. Anthropic replays a signed thinking block.
- Conversation checkpoints keep custom-model history across follow-ups, restarts and switching to an official model. Tool cards reopen as the original tool, not as a fake shell command.
- Settings page: context window, max output tokens, and an optional image endpoint.
- The console pins catalog status, local and official request counts, and the last error, and writes a line at the start and end of each custom-model turn.
- On Windows, cursor-inner stays in the notification area. The close button hides the window; quit from the icon menu or the settings page.
- Inline edit and terminal Cmd+K stay on this machine when a custom model is selected.
- `/summarize`, automatic compaction near the context-window limit, retries before any text is shown, and repair of common broken tool arguments.

### Changed

- Cursor's agent protocol is handled with generated code from `proto/cursor/agent_v1.proto`.

### Fixed

- Double-clicking the Windows executable no longer flashes and exits. The classic console is started detached from Windows Terminal; if that relaunch dies immediately, cursor-inner stays in the current window.

## [0.1.0] - 2026-10-04

First public release.

### Added

- Custom models in Cursor: OpenAI Chat Completions and Anthropic Messages endpoints are appended to Cursor's model list and answered locally; official models keep going to Cursor unchanged.
- Local takeover proxy that decrypts only `*.cursor.sh` and routes chats by model id.
- Takeover and restore on Windows, macOS and Linux. Cursor's own proxy settings are backed up and written back; a watchdog restores them after a crash or forced kill.
- Trust for the local root certificate: Windows user root store, macOS login keychain, Linux system store and NSS user database (one privileged prompt, `certutil` installed automatically when missing).
- Start at login: Windows logon task, macOS LaunchAgent, Linux XDG autostart.
- Settings page in Chinese and English, with connectivity tests that record tokens/s, time to first token and output tokens.
- Outbound socks5 / http proxy for Cursor, with a per-model switch for custom models.
- Console window with a pinned header showing the settings page address; press Enter to open it.
- On Windows, launching from Explorer, the Start menu or at login opens a classic console window so the taskbar shows the cursor-inner icon.
- One-line installers: `install.sh` for macOS and Linux, `install.ps1` for Windows, both verifying SHA-256 checksums.

[Unreleased]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.9...HEAD
[0.7.9]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.8...v0.7.9
[0.7.8]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.7...v0.7.8
[0.7.7]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.6...v0.7.7
[0.7.6]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.5...v0.7.6
[0.7.5]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.4...v0.7.5
[0.7.4]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.3...v0.7.4
[0.7.3]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.2...v0.7.3
[0.7.2]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.1...v0.7.2
[0.7.1]: https://github.com/CSGrandeur/cursor-inner/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/CSGrandeur/cursor-inner/compare/v0.6.5...v0.7.0
[0.6.5]: https://github.com/CSGrandeur/cursor-inner/compare/v0.6.4...v0.6.5
[0.6.4]: https://github.com/CSGrandeur/cursor-inner/compare/v0.6.3...v0.6.4
[0.6.3]: https://github.com/CSGrandeur/cursor-inner/compare/v0.6.2...v0.6.3
[0.6.2]: https://github.com/CSGrandeur/cursor-inner/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/CSGrandeur/cursor-inner/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.29...v0.6.0
[0.5.29]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.28...v0.5.29
[0.5.28]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.27...v0.5.28
[0.5.27]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.26...v0.5.27
[0.5.26]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.25...v0.5.26
[0.5.25]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.24...v0.5.25
[0.5.24]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.23...v0.5.24
[0.5.23]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.22...v0.5.23
[0.5.22]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.21...v0.5.22
[0.5.21]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.20...v0.5.21
[0.5.20]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.19...v0.5.20
[0.5.19]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.18...v0.5.19
[0.5.18]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.17...v0.5.18
[0.5.17]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.16...v0.5.17
[0.5.16]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.15...v0.5.16
[0.5.15]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.14...v0.5.15
[0.5.14]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.13...v0.5.14
[0.5.13]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.12...v0.5.13
[0.5.12]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.11...v0.5.12
[0.5.11]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.10...v0.5.11
[0.5.10]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.9...v0.5.10
[0.5.9]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.8...v0.5.9
[0.5.8]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.7...v0.5.8
[0.5.7]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.6...v0.5.7
[0.5.6]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.5...v0.5.6
[0.5.5]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.4...v0.5.5
[0.5.4]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.3...v0.5.4
[0.5.3]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.2...v0.5.3
[0.5.2]: https://github.com/CSGrandeur/cursor-inner/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/CSGrandeur/cursor-inner/compare/v0.4.0...v0.5.1
[0.4.0]: https://github.com/CSGrandeur/cursor-inner/compare/v0.3.7...v0.4.0
[0.3.7]: https://github.com/CSGrandeur/cursor-inner/compare/v0.3.6...v0.3.7
[0.3.6]: https://github.com/CSGrandeur/cursor-inner/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/CSGrandeur/cursor-inner/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/CSGrandeur/cursor-inner/compare/v0.3.2...v0.3.4
[0.3.2]: https://github.com/CSGrandeur/cursor-inner/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/CSGrandeur/cursor-inner/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/CSGrandeur/cursor-inner/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/CSGrandeur/cursor-inner/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/CSGrandeur/cursor-inner/releases/tag/v0.1.0
