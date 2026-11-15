package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// syncOnMessageTimeout bounds one --on-message run.
const syncOnMessageTimeout = 30 * time.Second

// syncOnMessageOutputLimit caps how much command output is quoted in a warning.
const syncOnMessageOutputLimit = 512

// SyncOnMessagePlaceholders lists the {name} placeholders --on-message fills in.
var SyncOnMessagePlaceholders = []string{"chat", "sender", "text", "chat_jid", "sender_jid", "id", "media", "time"}

func syncOnMessageEnabled(opts SyncOptions) bool {
	return len(opts.OnMessage) > 0
}

// ParseSyncOnMessage splits an --on-message template into arguments the way
// a shell would (whitespace separates; '…' is literal; "…" and \ escape),
// without running a shell. Placeholders are filled in per argument later, so
// a message's text always stays a single argument and is never interpreted.
func ParseSyncOnMessage(template string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inArg := false
	for i := 0; i < len(template); i++ {
		c := template[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		case c == '\'':
			end := strings.IndexByte(template[i+1:], '\'')
			if end < 0 {
				return nil, errors.New("--on-message: unterminated ' quote")
			}
			cur.WriteString(template[i+1 : i+1+end])
			i += end + 1
			inArg = true
		case c == '"':
			i++
			for ; i < len(template) && template[i] != '"'; i++ {
				if template[i] == '\\' && i+1 < len(template) && strings.IndexByte(`"\$`+"`", template[i+1]) >= 0 {
					i++
				}
				cur.WriteByte(template[i])
			}
			if i >= len(template) {
				return nil, errors.New(`--on-message: unterminated " quote`)
			}
			inArg = true
		case c == '\\' && i+1 < len(template):
			i++
			cur.WriteByte(template[i])
			inArg = true
		default:
			cur.WriteByte(c)
			inArg = true
		}
	}
	if inArg {
		args = append(args, cur.String())
	}
	if len(args) == 0 {
		return nil, errors.New("--on-message: empty command")
	}
	return args, nil
}

// runSyncOnMessage runs the --on-message command for an incoming message.
// Own messages, status broadcasts and non-message events are skipped.
func (a *App) runSyncOnMessage(ctx context.Context, opts SyncOptions, evt syncWebhookEvent) error {
	if !syncOnMessageEnabled(opts) || evt.Kind != SyncWebhookEventMessage {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, syncOnMessageTimeout)
	defer cancel()

	p := a.newSyncWebhookPayload(ctx, evt.Message)
	chatJID := canonicalJIDString(p.Chat)
	if p.FromMe || chatJID == "status@broadcast" {
		return nil
	}
	values := syncOnMessageValues(p, chatJID)
	pairs := make([]string, 0, 2*len(values))
	for k, v := range values {
		pairs = append(pairs, "{"+k+"}", v)
	}
	fill := strings.NewReplacer(pairs...)
	args := make([]string, len(opts.OnMessage))
	for i, arg := range opts.OnMessage {
		args[i] = fill.Replace(arg)
	}

	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.WaitDelay = time.Second // don't hang on grandchildren holding the output pipe
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("--on-message timed out after %s", syncOnMessageTimeout)
	}
	if err != nil {
		return fmt.Errorf("--on-message: %v%s", err, quoteSyncOnMessageOutput(output.Bytes()))
	}
	return nil
}

func syncOnMessageValues(p syncWebhookPayload, chatJID string) map[string]string {
	sender := p.PushName
	if sender == "" {
		sender = p.SenderJID
	}
	chat := p.ChatName
	if chat == "" {
		chat = sender
	}
	media := ""
	text := p.Text
	if p.Media != nil {
		media = p.Media.Type
		if text == "" {
			text = strings.TrimSpace("[" + p.Media.Type + "] " + p.Media.Caption)
		}
	}
	if p.ReactionEmoji != "" {
		text = "reacted " + p.ReactionEmoji
	}
	when := ""
	if !p.Timestamp.IsZero() {
		when = p.Timestamp.Local().Format("15:04")
	}
	return map[string]string{
		"chat": chat, "sender": sender, "text": text,
		"chat_jid": chatJID, "sender_jid": p.SenderJID, "id": p.ID,
		"media": media, "time": when,
	}
}

func quoteSyncOnMessageOutput(b []byte) string {
	s := strings.TrimSpace(string(b))
	if s == "" {
		return ""
	}
	if len(s) > syncOnMessageOutputLimit {
		s = s[:syncOnMessageOutputLimit] + "…"
	}
	return ": " + s
}
