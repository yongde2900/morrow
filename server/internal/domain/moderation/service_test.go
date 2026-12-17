package moderation

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

func TestRecordAndActions(t *testing.T) {
	d := dbtest.New(t)
	s := NewService(d)
	ctx := context.Background()
	target, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	reason := "內容不當"

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		return s.Record(ctx, tx, TargetWork, target, ActionHide, &reason)
	}); err != nil {
		t.Fatalf("Record(hide) error = %v", err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		return s.Record(ctx, tx, TargetWork, target, ActionUnhide, nil)
	}); err != nil {
		t.Fatalf("Record(unhide) error = %v", err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		return s.Record(ctx, tx, TargetWork, other, ActionHide, &reason)
	}); err != nil {
		t.Fatalf("Record(other) error = %v", err)
	}

	got, err := s.Actions(ctx, TargetWork, target)
	if err != nil {
		t.Fatalf("Actions() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("Actions() = %d records, want 2", len(got))
	}
	if got[0].Action != ActionUnhide || got[0].Reason != nil {
		t.Errorf("newest = %+v, want unhide without reason", got[0])
	}
	if got[1].Action != ActionHide || got[1].Reason == nil || *got[1].Reason != reason || got[1].TargetID != target || got[1].TargetType != TargetWork {
		t.Errorf("oldest = %+v, want hide with reason %q", got[1], reason)
	}
}

func TestActionsEmpty(t *testing.T) {
	s := NewService(dbtest.New(t))
	got, err := s.Actions(context.Background(), TargetWork, uuid.Must(uuid.NewV7()))
	if err != nil || len(got) != 0 {
		t.Fatalf("Actions() = %v, %v, want empty", got, err)
	}
}
