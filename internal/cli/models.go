package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/daffirds/agent-shift/internal/config"
	"github.com/daffirds/agent-shift/internal/engine"
	"github.com/daffirds/agent-shift/internal/engine/claude"
	"github.com/daffirds/agent-shift/internal/engine/codex"
	"github.com/daffirds/agent-shift/internal/ui"
)

func modelsCmd() *cobra.Command {
	return &cobra.Command{
		Use: "models [claude|codex]", Short: "List the models and effort levels an agent can use",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			names := []string{config.EngineClaude, config.EngineCodex}
			if len(args) == 1 {
				if !slices.Contains(names, args[0]) {
					return fmt.Errorf("unknown engine %q: use claude or codex", args[0])
				}
				names = args
			}
			var lists []*modelList
			for _, name := range names { // ask both CLIs at once
				lists = append(lists, loadModels(cmd.Context(), cfg, &config.Agent{Engine: name}))
			}
			for _, l := range lists {
				if err := l.wait(); err != nil {
					return err
				}
				printModels(l)
			}
			ui.Line("")
			ui.Info("Pick them in %s, or set %s and %s in the agent's config.",
				ui.Code("agent-shift ui"), ui.Code("model:"), ui.Code("effort:"))
			return nil
		},
	}
}

// modelList is an engine's model list, fetched in the background (asking a CLI takes a few
// seconds).
type modelList struct {
	label string
	done  chan struct{}
	list  []engine.Model
	err   error
}

func loadModels(ctx context.Context, cfg *config.Config, a *config.Agent) *modelList {
	b := binaryOf(cfg, a.Engine)
	eng := engineFor(a.Engine)
	spec := engine.Spec{Workdir: a.Workdir}
	l := &modelList{label: cliName(a.Engine), done: make(chan struct{})}
	go func() {
		defer close(l.done)
		if spec.Binary, l.err = engine.Find(eng.Name(), b.Path); l.err == nil {
			l.list, l.err = eng.Models(ctx, spec)
		}
	}()
	return l
}

// wait blocks until the list is in.
func (l *modelList) wait() error {
	select {
	case <-l.done:
		return nil
	default:
	}
	return ui.Spin("Asking "+l.label+" which models you can use", func(context.Context) error {
		<-l.done
		return nil
	})
}

func printModels(l *modelList) {
	ui.Heading(l.label)
	switch {
	case errors.Is(l.err, exec.ErrNotFound):
		ui.Info("%s", ui.Dim("not installed"))
		return
	case l.err != nil:
		ui.Warn("couldn't list its models: %v", l.err)
		return
	}
	key := func(id string) string {
		if id == "" {
			return `""`
		}
		return id
	}
	w := 0
	for _, m := range l.list {
		w = max(w, len(key(m.ID)))
	}
	for _, m := range l.list {
		ui.Line("  %s%s  %s  %s", ui.Code(key(m.ID)), strings.Repeat(" ", w-len(key(m.ID))), m.Name, ui.Dim(m.Description))
		ui.Line("  %s  %s", strings.Repeat(" ", w), ui.Dim("effort: "+effortList(m)))
	}
}

func effortList(m engine.Model) string {
	if len(m.Efforts) == 0 {
		return "not adjustable"
	}
	var levels []string
	for _, e := range m.Efforts {
		levels = append(levels, e.Level)
	}
	s := strings.Join(levels, " · ")
	if m.DefaultEffort != "" {
		s += " (default " + m.DefaultEffort + ")"
	}
	return s
}

func engineFor(name string) engine.Engine {
	if name == config.EngineCodex {
		return codex.Engine{}
	}
	return claude.Engine{}
}

func cliName(eng string) string {
	if eng == config.EngineCodex {
		return "Codex"
	}
	return "Claude Code"
}

func binaryOf(cfg *config.Config, eng string) config.Binary {
	if eng == config.EngineCodex {
		return cfg.Engines.Codex
	}
	return cfg.Engines.Claude
}
