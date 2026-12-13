package wa

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

func TestFakeSenderRecordsMessages(t *testing.T) {
	ctx := context.Background()
	sender := NewFakeSender()
	sender.logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	var callbacks []SentMessage
	sender.OnSend = func(message SentMessage) {
		callbacks = append(callbacks, message)
	}

	firstID, err := sender.SendText(ctx, Credentials{}, "+15551234567", "Hello")
	if err != nil {
		t.Fatalf("send text: %v", err)
	}
	secondID, err := sender.SendTemplate(ctx, Credentials{}, "923001234567", "welcome", "en_US", []string{"Ali"})
	if err != nil {
		t.Fatalf("send template: %v", err)
	}

	if firstID != "fake-wamid-1" || secondID != "fake-wamid-2" {
		t.Fatalf("ids = %q, %q", firstID, secondID)
	}

	sent := sender.Sent()
	if len(sent) != 2 {
		t.Fatalf("sent = %d, want 2", len(sent))
	}
	if sent[0].Type != "text" || sent[0].To != "15551234567" || sent[0].Body != "Hello" {
		t.Fatalf("sent[0] = %+v", sent[0])
	}
	if sent[1].Type != "template" || sent[1].To != "923001234567" ||
		sent[1].Template != "welcome" || sent[1].Language != "en_US" ||
		len(sent[1].Params) != 1 || sent[1].Params[0] != "Ali" {
		t.Fatalf("sent[1] = %+v", sent[1])
	}

	if len(callbacks) != 2 {
		t.Fatalf("callbacks = %d, want 2", len(callbacks))
	}
	if callbacks[0].Type != sent[0].Type || callbacks[0].To != sent[0].To ||
		callbacks[0].Body != sent[0].Body {
		t.Fatalf("callback = %+v", callbacks[0])
	}
}

func TestFakeSenderRespectsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	sender := NewFakeSender()
	sender.logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	if _, err := sender.SendText(ctx, Credentials{}, "15551234567", "Hello"); err == nil {
		t.Fatal("expected context error")
	}
	if got := len(sender.Sent()); got != 0 {
		t.Fatalf("sent = %d, want 0", got)
	}
}

func TestNewSenderChoosesMode(t *testing.T) {
	if _, ok := NewSender("fake", "v23.0").(*FakeSender); !ok {
		t.Fatal("fake mode did not return FakeSender")
	}
	if _, ok := NewSender("real", "v23.0").(*LiveSender); !ok {
		t.Fatal("real mode did not return LiveSender")
	}
}
