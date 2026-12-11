package designer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

func apply(t *testing.T, s *Service, userID uuid.UUID) *Application {
	t.Helper()
	a, err := s.Apply(context.Background(), userID, validInput())
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	return a
}

func count(t *testing.T, d *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Bun().QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestApproveCreatesDesigner(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)
	applied := apply(t, s, userID)

	got, err := s.Approve(ctx, applied.ID)
	if err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	if got.ID != applied.ID || got.Status != StatusApproved || got.ReviewedAt == nil || got.RejectionReason != nil {
		t.Fatalf("Approve() = %+v, want approved with reviewedAt", got)
	}
	if ok, err := s.IsDesigner(ctx, userID); !ok || err != nil {
		t.Fatalf("IsDesigner() = %v, %v; want true", ok, err)
	}

	designer := new(Designer)
	if err := d.Bun().NewSelect().Model(designer).Where("user_id = ?", userID).Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if designer.ApplicationID != applied.ID || designer.DisplayName != applied.DisplayName ||
		designer.Instagram == nil || *designer.Instagram != applied.Instagram ||
		!slices.Equal(designer.Skills, applied.Skills) {
		t.Fatalf("designer = %+v, want it to match application %+v", designer, applied)
	}
}

func TestRejectStoresReasonAndAllowsReapply(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)
	first := apply(t, s, userID)

	got, err := s.Reject(ctx, first.ID, "  IG 找不到作品  ")
	if err != nil {
		t.Fatalf("Reject() error = %v", err)
	}
	if got.ID != first.ID || got.Status != StatusRejected || got.ReviewedAt == nil ||
		got.RejectionReason == nil || *got.RejectionReason != "IG 找不到作品" {
		t.Fatalf("Reject() = %+v, want rejected with trimmed reason", got)
	}
	if ok, err := s.IsDesigner(ctx, userID); ok || err != nil {
		t.Fatalf("IsDesigner() = %v, %v; want false", ok, err)
	}

	second := apply(t, s, userID)
	latest, err := s.LatestApplication(ctx, userID)
	if err != nil || latest == nil || latest.ID != second.ID {
		t.Fatalf("LatestApplication() = %+v, %v; want %v", latest, err, second.ID)
	}
	if n := count(t, d, "SELECT count(*) FROM designer_applications WHERE user_id = ?", userID); n != 2 {
		t.Fatalf("applications = %d, want 2", n)
	}
}

func TestReviewOnlyPending(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()

	approved := apply(t, s, createUser(t, d))
	if _, err := s.Approve(ctx, approved.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Approve(ctx, approved.ID); !errors.Is(err, ErrApplicationNotPending) {
		t.Errorf("Approve() approved error = %v, want ErrApplicationNotPending", err)
	}
	if _, err := s.Reject(ctx, approved.ID, "no"); !errors.Is(err, ErrApplicationNotPending) {
		t.Errorf("Reject() approved error = %v, want ErrApplicationNotPending", err)
	}

	rejected := apply(t, s, createUser(t, d))
	if _, err := s.Reject(ctx, rejected.ID, "no"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Approve(ctx, rejected.ID); !errors.Is(err, ErrApplicationNotPending) {
		t.Errorf("Approve() rejected error = %v, want ErrApplicationNotPending", err)
	}

	unknown := uuid.Must(uuid.NewV7())
	if _, err := s.Approve(ctx, unknown); !errors.Is(err, ErrApplicationNotFound) {
		t.Errorf("Approve() unknown error = %v, want ErrApplicationNotFound", err)
	}
	if _, err := s.Reject(ctx, unknown, "no"); !errors.Is(err, ErrApplicationNotFound) {
		t.Errorf("Reject() unknown error = %v, want ErrApplicationNotFound", err)
	}
}

func TestRejectValidatesReason(t *testing.T) {
	s, d := newTestService(t)
	tests := []struct {
		name   string
		reason string
		want   error
	}{
		{"empty", "", ErrInvalidRejectionReason},
		{"blank", "   ", ErrInvalidRejectionReason},
		{"201 runes", strings.Repeat("因", 201), ErrInvalidRejectionReason},
		{"200 runes", strings.Repeat("因", 200), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := apply(t, s, createUser(t, d))
			if _, err := s.Reject(context.Background(), a.ID, tt.reason); !errors.Is(err, tt.want) {
				t.Fatalf("Reject() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestApproveRollsBackWhenDesignerInsertFails(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)
	a := apply(t, s, userID)
	_, err := d.Bun().ExecContext(ctx,
		"INSERT INTO designers (user_id, application_id, display_name, skills) VALUES (?, ?, 'Amy', '{hair}')", userID, a.ID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Approve(ctx, a.ID); err == nil {
		t.Fatal("Approve() error = nil, want insert failure")
	}
	if n := count(t, d, "SELECT count(*) FROM designer_applications WHERE id = ? AND status = 'pending' AND reviewed_at IS NULL", a.ID); n != 1 {
		t.Fatalf("pending applications = %d, want 1", n)
	}
}

func TestApproveAndReapplyConcurrently(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()

	for range 20 {
		userID := createUser(t, d)
		a := apply(t, s, userID)

		var approveErr, applyErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, approveErr = s.Approve(ctx, a.ID) })
		wg.Go(func() { _, applyErr = s.Apply(ctx, userID, validInput()) })
		wg.Wait()

		if approveErr != nil {
			t.Fatalf("Approve() error = %v", approveErr)
		}
		if !errors.Is(applyErr, ErrAlreadyDesigner) && !errors.Is(applyErr, ErrApplicationPending) {
			t.Fatalf("Apply() error = %v, want ErrAlreadyDesigner or ErrApplicationPending", applyErr)
		}
		if ok, err := s.IsDesigner(ctx, userID); !ok || err != nil {
			t.Fatalf("IsDesigner() = %v, %v; want true", ok, err)
		}
		if n := count(t, d, "SELECT count(*) FROM designer_applications WHERE user_id = ? AND status = 'pending'", userID); n != 0 {
			t.Fatalf("pending applications = %d, want 0", n)
		}
	}
}

func TestListPendingOldestFirst(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()

	first := apply(t, s, createUser(t, d))
	rejected := apply(t, s, createUser(t, d))
	third := apply(t, s, createUser(t, d))
	if _, err := s.Reject(ctx, rejected.ID, "no"); err != nil {
		t.Fatal(err)
	}
	// 讓寫入順序和 created_at 順序相反，確認排序依 created_at。
	_, err := d.Bun().ExecContext(ctx,
		"UPDATE designer_applications SET created_at = created_at - interval '1 hour' WHERE id = ?", third.ID)
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.ListPending(ctx)
	if err != nil {
		t.Fatalf("ListPending() error = %v", err)
	}
	if len(got) != 2 || got[0].ID != third.ID || got[1].ID != first.ID {
		t.Fatalf("ListPending() = %+v, want [%v %v]", got, third.ID, first.ID)
	}
}
