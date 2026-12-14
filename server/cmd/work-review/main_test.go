package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/work"
)

type fakeEnforcer struct {
	hideErr error

	calls  []string
	id     uuid.UUID
	reason string
}

func (f *fakeEnforcer) HideWork(_ context.Context, id uuid.UUID, reason string) error {
	f.calls = append(f.calls, "hide")
	f.id, f.reason = id, reason
	return f.hideErr
}

func (f *fakeEnforcer) UnhideWork(_ context.Context, id uuid.UUID) error {
	f.calls = append(f.calls, "unhide")
	f.id = id
	return nil
}

func TestRunParsesCommands(t *testing.T) {
	ctx := context.Background()
	id := uuid.MustParse("0198a000-0000-7000-8000-000000000001")

	t.Run("hide", func(t *testing.T) {
		f := &fakeEnforcer{}
		var out strings.Builder
		if err := run(ctx, []string{"hide", id.String(), "內容", "不當"}, f, &out); err != nil {
			t.Fatalf("run() error = %v", err)
		}
		if !slices.Equal(f.calls, []string{"hide"}) || f.id != id || f.reason != "內容 不當" {
			t.Fatalf("calls = %v, id = %v, reason = %q", f.calls, f.id, f.reason)
		}
		if got, want := out.String(), id.String()+" hidden\n"; got != want {
			t.Fatalf("output = %q, want %q", got, want)
		}
	})

	t.Run("unhide", func(t *testing.T) {
		f := &fakeEnforcer{}
		var out strings.Builder
		if err := run(ctx, []string{"unhide", id.String()}, f, &out); err != nil {
			t.Fatalf("run() error = %v", err)
		}
		if !slices.Equal(f.calls, []string{"unhide"}) || f.id != id {
			t.Fatalf("calls = %v, id = %v", f.calls, f.id)
		}
		if got, want := out.String(), id.String()+" published\n"; got != want {
			t.Fatalf("output = %q, want %q", got, want)
		}
	})

	for name, args := range map[string][]string{
		"no command":          {},
		"hide without id":     {"hide"},
		"hide without reason": {"hide", id.String()},
		"hide invalid id":     {"hide", "not-a-uuid", "原因"},
		"unhide without id":   {"unhide"},
		"unhide invalid id":   {"unhide", "not-a-uuid"},
		"unhide extra args":   {"unhide", id.String(), "x"},
		"unknown":             {"unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeEnforcer{}
			var out strings.Builder
			err := run(ctx, args, f, &out)
			if err == nil || !strings.Contains(err.Error(), usage) {
				t.Fatalf("run(%v) error = %v, want usage", args, err)
			}
			if len(f.calls) != 0 || out.String() != "" {
				t.Fatalf("calls = %v, output = %q, want none", f.calls, out.String())
			}
		})
	}
}

func TestRunReportsAppErrorCode(t *testing.T) {
	f := &fakeEnforcer{hideErr: work.ErrWorkStatusConflict}
	var out strings.Builder
	err := run(context.Background(), []string{"hide", uuid.NewString(), "原因"}, f, &out)
	if err == nil || !strings.Contains(err.Error(), "WORK_STATUS_CONFLICT") {
		t.Fatalf("run() error = %v, want WORK_STATUS_CONFLICT", err)
	}
	if out.String() != "" {
		t.Fatalf("output = %q, want empty", out.String())
	}
}

func TestRunPassesOtherErrors(t *testing.T) {
	boom := errors.New("boom")
	f := &fakeEnforcer{hideErr: boom}
	err := run(context.Background(), []string{"hide", uuid.NewString(), "原因"}, f, &strings.Builder{})
	if !errors.Is(err, boom) {
		t.Fatalf("run() error = %v, want boom", err)
	}
}

func TestConnectAndRunRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	err := connectAndRun(context.Background(), []string{"unhide", uuid.NewString()})

	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("connectAndRun() error = %v, want missing DATABASE_URL", err)
	}
}
