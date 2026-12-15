package logging

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
)

var (
	sensitiveKeys = map[string]struct{}{
		"body":    {},
		"text":    {},
		"token":   {},
		"secret":  {},
		"api_key": {},
	}
	phonePattern = regexp.MustCompile(`\+?\d[\d\s().-]{5,}\d`)
)

// RedactHandler wraps a slog.Handler and removes or masks sensitive attributes.
type RedactHandler struct {
	next slog.Handler
}

func NewRedactHandler(next slog.Handler) slog.Handler {
	if next == nil {
		next = slog.Default().Handler()
	}
	return &RedactHandler{next: next}
}

func (h *RedactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *RedactHandler) Handle(ctx context.Context, record slog.Record) error {
	clean := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		if out, keep := redactAttr(attr); keep {
			clean.AddAttrs(out)
		}
		return true
	})
	return h.next.Handle(ctx, clean)
}

func (h *RedactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	filtered := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		if out, keep := redactAttr(attr); keep {
			filtered = append(filtered, out)
		}
	}
	return &RedactHandler{next: h.next.WithAttrs(filtered)}
}

func (h *RedactHandler) WithGroup(name string) slog.Handler {
	return &RedactHandler{next: h.next.WithGroup(name)}
}

func redactAttr(attr slog.Attr) (slog.Attr, bool) {
	if attr.Key == "" && attr.Value.Kind() == slog.KindAny && attr.Value.Any() == nil {
		return slog.Attr{}, false
	}
	if _, sensitive := sensitiveKeys[strings.ToLower(strings.TrimSpace(attr.Key))]; sensitive {
		return slog.Attr{}, false
	}

	value := attr.Value.Resolve()
	if value.Kind() == slog.KindGroup {
		group := value.Group()
		filtered := make([]slog.Attr, 0, len(group))
		for _, child := range group {
			if out, keep := redactAttr(child); keep {
				filtered = append(filtered, out)
			}
		}
		attr.Value = slog.GroupValue(filtered...)
		return attr, true
	}

	if masked, changed := maskValue(value); changed {
		attr.Value = masked
	}
	return attr, true
}

func maskValue(value slog.Value) (slog.Value, bool) {
	switch value.Kind() {
	case slog.KindString:
		return maskedString(value.String())
	case slog.KindInt64, slog.KindUint64, slog.KindFloat64:
		return maskedString(fmt.Sprint(value.Any()))
	case slog.KindAny:
		switch typed := value.Any().(type) {
		case string:
			return maskedString(typed)
		case []byte:
			return maskedString(string(typed))
		case error:
			return maskedString(typed.Error())
		default:
			if typed == nil {
				return value, false
			}
			return maskedString(fmt.Sprint(typed))
		}
	default:
		return value, false
	}
}

func maskedString(raw string) (slog.Value, bool) {
	masked := phonePattern.ReplaceAllStringFunc(raw, func(match string) string {
		digits := 0
		for _, r := range match {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits < 7 {
			return match
		}
		return "[redacted]"
	})
	if masked == raw {
		return slog.StringValue(raw), false
	}
	return slog.StringValue(masked), true
}
