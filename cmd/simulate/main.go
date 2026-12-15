package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/wasim"
)

const (
	defaultPhoneNumberID = "100000000000001"
	defaultEchoFrom      = "923000000002"
	httpTimeout          = 10 * time.Second
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "simulate: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: simulate <inbound|echo|chat> [flags]")
	}
	httpClient := &http.Client{Timeout: httpTimeout}
	switch args[0] {
	case "inbound":
		return runInbound(ctx, httpClient, args[1:], out)
	case "echo":
		return runEcho(ctx, httpClient, args[1:], out)
	case "chat":
		return runChat(ctx, httpClient, args[1:], in, out)
	default:
		return fmt.Errorf("unknown subcommand %q (use inbound, echo or chat)", args[0])
	}
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func postSigned(
	ctx context.Context,
	client *http.Client,
	url, secret string,
	body []byte,
) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", wasim.Sign(secret, body))
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("post webhook: %w", err)
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return 0, fmt.Errorf("read response: %w", err)
	}
	return resp.StatusCode, nil
}

func sendPayload(
	ctx context.Context,
	client *http.Client,
	url, secret string,
	body []byte,
	out io.Writer,
) error {
	status, err := postSigned(ctx, client, url, secret, body)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d %s\n", status, http.StatusText(status))
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return fmt.Errorf("webhook returned status %d", status)
	}
	return nil
}

func requireFlags(fs *flag.FlagSet, values map[string]*string, names ...string) error {
	for _, name := range names {
		if strings.TrimSpace(*values[name]) == "" {
			return fmt.Errorf("missing required flag --%s", name)
		}
	}
	return nil
}
