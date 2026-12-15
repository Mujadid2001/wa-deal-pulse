package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
)

func TestSetupLoggerRedactsSensitiveAttrs(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	oldStdout := os.Stdout
	os.Stdout = writer
	logger := setupLogger(&config.Config{AppEnv: "production"})
	logger.Info("test", slog.String("phone", "923001234567"), slog.String("body", "secret body"))
	os.Stdout = oldStdout
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close reader: %v", err)
	}
	text := string(output)
	if strings.Contains(text, "923001234567") || strings.Contains(text, "secret body") {
		t.Fatalf("sensitive value leaked in log: %s", text)
	}
	if !strings.Contains(text, "[redacted]") {
		t.Fatalf("phone was not masked: %s", text)
	}
}

func TestNewLLMProvider(t *testing.T) {
	tests := []struct {
		name     string
		mode     string
		provider string
		baseURL  string
		want     string
		wantErr  bool
	}{
		{name: "fake", mode: "fake", provider: "claude", want: "*llm.FakeProvider"},
		{name: "claude", mode: "live", provider: "claude", want: "*llm.ClaudeProvider"},
		{
			name: "OpenAI compatible", mode: "live", provider: "openai-compatible",
			baseURL: "https://api.example.test/v1", want: "*llm.OpenAICompatibleProvider",
		},
		{name: "unknown", mode: "live", provider: "unknown", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := newLLMProvider(test.mode, test.provider, test.baseURL)
			if (err != nil) != test.wantErr {
				t.Fatalf("newLLMProvider() error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && fmt.Sprintf("%T", got) != test.want {
				t.Fatalf("provider type = %T, want %s", got, test.want)
			}
		})
	}
}
