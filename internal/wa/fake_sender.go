package wa

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

type SentMessage struct {
	Type     string
	To       string
	Body     string
	Template string
	Language string
	Params   []string
}

type FakeSender struct {
	mu     sync.Mutex
	sent   []SentMessage
	nextID int
	OnSend func(SentMessage)
	logger *slog.Logger
}

func NewFakeSender() *FakeSender {
	return &FakeSender{logger: slog.Default()}
}

func (f *FakeSender) SendText(ctx context.Context, _ Credentials, to, body string) (string, error) {
	message := SentMessage{Type: "text", To: normalizeRecipient(to), Body: body}
	return f.record(ctx, message)
}

func (f *FakeSender) SendTemplate(
	ctx context.Context,
	_ Credentials,
	to, name, lang string,
	params []string,
) (string, error) {
	message := SentMessage{
		Type:     "template",
		To:       normalizeRecipient(to),
		Template: name,
		Language: lang,
		Params:   append([]string(nil), params...),
	}
	return f.record(ctx, message)
}

func (f *FakeSender) Sent() []SentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]SentMessage(nil), f.sent...)
}

func (f *FakeSender) record(ctx context.Context, message SentMessage) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	f.mu.Lock()
	f.nextID++
	id := fmt.Sprintf("fake-wamid-%d", f.nextID)
	f.sent = append(f.sent, message)
	count := len(f.sent)
	onSend := f.OnSend
	logger := f.logger
	f.mu.Unlock()

	if onSend != nil {
		onSend(message)
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.Info("fake whatsapp message sent", slog.Int("count", count))

	return id, nil
}
