package work

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

type store struct {
	db *db.DB
}

// ensureTags 確保 hair 類別有 names 這些標籤，回傳和 names 同順序的標籤。
// 先 INSERT … ON CONFLICT DO NOTHING 再查，同時建立同一個新標籤的交易都會成功。
func (s *store) ensureTags(ctx context.Context, names []string) ([]StyleTag, error) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	// 依名稱排序後再插入：兩個交易用相反順序插入同樣的新標籤時，才不會互相等待而 deadlock。
	sorted := slices.Sorted(slices.Values(names))
	fresh := make([]StyleTag, len(sorted))
	for i, name := range sorted {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		fresh[i] = StyleTag{ID: id, CategoryID: CategoryHair, Name: name, CreatedAt: now}
	}
	if _, err := s.db.Conn(ctx).NewInsert().Model(&fresh).On("CONFLICT (category_id, name) DO NOTHING").Exec(ctx); err != nil {
		return nil, err
	}

	var found []StyleTag
	err := s.db.Conn(ctx).NewSelect().Model(&found).
		Where("category_id = ?", CategoryHair).
		Where("name IN (?)", bun.In(names)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]StyleTag, len(found))
	for _, tag := range found {
		byName[tag.Name] = tag
	}
	tags := make([]StyleTag, len(names))
	for i, name := range names {
		tag, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("work: style tag %q not found after insert", name)
		}
		tags[i] = tag
	}
	return tags, nil
}

// insertWork 新增作品和它的標籤關聯；標籤的 position 依 tags 的順序。
func (s *store) insertWork(ctx context.Context, w *Work, tags []StyleTag) error {
	if _, err := s.db.Conn(ctx).NewInsert().Model(w).Exec(ctx); err != nil {
		return err
	}
	links := make([]workStyleTag, len(tags))
	for i, tag := range tags {
		links[i] = workStyleTag{WorkID: w.ID, TagID: tag.ID, Position: i}
	}
	_, err := s.db.Conn(ctx).NewInsert().Model(&links).Exec(ctx)
	return err
}

// lockOwnWork 鎖住設計師自己的作品並回傳；不存在或不是自己的時回傳 ErrWorkNotFound。
// 必須在 RunInTx 裡呼叫。
func (s *store) lockOwnWork(ctx context.Context, designerID, workID uuid.UUID) (*Work, error) {
	w := new(Work)
	err := s.db.Conn(ctx).NewSelect().Model(w).
		Where("id = ?", workID).
		Where("designer_id = ?", designerID).
		For("UPDATE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkNotFound
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// deleteWork 刪除作品；標籤關聯隨外鍵一起刪除。
func (s *store) deleteWork(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.Conn(ctx).NewDelete().Model((*Work)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

// lockAwaitingVideo 鎖住影片 id 對應、還在等轉檔結果的作品（processing 且還沒填長度）並回傳；
// 沒有時回傳 nil。必須在 RunInTx 裡呼叫。
func (s *store) lockAwaitingVideo(ctx context.Context, videoID string) (*Work, error) {
	w := new(Work)
	err := s.db.Conn(ctx).NewSelect().Model(w).
		Where("video_id = ?", videoID).
		Where("status = ?", StatusProcessing).
		Where("duration_ms IS NULL").
		For("UPDATE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// setTranscoded 填入轉檔結果；作品仍是 processing，等審核工作發布。
func (s *store) setTranscoded(ctx context.Context, id uuid.UUID, durationMS, width, height, coverTimeMS int) error {
	_, err := s.db.Conn(ctx).NewUpdate().Model((*Work)(nil)).
		Set("duration_ms = ?", durationMS).
		Set("width = ?", width).
		Set("height = ?", height).
		Set("cover_time_ms = ?", coverTimeMS).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// failProcessing 把處理中的作品改成 failed；作品已經不是 processing 時回傳 false。
func (s *store) failProcessing(ctx context.Context, id uuid.UUID, reason FailureReason) (bool, error) {
	res, err := s.db.Conn(ctx).NewUpdate().Model((*Work)(nil)).
		Set("status = ?", StatusFailed).
		Set("failure_reason = ?", reason).
		Where("id = ?", id).
		Where("status = ?", StatusProcessing).
		Exec(ctx)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// publishProcessing 把處理中的作品改成 published；作品已經不是 processing 時不做事。
func (s *store) publishProcessing(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := s.db.Conn(ctx).NewUpdate().Model((*Work)(nil)).
		Set("status = ?", StatusPublished).
		Set("published_at = ?", now).
		Where("id = ?", id).
		Where("status = ?", StatusProcessing).
		Exec(ctx)
	return err
}

// workByID 回傳作品；不存在時回傳 nil。
func (s *store) workByID(ctx context.Context, id uuid.UUID) (*Work, error) {
	w := new(Work)
	err := s.db.Conn(ctx).NewSelect().Model(w).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// staleProcessing 回傳 createdBefore 之前建立、還在等轉檔結果（processing 且還沒填長度）的作品，由舊到新最多 limit 個。
func (s *store) staleProcessing(ctx context.Context, createdBefore time.Time, limit int) ([]Work, error) {
	var works []Work
	err := s.db.Conn(ctx).NewSelect().Model(&works).
		Where("status = ?", StatusProcessing).
		Where("duration_ms IS NULL").
		Where("created_at <= ?", createdBefore).
		OrderExpr("created_at ASC, id ASC").
		Limit(int64(limit)).
		Scan(ctx)
	return works, err
}
