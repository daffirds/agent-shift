# agent-shift — setup & usage

`agent-shift` is a small daemon that connects **a bot of your own Slack app** to **Claude Code** or
**Codex** running on your machine.

- You define **agents**: a trigger (workspace + channel/DM/group DM + sender + text filter), a system
  prompt, an engine (Claude Code or Codex) and a working directory.
- When a **top-level** message matches an agent, agent-shift starts a new CLI session in that directory
  and hands it the message.
- Every later **reply and reaction in that message's thread** is steered into the same session —
  even while it is working.
- The agent talks back through Slack tools (reply, send to anyone, read threads/channels, look people
  up, download/upload files, react, edit). Messages are posted by the bot.

The CLIs run with their own logins, so your Claude / ChatGPT subscriptions are used. Slack is read by
**polling** with the bot token of a small private Slack app that has no event subscription and no
Socket Mode. Slack never pushes anything to agent-shift, so there is nothing for it to fail to
deliver, or to switch off, while your computer is off.

---

## 1. Requirements

| | |
|---|---|
| OS | macOS |
| Go | 1.26+ (only to build) |
| Engines | [Claude Code](https://claude.com/claude-code) and/or [Codex CLI](https://developers.openai.com/codex/cli), installed and logged in (`claude auth login`, `codex login`) |
| Slack | A workspace where you may create and install an app for yourself. Some workspaces require an admin to approve it. |
| Node.js | 20+ (only if you change the UI in `web/`) |

## 2. Build & install

```sh
git clone https://github.com/daffirds/agent-shift && cd agent-shift
go build -o ~/.local/bin/agent-shift ./cmd/agent-shift        # or any folder on your PATH
```

The configuration UI is a Vite app in `web/`. Its build is committed in `internal/webui/dist` and
embedded in the binary, so `go build` is all you need. After changing the UI, rebuild it with
`cd web && npm install && npm run build`. `npm run dev` serves it with hot reload and proxies the API to
a running `agent-shift ui`.

## 3. Set up

```sh
agent-shift ui
```

This opens the configuration UI in your browser, served from `127.0.0.1` for as long as the command
runs (`--no-browser` prints the link instead). The link carries a one-time key; other sites in your
browser can't use the UI. `agent-shift setup` is an alias.

**1 · Slack app.** On the **Connect** page, click **Create app in Slack**. Slack opens with the app
manifest filled in (a bot user with the bot scopes listed in `internal/slack/scopes.go`). Pick your
workspace, click **Create**, then **Install to Workspace** and allow it.

**2 · Token.** In the app's **OAuth & Permissions** page, copy the **Bot User OAuth Token** (`xoxb-…`)
and paste it on the **Connect** page. agent-shift asks Slack which bot the token belongs to, adds the
workspace, and stores the token in the macOS Keychain, never in the config file. Missing scopes are
listed; add them to the app and reinstall it.

**3 · Invite the bot** to every conversation an agent should watch: `/invite @agent-shift` in Slack.
In a channel where you may not invite people, add it from the channel's details → **Agents & apps**
→ **Add apps** instead. The bot only sees conversations it is a member of.

**4 · Create an agent** on the **Agents** page:

| Field | Notes |
|---|---|
| Name | e.g. `ticket-triage` |
| Engine | Claude Code or Codex |
| Working directory | where the session runs, usually a repo |
| Conversations | channels, private channels, DMs and group DMs the bot is a member of (searchable) |
| Who can trigger | anyone · specific people / bots / **workflows** (picked from recent senders, or typed IDs) |
| Only messages containing… | optional keywords (case-insensitive, any matches) and/or a regex |
| System prompt | what the agent should do |
| Who can steer from the thread | anyone · only the trigger senders |
| Git worktree per session | each session gets its own checkout, so several can work on one repo at once |
| Model · reasoning effort | picked from the models your Claude Code / Codex login offers, then one of that model's effort levels (higher = thinks longer, slower, uses more of your plan). **Default** follows the CLI's own setting |

**5 · Run.** **Start daemon** in the top bar starts it in the background as a LaunchAgent, so it also
starts at every login. Every save is applied to a running daemon right away.

Post a matching message and watch the thread.

## 4. How a session behaves

- **Start** — only *top-level* messages trigger (never thread replies). The first enabled agent whose
  trigger matches wins. The agent receives the message (text, blocks, attachments, file list) plus
  who/where/link.
- **Steer** — new replies and reactions in the thread go to the same session. If it is busy they are
  injected into the running turn (Claude: streamed input · Codex: `turn/steer`).
- **Stop** — there is no stop button in Slack. Ask the agent in the thread ("stop", "hold off"); it
  reaches the running turn like any other reply, and the agent is told to stop when asked. A 🛑 reaction
  is just a reaction the agent reads. From your terminal, `agent-shift sessions interrupt <id>` cuts
  the current turn off.
- **Heard** — the bot reacts 👀 on every message it hands to the agent (the trigger and each reply),
  as soon as it picks it up. Anything else, progress or ✅ when done, comes from the agent, which is
  told that nobody sees its progress unless it shows it. `agent-shift sessions list` shows what is
  running.
- **Permissions** — every session runs with full permissions (Claude `bypassPermissions`, Codex
  `danger-full-access`), and Claude sessions can use your browser through Claude in Chrome.
- **Idle** — after 30 minutes without activity the CLI process stops; the next thread message resumes
  the same conversation (`claude --resume` / Codex `thread/resume`).
- **Restarts** — sessions survive daemon restarts; one that was mid-turn continues with the next
  reply in its thread.
- **Polling** — one worker per workspace reads Slack within its rate limits:
  - threads with a session at work or recent activity ("hot") every ~4 s;
  - the agents' trigger conversations every ~5 s, slower when there are many (about 30 reads a minute
    in total);
  - every other tracked thread in turn, stalest first, with the budget left (at most one read every
    3 s); a new reply turns its thread hot again.

  So a reply in a live thread lands within seconds, and a reply to a quiet thread when its turn
  comes, usually within a minute or two. On the computer this is a few small HTTPS requests per second at most.
- **Offline catch-up** — polling resumes where it stopped. After the daemon was off (computer shut
  down or asleep, network down) the first reads go back to the last watermark, up to 3 days:
  matching top-level messages start sessions, oldest first (the agent is told it is
  picking them up late and gets the thread's replies so far), and new replies in tracked threads are
  steered into their sessions. Nothing is handled twice. Reactions made while offline are not replayed.
  An agent created or turned on while the daemon runs only sees messages posted from then on.
- **Expiry** — after 7 days without activity the thread stops steering.
- **Errors** — if the CLI can't start or a turn fails (e.g. usage limit), nothing is posted to Slack.
  `agent-shift sessions list` shows a session that couldn't start as failed, `agent-shift sessions show <id>`
  gives the last error, and the log has the details. The next reply in the thread retries.

Apart from that 👀, agent-shift never writes to Slack on its own: every message, edit, upload and other
reaction comes from one of the agent's tool calls. The bot's own messages, files and reactions are never fed back to an agent or
used as triggers.

### Tools available to the agent

All tools come from the `agentshift` MCP server that agent-shift hosts locally for each session (they are
pre-approved, so they never wait for a permission prompt):

| Tool | What it does |
|---|---|
| `slack_reply` | reply in the session's thread (optionally also to the channel) |
| `slack_send_message` | send to `#channel`, `@person`, email, user/channel ID, or a group DM — optionally into a thread |
| `slack_read_thread` | read a thread (default: the session's) |
| `slack_read_channel` | read recent messages of a channel / DM |
| `slack_get_user`, `slack_find_conversations` | look people and conversations up |
| `slack_download_file` | save an attachment locally so the agent can read it |
| `slack_upload_file` | share a local file (default: into the thread) |
| `slack_react` | add/remove a reaction (default: on the trigger message) |
| `slack_edit_message`, `slack_delete_message` | only for messages the bot sent |

Messages are written in standard Markdown and rendered with Slack's markdown block.

## 5. Everyday commands

```text
agent-shift ui                       configuration UI in your browser (alias: setup)
agent-shift start | stop | restart   background daemon (a LaunchAgent: start also means at login)
agent-shift run                      run in the foreground with live logs (Ctrl+C to stop)
agent-shift status                   daemon, Slack connections, agents, sessions
agent-shift logs -f                  follow the daemon log
agent-shift reload                   apply config.yaml edits to the running daemon
agent-shift models [claude|codex]    models and effort levels your CLIs offer
agent-shift sessions list [-a] | show <id> | logs <id> | interrupt <id> | stop <id> | prune
agent-shift doctor                   check everything
```

- Session IDs can be shortened to any unique prefix.
- Agents and workspaces are created and edited in `agent-shift ui`, or in `config.yaml` followed by
  `agent-shift reload`.
- `agent-shift sessions logs <id>` shows what a session received and did (prompts, replies, tool calls);
  add `--raw -f` to follow the raw CLI protocol.

## 6. Configuration file

Everything lives in `~/.agent-shift/config.yaml` (set `AGENT_SHIFT_HOME` to use another directory). You can
edit it by hand; run `agent-shift reload` afterwards.

```yaml
version: 1
engines:                 # optional
  claude:
    path: ""             # default: PATH and the usual install locations
  codex:
    path: ""
workspaces:              # written by `agent-shift ui`
  - team_id: T0123ABCD
    name: Acme
    bot_user_id: U0999BOT1  # the bot agents read and post as (its token: OS keychain)
    bot_id: B0999BOT1
    bot_name: agent-shift
    app_id: A0123ABCD    # the Slack app the token belongs to
agents:
  - name: ticket-triage
    engine: claude       # claude | codex
    model: ""            # optional, e.g. opus / sonnet (claude) or gpt-6.1-sol (codex); empty = CLI default
    effort: ""           # optional reasoning effort, e.g. low | medium | high | xhigh | max; empty = model default
                         # `agent-shift models` lists what your CLIs accept
    workdir: /Users/ana/code/payments
    worktree: true       # one git worktree per session
    system_prompt: |
      You triage support tickets for the payments service...
    trigger:
      workspace: T0123ABCD
      conversations:     # channel / private channel / DM / group DM IDs (plain IDs work too)
        - id: C0456EFGH
          name: tickets
      from:              # optional: user (U…), bot/workflow (B…) or app (A…) IDs
        - id: B0789IJKL
          name: Ticket intake workflow
      contains: ["New ticket"]   # optional, any of these (case-insensitive)
      regex: ""                  # optional, must also match
    thread_from: []      # optional: who may steer from the thread (empty = anyone)
```

## 7. Example: tickets from a Slack workflow → pull requests

1. Have a Slack **Workflow** post tickets into a channel, e.g. a form, or *"From a webhook"* so other
   systems can file tickets with
   `curl -X POST -H 'Content-Type: application/json' -d '{"ticket":"…"}' <workflow webhook URL>`,
   with a *"Send a message to #tickets"* step.
2. Invite the bot to `#tickets` (`/invite @agent-shift`) and submit one ticket so the workflow shows
   up as a sender.
3. In `agent-shift ui` → **Agents** → **New agent**:
   - conversation `#tickets`; **Who can trigger** → *Specific senders* → pick the workflow (listed as
     `workflow`, e.g. `B0789IJKL`),
   - workdir = your repo, **worktree** on,
   - a system prompt such as:

     > Each message is a ticket from our intake workflow. Acknowledge it in the thread, reproduce the
     > problem, fix it on a new branch, run the tests, push, and open a draft PR with
     > `gh pr create --draft`. Reply in the thread with a short summary and the PR link. If the ticket
     > is unclear, ask in the thread and wait for an answer.

Replies in the ticket's thread ("also handle X", "use the staging config") steer the running session,
and "stop" in the thread stops it. `agent-shift sessions prune` later removes worktrees of ended sessions (branches are kept).

## 8. Files

```text
~/.agent-shift/
  config.yaml                     your configuration
  daemon.json, daemon.lock        running daemon info (local control address/token, pid)
  state.json                      until when Slack events were received (for offline catch-up)
  logs/daemon.log                 daemon log (rotated)
  sessions/<id>/session.json      session state (thread ↔ CLI conversation)
  sessions/<id>/transcript.jsonl  raw CLI protocol log (agent-shift sessions logs <id>)
  sessions/<id>/files/            attachments downloaded by the agent
  worktrees/<id>/                 git worktrees (when enabled)
```

## 9. Running in the background

`agent-shift start` installs a LaunchAgent (`~/Library/LaunchAgents/com.github.daffirds.agent-shift.plist`)
and loads it: launchd runs the daemon in your login session (needed for the Keychain), restarts it if
it crashes, and starts it again at every login. `agent-shift stop` unloads and removes it. The
LaunchAgent records the `PATH` of the shell that ran `start`, so `claude` / `codex` are found; run
`agent-shift restart` from a shell after moving them, or set `engines.<name>.path`. Each session's CLI
runs in its own process group, so stopping a session (or the daemon) also stops everything it spawned.

## 10. Security notes

- The agent posts **as the bot**, and runs on your machine. Keep `from` and `thread_from` as tight as
  the task allows; anyone who can post in the thread can steer the session unless `thread_from` is set.
- Slack text is handed to Claude verbatim (no slash commands, no `@file` expansion).
- Every session runs Claude with `bypassPermissions` (and Claude in Chrome) and Codex with
  `danger-full-access`: point agents only at repos and a machine where that is acceptable.
- The local MCP/control endpoints and the configuration UI listen on `127.0.0.1` only and require
  per-session / per-daemon / per-run random tokens. The UI also refuses other hosts and origins.
- The bot token lives in the OS keychain. Anyone with it can act as the bot in Slack within its
  scopes; revoke it by uninstalling the app (or regenerating its tokens) in Slack.

## 11. Troubleshooting

- `agent-shift doctor` checks the CLIs and their logins, each Slack token and its
  scopes, the config and the daemon.
- `agent-shift logs -f` shows what the daemon does; `agent-shift sessions logs <id>` what a session did.
- **Nothing happens on a message** — is it top-level (not in a thread)? Does it match the agent's
  trigger on the **Agents** page? Is the bot a member of the channel (`/invite @agent-shift`)? Is the
  daemon running?
- **"missing scopes"** — the token lacks scopes agent-shift needs (listed in
  `internal/slack/scopes.go`). Add them under the app's **OAuth & Permissions**, reinstall the app,
  and paste the new token with **Replace token**.
- **Removed reactions** are not passed on; added ones are, for threads being read.
- **Computer was off or asleep** — missed messages are replayed when the daemon is back (see
  *Offline catch-up*); `agent-shift status` shows when a workspace is still catching up. Anything older than 3 days is
  skipped, and the very first start replays nothing. The LaunchAgent brings the daemon back as soon
  as you log in.
