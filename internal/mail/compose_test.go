package mail

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-message"
)

func buildForTest(t *testing.T, html string) []byte {
	t.Helper()
	raw, err := BuildMessage(ComposeInput{
		From:    Addr{Name: "Sender", Email: "sender@example.com"},
		To:      []Addr{{Email: "rcpt@example.com"}},
		Subject: "plain check",
		Text:    "hello plain body",
		HTML:    html,
		Date:    time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("BuildMessage: %v", err)
	}
	return raw
}

func TestBuildMessagePlainTextOnly(t *testing.T) {
	raw := buildForTest(t, "")
	ent, err := message.Read(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	mt, params, err := ent.Header.ContentType()
	if err != nil {
		t.Fatalf("content type: %v", err)
	}
	if mt != "text/plain" {
		t.Fatalf("content type = %q, want text/plain", mt)
	}
	if params["charset"] != "utf-8" {
		t.Fatalf("charset = %q, want utf-8", params["charset"])
	}
	body, err := io.ReadAll(ent.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), "hello plain body") {
		t.Fatalf("body missing text: %q", body)
	}
}

func TestBuildMessageWithHTMLKeepsBothParts(t *testing.T) {
	raw := buildForTest(t, "<p>hello plain body</p>")
	s := string(raw)
	if !strings.Contains(s, "multipart/alternative") {
		t.Fatalf("html message must be multipart/alternative:\n%s", s)
	}
	if !strings.Contains(s, "text/plain") || !strings.Contains(s, "text/html") {
		t.Fatalf("html message must carry both parts:\n%s", s)
	}
}

func TestBuildMessagePlainTextWithAttachmentHasNoHTMLPart(t *testing.T) {
	raw, err := BuildMessage(ComposeInput{
		From:    Addr{Email: "sender@example.com"},
		To:      []Addr{{Email: "rcpt@example.com"}},
		Subject: "plain check",
		Text:    "hello plain body",
		Date:    time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
		Attachments: []OutgoingAttachment{
			{Filename: "a.txt", ContentType: "text/plain", Data: []byte("data")},
		},
	})
	if err != nil {
		t.Fatalf("BuildMessage: %v", err)
	}
	if strings.Contains(string(raw), "text/html") {
		t.Fatalf("plain message with attachment must not carry an html part:\n%s", raw)
	}
	if !strings.Contains(string(raw), "hello plain body") {
		t.Fatalf("body missing text:\n%s", raw)
	}
}
