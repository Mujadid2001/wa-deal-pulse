package followup

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLockLeadSerializesSameLead(t *testing.T) {
	db := newTestDB(t)
	worker := &Worker{DB: db}
	ctx := context.Background()
	leadID := uuid.New()

	release, err := worker.lockLead(ctx, leadID)
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	released := false
	defer func() {
		if !released {
			release()
		}
	}()

	acquired := make(chan func(), 1)
	go func() {
		secondRelease, err := worker.lockLead(ctx, leadID)
		if err == nil {
			acquired <- secondRelease
		}
	}()

	select {
	case secondRelease := <-acquired:
		secondRelease()
		t.Fatal("second lock acquired while first was held")
	case <-time.After(100 * time.Millisecond):
	}

	release()
	released = true
	select {
	case secondRelease := <-acquired:
		secondRelease()
	case <-time.After(5 * time.Second):
		t.Fatal("second lock was not acquired after release")
	}
}
