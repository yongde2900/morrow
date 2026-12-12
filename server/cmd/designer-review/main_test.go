package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

type fakeReviewer struct {
	pending    []designer.Application
	approveErr error

	calls  []string
	id     uuid.UUID
	reason string
}

func (f *fakeReviewer) ListPending(context.Context) ([]designer.Application, error) {
	f.calls = append(f.calls, "list")
	return f.pending, nil
}

func (f *fakeReviewer) Approve(_ context.Context, id uuid.UUID) (*designer.Application, error) {
	f.calls = append(f.calls, "approve")
	f.id = id
	if f.approveErr != nil {
		return nil, f.approveErr
	}
	return &designer.Application{ID: id, Status: designer.StatusApproved}, nil
}

func (f *fakeReviewer) Reject(_ context.Context, id uuid.UUID, reason string) (*designer.Application, error) {
	f.calls = append(f.calls, "reject")
	f.id, f.reason = id, reason
	return &designer.Application{ID: id, Status: designer.StatusRejected}, nil
}

func TestRunParsesCommands(t *testing.T) {
	ctx := context.Background()
	id := uuid.MustParse("0198a000-0000-7000-8000-000000000001")
	other := uuid.MustParse("0198a000-0000-7000-8000-000000000002")

	t.Run("list", func(t *testing.T) {
		f := &fakeReviewer{pending: []designer.Application{
			{ID: id, DisplayName: "小美", ShopName: "晨光髮廊", Instagram: "mei.hair", Skills: []designer.Skill{designer.SkillHair, designer.SkillNail}},
			{ID: other, DisplayName: "阿明\n假的一行", ShopName: "明日美甲", Instagram: "ming_nail", Skills: []designer.Skill{designer.SkillNail}},
		}}
		var out strings.Builder
		if err := run(ctx, []string{"list"}, f, &out); err != nil {
			t.Fatalf("run() error = %v", err)
		}
		if !slices.Equal(f.calls, []string{"list"}) {
			t.Fatalf("calls = %v", f.calls)
		}
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		if len(lines) != 2 {
			t.Fatalf("got %d lines, want 2:\n%s", len(lines), out.String())
		}
		for _, want := range []string{id.String(), "小美", "晨光髮廊", "mei.hair", "hair,nail"} {
			if !strings.Contains(lines[0], want) {
				t.Errorf("line %q does not contain %q", lines[0], want)
			}
		}
		if !strings.Contains(lines[1], other.String()) {
			t.Errorf("line %q does not contain %q", lines[1], other)
		}
	})

	t.Run("list empty", func(t *testing.T) {
		var out strings.Builder
		if err := run(ctx, []string{"list"}, &fakeReviewer{}, &out); err != nil {
			t.Fatalf("run() error = %v", err)
		}
		if got, want := out.String(), "沒有審核中的申請\n"; got != want {
			t.Fatalf("output = %q, want %q", got, want)
		}
	})

	t.Run("approve", func(t *testing.T) {
		f := &fakeReviewer{}
		var out strings.Builder
		if err := run(ctx, []string{"approve", id.String()}, f, &out); err != nil {
			t.Fatalf("run() error = %v", err)
		}
		if !slices.Equal(f.calls, []string{"approve"}) || f.id != id {
			t.Fatalf("calls = %v, id = %v", f.calls, f.id)
		}
		if got, want := out.String(), id.String()+" approved\n"; got != want {
			t.Fatalf("output = %q, want %q", got, want)
		}
	})

	t.Run("reject", func(t *testing.T) {
		f := &fakeReviewer{}
		var out strings.Builder
		if err := run(ctx, []string{"reject", id.String(), "IG", "找不到"}, f, &out); err != nil {
			t.Fatalf("run() error = %v", err)
		}
		if !slices.Equal(f.calls, []string{"reject"}) || f.id != id || f.reason != "IG 找不到" {
			t.Fatalf("calls = %v, id = %v, reason = %q", f.calls, f.id, f.reason)
		}
		if got, want := out.String(), id.String()+" rejected\n"; got != want {
			t.Fatalf("output = %q, want %q", got, want)
		}
	})

	for name, args := range map[string][]string{
		"no command":            {},
		"list with argument":    {"list", "x"},
		"approve without id":    {"approve"},
		"approve invalid id":    {"approve", "not-a-uuid"},
		"approve extra args":    {"approve", id.String(), "x"},
		"reject without id":     {"reject"},
		"reject without reason": {"reject", id.String()},
		"reject invalid id":     {"reject", "not-a-uuid", "理由"},
		"unknown":               {"unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeReviewer{}
			var out strings.Builder
			err := run(ctx, args, f, &out)
			if err == nil || !strings.Contains(err.Error(), usage) {
				t.Fatalf("run(%v) error = %v, want usage", args, err)
			}
			if len(f.calls) != 0 {
				t.Fatalf("calls = %v, want none", f.calls)
			}
		})
	}
}

func TestRunReportsAppErrorCode(t *testing.T) {
	f := &fakeReviewer{approveErr: designer.ErrApplicationNotPending}
	var out strings.Builder
	err := run(context.Background(), []string{"approve", uuid.NewString()}, f, &out)
	if err == nil || !strings.Contains(err.Error(), "APPLICATION_NOT_PENDING") {
		t.Fatalf("run() error = %v, want APPLICATION_NOT_PENDING", err)
	}
	if out.String() != "" {
		t.Fatalf("output = %q, want empty", out.String())
	}
}

func TestConnectAndRunRequiresRedisURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://morrow:morrow@localhost:1/morrow")
	t.Setenv("REDIS_URL", "")

	err := connectAndRun(context.Background(), []string{"list"})

	if err == nil || !strings.Contains(err.Error(), "REDIS_URL 都要設定") {
		t.Fatalf("connectAndRun() error = %v, want missing REDIS_URL", err)
	}
}
