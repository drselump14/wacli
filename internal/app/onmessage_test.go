package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/openclaw/wacli/internal/wa"
	"go.mau.fi/whatsmeow/types"
)

func TestParseSyncOnMessage(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"notify -t {chat} -m {text}", []string{"notify", "-t", "{chat}", "-m", "{text}"}},
		{`notify -t 'New: {chat}' -m "from {sender}"`, []string{"notify", "-t", "New: {chat}", "-m", "from {sender}"}},
		{`a "x \"y\" \\z" b\ c`, []string{"a", `x "y" \z`, "b c"}},
		{`a '' b`, []string{"a", "", "b"}},
	}
	for _, c := range cases {
		got, err := ParseSyncOnMessage(c.in)
		if err != nil {
			t.Fatalf("ParseSyncOnMessage(%q): %v", c.in, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("ParseSyncOnMessage(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"", "   ", "a 'b", `a "b`} {
		if _, err := ParseSyncOnMessage(bad); err == nil {
			t.Fatalf("ParseSyncOnMessage(%q) should fail", bad)
		}
	}
}

func TestSyncOnMessageFillsPlaceholdersWithoutShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh to capture argv")
	}
	a := newTestApp(t)
	out := filepath.Join(t.TempDir(), "argv")
	tmpl, err := ParseSyncOnMessage(`/bin/sh -c 'printf "%s\n" "$@" > "$0"' ` + out + ` {chat} {sender} {text} {id}`)
	if err != nil {
		t.Fatal(err)
	}
	chat := types.JID{User: "15551234567", Server: types.DefaultUserServer}
	evt := syncWebhookEvent{Kind: SyncWebhookEventMessage, Message: wa.ParsedMessage{
		Chat: chat, ID: "MSG1", SenderJID: chat.String(), PushName: "Alice",
		Text: "hi; $(touch pwned) {sender}",
	}}
	if err := a.runSyncOnMessage(context.Background(), SyncOptions{OnMessage: tmpl}, evt); err != nil {
		t.Fatalf("runSyncOnMessage: %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	// No chat name in the store, so {chat} falls back to the sender. The text
	// arrives as one literal argument: not split, not run, not re-expanded.
	want := "Alice\nAlice\nhi; $(touch pwned) {sender}\nMSG1\n"
	if string(got) != want {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}

func TestSyncOnMessageSkipsOwnMessages(t *testing.T) {
	a := newTestApp(t)
	marker := filepath.Join(t.TempDir(), "ran")
	opts := SyncOptions{OnMessage: []string{"touch", marker}}
	evt := syncWebhookEvent{Kind: SyncWebhookEventMessage, Message: wa.ParsedMessage{ID: "M", FromMe: true}}
	if err := a.runSyncOnMessage(context.Background(), opts, evt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("command ran for an own message")
	}
}

func TestSyncOnMessageMediaAndReactionText(t *testing.T) {
	v := syncOnMessageValues(syncWebhookPayload{Media: &syncWebhookMedia{Type: "image", Caption: "look"}}, "")
	if v["text"] != "[image] look" || v["media"] != "image" {
		t.Fatalf("media values = %v", v)
	}
	v = syncOnMessageValues(syncWebhookPayload{ParsedMessage: wa.ParsedMessage{ReactionEmoji: "👍"}}, "")
	if v["text"] != "reacted 👍" {
		t.Fatalf("reaction text = %q", v["text"])
	}
}

func TestSyncOnMessageReportsFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
	a := newTestApp(t)
	opts := SyncOptions{OnMessage: []string{"/bin/sh", "-c", "echo boom >&2; exit 3"}}
	evt := syncWebhookEvent{Kind: SyncWebhookEventMessage, Message: wa.ParsedMessage{ID: "M"}}
	err := a.runSyncOnMessage(context.Background(), opts, evt)
	if err == nil || !strings.Contains(err.Error(), "exit status 3") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}

func TestSyncOnMessageAloneEnablesQueue(t *testing.T) {
	if !syncWebhookEnabled(SyncOptions{OnMessage: []string{"true"}}) {
		t.Fatal("--on-message alone should enable the delivery queue")
	}
}
