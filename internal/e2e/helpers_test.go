package e2e

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wasim"
)

func (e *testEnv) post(t *testing.T, body []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, e.webhookURL, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", wasim.Sign(appSecret, body))
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("post webhook: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("webhook status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func (e *testEnv) tick() {
	e.clock.Advance(time.Minute)
}

func (e *testEnv) sendInbound(t *testing.T, from, name, text string) {
	t.Helper()
	body, err := wasim.InboundPayload(wasim.Inbound{
		PhoneNumberID: phoneNumberID,
		From:          from,
		Name:          name,
		Text:          text,
		Timestamp:     e.clock.Now(),
	})
	if err != nil {
		t.Fatalf("build inbound: %v", err)
	}
	e.post(t, body)
}

func (e *testEnv) sendEcho(t *testing.T, text string) {
	t.Helper()
	body, err := wasim.EchoPayload(wasim.Echo{
		PhoneNumberID: phoneNumberID,
		From:          businessPhone,
		To:            customerPhone,
		Text:          text,
		Timestamp:     e.clock.Now(),
	})
	if err != nil {
		t.Fatalf("build echo: %v", err)
	}
	e.post(t, body)
}

func waitFor(t *testing.T, timeout time.Duration, desc string, fn func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		ok, err := fn()
		if err == nil && ok {
			return
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s (last error: %v)", desc, lastErr)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (e *testEnv) leadRaw() (*store.Lead, error) {
	return store.GetLeadByPhone(context.Background(), e.db.Pool, e.client.ID, customerPhone)
}

func (e *testEnv) conversationRaw() (*store.Conversation, error) {
	lead, err := e.leadRaw()
	if err != nil {
		return nil, err
	}
	conv, err := store.GetOrCreateConversation(context.Background(), e.db.Pool, e.client.ID, lead.ID)
	if err != nil {
		return nil, err
	}
	return &conv, nil
}

func (e *testEnv) messagesRaw() ([]store.Message, error) {
	conv, err := e.conversationRaw()
	if err != nil {
		return nil, err
	}
	return store.ListMessages(context.Background(), e.db.Pool, e.client.ID, conv.ID)
}

func (e *testEnv) countOutboundRaw() (int, error) {
	messages, err := e.messagesRaw()
	if err != nil {
		return 0, err
	}
	count := 0
	for _, message := range messages {
		if message.Direction == "out" {
			count++
		}
	}
	return count, nil
}

func (e *testEnv) countOutbound(t *testing.T) int {
	t.Helper()
	count, err := e.countOutboundRaw()
	if err != nil {
		t.Fatalf("count outbound: %v", err)
	}
	return count
}

func (e *testEnv) waitForLeadStatus(t *testing.T, status string, timeout time.Duration) {
	t.Helper()
	waitFor(t, timeout, "lead status "+status, func() (bool, error) {
		lead, err := e.leadRaw()
		if err != nil {
			return false, err
		}
		return lead.Status == status, nil
	})
}

func (e *testEnv) waitForOutboundCount(t *testing.T, want int, timeout time.Duration) {
	t.Helper()
	waitFor(t, timeout, fmt.Sprintf("outbound count %d", want), func() (bool, error) {
		count, err := e.countOutboundRaw()
		if err != nil {
			return false, err
		}
		return count >= want, nil
	})
}

func (e *testEnv) waitForInboundQueueIdle(t *testing.T, timeout time.Duration) {
	t.Helper()
	waitFor(t, timeout, "inbound jobs to finish", func() (bool, error) {
		var count int
		err := e.db.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM river_job
			 WHERE kind = $1 AND state NOT IN ('completed', 'discarded', 'cancelled')`,
			(jobs.HandleInbound{}).Kind()).Scan(&count)
		return count == 0, err
	})
}

func (e *testEnv) csvHasQualifiedRow() (bool, error) {
	path := filepath.Join(e.sheetsDir, "sheets-"+demoSheetID+".csv")
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return false, err
	}
	for _, row := range records {
		if len(row) >= 6 && row[0] == customerPhone && row[5] == store.LeadQualified {
			return true, nil
		}
	}
	return false, nil
}

func (e *testEnv) triggerFirstFollowUp(t *testing.T) {
	t.Helper()
	tag, err := e.db.Pool.Exec(context.Background(),
		`UPDATE river_job SET state = 'available', scheduled_at = now()
		 WHERE kind = $1 AND state IN ('scheduled', 'available')
		   AND args->>'FollowUpKind' = 'first'`,
		(jobs.FollowUp{}).Kind())
	if err != nil {
		t.Fatalf("trigger follow-up job: %v", err)
	}
	if tag.RowsAffected() == 0 {
		t.Fatal("no scheduled first follow-up job found")
	}
}
