package work

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/apperr"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

const (
	pageSize       = 30
	maxTagSuggests = 20
	signedURLTTL   = 6 * time.Hour // 簽章網址的有效期限；上限是 24 小時
)

// ErrInvalidCursor 是分頁游標格式不對。
var ErrInvalidCursor = apperr.New("INVALID_CURSOR", http.StatusUnprocessableEntity, "分頁參數不正確")

// Page 是一頁作品；沒有下一頁時 NextCursor 是空字串。
type Page struct {
	Items      []Detail
	NextCursor string
}

// TagSuggestion 是搜尋標籤的一筆結果；WorkCount 只算已發布且沒隱藏的作品。
type TagSuggestion struct {
	Tag       StyleTag
	WorkCount int
}

// MyWorkFilter 是作品管理頁的篩選。
type MyWorkFilter string

const (
	FilterAll       MyWorkFilter = ""
	FilterPublished MyWorkFilter = "published" // 顧客看得到的
	FilterUnlisted  MyWorkFilter = "unlisted"  // 自己下架的
	FilterHidden    MyWorkFilter = "hidden"    // 被管理員下架的
	FilterDraft     MyWorkFilter = "draft"     // 草稿
)

// filterWhere 回傳篩選條件：FilterAll 不篩；FilterPublished 是顧客看得到的（publicWorks）；
// FilterUnlisted 是已發布但自己下架的；FilterHidden 是被管理員下架的；FilterDraft 是草稿。
func filterWhere(f MyWorkFilter) (func(*bun.SelectQuery) *bun.SelectQuery, error) {
	switch f {
	case FilterAll:
		return func(q *bun.SelectQuery) *bun.SelectQuery { return q }, nil
	case FilterPublished:
		return publicWorks, nil
	case FilterUnlisted:
		return func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Where("status = ?", StatusPublished).Where("unlisted_at IS NOT NULL")
		}, nil
	case FilterHidden:
		return func(q *bun.SelectQuery) *bun.SelectQuery { return q.Where("status = ?", StatusHidden) }, nil
	case FilterDraft:
		return func(q *bun.SelectQuery) *bun.SelectQuery { return q.Where("status = ?", StatusDraft) }, nil
	default:
		return nil, ErrInvalidFilter
	}
}

// ListMine 回傳設計師自己的作品（filter 為空時四種狀態都有）；第一頁先放全部置頂的，再接沒置頂的，新的在前。
// 不檢查是不是設計師，不是設計師就是空清單。cursor 空字串表示第一頁，格式不對時回傳 ErrInvalidCursor，
// 不認識的 filter 回傳 ErrInvalidFilter。
func (s *Service) ListMine(ctx context.Context, designerID uuid.UUID, filter MyWorkFilter, cursor string) (*Page, error) {
	where, err := filterWhere(filter)
	if err != nil {
		return nil, err
	}
	return s.listPage(ctx, designerID, cursor, where)
}

// ListPublished 回傳設計師已發布、沒有被隱藏帳號遮住的作品；排序同 ListMine。
func (s *Service) ListPublished(ctx context.Context, designerID uuid.UUID, cursor string) (*Page, error) {
	return s.listPage(ctx, designerID, cursor, publicWorks)
}

func (s *Service) listPage(ctx context.Context, designerID uuid.UUID, cursor string, where func(*bun.SelectQuery) *bun.SelectQuery) (*Page, error) {
	var (
		before   time.Time
		beforeID uuid.UUID
		err      error
	)
	if cursor != "" {
		if before, beforeID, err = decodeCursor(cursor); err != nil {
			return nil, ErrInvalidCursor
		}
	}
	works, err := s.store.listWorks(ctx, designerID, where, cursor != "", before, beforeID, pageSize+1)
	if err != nil {
		return nil, err
	}
	var pinned []Work
	if cursor == "" {
		if pinned, err = s.store.pinnedWorks(ctx, designerID, where); err != nil {
			return nil, err
		}
	}
	page := &Page{Items: []Detail{}}
	if len(works) > pageSize {
		works = works[:pageSize]
		last := works[pageSize-1]
		page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	works = append(pinned, works...)
	if len(works) == 0 {
		return page, nil
	}
	// 同一頁都是同一位設計師。
	d, err := s.designer.Designer(ctx, designerID)
	if err != nil {
		return nil, err
	}
	if page.Items, err = s.details(ctx, works, map[uuid.UUID]designer.Designer{designerID: *d}); err != nil {
		return nil, err
	}
	return page, nil
}

// Get 回傳 viewerID 看得到的作品：別人只看得到公開的作品（已發布、沒被設計師下架、帳號不是刪除中）；
// 設計師本人另外看得到自己已下架和被管理員下架的作品。帳號刪除中（owner_hidden_at）的作品誰都看不到。
// 其他情況回傳 ErrWorkNotFound。
func (s *Service) Get(ctx context.Context, workID, viewerID uuid.UUID) (*Detail, error) {
	w, err := s.store.workByID(ctx, workID)
	if err != nil {
		return nil, err
	}
	if w == nil || !visibleTo(w, viewerID) {
		return nil, ErrWorkNotFound
	}
	d, err := s.designer.Designer(ctx, w.DesignerID)
	if err != nil {
		return nil, err
	}
	details, err := s.details(ctx, []Work{*w}, map[uuid.UUID]designer.Designer{w.DesignerID: *d})
	if err != nil {
		return nil, err
	}
	return &details[0], nil
}

func visibleTo(w *Work, viewerID uuid.UUID) bool {
	if w.OwnerHiddenAt != nil {
		return false
	}
	if w.DesignerID == viewerID {
		return w.Status == StatusPublished || w.Status == StatusHidden || w.Status == StatusDraft
	}
	return w.Public()
}

// SearchTags 回傳 category 類別裡名稱含 q 的標籤，最多 20 個。
// q 先照標籤的規則正規化；空白時回傳全部，依作品數由多到少、同數量依名稱排；
// 有 q 時名稱以 q 開頭的排前面。
func (s *Service) SearchTags(ctx context.Context, category, q string) ([]TagSuggestion, error) {
	return s.store.searchTags(ctx, category, normalizeTagQuery(q), maxTagSuggests)
}

// details 組出 works 的標籤、服務；designers 是已經取得的設計師。
func (s *Service) details(ctx context.Context, works []Work, designers map[uuid.UUID]designer.Designer) ([]Detail, error) {
	var tagIDs, serviceIDs []uuid.UUID
	for _, w := range works {
		tagIDs = append(tagIDs, w.TagIDs...)
		if w.ServiceID != nil {
			serviceIDs = append(serviceIDs, *w.ServiceID)
		}
	}
	tags, err := s.store.tagsByID(ctx, tagIDs)
	if err != nil {
		return nil, err
	}
	services, err := s.designer.ServiceItemsByID(ctx, serviceIDs)
	if err != nil {
		return nil, err
	}
	out := make([]Detail, len(works))
	for i, w := range works {
		d := Detail{Work: w, Tags: make([]StyleTag, 0, len(w.TagIDs)), Designer: designers[w.DesignerID]}
		for _, id := range w.TagIDs {
			if tag, ok := tags[id]; ok {
				d.Tags = append(d.Tags, tag)
			}
		}
		if w.ServiceID != nil {
			if item, ok := services[*w.ServiceID]; ok {
				d.Service = &item
			}
		}
		out[i] = d
	}
	return out, nil
}

// MediaURLs 回傳作品的封面和播放網址：公開的作品用公開網址；已下架、被管理員下架或草稿用 signedURLTTL 後失效的
// 簽章網址（只能給設計師本人，由呼叫者負責）；其他狀態沒有可播的影片，回傳空字串。
func (s *Service) MediaURLs(w *Work, now time.Time) (cover, playback string) {
	at := time.Duration(w.CoverTimeMS) * time.Millisecond
	switch {
	case w.Public():
		return s.video.ThumbnailURL(w.VideoID, at), s.video.PlaybackURL(w.VideoID)
	case w.Status == StatusPublished || w.Status == StatusHidden || w.Status == StatusDraft:
		exp := now.Add(signedURLTTL)
		return s.video.SignedThumbnailURL(w.VideoID, at, exp), s.video.SignedPlaybackURL(w.VideoID, exp)
	default:
		return "", ""
	}
}
