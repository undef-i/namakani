package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSaveDraftReplacementIsOneEvent(t *testing.T) {
	f := newDrainFixture(t)
	f.armSend(t)
	f.addMessage(t, 10, 4, "Drafts", 100, 17)
	ch, unsub := f.srv.hub.subscribe()
	defer unsub()
	req := f.authedReq(http.MethodPost, "/api/drafts",
		`{"account_id":1,"draft_id":10,"to":"b@x.test","subject":"draft check","text":"body","html":"","attachments":[]}`)
	rec := httptest.NewRecorder()
	f.srv.handleSaveDraft(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save draft status = %d, body %s", rec.Code, rec.Body.String())
	}
	var messages []map[string]any
	for {
		select {
		case data := <-ch:
			var ev map[string]any
			if err := json.Unmarshal(data, &ev); err != nil {
				t.Fatalf("unmarshal event: %v", err)
			}
			switch ev["type"] {
			case "messages":
				messages = append(messages, ev)
			case "removed":
				t.Fatalf("replacement sent a separate removed event %s; the list would paint the new and old drafts in different frames", data)
			}
		default:
			goto drained
		}
	}
drained:
	if len(messages) != 1 {
		t.Fatalf("messages events = %d, want exactly 1", len(messages))
	}
	removed, ok := messages[0]["removed"].(map[string]any)
	if !ok {
		t.Fatalf("messages event %v carries no removed part; the old draft would linger until a second event", messages[0])
	}
	ids, _ := removed["ids"].([]any)
	if len(ids) != 1 || ids[0] != float64(10) {
		t.Fatalf("removed ids = %v, want [10]", removed["ids"])
	}
	if removed["folder_id"] != float64(4) {
		t.Fatalf("removed folder_id = %v, want 4", removed["folder_id"])
	}
}
