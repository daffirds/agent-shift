package slack

// ReactionEvent is a reaction the poller noticed on a message of a tracked thread.
type ReactionEvent struct {
	Added    bool
	User     string
	Name     string
	Channel  string
	TS       string // the reacted-to message
	ItemUser string
	EventTS  string
}

// Relevant subtypes: a new message someone wrote (or a workflow/bot posted).
// Everything else (edits, deletes, joins, topic changes…) is ignored by the relay.
var newMessageSubtypes = map[string]bool{
	"":                 true,
	"bot_message":      true,
	"file_share":       true,
	"thread_broadcast": true,
	"me_message":       true,
}

// IsNewMessage reports whether this message event represents a freshly posted message.
func (m *Message) IsNewMessage() bool { return newMessageSubtypes[m.Subtype] && !m.Hidden }
