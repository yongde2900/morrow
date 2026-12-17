package work

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Feed 回傳所有設計師已發布、沒有被隱藏帳號遮住的作品，最近發布的在前。
// cursor 空字串表示第一頁，格式不對時回傳 ErrInvalidCursor。
// 游標的時間欄位是 published_at，和 ListMine 的 created_at 不同。
func (s *Service) Feed(ctx context.Context, cursor string) (*Page, error) {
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
	works, err := s.store.feedWorks(ctx, cursor != "", before, beforeID, pageSize+1)
	if err != nil {
		return nil, err
	}
	page := &Page{Items: []Detail{}}
	if len(works) > pageSize {
		works = works[:pageSize]
		last := works[pageSize-1]
		page.NextCursor = encodeCursor(*last.PublishedAt, last.ID)
	}
	if len(works) == 0 {
		return page, nil
	}
	seen := map[uuid.UUID]bool{}
	var designerIDs []uuid.UUID
	for _, w := range works {
		if !seen[w.DesignerID] {
			seen[w.DesignerID] = true
			designerIDs = append(designerIDs, w.DesignerID)
		}
	}
	designers, err := s.designer.DesignersByID(ctx, designerIDs)
	if err != nil {
		return nil, err
	}
	if page.Items, err = s.details(ctx, works, designers); err != nil {
		return nil, err
	}
	return page, nil
}
