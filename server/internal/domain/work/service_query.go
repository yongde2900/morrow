package work

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/apperr"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

const (
	pageSize       = 30
	maxTagSuggests = 20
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

// ListMine 回傳設計師自己的作品（四種狀態都有），新的在前。
// 不檢查是不是設計師，不是設計師就是空清單。cursor 空字串表示第一頁，格式不對時回傳 ErrInvalidCursor。
func (s *Service) ListMine(ctx context.Context, designerID uuid.UUID, cursor string) (*Page, error) {
	return s.listPage(ctx, designerID, cursor, false)
}

// ListPublished 回傳設計師已發布、沒有被隱藏帳號遮住的作品，新的在前。
func (s *Service) ListPublished(ctx context.Context, designerID uuid.UUID, cursor string) (*Page, error) {
	return s.listPage(ctx, designerID, cursor, true)
}

func (s *Service) listPage(ctx context.Context, designerID uuid.UUID, cursor string, publishedOnly bool) (*Page, error) {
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
	works, err := s.store.listWorks(ctx, designerID, publishedOnly, cursor != "", before, beforeID, pageSize+1)
	if err != nil {
		return nil, err
	}
	page := &Page{Items: []Detail{}}
	if len(works) > pageSize {
		works = works[:pageSize]
		last := works[pageSize-1]
		page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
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

// Get 回傳已發布、沒有被隱藏帳號遮住的作品；其他情況回傳 ErrWorkNotFound。
func (s *Service) Get(ctx context.Context, workID uuid.UUID) (*Detail, error) {
	w, err := s.store.publishedWork(ctx, workID)
	if err != nil {
		return nil, err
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

// PlaybackURL 回傳影片的播放網址；handler 只在作品已發布時使用。
func (s *Service) PlaybackURL(videoID string) string {
	return s.video.PlaybackURL(videoID)
}

// ThumbnailURL 回傳影片在 at 的縮圖網址；handler 只在作品已發布時使用。
func (s *Service) ThumbnailURL(videoID string, at time.Duration) string {
	return s.video.ThumbnailURL(videoID, at)
}
