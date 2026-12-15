package admin

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func makeNumber(t *testing.T, db *store.DB, client *store.Client, phoneNumberID string) *store.Number {
	t.Helper()
	number := &store.Number{ClientID: client.ID, PhoneNumberID: phoneNumberID}
	if err := store.CreateNumber(context.Background(), db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}
	return number
}

func makeLead(t *testing.T, db *store.DB, client *store.Client, number *store.Number, phone, name, status string) *store.Lead {
	t.Helper()
	lead, _, err := store.UpsertLeadByPhone(context.Background(), db.Pool, client.ID, number.ID, phone, name)
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}
	if status != "" {
		if err := store.SetLeadStatus(context.Background(), db.Pool, client.ID, lead.ID, status); err != nil {
			t.Fatalf("set lead status: %v", err)
		}
		lead.Status = status
	}
	return &lead
}

func TestLeadListFiltersByClientAndStatus(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	clientA := createStoredClient(t, db, "Client A")
	clientB := createStoredClient(t, db, "Client B")
	numA := makeNumber(t, db, clientA, "pn-filter-a")
	numB := makeNumber(t, db, clientB, "pn-filter-b")
	makeLead(t, db, clientA, numA, "923001110001", "Qualified Alpha", store.LeadQualified)
	makeLead(t, db, clientA, numA, "923001110002", "Cold Alpha", store.LeadCold)
	makeLead(t, db, clientB, numB, "923001110003", "Qualified Beta", store.LeadQualified)

	w := authedGet(t, server, cookie, "/admin/leads?client_id="+clientA.ID.String()+"&status="+store.LeadQualified)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, "Qualified Alpha") || strings.Contains(body, "Cold Alpha") || strings.Contains(body, "Qualified Beta") {
		t.Fatalf("filtered leads page wrong: %s", body)
	}

	w = authedGet(t, server, cookie, "/admin/leads?client_id="+clientA.ID.String())
	body = w.Body.String()
	if !strings.Contains(body, "Qualified Alpha") || !strings.Contains(body, "Cold Alpha") || strings.Contains(body, "Qualified Beta") {
		t.Fatalf("client-scoped leads page wrong: %s", body)
	}
}

func TestLeadListPagination(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Paged Client")
	number := makeNumber(t, db, client, "pn-paged")
	for i := 0; i < 27; i++ {
		phone := "9230022" + string(rune('0'+i/10)) + string(rune('0'+i%10)) + "00"
		makeLead(t, db, client, number, phone, "Paged Lead", store.LeadNew)
	}

	first := authedGet(t, server, cookie, "/admin/leads?client_id="+client.ID.String())
	second := authedGet(t, server, cookie, "/admin/leads?client_id="+client.ID.String()+"&page=2")
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("statuses = %d, %d", first.Code, second.Code)
	}
	if count := strings.Count(first.Body.String(), "data-lead-id="); count != leadsPageSize {
		t.Fatalf("page 1 rows = %d, want %d", count, leadsPageSize)
	}
	if count := strings.Count(second.Body.String(), "data-lead-id="); count != 2 {
		t.Fatalf("page 2 rows = %d, want 2", count)
	}
	if !strings.Contains(first.Body.String(), "Next") || !strings.Contains(second.Body.String(), "Previous") {
		t.Fatal("pagination links missing")
	}
}

func TestLeadThreadShowsMessagesInOrder(t *testing.T) {
	db := newAdminTestDB(t)
	clk := clock.NewFakeClock(time.Now())
	server := newDBTestServer(t, db, clk)
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Thread Client")
	number := makeNumber(t, db, client, "pn-thread")
	lead := makeLead(t, db, client, number, "923003330001", "Thread Lead", store.LeadNew)
	conversation, err := store.GetOrCreateConversation(context.Background(), db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("conversation: %v", err)
	}
	base := clk.Now().Add(-time.Hour)
	for _, msg := range []store.Message{
		{ConversationID: conversation.ID, Direction: "out", SenderType: "ai", Body: "AI second", CreatedAt: base.Add(2 * time.Minute)},
		{ConversationID: conversation.ID, Direction: "in", SenderType: "lead", Body: "Lead first", CreatedAt: base},
		{ConversationID: conversation.ID, Direction: "out", SenderType: "human", Body: "Human third", CreatedAt: base.Add(4 * time.Minute)},
	} {
		if _, _, err := store.InsertMessage(context.Background(), db.Pool, client.ID, msg); err != nil {
			t.Fatalf("insert message: %v", err)
		}
	}

	w := authedGet(t, server, cookie, "/admin/leads/"+lead.ID.String())
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	first := strings.Index(body, "Lead first")
	second := strings.Index(body, "AI second")
	third := strings.Index(body, "Human third")
	if first < 0 || second < 0 || third < 0 || !(first < second && second < third) {
		t.Fatalf("messages out of order: %d %d %d", first, second, third)
	}
	for _, class := range []string{"bubble-lead", "bubble-ai", "bubble-human"} {
		if !strings.Contains(body, class) {
			t.Fatalf("missing bubble style %s", class)
		}
	}
}

func TestPauseAndResumeLeadTakeover(t *testing.T) {
	db := newAdminTestDB(t)
	clk := clock.NewFakeClock(time.Now())
	server := newDBTestServer(t, db, clk)
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Takeover Client")
	number := makeNumber(t, db, client, "pn-takeover")
	lead := makeLead(t, db, client, number, "923004440001", "Takeover Lead", store.LeadQualified)
	conversation, err := store.GetOrCreateConversation(context.Background(), db.Pool, client.ID, lead.ID)
	if err != nil {
		t.Fatalf("conversation: %v", err)
	}
	path := "/admin/leads/" + lead.ID.String() + "/pause"
	w := authedPost(t, server, cookie, path, url.Values{"client_id": {client.ID.String()}})
	if w.Code != http.StatusOK {
		t.Fatalf("pause status = %d, body = %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "<!DOCTYPE") || !strings.Contains(w.Body.String(), `id="conversation-state"`) {
		t.Fatalf("pause did not return state fragment: %s", w.Body.String())
	}
	gotLead, err := store.GetLead(context.Background(), db.Pool, client.ID, lead.ID)
	if err != nil || gotLead.Status != store.LeadHumanActive {
		t.Fatalf("lead after pause = %+v err=%v", gotLead, err)
	}
	gotConv, err := store.GetConversation(context.Background(), db.Pool, client.ID, conversation.ID)
	if err != nil || gotConv.TakeoverUntil == nil {
		t.Fatalf("conversation after pause = %+v err=%v", gotConv, err)
	}
	wantUntil := clk.Now().Add(24 * time.Hour).Truncate(time.Microsecond)
	if !gotConv.TakeoverUntil.Equal(wantUntil) {
		t.Fatalf("takeover until = %s, want %s", gotConv.TakeoverUntil, wantUntil)
	}

	w = authedPost(t, server, cookie, "/admin/leads/"+lead.ID.String()+"/resume", url.Values{"client_id": {client.ID.String()}})
	if w.Code != http.StatusOK {
		t.Fatalf("resume status = %d, body = %s", w.Code, w.Body.String())
	}
	gotLead, err = store.GetLead(context.Background(), db.Pool, client.ID, lead.ID)
	if err != nil || gotLead.Status != store.LeadQualified {
		t.Fatalf("lead after resume = %+v err=%v", gotLead, err)
	}
	gotConv, err = store.GetConversation(context.Background(), db.Pool, client.ID, conversation.ID)
	if err != nil || gotConv.TakeoverUntil != nil {
		t.Fatalf("conversation after resume = %+v err=%v", gotConv, err)
	}
	if !strings.Contains(w.Body.String(), "Not locked") {
		t.Fatalf("resume fragment missing unlocked state: %s", w.Body.String())
	}
}

func TestRetrySyncEnqueuesJob(t *testing.T) {
	db := newAdminTestDB(t)
	enqueuer := &jobs.FakeEnqueuer{}
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()), enqueuer)
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Sync Client")
	number := makeNumber(t, db, client, "pn-sync")
	lead := makeLead(t, db, client, number, "923005550001", "Sync Lead", store.LeadNew)
	if err := store.InsertSyncLog(context.Background(), db.Pool, client.ID, lead.ID, "sheets", "failed", 3, "boom"); err != nil {
		t.Fatalf("insert sync log: %v", err)
	}
	var syncID string
	if err := db.Pool.QueryRow(context.Background(),
		`SELECT id::text FROM sync_logs WHERE lead_id = $1`, lead.ID).Scan(&syncID); err != nil {
		t.Fatalf("read sync id: %v", err)
	}
	w := authedPost(t, server, cookie, "/admin/sync/"+syncID+"/retry", url.Values{"client_id": {client.ID.String()}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("retry status = %d, body = %s", w.Code, w.Body.String())
	}
	if enqueuer.Len() != 1 {
		t.Fatalf("enqueued jobs = %d, want 1", enqueuer.Len())
	}
	job, ok := enqueuer.Jobs[0].(jobs.SyncLead)
	if !ok || job.ClientID != client.ID || job.LeadID != lead.ID {
		t.Fatalf("enqueued job = %#v", enqueuer.Jobs[0])
	}
}

func TestReviewShowsLatestReason(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Review Client")
	number := makeNumber(t, db, client, "pn-review")
	lead := makeLead(t, db, client, number, "923006660001", "Review Lead", store.LeadNeedsReview)
	if err := store.InsertAuditEvent(context.Background(), db.Pool, client.ID, "llm_failed",
		map[string]string{"lead_id": lead.ID.String(), "reason": "extraction timeout"}); err != nil {
		t.Fatalf("insert audit: %v", err)
	}
	w := authedGet(t, server, cookie, "/admin/review?client_id="+client.ID.String())
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Review Lead") || !strings.Contains(w.Body.String(), "extraction timeout") {
		t.Fatalf("review page missing reason: %s", w.Body.String())
	}
}

func TestSyncProblemsListsFailed(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Problems Client")
	number := makeNumber(t, db, client, "pn-problems")
	lead := makeLead(t, db, client, number, "923007770001", "Problem Lead", store.LeadNew)
	if err := store.InsertSyncLog(context.Background(), db.Pool, client.ID, lead.ID, "crm", "failed", 2, "http 500"); err != nil {
		t.Fatalf("insert sync log: %v", err)
	}
	w := authedGet(t, server, cookie, "/admin/sync?client_id="+client.ID.String())
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "http 500") || !strings.Contains(w.Body.String(), "Retry") {
		t.Fatalf("sync page = %d %s", w.Code, w.Body.String())
	}
}
