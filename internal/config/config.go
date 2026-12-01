// Package config defines agent-shift's YAML configuration: Slack workspaces, CLI engines
// and agents (a trigger + system prompt + engine + working directory).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/daffirds/agent-shift/internal/app"
)

const CurrentVersion = 1

// Engine names.
const (
	EngineClaude = "claude"
	EngineCodex  = "codex"
)

type Config struct {
	Version    int         `yaml:"version"`
	Engines    Engines     `yaml:"engines,omitempty"`
	Workspaces []Workspace `yaml:"workspaces"`
	Agents     []Agent     `yaml:"agents"`
}

type Engines struct {
	Claude Binary `yaml:"claude,omitempty"`
	Codex  Binary `yaml:"codex,omitempty"`
}

// Binary locates an engine CLI. Path is optional; the binary is looked up on PATH and in the
// usual install locations otherwise.
type Binary struct {
	Path string `yaml:"path,omitempty"`
}

// Workspace is a Slack workspace agent-shift polls with its app's bot token (kept in the OS
// keychain). Agents read and post as that bot.
type Workspace struct {
	TeamID string `yaml:"team_id" json:"team_id"`
	Name   string `yaml:"name" json:"name"`
	URL    string `yaml:"url,omitempty" json:"url,omitempty"`
	// BotUserID and BotID identify the bot: its messages, files and reactions are the agents' own.
	BotUserID string `yaml:"bot_user_id" json:"bot_user_id"`
	BotID     string `yaml:"bot_id" json:"bot_id"`
	BotName   string `yaml:"bot_name,omitempty" json:"bot_name,omitempty"`
	// AppID is the Slack app the token belongs to (for links to its settings).
	AppID string `yaml:"app_id,omitempty" json:"app_id,omitempty"`
}

type Agent struct {
	Name     string `yaml:"name" json:"name"`
	Disabled bool   `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	Engine   string `yaml:"engine" json:"engine"`
	// Model and Effort (reasoning effort) choose from what the engine's CLI offers
	// (`agent-shift models`). Empty uses the CLI's own default.
	Model  string `yaml:"model,omitempty" json:"model,omitempty"`
	Effort string `yaml:"effort,omitempty" json:"effort,omitempty"`
	// Workdir is where the CLI session runs.
	Workdir string `yaml:"workdir" json:"workdir"`
	// Worktree runs each session in its own git worktree of Workdir, so parallel sessions don't collide.
	Worktree     bool    `yaml:"worktree,omitempty" json:"worktree,omitempty"`
	SystemPrompt string  `yaml:"system_prompt,omitempty" json:"system_prompt,omitempty"`
	Trigger      Trigger `yaml:"trigger" json:"trigger"`
	// ThreadFrom limits who can steer the session from the thread. Empty means anyone in the thread.
	ThreadFrom []Ref `yaml:"thread_from,omitempty" json:"thread_from,omitempty"`
	// Footer is appended to every Slack message the agent sends. Default: "Assisted by Claude|Codex".
	Footer string `yaml:"footer,omitempty" json:"footer,omitempty"`
}

// Trigger decides which parent-level Slack messages start a new session.
type Trigger struct {
	Workspace string `yaml:"workspace" json:"workspace"`
	// Conversations: channels, private channels, DMs or group DMs (by ID).
	Conversations []Ref `yaml:"conversations" json:"conversations"`
	// From limits who can trigger (user, bot/workflow or app IDs). Empty means anyone.
	From []Ref `yaml:"from,omitempty" json:"from,omitempty"`
	// Contains matches if the message contains any of these strings (case-insensitive). Empty means any.
	Contains []string `yaml:"contains,omitempty" json:"contains,omitempty"`
	// Regex additionally requires the message to match this regular expression.
	Regex string `yaml:"regex,omitempty" json:"regex,omitempty"`
}

// Ref is a Slack ID with an optional human-readable name (the name is only for readability).
// In YAML it can be written as a plain string ("C0123") or as {id, name}.
type Ref struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
}

func (r *Ref) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		r.ID = strings.TrimSpace(n.Value)
		return nil
	}
	type plain Ref
	return n.Decode((*plain)(r))
}

func (r Ref) String() string {
	if r.Name != "" {
		return r.Name + " (" + r.ID + ")"
	}
	return r.ID
}

// Defaults fills unset values.
func (c *Config) Defaults() {
	if c.Version == 0 {
		c.Version = CurrentVersion
	}
}

// Validate reports configuration errors that would prevent the daemon from working.
func (c *Config) Validate() error {
	var errs []error
	seen := map[string]bool{}
	for _, w := range c.Workspaces {
		if w.TeamID == "" || w.BotUserID == "" || w.BotID == "" {
			errs = append(errs, fmt.Errorf("workspace %q: team_id, bot_user_id and bot_id are required (reconnect it with a bot token in `agent-shift ui`)", w.Name))
		}
	}
	for _, a := range c.Agents {
		name := a.Name
		switch {
		case name == "":
			errs = append(errs, errors.New("agent with empty name"))
			continue
		case seen[name]:
			errs = append(errs, fmt.Errorf("agent %q: duplicate name", name))
		}
		seen[name] = true
		if a.Engine != EngineClaude && a.Engine != EngineCodex {
			errs = append(errs, fmt.Errorf("agent %q: engine must be %q or %q", name, EngineClaude, EngineCodex))
		}
		if a.Workdir == "" {
			errs = append(errs, fmt.Errorf("agent %q: workdir is required", name))
		}
		if c.Workspace(a.Trigger.Workspace) == nil {
			errs = append(errs, fmt.Errorf("agent %q: trigger.workspace %q is not a connected workspace", name, a.Trigger.Workspace))
		}
		if len(a.Trigger.Conversations) == 0 {
			errs = append(errs, fmt.Errorf("agent %q: trigger.conversations is empty", name))
		}
		if a.Trigger.Regex != "" {
			if _, err := regexp.Compile(a.Trigger.Regex); err != nil {
				errs = append(errs, fmt.Errorf("agent %q: trigger.regex: %w", name, err))
			}
		}
	}
	return errors.Join(errs...)
}

// Warnings reports problems that don't stop the daemon but likely break an agent.
func (c *Config) Warnings() []string {
	var out []string
	for _, a := range c.Agents {
		if a.Disabled {
			continue
		}
		if st, err := os.Stat(a.Workdir); err != nil || !st.IsDir() {
			out = append(out, fmt.Sprintf("agent %q: workdir %s does not exist", a.Name, a.Workdir))
		}
	}
	return out
}

func (c *Config) Workspace(teamID string) *Workspace {
	for i := range c.Workspaces {
		if c.Workspaces[i].TeamID == teamID {
			return &c.Workspaces[i]
		}
	}
	return nil
}

func (c *Config) Agent(name string) *Agent {
	for i := range c.Agents {
		if c.Agents[i].Name == name {
			return &c.Agents[i]
		}
	}
	return nil
}

// UpsertWorkspace adds or replaces a workspace by team ID.
func (c *Config) UpsertWorkspace(w Workspace) {
	if cur := c.Workspace(w.TeamID); cur != nil {
		*cur = w
		return
	}
	c.Workspaces = append(c.Workspaces, w)
}

// UpsertAgent adds or replaces an agent. oldName allows renames.
func (c *Config) UpsertAgent(oldName string, a Agent) {
	if oldName == "" {
		oldName = a.Name
	}
	if cur := c.Agent(oldName); cur != nil {
		*cur = a
		return
	}
	c.Agents = append(c.Agents, a)
}

func (c *Config) RemoveAgent(name string) bool {
	n := len(c.Agents)
	c.Agents = slices.DeleteFunc(c.Agents, func(a Agent) bool { return a.Name == name })
	return len(c.Agents) != n
}

func (c *Config) RemoveWorkspace(teamID string) bool {
	n := len(c.Workspaces)
	c.Workspaces = slices.DeleteFunc(c.Workspaces, func(w Workspace) bool { return w.TeamID == teamID })
	return len(c.Workspaces) != n
}

// EngineLabel is the human name of the agent's engine ("Claude" / "Codex").
func (a *Agent) EngineLabel() string {
	if a.Engine == EngineCodex {
		return "Codex"
	}
	return "Claude"
}

func (a *Agent) FooterText() string {
	if a.Footer != "" {
		return a.Footer
	}
	return "Assisted by " + a.EngineLabel()
}

// Load reads the config file. A missing file yields an empty, defaulted config and fs.ErrNotExist.
func Load() (*Config, error) { return LoadFile(app.ConfigPath()) }

func LoadFile(path string) (*Config, error) {
	cfg := &Config{}
	data, err := os.ReadFile(path)
	if err != nil {
		cfg.Defaults()
		return cfg, err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	cfg.Defaults()
	return cfg, nil
}

const header = `# agent-shift configuration — edit by hand or in the web UI (` + "`agent-shift ui`" + `).
# Apply changes to a running daemon with ` + "`agent-shift reload`" + `.
# Slack tokens are stored in your OS keychain, not in this file.
`

// Save writes the config atomically with private permissions.
func (c *Config) Save() error { return c.SaveFile(app.ConfigPath()) }

func (c *Config) SaveFile(path string) error {
	var buf bytes.Buffer
	buf.WriteString(header)
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return WriteFileAtomic(path, buf.Bytes(), 0o600)
}

// WriteFileAtomic writes via a temp file + rename so readers never see partial content.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
