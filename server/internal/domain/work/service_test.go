package work

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

func newTestService(t *testing.T) (*Service, *db.DB, *fakeVideo) {
	t.Helper()
	d := dbtest.New(t)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeVideo{}
	return NewService(d, designer.NewService(d, auth.NewService(d, nil)), fake, inserter), d, fake
}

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

// newDesigner 建一位使用者並讓他成為設計師。
func newDesigner(t *testing.T, d *db.DB) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	userID := createUser(t, d)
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
	return userID
}

func newServiceItem(t *testing.T, d *db.DB, designerID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := d.Bun().ExecContext(context.Background(),
		"INSERT INTO designer_services (id, designer_id, name, price, price_is_starting, position) VALUES (?, ?, ?, 800, false, 0)", id, designerID, name)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func validCreate() CreateInput {
	return CreateInput{Description: "新作品", Tags: []string{"層次剪"}, CoverTimeMS: 1500, SizeBytes: 50 << 20}
}

func countRows(t *testing.T, d *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Bun().QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateSucceeds(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	designerID := newDesigner(t, d)
	serviceID := newServiceItem(t, d, designerID, "剪髮")

	in := CreateInput{
		Description: "  春季作品  ",
		Tags:        []string{"層次剪", "#新風格"},
		ServiceID:   &serviceID,
		CoverTimeMS: 2500,
		SizeBytes:   123456,
	}
	detail, uploadURL, err := s.Create(ctx, designerID, in)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if uploadURL != "https://upload.example.com/video-1" {
		t.Errorf("uploadURL = %q", uploadURL)
	}
	if want := []createCall{{SizeBytes: 123456, MaxDuration: MaxDuration}}; !reflect.DeepEqual(fake.created, want) {
		t.Errorf("CreateUpload calls = %+v, want %+v", fake.created, want)
	}

	w := detail.Work
	if w.Status != StatusProcessing || w.VideoID != "video-1" || w.DesignerID != designerID ||
		w.Description != "春季作品" || w.CoverTimeMS != 2500 || w.ServiceID == nil || *w.ServiceID != serviceID {
		t.Errorf("Work = %+v", w)
	}
	if detail.Service == nil || detail.Service.ID != serviceID || detail.Service.Name != "剪髮" {
		t.Errorf("Service = %+v", detail.Service)
	}
	if detail.Designer.UserID != designerID || detail.Designer.DisplayName != "Amy" {
		t.Errorf("Designer = %+v", detail.Designer)
	}

	// 層次剪是 migration 放入的標籤，新風格是這次新建的。
	var gotTags []string
	for _, tag := range detail.Tags {
		if tag.CategoryID != CategoryHair {
			t.Errorf("tag %q category = %q", tag.Name, tag.CategoryID)
		}
		gotTags = append(gotTags, tag.Name)
	}
	if want := []string{"層次剪", "新風格"}; !reflect.DeepEqual(gotTags, want) {
		t.Errorf("Detail.Tags = %v, want %v", gotTags, want)
	}

	var rows []struct {
		Name     string
		Position int
	}
	err = d.Bun().NewRaw(`SELECT t.name, wt.position FROM work_style_tags wt JOIN style_tags t ON t.id = wt.tag_id
		WHERE wt.work_id = ? ORDER BY wt.position`, w.ID).Scan(ctx, &rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Name != "層次剪" || rows[0].Position != 0 || rows[1].Name != "新風格" || rows[1].Position != 1 {
		t.Errorf("work_style_tags = %+v", rows)
	}
	if n := countRows(t, d, "SELECT count(*) FROM style_tags WHERE name = '層次剪'"); n != 1 {
		t.Errorf("層次剪 rows = %d, want 1 (existing tag reused)", n)
	}
	if n := countRows(t, d, "SELECT count(*) FROM style_tags WHERE name = '新風格' AND category_id = 'hair'"); n != 1 {
		t.Errorf("新風格 rows = %d, want 1", n)
	}
}

func TestCreateWithoutService(t *testing.T) {
	s, d, _ := newTestService(t)
	designerID := newDesigner(t, d)

	detail, _, err := s.Create(context.Background(), designerID, validCreate())
	if err != nil {
		t.Fatal(err)
	}
	if detail.Service != nil || detail.Work.ServiceID != nil {
		t.Errorf("Service = %+v, ServiceID = %v, want nil", detail.Service, detail.Work.ServiceID)
	}
}

func TestCreateValidationErrors(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*CreateInput)
		want   error
	}{
		{"description too long", func(in *CreateInput) { in.Description = strings.Repeat("字", 301) }, ErrInvalidDescription},
		{"no tags", func(in *CreateInput) { in.Tags = nil }, ErrInvalidTags},
		{"bad tag", func(in *CreateInput) { in.Tags = []string{"a b"} }, ErrInvalidTag},
		{"cover time", func(in *CreateInput) { in.CoverTimeMS = 120001 }, ErrInvalidCoverTime},
		{"size zero", func(in *CreateInput) { in.SizeBytes = 0 }, ErrVideoTooLarge},
		{"size over 1 GiB", func(in *CreateInput) { in.SizeBytes = 1<<30 + 1 }, ErrVideoTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, d, fake := newTestService(t)
			designerID := newDesigner(t, d)
			in := validCreate()
			tt.modify(&in)

			_, _, err := s.Create(context.Background(), designerID, in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if len(fake.created) != 0 {
				t.Errorf("CreateUpload was called %d times", len(fake.created))
			}
			if n := countRows(t, d, "SELECT count(*) FROM works"); n != 0 {
				t.Errorf("works rows = %d", n)
			}
		})
	}
}

func TestCreateNotDesigner(t *testing.T) {
	s, d, fake := newTestService(t)
	_, _, err := s.Create(context.Background(), createUser(t, d), validCreate())
	if !errors.Is(err, designer.ErrNotDesigner) {
		t.Fatalf("error = %v, want ErrNotDesigner", err)
	}
	if len(fake.created) != 0 {
		t.Errorf("CreateUpload was called")
	}
}

func TestCreateHiddenDesigner(t *testing.T) {
	s, d, fake := newTestService(t)
	designerID := newDesigner(t, d)
	if _, err := d.Bun().ExecContext(context.Background(), "UPDATE designers SET hidden_at = now() WHERE user_id = ?", designerID); err != nil {
		t.Fatal(err)
	}

	_, _, err := s.Create(context.Background(), designerID, validCreate())
	if !errors.Is(err, designer.ErrNotDesigner) {
		t.Fatalf("error = %v, want ErrNotDesigner", err)
	}
	if len(fake.created) != 0 {
		t.Errorf("CreateUpload was called")
	}
}

func TestCreateServiceNotOwned(t *testing.T) {
	s, d, fake := newTestService(t)
	designerID := newDesigner(t, d)
	otherServiceID := newServiceItem(t, d, newDesigner(t, d), "別人的服務")

	for name, id := range map[string]uuid.UUID{
		"someone else's": otherServiceID,
		"missing":        uuid.Must(uuid.NewV7()),
	} {
		t.Run(name, func(t *testing.T) {
			in := validCreate()
			in.ServiceID = &id
			_, _, err := s.Create(context.Background(), designerID, in)
			if !errors.Is(err, designer.ErrServiceNotFound) {
				t.Fatalf("error = %v, want ErrServiceNotFound", err)
			}
			if len(fake.created) != 0 {
				t.Errorf("CreateUpload was called")
			}
		})
	}
}

func TestCreateUploadFailureRollsBack(t *testing.T) {
	s, d, fake := newTestService(t)
	designerID := newDesigner(t, d)
	fake.createErr = errors.New("cloudflare down")
	in := validCreate()
	in.Tags = []string{"層次剪", "新風格"}

	_, _, err := s.Create(context.Background(), designerID, in)
	if !errors.Is(err, fake.createErr) {
		t.Fatalf("error = %v, want %v", err, fake.createErr)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works"); n != 0 {
		t.Errorf("works rows = %d, want 0", n)
	}
	if n := countRows(t, d, "SELECT count(*) FROM style_tags WHERE name = '新風格'"); n != 0 {
		t.Errorf("新風格 rows = %d, want 0 (tag creation rolled back)", n)
	}
}

func TestCreateConcurrentNewTag(t *testing.T) {
	s, d, _ := newTestService(t)
	a, b := newDesigner(t, d), newDesigner(t, d)
	in := validCreate()
	in.Tags = []string{"全新標籤"}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []uuid.UUID{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, errs[i] = s.Create(context.Background(), id, in)
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("Create #%d error = %v", i, err)
		}
	}
	if n := countRows(t, d, "SELECT count(*) FROM style_tags WHERE name = '全新標籤'"); n != 1 {
		t.Errorf("style_tags rows = %d, want 1", n)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works"); n != 2 {
		t.Errorf("works rows = %d, want 2", n)
	}
}

// 兩個交易用相反的順序建立同樣的新標籤，不能因為互相等待而 deadlock。
func TestCreateConcurrentNewTagsOppositeOrder(t *testing.T) {
	s, d, _ := newTestService(t)
	a, b := newDesigner(t, d), newDesigner(t, d)

	for round := range 20 {
		x, y := fmt.Sprintf("新甲%d", round), fmt.Sprintf("新乙%d", round)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, c := range []struct {
			designerID uuid.UUID
			tags       []string
		}{{a, []string{x, y}}, {b, []string{y, x}}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				in := validCreate()
				in.Tags = c.tags
				_, _, errs[i] = s.Create(context.Background(), c.designerID, in)
			}()
		}
		wg.Wait()

		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d: Create #%d error = %v", round, i, err)
			}
		}
		for _, name := range []string{x, y} {
			if n := countRows(t, d, "SELECT count(*) FROM style_tags WHERE name = ?", name); n != 1 {
				t.Fatalf("round %d: style_tags %q rows = %d, want 1", round, name, n)
			}
		}
	}
}

func TestCancelUpload(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	designerID := newDesigner(t, d)
	detail, _, err := s.Create(ctx, designerID, validCreate())
	if err != nil {
		t.Fatal(err)
	}

	if err := s.CancelUpload(ctx, designerID, detail.Work.ID); err != nil {
		t.Fatalf("CancelUpload() error = %v", err)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", detail.Work.ID); n != 0 {
		t.Errorf("work still exists")
	}
	if n := countRows(t, d, "SELECT count(*) FROM work_style_tags WHERE work_id = ?", detail.Work.ID); n != 0 {
		t.Errorf("work_style_tags rows = %d, want 0", n)
	}
	if want := []string{detail.Work.VideoID}; !reflect.DeepEqual(fake.deleted, want) {
		t.Errorf("Delete calls = %v, want %v", fake.deleted, want)
	}
}

func TestCancelUploadDeleteFailureStillDeletesWork(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	designerID := newDesigner(t, d)
	detail, _, err := s.Create(ctx, designerID, validCreate())
	if err != nil {
		t.Fatal(err)
	}
	fake.deleteErr = errors.New("cloudflare down")

	if err := s.CancelUpload(ctx, designerID, detail.Work.ID); err != nil {
		t.Fatalf("CancelUpload() error = %v, want nil", err)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", detail.Work.ID); n != 0 {
		t.Errorf("work still exists")
	}
	if len(fake.deleted) != 1 {
		t.Errorf("Delete calls = %v, want 1", fake.deleted)
	}
}

func TestCancelUploadPublishedWork(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	designerID := newDesigner(t, d)
	detail, _, err := s.Create(ctx, designerID, validCreate())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET status = 'published' WHERE id = ?", detail.Work.ID); err != nil {
		t.Fatal(err)
	}

	if err := s.CancelUpload(ctx, designerID, detail.Work.ID); !errors.Is(err, ErrWorkNotCancellable) {
		t.Fatalf("error = %v, want ErrWorkNotCancellable", err)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", detail.Work.ID); n != 1 {
		t.Errorf("work was deleted")
	}
	if len(fake.deleted) != 0 {
		t.Errorf("Delete was called")
	}
}

func TestCancelUploadNotFound(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	owner := newDesigner(t, d)
	detail, _, err := s.Create(ctx, owner, validCreate())
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct{ designerID, workID uuid.UUID }{
		"someone else's": {newDesigner(t, d), detail.Work.ID},
		"missing":        {owner, uuid.Must(uuid.NewV7())},
	} {
		t.Run(name, func(t *testing.T) {
			if err := s.CancelUpload(ctx, c.designerID, c.workID); !errors.Is(err, ErrWorkNotFound) {
				t.Fatalf("error = %v, want ErrWorkNotFound", err)
			}
		})
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", detail.Work.ID); n != 1 {
		t.Errorf("work was deleted")
	}
	if len(fake.deleted) != 0 {
		t.Errorf("Delete was called")
	}
}

// 標籤的搜尋靠正規化後的名稱相等，所以 migration 放入的標籤必須已經是正規化的形式。
func TestSeededStyleTagsAreNormalized(t *testing.T) {
	d := dbtest.New(t)
	var names []string
	if err := d.Bun().NewRaw("SELECT name FROM style_tags").Scan(context.Background(), &names); err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no seeded style tags")
	}
	for _, name := range names {
		got, err := normalizeTags([]string{name})
		if err != nil || !reflect.DeepEqual(got, []string{name}) {
			t.Errorf("normalizeTags(%q) = %v, %v; want unchanged", name, got, err)
		}
	}
}
