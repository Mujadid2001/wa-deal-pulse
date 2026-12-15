package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func decodeLog(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var output map[string]any
	if err := json.Unmarshal(buf.Bytes(), &output); err != nil {
		t.Fatalf("decode log: %v\n%s", err, buf.String())
	}
	return output
}

func TestRedactHandlerMasksPhonesAndDropsSensitiveKeys(t *testing.T) {
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, nil)
	logger := slog.New(NewRedactHandler(base))

	logger.Info("event",
		slog.String("phone", "+92 300 1234567"),
		slog.Int("count", 12345),
		slog.String("name", "Ayesha"),
		slog.String("body", "private message"),
		slog.String("text", "private text"),
		slog.String("token", "tok-123"),
		slog.String("secret", "shh"),
		slog.String("api_key", "key-123"),
		slog.Any("int_phone", 923001234567),
		slog.Group("nested",
			slog.String("phone", "923001234567"),
			slog.String("body", "nested body"),
			slog.String("ok", "yes"),
		),
	)

	raw := buf.String()
	for _, leaked := range []string{"1234567", "923001234567", "private message", "private text", "tok-123", "shh", "key-123", "nested body", `"body"`, `"text"`, `"token"`, `"secret"`, `"api_key"`} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("log leaked %q: %s", leaked, raw)
		}
	}
	if !strings.Contains(raw, "Ayesha") || !strings.Contains(raw, "12345") || !strings.Contains(raw, "yes") {
		t.Fatalf("log over-redacted safe values: %s", raw)
	}
	output := decodeLog(t, &buf)
	if output["level"] != "INFO" || output["msg"] != "event" {
		t.Fatalf("output = %+v", output)
	}
	nested, ok := output["nested"].(map[string]any)
	if !ok || nested["ok"] != "yes" {
		t.Fatalf("nested = %+v", output["nested"])
	}
	if nested["phone"] != "[redacted]" {
		t.Fatalf("nested phone = %v, want [redacted]", nested["phone"])
	}
	if output["phone"] != "[redacted]" {
		t.Fatalf("phone = %v, want [redacted]", output["phone"])
	}
}

func TestRedactHandlerHandlesWithAttrsAndGroups(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewRedactHandler(slog.NewJSONHandler(&buf, nil))).
		With("token", "with-token", "safe", "value").
		WithGroup("request")

	logger.Info("grouped", slog.String("phone", "15551234567"), slog.String("body", "hidden"))

	raw := buf.String()
	for _, leaked := range []string{"with-token", "15551234567", "hidden", `"token"`, `"body"`} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("log leaked %q: %s", leaked, raw)
		}
	}
	if !strings.Contains(raw, "value") || !strings.Contains(raw, "request") {
		t.Fatalf("log lost safe values: %s", raw)
	}
}

func TestRedactHandlerKeepsNonPhoneStrings(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewRedactHandler(slog.NewJSONHandler(&buf, nil)))
	logger.Info("short", slog.String("value", "order 12345"), slog.String("text_free", "hello"))

	raw := buf.String()
	if !strings.Contains(raw, "order 12345") || !strings.Contains(raw, "hello") {
		t.Fatalf("short number was redacted: %s", raw)
	}
}
