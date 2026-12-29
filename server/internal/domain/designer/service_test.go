package designer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

func newTestService(t *testing.T) (*Service, *db.DB) {
	t.Helper()
	d := dbtest.New(t)
	// 這個領域只用到 auth 鎖使用者列，不需要 Redis。
	return NewService(d, auth.NewService(d, nil)), d
}

// createUser 直接用 SQL 建使用者，省去註冊時雜湊密碼的時間。
func createUser(t *testing.T, d *db.DB) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := d.Bun().ExecContext(context.Background(),
		"INSERT INTO users (id, email, password_hash, nickname) VALUES (?, ?, 'x', 'x')", id, id.String()+"@example.com")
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

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.DeleteUserData(ctx, tx, userID) }); err != nil {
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

	if err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error { return s.DeleteUserData(ctx, tx, createUser(t, d)) }); err != nil {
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
	var stored string
	err = d.Bun().QueryRowContext(context.Background(),
		"SELECT shop_name FROM designer_applications WHERE id = ?", got.ID).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	if stored != "店名" {
		t.Fatalf("stored shop_name = %q, want %q", stored, "店名")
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

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, userID) }); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if !hidden(t, d, userID) || hidden(t, d, otherID) {
		t.Fatal("after HideUser: want only the user hidden")
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.UnhideUser(ctx, tx, userID) }); err != nil {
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

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, userID) }); err != nil {
		t.Fatalf("HideUser() error = %v, want nil", err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.UnhideUser(ctx, tx, userID) }); err != nil {
		t.Fatalf("UnhideUser() error = %v, want nil", err)
	}
}

// contactValues 把聯繫方式欄位攤平成字串，NULL 顯示為 "<nil>"。
func contactValues(d *Designer) [4]string {
	value := func(s *string) string {
		if s == nil {
			return "<nil>"
		}
		return *s
	}
	return [4]string{value(d.LineID), value(d.Instagram), value(d.Phone), value(d.BookingURL)}
}

func TestUpdateContactValidatesAndNormalizes(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)
	makeDesigner(t, d, userID)

	longURL := func(n int) string { return "https://example.com/" + strings.Repeat("a", n-len("https://example.com/")) }
	none := [4]string{"<nil>", "<nil>", "<nil>", "<nil>"}
	line := func(v string) [4]string { return [4]string{v, "<nil>", "<nil>", "<nil>"} }
	ig := func(v string) [4]string { return [4]string{"<nil>", v, "<nil>", "<nil>"} }
	phone := func(v string) [4]string { return [4]string{"<nil>", "<nil>", v, "<nil>"} }
	booking := func(v string) [4]string { return [4]string{"<nil>", "<nil>", "<nil>", v} }

	tests := []struct {
		name    string
		in      ContactInput
		want    [4]string
		wantErr error
	}{
		{"line id", ContactInput{LineID: "amber.mori"}, line("amber.mori"), nil},
		{"line official account", ContactInput{LineID: "@abc1234"}, line("@abc1234"), nil},
		{"line id trimmed and lowercased", ContactInput{LineID: " Amber_Mori "}, line("amber_mori"), nil},
		{"line id too short", ContactInput{LineID: "abc"}, none, ErrInvalidLineID},
		{"line id with spaces", ContactInput{LineID: "a b c d"}, none, ErrInvalidLineID},
		{"line id 21 chars", ContactInput{LineID: strings.Repeat("a", 21)}, none, ErrInvalidLineID},
		{"instagram", ContactInput{Instagram: "@Amber.Mori"}, ig("amber.mori"), nil},
		{"instagram only at sign", ContactInput{Instagram: "@"}, none, ErrInvalidInstagram},
		{"instagram with space", ContactInput{Instagram: "a b"}, none, ErrInvalidInstagram},
		{"phone with spaces and hyphen", ContactInput{Phone: "0912-345 678"}, phone("0912345678"), nil},
		{"international phone", ContactInput{Phone: "+886912345678"}, phone("+886912345678"), nil},
		{"phone too short", ContactInput{Phone: "1234567"}, none, ErrInvalidPhone},
		{"phone too long", ContactInput{Phone: strings.Repeat("1", 16)}, none, ErrInvalidPhone},
		{"phone only separators", ContactInput{Phone: "- -"}, none, ErrInvalidPhone},
		{"booking url", ContactInput{BookingURL: " https://example.com/book "}, booking("https://example.com/book"), nil},
		{"booking url http", ContactInput{BookingURL: "http://x.com"}, none, ErrInvalidBookingURL},
		{"booking url userinfo host", ContactInput{BookingURL: "https://line.me@evil.example/"}, none, ErrInvalidBookingURL},
		{"booking url user and password", ContactInput{BookingURL: "https://user:pass@example.com/"}, none, ErrInvalidBookingURL},
		{"booking url without host", ContactInput{BookingURL: "https://"}, none, ErrInvalidBookingURL},
		{"booking url port only", ContactInput{BookingURL: "https://:443/book"}, none, ErrInvalidBookingURL},
		{"booking url unparsable", ContactInput{BookingURL: "https://exa mple.com"}, none, ErrInvalidBookingURL},
		{"booking url 500 chars", ContactInput{BookingURL: longURL(500)}, booking(longURL(500)), nil},
		{"booking url 501 chars", ContactInput{BookingURL: longURL(501)}, none, ErrInvalidBookingURL},
		{"zero width in line id", ContactInput{LineID: "amber\u200b.mori"}, line("amber.mori"), nil},
		{"zero width in instagram", ContactInput{Instagram: "\ufeff@amber\u200c"}, ig("amber"), nil},
		{"zero width in phone", ContactInput{Phone: "0912\u2060345678"}, phone("0912345678"), nil},
		{"zero width in booking url", ContactInput{BookingURL: "https://example.com/\u200bbook"}, booking("https://example.com/book"), nil},
		{"only zero width clears", ContactInput{LineID: "\u200b"}, none, nil},
		{"control char in line id", ContactInput{LineID: "amber\x00mori"}, none, ErrInvalidLineID},
		{"control char in instagram", ContactInput{Instagram: "amber\nmori"}, none, ErrInvalidInstagram},
		{"tab in phone", ContactInput{Phone: "0912\t345678"}, none, ErrInvalidPhone},
		{"newline in booking url", ContactInput{BookingURL: "https://example.com/\nbook"}, none, ErrInvalidBookingURL},
		{"all blank", ContactInput{LineID: " ", Instagram: "", Phone: " ", BookingURL: ""}, none, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.UpdateContact(ctx, userID, tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateContact() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && contactValues(got) != tt.want {
				t.Fatalf("UpdateContact() = %v, want %v", contactValues(got), tt.want)
			}
		})
	}
}

func TestUpdateContactReplacesAndClears(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)
	makeDesigner(t, d, userID)
	full := ContactInput{LineID: "amber.mori", Instagram: "amber", Phone: "0912345678", BookingURL: "https://example.com"}
	if _, err := s.UpdateContact(ctx, userID, full); err != nil {
		t.Fatal(err)
	}

	// 任一欄位錯誤時整組都不更新。
	if _, err := s.UpdateContact(ctx, userID, ContactInput{LineID: "newid", Phone: "1"}); !errors.Is(err, ErrInvalidPhone) {
		t.Fatalf("UpdateContact() error = %v, want ErrInvalidPhone", err)
	}
	profile, err := s.Profile(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if want := [4]string{"amber.mori", "amber", "0912345678", "https://example.com"}; contactValues(&profile.Designer) != want {
		t.Fatalf("after invalid update = %v, want %v", contactValues(&profile.Designer), want)
	}

	if _, err := s.UpdateContact(ctx, userID, ContactInput{}); err != nil {
		t.Fatalf("UpdateContact() error = %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM designers WHERE user_id = ?
		AND line_id IS NULL AND instagram IS NULL AND phone IS NULL AND booking_url IS NULL`, userID); n != 1 {
		t.Fatal("after clearing: want all contact columns NULL")
	}
}

func TestUpdateContactRequiresDesigner(t *testing.T) {
	s, d := newTestService(t)

	_, err := s.UpdateContact(context.Background(), createUser(t, d), ContactInput{LineID: "amber.mori"})
	if !errors.Is(err, ErrNotDesigner) {
		t.Fatalf("UpdateContact() error = %v, want ErrNotDesigner", err)
	}
}

func TestProfileReturnsDesignerAndOrderedServices(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID, otherID := createUser(t, d), createUser(t, d)
	makeDesigner(t, d, userID)
	makeDesigner(t, d, otherID)
	insert := func(designerID uuid.UUID, name string, position int) {
		t.Helper()
		_, err := d.Bun().ExecContext(ctx,
			`INSERT INTO designer_services (id, designer_id, name, price, price_is_starting, position)
			 VALUES (?, ?, ?, 800, false, ?)`, uuid.Must(uuid.NewV7()), designerID, name, position)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert(userID, "染髮", 1)
	insert(userID, "剪髮", 0)
	insert(otherID, "別人的服務", 0)

	got, err := s.Profile(ctx, userID)
	if err != nil {
		t.Fatalf("Profile() error = %v", err)
	}
	if got.Designer.UserID != userID || got.Designer.DisplayName != "Amy" {
		t.Fatalf("Designer = %+v", got.Designer)
	}
	var names []string
	for _, item := range got.Services {
		names = append(names, item.Name)
	}
	if want := []string{"剪髮", "染髮"}; !slices.Equal(names, want) {
		t.Fatalf("services = %v, want %v", names, want)
	}
}

func TestProfileNotFound(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)
	makeDesigner(t, d, userID)

	for name, id := range map[string]uuid.UUID{"not a designer": createUser(t, d), "unknown id": uuid.Must(uuid.NewV7())} {
		if _, err := s.Profile(ctx, id); !errors.Is(err, ErrDesignerNotFound) {
			t.Fatalf("%s: Profile() error = %v, want ErrDesignerNotFound", name, err)
		}
	}

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, userID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Profile(ctx, userID); !errors.Is(err, ErrDesignerNotFound) {
		t.Fatalf("hidden: Profile() error = %v, want ErrDesignerNotFound", err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.UnhideUser(ctx, tx, userID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Profile(ctx, userID); err != nil {
		t.Fatalf("unhidden: Profile() error = %v", err)
	}
}

func TestActiveDesigner(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()

	d, err := s.ActiveDesigner(ctx, userID)
	if err != nil {
		t.Fatalf("ActiveDesigner() error = %v", err)
	}
	if d.UserID != userID || d.DisplayName != "Amy" {
		t.Errorf("ActiveDesigner() = %+v", d)
	}

	if err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, userID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ActiveDesigner(ctx, userID); !errors.Is(err, ErrNotDesigner) {
		t.Errorf("hidden designer: error = %v, want ErrNotDesigner", err)
	}
}

func TestActiveDesignerNotDesigner(t *testing.T) {
	s, d := newTestService(t)
	if _, err := s.ActiveDesigner(context.Background(), createUser(t, d)); !errors.Is(err, ErrNotDesigner) {
		t.Errorf("error = %v, want ErrNotDesigner", err)
	}
}

func TestDesignerIgnoresHiddenAt(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	userID := createUser(t, d)
	makeDesigner(t, d, userID)
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, userID) }); err != nil {
		t.Fatal(err)
	}

	got, err := s.Designer(ctx, userID)
	if err != nil {
		t.Fatalf("Designer() error = %v", err)
	}
	if got.UserID != userID || got.DisplayName != "Amy" || got.HiddenAt == nil {
		t.Errorf("Designer() = %+v", got)
	}
}

func TestDesignerNotFound(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()

	for name, id := range map[string]uuid.UUID{"not a designer": createUser(t, d), "unknown": uuid.Must(uuid.NewV7())} {
		if _, err := s.Designer(ctx, id); !errors.Is(err, ErrDesignerNotFound) {
			t.Errorf("%s: Designer() error = %v, want ErrDesignerNotFound", name, err)
		}
	}
}

func TestDesignersByID(t *testing.T) {
	s, d := newTestService(t)
	ctx := context.Background()
	a, b, hiding := createUser(t, d), createUser(t, d), createUser(t, d)
	for _, id := range []uuid.UUID{a, b, hiding} {
		makeDesigner(t, d, id)
	}
	if _, err := d.Bun().ExecContext(ctx, "UPDATE designers SET display_name = 'Bob' WHERE user_id = ?", b); err != nil {
		t.Fatal(err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, hiding) }); err != nil {
		t.Fatal(err)
	}

	got, err := s.DesignersByID(ctx, []uuid.UUID{a, b, hiding, a, uuid.Must(uuid.NewV7())})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d designers, want 3", len(got))
	}
	if got[a].DisplayName != "Amy" || got[b].DisplayName != "Bob" {
		t.Errorf("display names = %q, %q", got[a].DisplayName, got[b].DisplayName)
	}
	if got[hiding].HiddenAt == nil {
		t.Errorf("hidden designer should be returned with HiddenAt set")
	}
}

func TestDesignersByIDEmpty(t *testing.T) {
	s, _ := newTestService(t)
	got, err := s.DesignersByID(context.Background(), nil)
	if err != nil || len(got) != 0 {
		t.Errorf("DesignersByID(nil) = %v, %v", got, err)
	}
}

// lockActive 在自己的交易裡呼叫 LockActiveDesigner。
func lockActive(s *Service, userID uuid.UUID) (*Designer, error) {
	var d *Designer
	err := s.db.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		var err error
		d, err = s.LockActiveDesigner(ctx, tx, userID)
		return err
	})
	return d, err
}

func TestLockActiveDesigner(t *testing.T) {
	s, userID := newDesigner(t)

	d, err := lockActive(s, userID)
	if err != nil {
		t.Fatalf("LockActiveDesigner() error = %v", err)
	}
	if d.UserID != userID || d.DisplayName != "Amy" {
		t.Errorf("LockActiveDesigner() = %+v", d)
	}
}

func TestLockActiveDesignerRejects(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		setup func(t *testing.T, s *Service) uuid.UUID
		want  error
	}{
		"not a designer": {func(t *testing.T, s *Service) uuid.UUID { return createUser(t, s.db) }, ErrNotDesigner},
		"hidden": {func(t *testing.T, s *Service) uuid.UUID {
			userID := createUser(t, s.db)
			makeDesigner(t, s.db, userID)
			if _, err := s.db.Bun().ExecContext(ctx, "UPDATE designers SET hidden_at = now() WHERE user_id = ?", userID); err != nil {
				t.Fatal(err)
			}
			return userID
		}, ErrNotDesigner},
		// 只設帳號狀態、designers 沒隱藏：確認是看 auth 的刪除狀態，不只看 hidden_at。
		"pending deletion": {func(t *testing.T, s *Service) uuid.UUID {
			userID := createUser(t, s.db)
			makeDesigner(t, s.db, userID)
			if _, err := s.db.Bun().ExecContext(ctx,
				"UPDATE users SET deletion_requested_at = now(), deletion_scheduled_at = now() + interval '14 days' WHERE id = ?", userID); err != nil {
				t.Fatal(err)
			}
			return userID
		}, ErrNotDesigner},
		"no such user": {func(*testing.T, *Service) uuid.UUID { return uuid.Must(uuid.NewV7()) }, auth.ErrUnauthenticated},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newTestService(t)
			if _, err := lockActive(s, c.setup(t, s)); !errors.Is(err, c.want) {
				t.Fatalf("error = %v, want %v", err, c.want)
			}
		})
	}
}

// 帳號刪除流程鎖住 users 那一列時，LockActiveDesigner 要等它結束。
func TestLockActiveDesignerWaitsForAccountLock(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()
	tx, err := s.db.Bun().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, "SELECT 1 FROM users WHERE id = ? FOR UPDATE", userID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := lockActive(s, userID)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("LockActiveDesigner returned while the account was locked (error = %v)", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("LockActiveDesigner() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("LockActiveDesigner did not return after the account lock was released")
	}
}
