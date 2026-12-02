<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/banner-light.svg">
    <img alt="agent-shift: on the left, a Slack thread where a workflow posts a ticket, a teammate replies and the fix comes back from agent-shift's bot; on the right, the Claude Code session on your machine that the ticket started, with the teammate's reply arriving mid-turn; in the middle, agent-shift carrying the trigger and the steer in and the agent's tool calls back out." src="assets/banner-light.svg" width="100%">
  </picture>
</p>

<p align="center">
  <b>Turn a Slack message into a Claude Code or Codex session on your own machine, and keep steering it from the thread.</b>
</p>

<p align="center">
  <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white">
  <img alt="macOS" src="https://img.shields.io/badge/OS-macOS-6e7681">
  <img alt="Claude Code and Codex" src="https://img.shields.io/badge/engines-Claude%20Code%20%7C%20Codex-8250df">
  <a href="LICENSE"><img alt="MIT License" src="https://img.shields.io/badge/license-MIT-f0a030"></a>
</p>

agent-shift is a small Go daemon that watches Slack through **a bot of your own Slack app**. When a
top-level message matches one of your agents, it starts a Claude Code or Codex session on your
computer, in the directory you chose, with that message as the first prompt. Every later reply and
reaction in the message's thread goes into the same session, even while it is working, and the agent
answers through Slack tools that post as the bot.

There is no server of your own. agent-shift reads Slack by **polling** with the bot token of a small
private Slack app that has no event subscription and no Socket Mode. Slack never pushes anything, so nothing goes undelivered while your computer is off, and Slack has nothing to turn
off. Nothing needs a public URL. The CLIs run with their own logins, so the work counts against your
Claude or ChatGPT subscription. agent-shift itself talks only to `slack.com` and to `127.0.0.1`.

The name: a shift is the stretch of work someone covers so you don't have to be there. agent-shift
puts an agent on shift in the conversations you choose. It takes what comes in, works on it in the
thread, and is still there when someone replies.

> **Status:** early work. macOS only. The
> Codex side speaks `codex app-server`'s JSON-RPC protocol and was checked against codex 0.166. The
> Claude Code side reads `claude --help` and only passes the optional flags that the installed version
> lists.

---

## In 30 seconds

An agent is a trigger, a prompt, an engine and a directory:

```yaml
# ~/.agent-shift/config.yaml (written for you by `agent-shift ui`)
agents:
  - name: ticket-triage
    engine: claude
    workdir: /Users/ana/code/payments
    worktree: true          # each session gets its own git worktree
    system_prompt: |
      Each message is a ticket. Reproduce it, fix it on a new branch, open a draft PR
      with `gh pr create --draft`, and reply in the thread with the link.
    trigger:
      workspace: T0123ABCD
      conversations: [{ id: C0456EFGH, name: tickets }]
      from: [{ id: B0789IJKL, name: Ticket intake workflow }]
```

A ticket lands in `#tickets`. A teammate adds a detail while the agent is still working:

```text
#tickets
  Ticket intake  WORKFLOW  10:02
  New ticket: checkout 500s with gift cards
  [✅ 1]
    ↳ Budi  10:09
      fyi it only happens with IDR
    ↳ agent-shift  APP  10:21
      Fixed: rounding ran before FX. Draft PR #412
```

```console
$ agent-shift sessions list
k7mfa2qe  ○ idle    ticket-triage    4m ago   #tickets — New ticket: checkout 500s with gift cards
```

**What that thread means.** The workflow's message was top-level, in a conversation the trigger
lists, from a sender the trigger lists, so it started session `k7mfa2qe`. agent-shift made a detached
git worktree of `payments`, started `claude -p` there with the agent's prompt appended to Claude
Code's system prompt, and gave it the message. Budi's reply did not wait behind the running turn; it
went into the turn itself. Every post, reaction and link in the thread came from a tool call the agent
made, and agent-shift posted nothing of its own. The session is `idle` now, so its CLI process is
still alive. After 30 minutes without activity the process stops, and the next reply in the thread
picks up the same conversation with `claude --resume`.

## How it works

```mermaid
flowchart LR
    daemon["agent-shift daemon<br/>poll · match · route · persist"] -- "Web API reads as the bot<br/>(history · replies)" --> slack["Slack<br/>(your app's bot)"]
    daemon -- "top-level match: new session<br/>thread reply: steer the turn" --> cli["claude -p (stream-json)<br/>or codex app-server"]
    cli -- "edits, commands" --> repo["workdir<br/>or git worktree"]
    cli -- "MCP over HTTP<br/>127.0.0.1/mcp/{token}" --> tools["agentshift tools<br/>slack_reply · slack_react · …"]
    tools -- "Web API as the bot" --> slack

    classDef acts fill:#f0a03022,stroke:#f0a030
    class cli,tools acts
```

The shaded boxes act: the CLI runs any command on your machine, with full permissions, and the tools
post as the bot. Everything else only reads, matches or routes.

Four design decisions do most of the work:

* **The bot is the only identity.** The token is your app's Bot User OAuth Token (`xoxb-…`), so the
  agent reads what the bot can read, the conversations it was invited to, and posts as the bot.
  Everything the bot posts, uploads or reacts with is an agent's own output, recognised by the bot's
  user and bot IDs. agent-shift never feeds it back to an agent or treats it as a trigger, so an agent
  can't start itself or another agent.
* **agent-shift never speaks.** It posts no progress, no errors and no "thinking…". Every message,
  reaction, edit and upload is a tool call the agent chose to make, and the agent is told that nobody
  reads its plain-text output. If a turn fails, for example on a usage limit, the thread stays quiet,
  `agent-shift sessions show <id>` has the error, and the next reply retries.
* **One thread, one session, and the process can come and go.** The first enabled agent whose trigger
  matches a top-level message owns its thread. The CLI process is not the session. It stops after 30
  minutes without activity, and the next message brings it back with the engine's own conversation
  id (`claude --resume`, Codex `thread/resume`). If that fails, a fresh process gets the thread's
  history from Slack.
* **Polling, on a budget, is the only inbound path.** Hot threads (a session at work or recent
  activity) are read every few seconds and the trigger conversations every few seconds more. The
  budget left re-reads the other tracked threads in turn, stalest first, and a new reply turns its
  thread hot again. The reads stay well inside Slack's rate limits. Each workspace keeps a watermark of how far it has read
  (`state.json`); after a restart or a wake from sleep, polling simply continues from there, at most
  three days back. Each session records the message timestamps it has seen, so nothing is handled
  twice.

More in [SETUP.md § How a session behaves](SETUP.md#4-how-a-session-behaves).

## Stop it from the thread

There is no stop button. Every reply in the thread reaches the agent while it works: Claude Code gets
it streamed into the running turn, Codex through `turn/steer`. So stopping is steering. Write "stop",
or "hold off until Rina confirms": the agent treats replies as instructions from the people in the
thread. A 🛑 reaction is read the same way: it is a reaction the agent sees, not a switch agent-shift
flips. Nothing in Slack
stops a turn on its own.

From your terminal, `agent-shift sessions interrupt <id>` cuts the current turn off. The session
stays open, and the next reply in the thread continues it.

<details>
<summary>What the agent is told (from <code>internal/session/prompt.go</code>)</summary>

Its instructions say:

```text
New replies and reactions in that thread are delivered to you as new messages, even while you are working. Treat them as updates or instructions from the people involved.
If a new message is for you and about your task, reply briefly or react so they know you saw it, then act on it. Otherwise ignore it, with no reply or reaction. Your instructions below come first.
```

A reaction is delivered as a message like this one:

```text
Ana (U0123ABCD) reacted with :octagonal_sign: on your message (ts 1793440601.760329): "2"
```

Replies arrive the same way, with the sender, the time and the text wrapped in `<slack_message>`
tags. A reply that was posted while agent-shift was offline is marked as such.
</details>

## Close the laptop

Nothing runs while your computer is off or asleep, and nothing needs to: Slack isn't trying to
deliver anything. Each workspace keeps a watermark of how far it has read (`state.json`). When the
daemon is back, its first reads start there: a missed reply goes to its thread's session, which comes
back with `claude --resume` in the same conversation, and a missed top-level message that matches an
agent starts a new session. A message picked up more than two minutes late tells the agent so before anything else:

```text
A new Slack message matched your trigger.

It was posted 40 minutes ago while agent-shift (the program relaying Slack to you) was offline —
this computer was off, asleep or disconnected — so you are picking it up late. Make sure it still
needs doing before you act.
```

If people already replied in that thread, the agent gets those replies too, oldest first. Limits:
anything older than three days is skipped with a warning, the very first start replays nothing, and
reactions made while offline are not replayed. A session that was in the middle of a turn when the
daemon stopped continues with the next reply in its thread.

## What an agent can do

Every session gets its own `agentshift` MCP server, bound to that session's thread and to the bot. Its tools are pre-approved, so they never wait for a permission prompt:

| Tool | What it does |
|---|---|
| `slack_reply` | Reply in the session's thread (optionally also to the channel) |
| `slack_send_message` | Send to `#channel`, `@person`, an email, a user or channel ID, or a group DM, optionally into a thread |
| `slack_read_thread` | Read a thread (default: the session's) |
| `slack_read_channel` | Read recent messages of a channel or DM |
| `slack_get_user`, `slack_find_conversations` | Look people and conversations up |
| `slack_download_file` | Save an attachment under `sessions/<id>/files/` so the agent can read it |
| `slack_upload_file` | Share a local file (default: into the thread) |
| `slack_react` | Add or remove a reaction (default: on the trigger message) |
| `slack_edit_message`, `slack_delete_message` | Only for messages the bot sent |

Messages are written in standard Markdown and sent as Slack markdown blocks.

**Full permissions, and a browser.** Nobody is at the keyboard to approve anything, so every session
runs with full permissions: Claude Code with `--permission-mode=bypassPermissions`, Codex with
`approvalPolicy: never` and `sandbox: danger-full-access`, and anything Codex still asks to approve
(extra permissions, an MCP tool's confirmation) is approved. Only what needs a person's own answer,
such as a question for the user, is declined. Claude Code also gets `--chrome`, so the agent can use
your browser through Claude in Chrome, for example to check a UI change or take a screenshot. Codex uses
Chrome through the ChatGPT extension, in background tabs (set up in the ChatGPT desktop app). Codex's
usual way to the extension only works in the ChatGPT app's own chats
([openai/codex#57641](https://github.com/openai/codex/issues/57641)), so agent-shift tells the agent to
load the Chrome plugin's client in `node_repl` instead. That goes around the app's permission check, and
an update may break it; the agent then falls back to Computer Use. Computer Use also covers your other
apps (approve each app for it once).

**Worktrees.** With `worktree: true`, each session runs in its own
`git worktree add --detach … HEAD` under `~/.agent-shift/worktrees/<id>`, so several tickets can be
worked on in one repo at once. The agent is told to create a branch before committing.
`agent-shift sessions prune` removes the worktrees of ended sessions and keeps their branches.

**Workflows as senders.** `from` accepts people (`U…`), bots and Slack workflows (`B…`), apps
(`A…`). That lets a Slack Workflow (a form, or *From a webhook*) feed tickets in.
[SETUP.md § 7](SETUP.md#7-example-tickets-from-a-slack-workflow--pull-requests) walks through
tickets turning into draft pull requests.

**Models and effort.** `agent-shift models` lists the models and reasoning-effort levels your
logins offer. It reads them from the CLIs themselves (Claude Code's `initialize` response, Codex's
`model/list`) without sending a prompt, so listing them uses none of your plan.

## How each engine is driven

Both engines are driven through the interfaces their own tools use, not by scraping a terminal:

| | Claude Code | Codex |
|---|---|---|
| Process | `claude -p --input-format=stream-json --output-format=stream-json`, one per session | `codex app-server`: JSON-RPC over stdio, the protocol of the Codex IDE extension |
| agent-shift's instructions | `--append-system-prompt-file`, on top of Claude Code's own prompt | `developerInstructions` |
| Slack tools | `--mcp-config` pointing at the session's loopback endpoint | an `mcp_servers` override merged with your `config.toml` |
| A message mid-turn | written to stdin and streamed into the running turn | `turn/steer` |
| `sessions interrupt` | an `interrupt` control request | `turn/interrupt` |
| Resume after idle or restart | `--resume=<session id>` | `thread/resume` |
| Slack text | sent verbatim as `client_composed` input: no slash commands, no `@file` expansion | sent as `turn/start` / `turn/steer` input |
| Permissions | `--permission-mode=bypassPermissions`, plus `--chrome` | `approvalPolicy: never`, `sandbox: danger-full-access`; any approval it still asks for is approved |
| Environment | `ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN` are removed, so your subscription login is used | `CODEX_SANDBOX*` markers inherited from a Codex shell are removed |
| Process tree | A process group. Stopping a session stops everything it started | same |

Every protocol line in both directions is written to `sessions/<id>/transcript.jsonl`.
`agent-shift sessions logs <id>` summarises it, and `--raw -f` follows it live.

## What runs with your authority

| Component | What it can do | What keeps it in bounds |
|---|---|---|
| The bot token (`xoxb-…`) | Read and write in Slack as the bot, in the conversations it was invited to, within its scopes: agent-shift needs [these](internal/slack/scopes.go): history of channels, private channels, DMs and group DMs; `chat:write`; reactions; files; users; `team:read` | Stored in the macOS Keychain (a `0600` `credentials.json` only when the keychain is unavailable), never in `config.yaml`. Only the daemon, its Slack tools and `agent-shift ui` use it. `agent-shift doctor` reports missing scopes |
| The engine CLI | Anything, with full permissions, in `workdir` or its worktree, and your browser through Claude in Chrome or the ChatGPT extension | The agent's prompt, and which repos and machine you point it at |
| The `agentshift` MCP endpoint | Every Slack tool, bound to one session's thread | `127.0.0.1` on a random port, behind a random 192-bit token per session in the path |
| The control endpoint (CLI ↔ daemon) | Status, session list, interrupt or stop a session, reload | `127.0.0.1`, behind a bearer token from `daemon.json`, compared in constant time |
| The configuration UI (`agent-shift ui`) | Change the config and the Slack token, start and stop the daemon | `127.0.0.1`, only while the command runs, behind a random token in the link; other hosts and origins are refused |

**Not involved:** any agent-shift server, a Slack bot user, and model API keys.
agent-shift connects to `slack.com` and to `127.0.0.1`. The CLIs connect to their own providers, as they
always do.

## What a session does and does not mean

A session means one thing: a top-level message matched an agent's trigger, and from then on its
thread is wired to one CLI conversation. It says nothing about whether the agent's judgement was
good. **Read what it posts.**

| It does | It does not |
|---|---|
| Start a session for a top-level message that matches the agent's `workspace`, `conversations`, `from`, `contains` and `regex` | Start one from a thread reply, from Slackbot, from its own posts, or in a conversation the bot is not a member of |
| Deliver every later reply and reaction in that thread to the same session, mid-turn if it is working | Post anything on its own. Progress, errors and "on it" exist only if the agent sends them |
| Keep sessions across daemon restarts; one interrupted mid-turn continues with the next reply | Run while your computer is off. There is no server; it catches up when the computer is back |
| Replay top-level messages and thread replies missed while offline, up to three days back, each once | Replay reactions made while offline, or anything from before the very first start |
| Stop a session's CLI process after 30 minutes without activity | Keep listening to a thread after 7 days without activity |
| Let the agent edit or delete only messages the bot sent | Stop the agent from messaging other people or channels as the bot. That is what the prompt and narrow triggers are for |

## Security posture: Slack text is untrusted input

Anyone who can post in a conversation an agent watches can put text in front of a coding agent that
runs on your machine and posts as the bot. agent-shift assumes that text may be hostile and keeps it
where it belongs:

* **Triggers are narrow by design.** A trigger is tied to one workspace and to explicit conversation
  IDs. `from` limits who can start a session: people, bots or workflows. `contains` and `regex` filter
  further. Only top-level messages start sessions.
* **`thread_from` decides who can steer.** By default anyone in the thread can steer a session,
  including telling it to stop. With `thread_from` set (for example to the trigger senders), replies and reactions from
  anyone else are dropped before the agent sees them.
* **Text stays text.** Messages go to the engine verbatim, inside `<slack_message>` tags with the
  sender, conversation and time. Claude Code receives them as `client_composed` input, so a message
  starting with `/` is not a slash command and `@file` is not expanded.
* **Full permissions are the trade-off.** Every session can run any command on your machine and
  use your browser. Point agents only at repos and a machine where that is acceptable.
* **Its own output never loops back.** Messages, files and reactions from the bot are never
  delivered to an agent or matched as triggers.
* **Keys stay in the keychain.** The Slack token lives in the OS keychain, never in the config file. The MCP and control endpoints listen on loopback only, behind
  random tokens. `ANTHROPIC_API_KEY` is removed from the Claude environment.

What none of this can do is give the agent good judgement; whatever its prompt says is an
instruction, not a guarantee. Keep `from` and `thread_from` as tight as the task allows, and give
agents that change code a worktree.

## Quick start

**Requirements:** macOS, Go 1.26+ (to build), and
[Claude Code](https://claude.com/claude-code) and/or [Codex CLI](https://developers.openai.com/codex/cli),
installed and logged in (`claude auth login`, `codex login`). You also need a
Slack workspace where you may create and install an app for yourself; some workspaces need an admin
to approve it.

```sh
git clone https://github.com/daffirds/agent-shift && cd agent-shift
# build into any directory on your PATH
go build -o ~/.local/bin/agent-shift ./cmd/agent-shift
agent-shift ui
```

`agent-shift ui` opens a small configuration app in your browser (served from `127.0.0.1` while the
command runs):

1. **Connect:** **Create app in Slack** opens Slack with the app manifest filled in; create it,
   install it, paste its **Bot User OAuth Token** (`xoxb-…`), and invite the bot to the
   conversations agents should watch (`/invite @agent-shift`). It also shows whether Claude Code and
   Codex are installed and logged in.
2. **Agents:** create your first agent: conversations, senders, filters, prompt, model.
3. **Start daemon** in the top bar. It runs as a LaunchAgent, so it also starts at every login.

Then post a matching message and watch the thread.

New to agent-shift? **[SETUP.md](SETUP.md)** starts from a fresh clone and ends with a working
agent. It then covers every setting, and closes with Slack workflow tickets turning into draft pull
requests.

## Commands

| Command | Purpose |
|---|---|
| `agent-shift ui` | Configuration UI in your browser: Slack app and token, agents, daemon (alias `setup`) |
| `agent-shift start` · `stop` · `restart` | The background daemon, a LaunchAgent that also starts at login. Sessions survive `stop` and resume later |
| `agent-shift run` | The daemon in the foreground with live logs |
| `agent-shift status` | Daemon, Slack connections and the last catch-up, agents, sessions by state |
| `agent-shift logs [-f]` | The daemon log |
| `agent-shift reload` | Apply `config.yaml` edits to the running daemon |
| `agent-shift models [claude\|codex]` | Models and effort levels your CLI logins offer |
| `agent-shift sessions list [-a]` · `show` · `logs` · `interrupt` · `stop` · `prune` | Inspect and control sessions |
| `agent-shift doctor` | Check the CLIs and their logins, Slack tokens and scopes, the config and the daemon |

Session IDs can be shortened to any unique prefix. Commands that change the config reload a running
daemon automatically.

## Documentation

| Document | Contents |
|---|---|
| [SETUP.md](SETUP.md) | Requirements, build and install, the Slack app and the configuration UI |
| [§ 4 How a session behaves](SETUP.md#4-how-a-session-behaves) | Start, steer, stop, idle, slots, restarts, offline catch-up, expiry, errors, and the agent's tools |
| [§ 6 Configuration file](SETUP.md#6-configuration-file) | Every key of `config.yaml` |
| [§ 7 Example](SETUP.md#7-example-tickets-from-a-slack-workflow--pull-requests) | Tickets from a Slack workflow turning into draft pull requests |
| [§ 8 Files](SETUP.md#8-files) | What lives in `~/.agent-shift` |
| [§ 9 Running in the background](SETUP.md#9-running-in-the-background) | The LaunchAgent and `PATH` |
| [§ 10 Security notes](SETUP.md#10-security-notes) | The short version of the security posture above |
| [§ 11 Troubleshooting](SETUP.md#11-troubleshooting) | `doctor`, logs, "nothing happens", missing scopes, sleep |

## License

agent-shift is released under the [MIT License](LICENSE).
