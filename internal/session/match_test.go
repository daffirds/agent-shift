package session

import (
	"testing"

	"github.com/daffirds/agent-shift/internal/config"
	"github.com/daffirds/agent-shift/internal/slack"
)

func TestIsOwn(t *testing.T) {
	ws := &Workspace{BotUserID: "U9", BotID: "B9"}
	for _, c := range []struct {
		m   slack.Message
		own bool
	}{
		{slack.Message{User: "U9", BotID: "B9"}, true}, // posted by the bot
		{slack.Message{User: "U9"}, true},              // a file it shared
		{slack.Message{BotID: "B9"}, true},
		{slack.Message{User: "U1"}, false},  // a person
		{slack.Message{BotID: "B1"}, false}, // a workflow
		{slack.Message{}, false},
	} {
		if got := ws.IsOwn(&c.m); got != c.own {
			t.Errorf("IsOwn(%+v) = %v, want %v", c.m, got, c.own)
		}
	}
}

func TestSenderIn(t *testing.T) {
	refs := []config.Ref{{ID: "U1"}, {ID: "B2"}}
	if !senderIn(refs, &slack.Message{User: "U1"}) || !senderIn(refs, &slack.Message{BotID: "B2"}) {
		t.Fatal("listed senders should match")
	}
	if senderIn(refs, &slack.Message{User: "U3"}) || senderIn(refs, &slack.Message{User: "me"}) {
		t.Fatal("other senders should not match")
	}
}
