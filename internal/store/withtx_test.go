package store

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestWithTxCommit(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	var id uuid.UUID
	err := db.WithTx(ctx, func(tx pgx.Tx) error {
		c := &Client{Name: "Committed"}
		if err := CreateClient(ctx, tx, c); err != nil {
			return err
		}
		id = c.ID
		return nil
	})
	if err != nil {
		t.Fatalf("with tx: %v", err)
	}
	if _, err := GetClient(ctx, db.Pool, id); err != nil {
		t.Fatalf("get committed client: %v", err)
	}
}

func TestWithTxRollback(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	sentinel := errors.New("rollback")
	var id uuid.UUID
	err := db.WithTx(ctx, func(tx pgx.Tx) error {
		c := &Client{Name: "Rolled Back"}
		if err := CreateClient(ctx, tx, c); err != nil {
			return err
		}
		id = c.ID
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("with tx error = %v, want sentinel", err)
	}
	if _, err := GetClient(ctx, db.Pool, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rolled back client error = %v, want ErrNotFound", err)
	}
}
