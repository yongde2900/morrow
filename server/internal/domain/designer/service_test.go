package designer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

func newTestService(t *testing.T) (*Service, *db.DB) {
	t.Helper()
	d := dbtest.New(t)
	return NewService(d), d
}

// createUser 直接用 SQL 建使用者：designer 不能 import auth。
func createUser(t *testing.T, d *db.DB) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := d.Bun().ExecContext(context.Background(),
		"INSERT INTO users (id, email, password_hash) VALUES (?, ?, 'x')", id, id.String()+"@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// makeDesigner 直接寫入一筆已核准的申請和對應的 designers。
func makeDesigner(t *testing.T, d *db.DB, userID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	appID := uuid.Must(uuid.NewV7())
	_, err := d.Bun().ExecContext(ctx,
		`INSERT INTO designer_applications (id, user_id, status, display_name, shop_name, instagram, skills, reviewed_at)
		 VALUES (?, ?, 'approved', 'Amy', 'Mori', 'amy', '{hair}', now())`, appID, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Bun().ExecContext(ctx,
		"INSERT INTO designers (user_id, application_id, display_name, skills) VALUES (?, ?, 'Amy', '{hair}')", userID, appID)
	if err != nil {
		t.Fatal(err)
	}
}

func validInput() ApplicationInput {
	return ApplicationInput{DisplayName: "Amy", ShopName: "Mori Hair", Instagram: "amy.hair", Skills: []Skill{SkillHair}}
}

func TestApplyCreatesPendingApplication(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)

	got, err := s.Apply(ctx, userID, ApplicationInput{
		DisplayName: " Amy ",
		ShopName:    " Mori Hair 信義店 ",
		Instagram:   "  @Amy.Hair  ",
		Skills:      []Skill{SkillMakeup, SkillHair},
	})
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if got.Status != StatusPending || got.UserID != userID {
		t.Fatalf("status, user = %q, %v; want pending, %v", got.Status, got.UserID, userID)
	}
	if got.DisplayName != "Amy" || got.ShopName != "Mori Hair 信義店" || got.Instagram != "amy.hair" {
		t.Fatalf("fields = %q, %q, %q; want normalized", got.DisplayName, got.ShopName, got.Instagram)
	}
	if want := []Skill{SkillHair, SkillMakeup}; !slices.Equal(got.Skills, want) {
		t.Fatalf("skills = %v, want %v", got.Skills, want)
	}
	if got.ID.Version() != 7 {
		t.Fatalf("id version = %d, want UUIDv7", got.ID.Version())
	}
	if got.RejectionReason != nil || got.ReviewedAt != nil {
		t.Fatalf("rejectionReason, reviewedAt = %v, %v; want nil", got.RejectionReason, got.ReviewedAt)
	}

	latest, err := s.LatestApplication(ctx, userID)
	if err != nil || latest == nil {
		t.Fatalf("LatestApplication() = %v, %v", latest, err)
	}
	if latest.ID != got.ID || latest.Status != StatusPending || latest.DisplayName != got.DisplayName ||
		latest.ShopName != got.ShopName || latest.Instagram != got.Instagram ||
		!slices.Equal(latest.Skills, got.Skills) || !latest.CreatedAt.Equal(got.CreatedAt) {
		t.Fatalf("LatestApplication() = %+v, want %+v", latest, got)
	}
}

func TestApplyValidatesInput(t *testing.T) {
	s, d := newTestService(t)
	tests := []struct {
		name   string
		mutate func(in *ApplicationInput)
		want   error
	}{
		{"empty display name", func(in *ApplicationInput) { in.DisplayName = "" }, ErrInvalidDisplayName},
		{"blank display name", func(in *ApplicationInput) { in.DisplayName = "   " }, ErrInvalidDisplayName},
		{"30 rune display name", func(in *ApplicationInput) { in.DisplayName = strings.Repeat("美", 30) }, nil},
		{"31 rune display name", func(in *ApplicationInput) { in.DisplayName = strings.Repeat("美", 31) }, ErrInvalidDisplayName},
		{"zero width only display name", func(in *ApplicationInput) { in.DisplayName = "\u200b" }, ErrInvalidDisplayName},
		{"empty shop name", func(in *ApplicationInput) { in.ShopName = "" }, ErrInvalidShopName},
		{"50 rune shop name", func(in *ApplicationInput) { in.ShopName = strings.Repeat("店", 50) }, nil},
		{"51 rune shop name", func(in *ApplicationInput) { in.ShopName = strings.Repeat("店", 51) }, ErrInvalidShopName},
		{"empty instagram", func(in *ApplicationInput) { in.Instagram = "" }, ErrInvalidInstagram},
		{"only at sign", func(in *ApplicationInput) { in.Instagram = "@" }, ErrInvalidInstagram},
		{"two at signs", func(in *ApplicationInput) { in.Instagram = "@@amy" }, ErrInvalidInstagram},
		{"space in instagram", func(in *ApplicationInput) { in.Instagram = "amy hair" }, ErrInvalidInstagram},
		{"chinese instagram", func(in *ApplicationInput) { in.Instagram = "艾米" }, ErrInvalidInstagram},
		{"31 char instagram", func(in *ApplicationInput) { in.Instagram = strings.Repeat("a", 31) }, ErrInvalidInstagram},
		{"at sign and 30 chars", func(in *ApplicationInput) { in.Instagram = "@" + strings.Repeat("a", 30) }, nil},
		{"nil skills", func(in *ApplicationInput) { in.Skills = nil }, ErrInvalidSkills},
		{"empty skills", func(in *ApplicationInput) { in.Skills = []Skill{} }, ErrInvalidSkills},
		{"duplicate skills", func(in *ApplicationInput) { in.Skills = []Skill{SkillHair, SkillHair} }, ErrInvalidSkills},
		{"unknown skill", func(in *ApplicationInput) { in.Skills = []Skill{"cut"} }, ErrInvalidSkills},
		{"all skills", func(in *ApplicationInput) { in.Skills = slices.Clone(AllSkills) }, nil},
		{"everything wrong", func(in *ApplicationInput) { *in = ApplicationInput{} }, ErrInvalidDisplayName},
		{"nul in display name", func(in *ApplicationInput) { in.DisplayName = "Amy\x00" }, ErrInvalidDisplayName},
		{"newline in display name", func(in *ApplicationInput) { in.DisplayName = "A\nmy" }, ErrInvalidDisplayName},
		{"tab in shop name", func(in *ApplicationInput) { in.ShopName = "Mori\tHair" }, ErrInvalidShopName},
		{"shop name error first", func(in *ApplicationInput) { in.ShopName, in.Instagram, in.Skills = "", "a b", nil }, ErrInvalidShopName},
		{"instagram error before skills", func(in *ApplicationInput) { in.Instagram, in.Skills = "a b", nil }, ErrInvalidInstagram},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := validInput()
			tt.mutate(&in)
			// 每個案例用新的使用者，通過的案例才不會互相撞到 pending。
			_, err := s.Apply(context.Background(), createUser(t, d), in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Apply() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestApplyRejectsSecondPendingApplication(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)

	if _, err := s.Apply(ctx, userID, validInput()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(ctx, userID, validInput()); !errors.Is(err, ErrApplicationPending) {
		t.Fatalf("second Apply() error = %v, want ErrApplicationPending", err)
	}
}

func TestApplyConcurrentSubmitsCreateOnePending(t *testing.T) {
	s, d := newTestService(t)
	userID := createUser(t, d)

	errs := make([]error, 10)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = s.Apply(context.Background(), userID, validInput())
		})
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, ErrApplicationPending):
			t.Errorf("Apply() error = %v, want ErrApplicationPending", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("succeeded = %d, want 1", succeeded)
	}
}

func TestApplyRejectsExistingDesigner(t *testing.T) {
	s, d := newTestService(t)
	userID := createUser(t, d)
	makeDesigner(t, d, userID)

	if _, err := s.Apply(context.Background(), userID, validInput()); !errors.Is(err, ErrAlreadyDesigner) {
		t.Fatalf("Apply() error = %v, want ErrAlreadyDesigner", err)
	}
}

func TestLatestApplicationNilWhenNone(t *testing.T) {
	s, d := newTestService(t)

	got, err := s.LatestApplication(context.Background(), createUser(t, d))
	if got != nil || err != nil {
		t.Fatalf("LatestApplication() = %v, %v; want nil, nil", got, err)
	}
}

func TestIsDesigner(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)

	if got, err := s.IsDesigner(ctx, userID); got || err != nil {
		t.Fatalf("IsDesigner() before = %v, %v; want false", got, err)
	}
	makeDesigner(t, d, userID)
	if got, err := s.IsDesigner(ctx, userID); !got || err != nil {
		t.Fatalf("IsDesigner() after = %v, %v; want true", got, err)
	}
}

func TestDeleteUserDataRemovesDesignerAndApplications(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID, otherID := createUser(t, d), createUser(t, d)

	if _, err := s.Reject(ctx, apply(t, s, userID).ID, "資料不足"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Approve(ctx, apply(t, s, userID).ID); err != nil {
		t.Fatal(err)
	}
	other := apply(t, s, otherID)

	if err := s.DeleteUserData(ctx, userID); err != nil {
		t.Fatalf("DeleteUserData() error = %v", err)
	}

	if ok, err := s.IsDesigner(ctx, userID); err != nil || ok {
		t.Fatalf("IsDesigner() = %v, %v; want false, nil", ok, err)
	}
	if a, err := s.LatestApplication(ctx, userID); err != nil || a != nil {
		t.Fatalf("LatestApplication() = %v, %v; want nil, nil", a, err)
	}
	if a, err := s.LatestApplication(ctx, otherID); err != nil || a == nil || a.ID != other.ID {
		t.Fatalf("other LatestApplication() = %v, %v; want %v", a, err, other.ID)
	}
}

func TestDeleteUserDataWithoutDataSucceeds(t *testing.T) {
	s, d := newTestService(t)

	if err := s.DeleteUserData(context.Background(), createUser(t, d)); err != nil {
		t.Fatalf("DeleteUserData() error = %v, want nil", err)
	}
}

func TestDeletingUserWithDesignerDataFails(t *testing.T) {
	s, d := newTestService(t)
	userID := createUser(t, d)
	apply(t, s, userID)

	_, err := d.Bun().ExecContext(context.Background(), "DELETE FROM users WHERE id = ?", userID)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("DELETE FROM users error = %v, want foreign key violation (23503)", err)
	}
}

func TestApplyRemovesZeroWidthCharacters(t *testing.T) {
	s, d := newTestService(t)
	in := validInput()
	in.ShopName = "店\u200b名"

	got, err := s.Apply(context.Background(), createUser(t, d), in)
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if got.ShopName != "店名" {
		t.Fatalf("ShopName = %q, want %q", got.ShopName, "店名")
	}
}

// hidden 回傳使用者的 designers 列有沒有 hidden_at。
func hidden(t *testing.T, d *db.DB, userID uuid.UUID) bool {
	t.Helper()
	var got bool
	err := d.Bun().QueryRowContext(context.Background(),
		"SELECT hidden_at IS NOT NULL FROM designers WHERE user_id = ?", userID).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestHideAndUnhideUser(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID, otherID := createUser(t, d), createUser(t, d)
	makeDesigner(t, d, userID)
	makeDesigner(t, d, otherID)

	if err := s.HideUser(ctx, userID); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if !hidden(t, d, userID) || hidden(t, d, otherID) {
		t.Fatal("after HideUser: want only the user hidden")
	}
	if err := s.UnhideUser(ctx, userID); err != nil {
		t.Fatalf("UnhideUser() error = %v", err)
	}
	if hidden(t, d, userID) {
		t.Fatal("after UnhideUser: still hidden")
	}
}

func TestHideAndUnhideNonDesigner(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)

	if err := s.HideUser(ctx, userID); err != nil {
		t.Fatalf("HideUser() error = %v, want nil", err)
	}
	if err := s.UnhideUser(ctx, userID); err != nil {
		t.Fatalf("UnhideUser() error = %v, want nil", err)
	}
}
