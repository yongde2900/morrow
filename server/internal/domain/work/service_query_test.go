package work

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

// insertWorkRow 新增一支指定狀態的作品；published 的作品會有 published_at。
func insertWorkRow(t *testing.T, d *db.DB, designerID uuid.UUID, status string, createdAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := d.Bun().ExecContext(context.Background(),
		`INSERT INTO works (id, designer_id, video_id, status, cover_time_ms, created_at, published_at,
			failure_reason, hidden_reason)
		 VALUES (?, ?, ?, ?, 0, ?, CASE WHEN ? = 'published' THEN ?::timestamptz END,
			CASE WHEN ? = 'failed' THEN 'transcode_failed' END, CASE WHEN ? = 'hidden' THEN 'spam' END)`,
		id, designerID, "v-"+id.String(), status, createdAt, status, createdAt, status, status)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func tagWork(t *testing.T, d *db.DB, workID uuid.UUID, names ...string) {
	t.Helper()
	for _, name := range names {
		_, err := d.Bun().ExecContext(context.Background(),
			`INSERT INTO style_tags (id, category_id, name) VALUES (?, 'hair', ?) ON CONFLICT DO NOTHING`, uuid.Must(uuid.NewV7()), name)
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.Bun().ExecContext(context.Background(),
			`UPDATE works SET tag_ids = tag_ids || (SELECT id FROM style_tags WHERE category_id = 'hair' AND name = ?)
			 WHERE id = ?`, name, workID)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func workIDs(p *Page) []uuid.UUID {
	ids := make([]uuid.UUID, len(p.Items))
	for i, it := range p.Items {
		ids[i] = it.Work.ID
	}
	return ids
}

func TestListMinePaginatesNewestFirst(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	base := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	var all []uuid.UUID // 由舊到新
	for i := 0; i < 35; i++ {
		all = append(all, insertWorkRow(t, d, me, "published", base.Add(time.Duration(i)*time.Second)))
	}

	first, err := s.ListMine(ctx, me, FilterAll, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 30 || first.NextCursor == "" {
		t.Fatalf("first page = %d items, cursor %q", len(first.Items), first.NextCursor)
	}
	if first.Items[0].Work.ID != all[34] || first.Items[29].Work.ID != all[5] {
		t.Errorf("first page order wrong: %v ... %v", first.Items[0].Work.ID, first.Items[29].Work.ID)
	}
	if first.Items[0].Designer.UserID != me {
		t.Errorf("Designer = %+v", first.Items[0].Designer)
	}

	second, err := s.ListMine(ctx, me, FilterAll, first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 5 || second.NextCursor != "" {
		t.Fatalf("second page = %d items, cursor %q", len(second.Items), second.NextCursor)
	}
	if second.Items[0].Work.ID != all[4] || second.Items[4].Work.ID != all[0] {
		t.Errorf("second page order wrong")
	}
}

func TestListMineExactlyOnePageHasNoCursor(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	base := time.Now().UTC().Truncate(time.Microsecond)
	for i := 0; i < pageSize; i++ {
		insertWorkRow(t, d, me, "published", base.Add(time.Duration(i)*time.Second))
	}
	p, err := s.ListMine(context.Background(), me, FilterAll, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != pageSize || p.NextCursor != "" {
		t.Fatalf("page = %d items, cursor %q", len(p.Items), p.NextCursor)
	}
}

func TestListMineTiedCreatedAtOrdersByIDWithoutGaps(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	at := time.Now().UTC().Truncate(time.Microsecond)
	want := map[uuid.UUID]bool{}
	for i := 0; i < 32; i++ {
		want[insertWorkRow(t, d, me, "published", at)] = true
	}

	first, err := s.ListMine(ctx, me, FilterAll, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ListMine(ctx, me, FilterAll, first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	ids := append(workIDs(first), workIDs(second)...)
	if len(ids) != 32 {
		t.Fatalf("got %d works, want 32", len(ids))
	}
	for i, id := range ids {
		if !want[id] {
			t.Errorf("unexpected or duplicate work %v", id)
		}
		delete(want, id)
		if i > 0 && strings.Compare(ids[i-1].String(), id.String()) <= 0 {
			t.Errorf("ids[%d] not in descending id order", i)
		}
	}
}

func TestListMineIncludesAllStatusesButNotOthers(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC().Truncate(time.Microsecond)
	want := map[string]uuid.UUID{}
	for i, status := range []string{"processing", "failed", "published", "hidden"} {
		want[status] = insertWorkRow(t, d, me, status, now.Add(time.Duration(i)*time.Second))
	}
	insertWorkRow(t, d, other, "published", now)

	p, err := s.ListMine(ctx, me, FilterAll, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]uuid.UUID{}
	for _, it := range p.Items {
		got[string(it.Work.Status)] = it.Work.ID
	}
	if !reflect.DeepEqual(got, want) || len(p.Items) != 4 {
		t.Errorf("statuses = %v, want %v", got, want)
	}
}

func TestListMineNonDesignerIsEmpty(t *testing.T) {
	s, d, _ := newTestService(t)
	p, err := s.ListMine(context.Background(), createUser(t, d), FilterAll, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 0 || p.NextCursor != "" {
		t.Errorf("page = %+v", p)
	}
}

func TestListRejectsBadCursor(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	for _, cursor := range []string{"???", "MTIz"} {
		if _, err := s.ListMine(context.Background(), me, FilterAll, cursor); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("ListMine(%q) error = %v", cursor, err)
		}
		if _, err := s.ListPublished(context.Background(), me, cursor); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("ListPublished(%q) error = %v", cursor, err)
		}
	}
}

func TestListPublishedOnlyShowsVisiblePublished(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, status := range []string{"processing", "failed", "hidden"} {
		insertWorkRow(t, d, me, status, now)
	}
	visible := insertWorkRow(t, d, me, "published", now)
	hiddenOwner := insertWorkRow(t, d, me, "published", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", hiddenOwner); err != nil {
		t.Fatal(err)
	}

	p, err := s.ListPublished(ctx, me, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := workIDs(p); !reflect.DeepEqual(got, []uuid.UUID{visible}) {
		t.Errorf("ids = %v, want [%v]", got, visible)
	}
}

func TestListFillsTagsAndServices(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	serviceID := newServiceItem(t, d, me, "剪髮")
	now := time.Now().UTC().Truncate(time.Microsecond)
	a := insertWorkRow(t, d, me, "published", now)
	b := insertWorkRow(t, d, me, "published", now.Add(-time.Second))
	tagWork(t, d, a, "層次剪", "韓系")
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET service_id = ? WHERE id = ?", serviceID, a); err != nil {
		t.Fatal(err)
	}

	p, err := s.ListPublished(ctx, me, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 2 || p.Items[0].Work.ID != a || p.Items[1].Work.ID != b {
		t.Fatalf("items = %v", workIDs(p))
	}
	var names []string
	for _, tag := range p.Items[0].Tags {
		names = append(names, tag.Name)
	}
	if !reflect.DeepEqual(names, []string{"層次剪", "韓系"}) {
		t.Errorf("tags = %v", names)
	}
	if p.Items[0].Service == nil || p.Items[0].Service.ID != serviceID {
		t.Errorf("Service = %+v", p.Items[0].Service)
	}
	if p.Items[1].Service != nil || len(p.Items[1].Tags) != 0 {
		t.Errorf("second item = %+v", p.Items[1])
	}
}

func TestGetPublishedWorkWithRelations(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	serviceID := newServiceItem(t, d, me, "染髮")
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())
	tagWork(t, d, id, "奶茶棕", "霧感", "挑染")
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET service_id = ? WHERE id = ?", serviceID, id); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, id, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tag := range got.Tags {
		names = append(names, tag.Name)
	}
	if !reflect.DeepEqual(names, []string{"奶茶棕", "霧感", "挑染"}) {
		t.Errorf("tags = %v", names)
	}
	if got.Service == nil || got.Service.Name != "染髮" || got.Designer.UserID != me || got.Work.ID != id {
		t.Errorf("Detail = %+v", got)
	}

	// 服務被刪掉後 service_id 變 NULL。
	if _, err := d.Bun().ExecContext(ctx, "DELETE FROM designer_services WHERE id = ?", serviceID); err != nil {
		t.Fatal(err)
	}
	got, err = s.Get(ctx, id, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Service != nil || got.Work.ServiceID != nil {
		t.Errorf("after service delete: Service = %+v, ServiceID = %v", got.Service, got.Work.ServiceID)
	}
}

func TestGetHidesEverythingButVisiblePublished(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	now := time.Now().UTC()
	ids := map[string]uuid.UUID{"unknown": uuid.Must(uuid.NewV7())}
	for _, status := range []string{"processing", "hidden", "failed"} {
		ids[status] = insertWorkRow(t, d, me, status, now)
	}
	ids["owner hidden"] = insertWorkRow(t, d, me, "published", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", ids["owner hidden"]); err != nil {
		t.Fatal(err)
	}

	for name, id := range ids {
		if _, err := s.Get(ctx, id, uuid.Nil); !errors.Is(err, ErrWorkNotFound) {
			t.Errorf("%s: Get() error = %v, want ErrWorkNotFound", name, err)
		}
	}
}

func TestGetShowsHiddenWorkToItsDesignerOnly(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	hidden := insertWorkRow(t, d, me, "hidden", now)
	processing := insertWorkRow(t, d, me, "processing", now)
	ownerHidden := insertWorkRow(t, d, me, "hidden", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", ownerHidden); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, hidden, me)
	if err != nil || got.Work.ID != hidden || got.Work.Status != StatusHidden {
		t.Fatalf("Get(hidden, designer) = %+v, %v", got, err)
	}
	for name, c := range map[string]struct{ id, viewer uuid.UUID }{
		"hidden, other designer": {hidden, other},
		"processing, designer":   {processing, me},
		"owner hidden, designer": {ownerHidden, me},
	} {
		if _, err := s.Get(ctx, c.id, c.viewer); !errors.Is(err, ErrWorkNotFound) {
			t.Errorf("%s: Get() error = %v, want ErrWorkNotFound", name, err)
		}
	}
}

func TestMediaURLs(t *testing.T) {
	s, _, _ := newTestService(t)
	now := time.Unix(1_800_000_000, 0)
	exp := now.Add(6 * time.Hour).Unix()
	for _, tt := range []struct {
		status          Status
		cover, playback string
	}{
		{StatusPublished, "https://video.example.com/v1/thumbnails/thumbnail.jpg?time=1s", "https://video.example.com/v1/manifest.m3u8"},
		{StatusHidden, fmt.Sprintf("https://video.example.com/signed/v1/thumbnails/thumbnail.jpg?time=1500ms&exp=%d", exp), fmt.Sprintf("https://video.example.com/signed/v1/manifest.m3u8?exp=%d", exp)},
		{StatusProcessing, "", ""},
		{StatusFailed, "", ""},
	} {
		cover, playback := s.MediaURLs(&Work{Status: tt.status, VideoID: "v1", CoverTimeMS: 1500}, now)
		if cover != tt.cover || playback != tt.playback {
			t.Errorf("%s: MediaURLs() = %q, %q; want %q, %q", tt.status, cover, playback, tt.cover, tt.playback)
		}
	}
}

// suggestions 把結果攤成 "名稱:數量" 方便比較。
func suggestions(got []TagSuggestion) []string {
	out := make([]string, len(got))
	for i, g := range got {
		out[i] = fmt.Sprintf("%s:%d", g.Tag.Name, g.WorkCount)
	}
	return out
}

func TestSearchTagsEmptyQueryOrdersByWorkCountThenName(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	now := time.Now().UTC()
	// 清掉 migration 放入的標籤，結果才好預期。
	if _, err := d.Bun().ExecContext(ctx, "DELETE FROM style_tags"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		tagWork(t, d, insertWorkRow(t, d, me, "published", now), "bbb", "ccc")
	}
	tagWork(t, d, insertWorkRow(t, d, me, "published", now), "aaa", "bbb")
	tagWork(t, d, insertWorkRow(t, d, me, "published", now), "ddd")
	// 不算：沒發布、隱藏帳號。
	tagWork(t, d, insertWorkRow(t, d, me, "processing", now), "ddd", "zzz")
	owner := insertWorkRow(t, d, me, "published", now)
	tagWork(t, d, owner, "ddd", "zzz")
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", owner); err != nil {
		t.Fatal(err)
	}

	// 不算：設計師自己下架。
	unlisted := insertWorkRow(t, d, me, "published", now)
	tagWork(t, d, unlisted, "ddd", "zzz")
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET unlisted_at = now() WHERE id = ?", unlisted); err != nil {
		t.Fatal(err)
	}

	got, err := s.SearchTags(ctx, CategoryHair, "  ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"bbb:3", "ccc:2", "aaa:1", "ddd:1", "zzz:0"}
	if !reflect.DeepEqual(suggestions(got), want) {
		t.Errorf("SearchTags() = %v, want %v", suggestions(got), want)
	}
}

func TestSearchTagsMatchesContainedTextPrefixFirst(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	now := time.Now().UTC()
	tagWork(t, d, insertWorkRow(t, d, me, "published", now), "層次剪", "剪影")
	tagWork(t, d, insertWorkRow(t, d, me, "published", now), "層次剪")

	got, err := s.SearchTags(ctx, CategoryHair, "剪")
	if err != nil {
		t.Fatal(err)
	}
	// 剪影以「剪」開頭排前面，即使層次剪的作品比較多。
	want := []string{"剪影:1", "層次剪:2"}
	if !reflect.DeepEqual(suggestions(got), want) {
		t.Errorf("SearchTags(剪) = %v, want %v", suggestions(got), want)
	}
}

func TestSearchTagsNormalizesQuery(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	tagWork(t, d, insertWorkRow(t, d, newDesigner(t, d), "published", time.Now().UTC()), "korean")

	got, err := s.SearchTags(ctx, CategoryHair, "#ＫＯＲＥＡＮ")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(suggestions(got), []string{"korean:1"}) {
		t.Errorf("SearchTags() = %v", suggestions(got))
	}
}

func TestSearchTagsTreatsWildcardsAsPlainCharacters(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	tagWork(t, d, insertWorkRow(t, d, me, "published", time.Now().UTC()), "100%", "a_b", "axb")

	for q, want := range map[string][]string{"%": {"100%:1"}, "_": {"a_b:1"}} {
		got, err := s.SearchTags(ctx, CategoryHair, q)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(suggestions(got), want) {
			t.Errorf("SearchTags(%q) = %v, want %v", q, suggestions(got), want)
		}
	}
}

func TestSearchTagsReturnsAtMost20(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	names := make([]string, 25)
	for i := range names {
		names[i] = fmt.Sprintf("tag%02d", i)
	}
	tagWork(t, d, insertWorkRow(t, d, me, "published", time.Now().UTC()), names...)

	got, err := s.SearchTags(ctx, CategoryHair, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 20 {
		t.Errorf("len = %d, want 20", len(got))
	}
}

func TestUnlistedWorkIsOnlyVisibleToItsDesigner(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	id := insertWorkRow(t, d, me, "published", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET unlisted_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Get(ctx, id, other); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("Get(other) error = %v, want ErrWorkNotFound", err)
	}
	got, err := s.Get(ctx, id, me)
	if err != nil {
		t.Fatalf("Get(designer) error = %v", err)
	}
	if cover, playback := s.MediaURLs(&got.Work, now); !strings.Contains(cover, "/signed/") || !strings.Contains(playback, "/signed/") {
		t.Errorf("MediaURLs(unlisted) = %q, %q; want signed URLs", cover, playback)
	}
	if page, err := s.ListPublished(ctx, me, ""); err != nil || len(page.Items) != 0 {
		t.Errorf("ListPublished() = %v, %v; want no items", page, err)
	}
	if page, err := s.Feed(ctx, ""); err != nil || len(page.Items) != 0 {
		t.Errorf("Feed() = %v, %v; want no items", page, err)
	}
	if err := s.SyncVisibility(ctx, id); err != nil {
		t.Fatal(err)
	}
	if last := fake.setPublic[len(fake.setPublic)-1]; last.Public {
		t.Errorf("SyncVisibility set public = true for an unlisted work")
	}
}

// setWork 直接改一支作品的欄位，測試用。
func setWork(t *testing.T, d *db.DB, id uuid.UUID, set string) {
	t.Helper()
	if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET "+set+" WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
}

func TestListsPutPinnedWorksFirstOnTheFirstPageOnly(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	base := time.Now().UTC().Add(-time.Hour)
	// 33 支：最舊的兩支置頂，其餘 31 支沒置頂。第一頁 = 2 支置頂 + 最新的 30 支；第二頁 = 最舊的那支沒置頂的（works[2]）。
	var works []uuid.UUID
	for i := 0; i < pageSize+3; i++ {
		works = append(works, insertWorkRow(t, d, me, "published", base.Add(time.Duration(i)*time.Second)))
	}
	setWork(t, d, works[0], "pinned_at = now() - interval '1 minute'")
	setWork(t, d, works[1], "pinned_at = now()") // 後置頂的排前面

	for name, list := range map[string]func(cursor string) (*Page, error){
		"mine":      func(c string) (*Page, error) { return s.ListMine(ctx, me, FilterAll, c) },
		"published": func(c string) (*Page, error) { return s.ListPublished(ctx, me, c) },
	} {
		first, err := list("")
		if err != nil {
			t.Fatal(err)
		}
		got := workIDs(first)
		if len(got) != pageSize+2 || got[0] != works[1] || got[1] != works[0] || got[2] != works[len(works)-1] || first.NextCursor == "" {
			t.Fatalf("%s first page = %v (next %q)", name, got, first.NextCursor)
		}
		second, err := list(first.NextCursor)
		if err != nil {
			t.Fatal(err)
		}
		if got := workIDs(second); len(got) != 1 || got[0] != works[2] || second.NextCursor != "" {
			t.Fatalf("%s second page = %v (next %q), want only %v", name, got, second.NextCursor, works[2])
		}
	}
}

func TestListMineFilters(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	now := time.Now().UTC()
	public := insertWorkRow(t, d, me, "published", now)
	unlisted := insertWorkRow(t, d, me, "published", now.Add(time.Second))
	setWork(t, d, unlisted, "unlisted_at = now()")
	hidden := insertWorkRow(t, d, me, "hidden", now.Add(2*time.Second))
	processing := insertWorkRow(t, d, me, "processing", now.Add(3*time.Second))
	pinned := insertWorkRow(t, d, me, "published", now.Add(-time.Second))
	setWork(t, d, pinned, "pinned_at = now()")
	ownerHidden := insertWorkRow(t, d, me, "published", now.Add(4*time.Second))
	setWork(t, d, ownerHidden, "owner_hidden_at = now()")

	for filter, want := range map[MyWorkFilter][]uuid.UUID{
		FilterAll:       {pinned, ownerHidden, processing, hidden, unlisted, public},
		FilterPublished: {pinned, public},
		FilterUnlisted:  {unlisted},
		FilterHidden:    {hidden},
	} {
		page, err := s.ListMine(ctx, me, filter, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := workIDs(page); !slices.Equal(got, want) {
			t.Errorf("filter %q = %v, want %v", filter, got, want)
		}
	}
	if _, err := s.ListMine(ctx, me, "bogus", ""); !errors.Is(err, ErrInvalidFilter) {
		t.Errorf("bogus filter error = %v, want ErrInvalidFilter", err)
	}
}

func TestDraftsAreOnlyForTheirDesigner(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC().Truncate(time.Microsecond)
	draft := insertWorkRow(t, d, me, "draft", now)
	published := insertWorkRow(t, d, me, "published", now.Add(-time.Second))

	for filter, want := range map[MyWorkFilter][]uuid.UUID{
		FilterDraft:     {draft},
		FilterPublished: {published},
		FilterAll:       {draft, published},
	} {
		page, err := s.ListMine(ctx, me, filter, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := workIDs(page); !slices.Equal(got, want) {
			t.Errorf("filter %q = %v, want %v", filter, got, want)
		}
	}
	if got, err := s.Get(ctx, draft, me); err != nil || got.Work.ID != draft {
		t.Errorf("Get(draft, owner) = %+v, %v", got, err)
	}
	if _, err := s.Get(ctx, draft, other); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("Get(draft, other) error = %v, want ErrWorkNotFound", err)
	}
	for name, list := range map[string]func() (*Page, error){
		"ListPublished": func() (*Page, error) { return s.ListPublished(ctx, me, "") },
		"Feed":          func() (*Page, error) { return s.Feed(ctx, "") },
	} {
		p, err := list()
		if err != nil {
			t.Fatal(err)
		}
		if got := workIDs(p); !slices.Equal(got, []uuid.UUID{published}) {
			t.Errorf("%s = %v, want [%v]", name, got, published)
		}
	}
}

func TestMediaURLsOfADraftAreSigned(t *testing.T) {
	s, _, _ := newTestService(t)
	now := time.Unix(1_800_000_000, 0)
	exp := now.Add(6 * time.Hour).Unix()
	cover, playback := s.MediaURLs(&Work{Status: StatusDraft, VideoID: "v1", CoverTimeMS: 1500}, now)
	wantCover := fmt.Sprintf("https://video.example.com/signed/v1/thumbnails/thumbnail.jpg?time=1500ms&exp=%d", exp)
	wantPlayback := fmt.Sprintf("https://video.example.com/signed/v1/manifest.m3u8?exp=%d", exp)
	if cover != wantCover || playback != wantPlayback {
		t.Errorf("MediaURLs() = %q, %q; want %q, %q", cover, playback, wantCover, wantPlayback)
	}
}
