package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wasim"
	"github.com/google/uuid"
)

func runInbound(ctx context.Context, client *http.Client, args []string, out io.Writer) error {
	fs := newFlagSet("inbound")
	url := fs.String("url", "", "webhook URL")
	secret := fs.String("secret", "", "WhatsApp app secret")
	from := fs.String("from", "", "lead phone number")
	text := fs.String("text", "", "message body")
	name := fs.String("name", "", "profile name")
	phoneID := fs.String("phone-number-id", defaultPhoneNumberID, "WhatsApp phone number ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireFlags(fs, map[string]*string{
		"url": url, "secret": secret, "from": from, "text": text,
	}, "url", "secret", "from", "text"); err != nil {
		return err
	}

	payload, err := wasim.InboundPayload(wasim.Inbound{
		PhoneNumberID: *phoneID,
		From:          *from,
		Name:          *name,
		Text:          *text,
		Timestamp:     time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	return sendPayload(ctx, client, *url, *secret, payload, out)
}

func runEcho(ctx context.Context, client *http.Client, args []string, out io.Writer) error {
	fs := newFlagSet("echo")
	url := fs.String("url", "", "webhook URL")
	secret := fs.String("secret", "", "WhatsApp app secret")
	from := fs.String("from", "", "business phone (or customer phone with --to)")
	to := fs.String("to", "", "customer phone number")
	text := fs.String("text", "", "message body")
	phoneID := fs.String("phone-number-id", defaultPhoneNumberID, "WhatsApp phone number ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireFlags(fs, map[string]*string{
		"url": url, "secret": secret, "text": text,
	}, "url", "secret", "text"); err != nil {
		return err
	}
	businessFrom, customerTo, err := echoPhones(*from, *to)
	if err != nil {
		return err
	}

	payload, err := wasim.EchoPayload(wasim.Echo{
		PhoneNumberID: *phoneID,
		From:          businessFrom,
		To:            customerTo,
		Text:          *text,
		Timestamp:     time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	return sendPayload(ctx, client, *url, *secret, payload, out)
}

func echoPhones(from, to string) (string, string, error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if to == "" {
		if from == "" {
			return "", "", fmt.Errorf("missing required flag --to (or --from customer phone)")
		}
		return defaultEchoFrom, from, nil
	}
	if from == "" {
		from = defaultEchoFrom
	}
	return from, to, nil
}

type chatOptions struct {
	url           string
	secret        string
	from          string
	name          string
	phoneNumberID string
	delay         time.Duration
}

func runChat(
	ctx context.Context,
	client *http.Client,
	args []string,
	in io.Reader,
	out io.Writer,
) error {
	opts, err := parseChatFlags(args)
	if err != nil {
		return err
	}
	db, err := openChatDatabase(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	number, err := store.GetNumberByPhoneNumberID(ctx, db.Pool, opts.phoneNumberID)
	if err != nil {
		return fmt.Errorf("load number %s: %w", opts.phoneNumberID, err)
	}
	return chatLoop(ctx, client, opts, db, number.ClientID, in, out)
}

func parseChatFlags(args []string) (chatOptions, error) {
	fs := newFlagSet("chat")
	opts := chatOptions{}
	fs.StringVar(&opts.url, "url", "", "webhook URL")
	fs.StringVar(&opts.secret, "secret", "", "WhatsApp app secret")
	fs.StringVar(&opts.from, "from", "", "lead phone number")
	fs.StringVar(&opts.name, "name", "", "profile name")
	fs.StringVar(&opts.phoneNumberID, "phone-number-id", defaultPhoneNumberID, "WhatsApp phone number ID")
	fs.DurationVar(&opts.delay, "delay", 2*time.Second, "wait between message and reply lookup")
	if err := fs.Parse(args); err != nil {
		return chatOptions{}, err
	}
	if strings.TrimSpace(opts.url) == "" || strings.TrimSpace(opts.secret) == "" ||
		strings.TrimSpace(opts.from) == "" {
		return chatOptions{}, fmt.Errorf("chat requires --url, --secret and --from")
	}
	return opts, nil
}

func openChatDatabase(ctx context.Context) (*store.DB, error) {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set")
	}
	db, err := store.Connect(ctx, dbURL)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	return db, nil
}

func chatLoop(
	ctx context.Context,
	client *http.Client,
	opts chatOptions,
	db *store.DB,
	clientID uuid.UUID,
	in io.Reader,
	out io.Writer,
) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		payload, err := wasim.InboundPayload(wasim.Inbound{
			PhoneNumberID: opts.phoneNumberID,
			From:          opts.from,
			Name:          opts.name,
			Text:          line,
			Timestamp:     time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		status, err := postSigned(ctx, client, opts.url, opts.secret, payload)
		if err != nil {
			return err
		}
		if status < http.StatusOK || status >= http.StatusMultipleChoices {
			return fmt.Errorf("webhook returned status %d", status)
		}
		if err := wait(ctx, opts.delay); err != nil {
			return err
		}
		body, ok, err := latestOutbound(ctx, db, clientID, opts.from)
		if err != nil {
			return err
		}
		if ok {
			fmt.Fprintf(out, "AI> %s\n", body)
		} else {
			fmt.Fprintln(out, "AI> (no reply yet)")
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read input: %w", err)
	}
	return nil
}

func wait(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func latestOutbound(
	ctx context.Context,
	db *store.DB,
	clientID uuid.UUID,
	phone string,
) (string, bool, error) {
	lead, err := store.GetLeadByPhone(ctx, db.Pool, clientID, phone)
	if errors.Is(err, store.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("load lead: %w", err)
	}
	conversation, err := store.GetOrCreateConversation(ctx, db.Pool, clientID, lead.ID)
	if err != nil {
		return "", false, fmt.Errorf("load conversation: %w", err)
	}
	messages, err := store.ListMessages(ctx, db.Pool, clientID, conversation.ID)
	if err != nil {
		return "", false, fmt.Errorf("list messages: %w", err)
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Direction == "out" {
			return messages[i].Body, true, nil
		}
	}
	return "", false, nil
}
