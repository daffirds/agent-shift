package cli

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/daffirds/agent-shift/internal/app"
	"github.com/daffirds/agent-shift/internal/config"
	"github.com/daffirds/agent-shift/internal/daemon"
	"github.com/daffirds/agent-shift/internal/engine"
	"github.com/daffirds/agent-shift/internal/link"
	"github.com/daffirds/agent-shift/internal/ui"
)

func doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check CLIs, logins, Slack tokens and the daemon",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			ui.Banner(app.Name+" doctor", app.Version+" · "+runtime.GOOS+"/"+runtime.GOARCH)
			problems := 0

			ui.Heading("Coding agent CLIs")
			if checkCLIs(cfg) == 0 {
				problems++
			}
			for _, k := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
				if os.Getenv(k) != "" {
					ui.Info("%s", ui.Dim(k+" is set; agent-shift hides it from Claude so your subscription is used."))
				}
			}

			ui.Heading("Slack")
			if len(cfg.Workspaces) == 0 {
				ui.Fail("no workspace connected — connect one in %s", ui.Code("agent-shift ui"))
				problems++
			}
			for _, w := range cfg.Workspaces {
				missing, err := checkWorkspace(cmd.Context(), &w)
				if err != nil {
					ui.Fail("%s: %v", w.Name, err)
					problems++
					continue
				}
				ui.OK("%s: token works, as the bot %s", w.Name, w.BotName)
				if len(missing) > 0 {
					ui.Warn("%s: the token is missing Slack scopes %s (add them to the app and reinstall it)", w.Name, strings.Join(missing, ", "))
					problems++
				}
			}

			ui.Heading("Agents")
			if err := cfg.Validate(); err != nil {
				ui.Fail("config: %v", err)
				problems++
			}
			for _, w := range cfg.Warnings() {
				ui.Warn("%s", w)
				problems++
			}
			if len(cfg.Agents) == 0 {
				ui.Warn("no agents — create one in %s", ui.Code("agent-shift ui"))
			}
			for _, a := range cfg.Agents {
				if _, err := engine.Find(a.Engine, binaryOf(cfg, a.Engine).Path); err != nil {
					ui.Fail("%s: %s CLI not found", a.Name, a.Engine)
					problems++
				} else if !a.Disabled {
					ui.OK("%s (%s) → %s", a.Name, a.Engine, a.Workdir)
				}
			}

			ui.Heading("Daemon")
			if c, err := daemon.Connect(); err == nil {
				ui.OK("running (pid %d)", c.Runtime().PID)
			} else {
				ui.Warn("not running — %s", ui.Code("agent-shift start"))
			}
			if daemon.Installed() {
				ui.Info("%s", ui.Dim("started by launchd, also at login ("+daemon.PlistPath()+")"))
			}

			lineBreak()
			if problems > 0 {
				return fmt.Errorf("%d problem(s) found", problems)
			}
			ui.OK("All good")
			return nil
		},
	}
}

func lineBreak() { ui.Line("") }

// checkCLIs prints each engine's install and login status and returns how many are usable.
func checkCLIs(cfg *config.Config) int {
	usable := 0
	for _, e := range []struct{ id, label, install, login string }{
		{config.EngineClaude, "Claude Code", "https://claude.com/claude-code", "claude auth login"},
		{config.EngineCodex, "Codex", "https://developers.openai.com/codex/cli", "codex login"},
	} {
		bin, err := engine.Find(e.id, binaryOf(cfg, e.id).Path)
		if err != nil {
			ui.Info("%s", ui.Dim(fmt.Sprintf("%s not installed (%s)", e.label, e.install)))
			continue
		}
		version := engine.Version(bin)
		ok, detail := engine.AuthStatus(e.id, bin)
		if !ok {
			ui.Warn("%s %s found but not logged in — run %s", e.label, version, ui.Code(e.login))
			continue
		}
		ui.OK("%s %s %s", e.label, version, ui.Dim("("+detail+")"))
		usable++
	}
	return usable
}

// checkWorkspace verifies that the workspace's stored token still acts as the same bot, and
// returns the scopes it lacks.
func checkWorkspace(ctx context.Context, w *config.Workspace) ([]string, error) {
	token, err := link.Token(w.TeamID)
	if err != nil {
		return nil, err
	}
	id, err := link.Identify(ctx, token)
	if err != nil {
		return nil, err
	}
	if id.Workspace.TeamID != w.TeamID || id.Workspace.BotUserID != w.BotUserID {
		return nil, fmt.Errorf("the stored token now acts as the bot %s in %s; reconnect in `agent-shift ui`", id.Workspace.BotName, id.Workspace.Name)
	}
	return id.MissingScopes, nil
}
