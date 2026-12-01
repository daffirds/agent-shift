package slack

import (
	"net/url"
	"strings"
)

// BotScopes are the bot-token scopes agent-shift needs to read and post as the app's bot.
var BotScopes = []string{
	"channels:history", "channels:read",
	"groups:history", "groups:read",
	"im:history", "im:read", "im:write",
	"mpim:history", "mpim:read", "mpim:write",
	"chat:write",
	"reactions:read", "reactions:write",
	"files:read", "files:write",
	"users:read", "users:read.email",
	"team:read",
}

// MissingScopes returns the BotScopes not in granted. It returns nil when granted is empty
// (the scopes could not be determined).
func MissingScopes(granted []string) []string {
	if len(granted) == 0 {
		return nil
	}
	have := map[string]bool{}
	for _, s := range granted {
		have[s] = true
	}
	var out []string
	for _, s := range BotScopes {
		if !have[s] {
			out = append(out, s)
		}
	}
	return out
}

// Manifest returns the Slack app manifest (YAML) for agent-shift's app: a bot user with
// bot-token scopes. It subscribes to no events and has no Socket Mode, because agent-shift
// polls; Slack therefore has nothing to deliver, and nothing to switch off, while the computer
// is offline.
func Manifest(appName string) string {
	var b strings.Builder
	b.WriteString("_metadata:\n  major_version: 1\n")
	b.WriteString("display_information:\n")
	b.WriteString("  name: " + yamlQuote(appName) + "\n")
	b.WriteString("  description: Runs Claude Code / Codex sessions on a computer from Slack threads.\n")
	b.WriteString("  background_color: \"#1d1c1d\"\n")
	b.WriteString("features:\n  bot_user:\n")
	b.WriteString("    display_name: " + yamlQuote(appName) + "\n")
	b.WriteString("    always_online: true\n")
	b.WriteString("oauth_config:\n  scopes:\n    bot:\n")
	for _, s := range BotScopes {
		b.WriteString("      - " + s + "\n")
	}
	b.WriteString("settings:\n")
	b.WriteString("  org_deploy_enabled: false\n")
	b.WriteString("  socket_mode_enabled: false\n")
	b.WriteString("  token_rotation_enabled: false\n")
	return b.String()
}

// CreateAppURL opens Slack's "create app from manifest" flow with the manifest pre-filled.
func CreateAppURL(manifest string) string {
	return "https://api.slack.com/apps?new_app=1&manifest_yaml=" + url.QueryEscape(manifest)
}

// AppSettingsURL links to a page of an app's settings (e.g. "oauth", "install-on-team").
func AppSettingsURL(appID, page string) string {
	if appID == "" {
		return "https://api.slack.com/apps"
	}
	return "https://api.slack.com/apps/" + appID + "/" + page
}

func yamlQuote(s string) string {
	return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(s) + "\""
}
