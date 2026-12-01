package slack

import (
	"context"
	"encoding/json"
	"testing"
)

type noNames struct{}

func (noNames) UserName(_ context.Context, id string) string         { return id }
func (noNames) ConversationName(_ context.Context, id string) string { return "#" + id }

func TestRenderKeepsSpacesOutsideStyleMarkers(t *testing.T) {
	blocks := `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[
		{"type":"text","text":"Type: "},
		{"type":"text","text":" New Report ","style":{"bold":true}},
		{"type":"text","text":"done"}]}]}]`
	var m Message
	if err := json.Unmarshal([]byte(`{"blocks":`+blocks+`}`), &m); err != nil {
		t.Fatal(err)
	}
	if got, want := Render(context.Background(), noNames{}, &m), "Type:  **New Report** done"; got != want {
		t.Fatalf("Render = %q, want %q", got, want)
	}
}
