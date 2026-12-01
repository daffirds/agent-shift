// Package link builds the Slack clients a configuration describes from the tokens in the OS
// keychain, and identifies the bot behind a token.
package link

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/daffirds/agent-shift/internal/config"
	"github.com/daffirds/agent-shift/internal/secret"
	"github.com/daffirds/agent-shift/internal/slack"
)

// ErrNoToken means a workspace's Slack token is missing from the keychain.
var ErrNoToken = errors.New("no Slack token stored for this workspace; reconnect it in `agent-shift ui`")

// Token returns a workspace's stored bot token.
func Token(teamID string) (string, error) {
	t, err := secret.Get(secret.SlackToken(teamID))
	if errors.Is(err, secret.ErrNotFound) || (err == nil && t == "") {
		return "", ErrNoToken
	}
	return t, err
}

// Slack returns a client acting as the workspace's bot.
func Slack(w *config.Workspace) (*slack.Client, error) {
	t, err := Token(w.TeamID)
	if err != nil {
		return nil, err
	}
	return slack.NewClient(t), nil
}

// Identity is the bot a Slack token acts as.
type Identity struct {
	Workspace     config.Workspace
	MissingScopes []string
}

// CheckToken rejects strings that cannot be a Slack bot token.
func CheckToken(token string) error {
	switch {
	case token == "":
		return errors.New("paste the Bot User OAuth Token (xoxb-…)")
	case strings.HasPrefix(token, "xoxp-"):
		return errors.New("that is a user token (xoxp-…); agent-shift needs the Bot User OAuth Token (xoxb-…)")
	case strings.HasPrefix(token, "xapp-"):
		return errors.New("that is an app-level token (xapp-…); agent-shift needs the Bot User OAuth Token (xoxb-…)")
	case !strings.HasPrefix(token, "xoxb-"):
		return errors.New("a Bot User OAuth Token starts with xoxb-")
	}
	return nil
}

// Identify asks Slack who a token is.
func Identify(ctx context.Context, token string) (*Identity, error) {
	if err := CheckToken(token); err != nil {
		return nil, err
	}
	c := slack.NewClient(token)
	auth, err := c.AuthTest(ctx)
	if err != nil {
		if slack.IsCode(err, "invalid_auth", "not_authed", "token_revoked", "account_inactive") {
			return nil, errors.New("Slack rejected this token (revoked, or from a reinstalled app?)")
		}
		return nil, fmt.Errorf("slack auth.test: %w", err)
	}
	if auth.UserID == "" || auth.BotID == "" || auth.TeamID == "" {
		return nil, errors.New("this token did not report a bot user")
	}
	w := config.Workspace{TeamID: auth.TeamID, Name: auth.Team, URL: auth.URL, BotUserID: auth.UserID, BotID: auth.BotID, BotName: auth.User, AppID: auth.AppID}
	if u, err := c.UserInfo(ctx, auth.UserID); err == nil {
		w.BotName = u.Display()
	}
	if w.AppID == "" {
		if b, err := c.BotInfo(ctx, auth.BotID); err == nil {
			w.AppID = b.AppID
		}
	}
	id := &Identity{Workspace: w}
	if scopes, err := c.Scopes(ctx); err == nil {
		id.MissingScopes = slack.MissingScopes(scopes)
	}
	return id, nil
}
