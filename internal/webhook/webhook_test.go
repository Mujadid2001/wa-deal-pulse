package webhook

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestGetChallenge(t *testing.T) {
	env := newTestEnv(t)

	query := url.Values{
		"hub.mode":         {"subscribe"},
		"hub.verify_token": {env.number.VerifyToken},
		"hub.challenge":    {"challenge-123"},
	}
	rec := env.get(t, env.number.WebhookToken, "?"+query.Encode())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "challenge-123" {
		t.Fatalf("body = %q, want challenge", rec.Body.String())
	}

	query.Set("hub.verify_token", "wrong")
	if rec := env.get(t, env.number.WebhookToken, "?"+query.Encode()); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong token status = %d, want %d", rec.Code, http.StatusForbidden)
	}

	if rec := env.get(t, "unknown-token", "?"+query.Encode()); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown token status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestPostRejectsBadSignature(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "inbound_text.json")

	rec := env.post(t, env.number.WebhookToken, body, "sha256=deadbeef")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if rec := env.post(t, env.number.WebhookToken, body, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing signature status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	if got := env.countRows(t, "leads"); got != 0 {
		t.Fatalf("leads = %d, want 0", got)
	}
	if got := env.countRows(t, "messages"); got != 0 {
		t.Fatalf("messages = %d, want 0", got)
	}
	if env.enqueuer.Len() != 0 {
		t.Fatalf("enqueued = %d, want 0", env.enqueuer.Len())
	}
}

func TestPostRejectsMalformedPayload(t *testing.T) {
	env := newTestEnv(t)
	body := []byte("{not json")

	rec := env.postValid(t, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if env.enqueuer.Len() != 0 {
		t.Fatalf("enqueued = %d, want 0", env.enqueuer.Len())
	}
}

func TestPostRejectsMissingMessageID(t *testing.T) {
	env := newTestEnv(t)
	body := []byte(strings.Replace(
		string(readFixture(t, "inbound_text.json")),
		`"id": "wamid.HBgLMTU1NTAwMDExMTEVAgASGBQzQkQ0NkQ1RkQxQjM4RjY5QTESEA==",`,
		`"id": "",`, 1))

	if rec := env.postValid(t, body); rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if got := env.countRows(t, "messages"); got != 0 {
		t.Fatalf("messages = %d, want 0", got)
	}
	if env.enqueuer.Len() != 0 {
		t.Fatalf("enqueued = %d, want 0", env.enqueuer.Len())
	}
}

func TestPostRejectsPhoneNumberMismatch(t *testing.T) {
	env := newTestEnv(t)
	body := []byte(strings.Replace(
		string(readFixture(t, "inbound_text.json")),
		`"phone_number_id": "123456789012345"`,
		`"phone_number_id": "999999999999999"`, 1))

	if rec := env.postValid(t, body); rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if got := env.countRows(t, "messages"); got != 0 {
		t.Fatalf("messages = %d, want 0", got)
	}
	if env.enqueuer.Len() != 0 {
		t.Fatalf("enqueued = %d, want 0", env.enqueuer.Len())
	}
}

func TestPostUnknownToken(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "inbound_text.json")

	rec := env.postSigned(t, "unknown-token", body)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	getRec := env.get(t, "unknown-token", "")
	if getRec.Code != http.StatusNotFound {
		t.Fatalf("GET status = %d, want %d", getRec.Code, http.StatusNotFound)
	}
	if rec.Body.String() != getRec.Body.String() || rec.Body.Len() == 0 {
		t.Fatalf("unknown token bodies differ: POST=%q GET=%q", rec.Body.String(), getRec.Body.String())
	}
}

func TestPostRejectsOversizedBody(t *testing.T) {
	env := newTestEnv(t)
	body := make([]byte, maxBodyBytes+1)
	rec := env.postSigned(t, env.number.WebhookToken, body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestPostMissingAppSecret(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.db.Pool.Exec(context.Background(),
		`DELETE FROM client_secrets WHERE client_id = $1`, env.client.ID); err != nil {
		t.Fatalf("delete secret: %v", err)
	}

	body := readFixture(t, "inbound_text.json")
	if rec := env.postValid(t, body); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestPostInboundStoresAndEnqueues(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "inbound_text.json")

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	ctx := context.Background()
	lead, err := store.GetLeadByPhone(ctx, env.db.Pool, env.client.ID, customerPhone)
	if err != nil {
		t.Fatalf("get lead: %v", err)
	}
	if lead.Name == nil || *lead.Name != "Alice" {
		t.Fatalf("lead name = %v, want Alice", lead.Name)
	}

	conversation, err := store.GetOrCreateConversation(ctx, env.db.Pool, env.client.ID, lead.ID)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	if conversation.LastInboundAt == nil {
		t.Fatal("last inbound not set")
	}

	messages, err := store.ListMessages(ctx, env.db.Pool, env.client.ID, conversation.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(messages))
	}
	message := messages[0]
	if message.Direction != "in" || message.SenderType != "lead" {
		t.Fatalf("direction/sender = %s/%s, want in/lead", message.Direction, message.SenderType)
	}
	if message.Body != "Hi, I need a quote for a bathroom remodel" {
		t.Fatalf("body = %q", message.Body)
	}
	if message.WAMessageID == nil || *message.WAMessageID == "" {
		t.Fatal("wa message id not stored")
	}

	if env.enqueuer.Len() != 1 {
		t.Fatalf("enqueued = %d, want 1", env.enqueuer.Len())
	}
	job, ok := env.enqueuer.Jobs[0].(jobs.HandleInbound)
	if !ok {
		t.Fatalf("job type = %T, want jobs.HandleInbound", env.enqueuer.Jobs[0])
	}
	if job.ConversationID != conversation.ID || job.MessageID != message.ID {
		t.Fatalf("job = %+v, want conversation %s message %s", job, conversation.ID, message.ID)
	}
}

func TestPostDuplicateInboundIgnored(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "inbound_text.json")

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("first status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("second status = %d, want %d", rec.Code, http.StatusOK)
	}

	if got := env.countRows(t, "leads"); got != 1 {
		t.Fatalf("leads = %d, want 1", got)
	}
	if got := env.countRows(t, "messages"); got != 1 {
		t.Fatalf("messages = %d, want 1", got)
	}
	if env.enqueuer.Len() != 1 {
		t.Fatalf("enqueued = %d, want 1", env.enqueuer.Len())
	}
}

func TestPostMultipleInbound(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "multiple_messages.json")

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := env.countRows(t, "leads"); got != 2 {
		t.Fatalf("leads = %d, want 2", got)
	}
	if got := env.countRows(t, "messages"); got != 2 {
		t.Fatalf("messages = %d, want 2", got)
	}
	if env.enqueuer.Len() != 2 {
		t.Fatalf("enqueued = %d, want 2", env.enqueuer.Len())
	}
}

func TestPostEchoEnqueuesClassify(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "echo_text.json")

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := env.countRows(t, "leads"); got != 0 {
		t.Fatalf("leads = %d, want 0", got)
	}
	if env.enqueuer.Len() != 1 {
		t.Fatalf("enqueued = %d, want 1", env.enqueuer.Len())
	}
	job, ok := env.enqueuer.Jobs[0].(jobs.ClassifyEcho)
	if !ok {
		t.Fatalf("job type = %T, want jobs.ClassifyEcho", env.enqueuer.Jobs[0])
	}
	if job.CustomerPhone != customerPhone {
		t.Fatalf("customer phone = %q, want %q", job.CustomerPhone, customerPhone)
	}
	if job.Body != "On it, I will send the quote shortly." {
		t.Fatalf("body = %q", job.Body)
	}
	if job.WAMessageID == "" {
		t.Fatal("wa message id empty")
	}
}

func TestPostOwnerCommand(t *testing.T) {
	env := newTestEnv(t)
	body := []byte(strings.ReplaceAll(string(readFixture(t, "inbound_text.json")), customerPhone, ownerPhone))

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := env.countRows(t, "leads"); got != 0 {
		t.Fatalf("leads = %d, want 0", got)
	}
	if env.enqueuer.Len() != 1 {
		t.Fatalf("enqueued = %d, want 1", env.enqueuer.Len())
	}
	job, ok := env.enqueuer.Jobs[0].(jobs.OwnerCommand)
	if !ok {
		t.Fatalf("job type = %T, want jobs.OwnerCommand", env.enqueuer.Jobs[0])
	}
	if job.NumberID != env.number.ID {
		t.Fatalf("number id = %s, want %s", job.NumberID, env.number.ID)
	}

	number, err := store.GetNumber(context.Background(), env.db.Pool, env.client.ID, env.number.ID)
	if err != nil {
		t.Fatalf("get number: %v", err)
	}
	if number.OwnerLastInboundAt == nil {
		t.Fatal("owner last inbound not set")
	}
}

func TestPostStatusUpdatesMessage(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "status_delivered.json")

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("unknown status = %d, want %d", rec.Code, http.StatusOK)
	}

	ctx := context.Background()
	lead, _, err := store.UpsertLeadByPhone(ctx, env.db.Pool, env.client.ID, env.number.ID, customerPhone, "Alice")
	if err != nil {
		t.Fatalf("upsert lead: %v", err)
	}
	conversation, err := store.GetOrCreateConversation(ctx, env.db.Pool, env.client.ID, lead.ID)
	if err != nil {
		t.Fatalf("conversation: %v", err)
	}
	waID := "wamid.HBgLMTU1NTAwMDExMTEVAgASGBQzQkQ0NkQ1RkQxQjM4RjY5QTESEA=="
	if _, _, err := store.InsertMessage(ctx, env.db.Pool, env.client.ID, store.Message{
		ConversationID: conversation.ID,
		Direction:      "out",
		SenderType:     "ai",
		MsgType:        "text",
		Body:           "quote sent",
		WAMessageID:    &waID,
	}); err != nil {
		t.Fatalf("insert message: %v", err)
	}

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	messages, err := store.ListMessages(ctx, env.db.Pool, env.client.ID, conversation.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 || messages[0].DeliveryStatus == nil || *messages[0].DeliveryStatus != "delivered" {
		t.Fatalf("delivery status not updated: %+v", messages)
	}
}

func TestPostUsesClockForMissingTimestamp(t *testing.T) {
	env := newTestEnv(t)
	body := readFixture(t, "inbound_text.json")
	body = []byte(strings.Replace(string(body), `"timestamp": "1700000000",`, "", 1))

	if rec := env.postValid(t, body); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	lead, err := store.GetLeadByPhone(context.Background(), env.db.Pool, env.client.ID, customerPhone)
	if err != nil {
		t.Fatalf("get lead: %v", err)
	}
	conversation, err := store.GetOrCreateConversation(context.Background(), env.db.Pool, env.client.ID, lead.ID)
	if err != nil {
		t.Fatalf("conversation: %v", err)
	}
	messages, err := store.ListMessages(context.Background(), env.db.Pool, env.client.ID, conversation.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(messages))
	}
	want := env.clock.Now().Truncate(time.Second)
	if !messages[0].CreatedAt.Truncate(time.Second).Equal(want) {
		t.Fatalf("created at = %s, want %s", messages[0].CreatedAt, want)
	}
}
