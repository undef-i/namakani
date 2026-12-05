package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEventVersionReportsTheCurrentBroadcastSequence(t *testing.T) {
	f := newGmailFixture(t)
	readSeq := func() int64 {
		resp := f.doReq(t, http.MethodGet, "/api/events/version", "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("event version status = %d; want 200", resp.StatusCode)
		}
		var out struct {
			Seq *int64 `json:"seq"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode event version: %v", err)
		}
		if out.Seq == nil {
			t.Fatal("event version response carries no sequence: without it the client cannot reconcile its position against the broadcast stream")
		}
		return *out.Seq
	}
	plain, err := http.Get(f.http.URL + "/api/events/version")
	if err != nil {
		t.Fatalf("unauthenticated event version request: %v", err)
	}
	plain.Body.Close()
	if plain.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated event version status = %d; want 401", plain.StatusCode)
	}
	before := readSeq()
	f.srv.hub.broadcast(map[string]any{"type": "folder", "folder": map[string]any{"id": 1}})
	after := readSeq()
	if after != before+1 {
		t.Fatalf("event version = %d after one broadcast, was %d: the version must be the broadcast sequence itself", after, before)
	}
}

func TestEventsStreamOpensWithAHelloFrameCarryingTheCurrentSequence(t *testing.T) {
	f := newGmailFixture(t)
	f.srv.hub.broadcast(map[string]any{"type": "folder", "folder": map[string]any{"id": 1}})
	f.srv.hub.broadcast(map[string]any{"type": "folder", "folder": map[string]any{"id": 2}})
	req, err := http.NewRequest(http.MethodGet, f.http.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "namakani_session", Value: f.token})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get events: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("events status = %d; want 200", resp.StatusCode)
	}
	frames := make(chan string, 64)
	go func() {
		defer close(frames)
		r := bufio.NewReader(resp.Body)
		var sb strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			sb.WriteString(line)
			if line == "\n" {
				frames <- sb.String()
				sb.Reset()
			}
		}
	}()
	nextEvent := func() map[string]any {
		deadline := time.After(5 * time.Second)
		for {
			select {
			case frame, ok := <-frames:
				if !ok {
					t.Fatal("event stream closed while waiting for a data frame")
				}
				var data string
				for _, line := range strings.Split(frame, "\n") {
					if strings.HasPrefix(line, "data: ") {
						data = strings.TrimPrefix(line, "data: ")
					}
				}
				if data == "" {
					continue
				}
				var ev map[string]any
				if err := json.Unmarshal([]byte(data), &ev); err != nil {
					t.Fatalf("event data is not JSON: %v", err)
				}
				return ev
			case <-deadline:
				t.Fatal("no data frame arrived within 5s: the stream must open with a hello frame carrying the current sequence")
			}
		}
	}
	hello := nextEvent()
	if hello["type"] != "hello" {
		t.Fatalf("first data frame type = %v; want hello: a client that joins mid-stream cannot otherwise learn the sequence it has adopted", hello["type"])
	}
	if hello["seq"] != float64(2) {
		t.Fatalf("hello seq = %v; want 2 after two broadcasts", hello["seq"])
	}
	f.srv.hub.broadcast(map[string]any{"type": "folder", "folder": map[string]any{"id": 3}})
	ev := nextEvent()
	if ev["type"] == "ping" {
		ev = nextEvent()
	}
	if ev["seq"] != float64(3) {
		t.Fatalf("first broadcast after hello carries seq = %v; want 3, exactly one past the hello sequence", ev["seq"])
	}
}
