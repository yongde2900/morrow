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
)

type store struct{ db bun.IDB }

type txStore struct {
	store
	tx bun.Tx
}

func (s *store) withTx(tx bun.Tx) *txStore {
	return &txStore{store: store{db: tx}, tx: tx}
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
	if _, err := s.db.NewInsert().Model(&fresh).On("CONFLICT (category_id, name) DO NOTHING").Exec(ctx); err != nil {
		return nil, err
	}

	var found []StyleTag
	err := s.db.NewSelect().Model(&found).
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

// insertWork 新增作品。
func (s *store) insertWork(ctx context.Context, w *Work) error {
	_, err := s.db.NewInsert().Model(w).Exec(ctx)
	return err
}

// lockOwnWork 鎖住設計師自己的作品並回傳；不存在或不是自己的時回傳 ErrWorkNotFound。
// 鎖到 tx 結束。
func (s *txStore) lockOwnWork(ctx context.Context, designerID, workID uuid.UUID) (*Work, error) {
	w := new(Work)
	err := s.tx.NewSelect().Model(w).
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

// updateManaged 寫入 w 的 unlisted_at 和 pinned_at。
func (s *store) updateManaged(ctx context.Context, w *Work) error {
	_, err := s.db.NewUpdate().Model(w).Column("unlisted_at", "pinned_at").WherePK().Exec(ctx)
	return err
}

// updateContent 寫入 w 的描述、標籤、關聯服務和封面時間。
func (s *store) updateContent(ctx context.Context, w *Work) error {
	_, err := s.db.NewUpdate().Model(w).Column("description", "tag_ids", "service_id", "cover_time_ms").WherePK().Exec(ctx)
	return err
}

// deleteWork 刪除作品。
func (s *store) deleteWork(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.NewDelete().Model((*Work)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

// publishDraft 把草稿改回 processing，交給原本的審核流程發布；作品已經不是草稿時回傳 false。
func (s *store) publishDraft(ctx context.Context, id uuid.UUID) (bool, error) {
	res, err := s.db.NewUpdate().Model((*Work)(nil)).
		Set("status = ?", StatusProcessing).
		Where("id = ?", id).
		Where("status = ?", StatusDraft).
		Exec(ctx)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// awaitingVideo 是還可能等轉檔結果的狀態：草稿和處理中都會轉檔。
var awaitingVideo = []Status{StatusProcessing, StatusDraft}

// lockAwaitingVideo 鎖住影片 id 對應、還在等轉檔結果的作品（processing 或 draft 且還沒填長度）並回傳；
// 沒有時回傳 nil。鎖到 tx 結束。
func (s *txStore) lockAwaitingVideo(ctx context.Context, videoID string) (*Work, error) {
	w := new(Work)
	err := s.tx.NewSelect().Model(w).
		Where("video_id = ?", videoID).
		Where("status IN (?)", bun.In(awaitingVideo)).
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

// setTranscoded 填入轉檔結果；作品維持原本的狀態：processing 等審核工作發布，draft 等設計師發布。
func (s *store) setTranscoded(ctx context.Context, id uuid.UUID, durationMS, width, height, coverTimeMS int) error {
	_, err := s.db.NewUpdate().Model((*Work)(nil)).
		Set("duration_ms = ?", durationMS).
		Set("width = ?", width).
		Set("height = ?", height).
		Set("cover_time_ms = ?", coverTimeMS).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// failAwaitingVideo 把等轉檔結果的作品（processing 或 draft）改成 failed；已經不是這兩種狀態時回傳 false。
func (s *store) failAwaitingVideo(ctx context.Context, id uuid.UUID, reason FailureReason) (bool, error) {
	res, err := s.db.NewUpdate().Model((*Work)(nil)).
		Set("status = ?", StatusFailed).
		Set("failure_reason = ?", reason).
		Where("id = ?", id).
		Where("status IN (?)", bun.In(awaitingVideo)).
		Exec(ctx)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// publishProcessing 把處理中的作品改成 published；作品已經不是 processing 時不做事。
func (s *store) publishProcessing(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := s.db.NewUpdate().Model((*Work)(nil)).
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
	err := s.db.NewSelect().Model(w).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// staleAwaitingVideo 回傳 createdBefore 之前建立、還在等轉檔結果（processing 或 draft 且還沒填長度）的作品，由舊到新最多 limit 個。
func (s *store) staleAwaitingVideo(ctx context.Context, createdBefore time.Time, limit int) ([]Work, error) {
	var works []Work
	err := s.db.NewSelect().Model(&works).
		Where("status IN (?)", bun.In(awaitingVideo)).
		Where("duration_ms IS NULL").
		Where("created_at <= ?", createdBefore).
		OrderExpr("created_at ASC, id ASC").
		Limit(int64(limit)).
		Scan(ctx)
	return works, err
}

// addPublic 是 Work.Public 的 SQL 版本，兩者要一起改：用 add（查詢的 Where 或 JoinOn）逐一加上條件，works 表的別名是 w。
func addPublic(add func(query string, args ...any) *bun.SelectQuery) *bun.SelectQuery {
	add("w.status = ?", StatusPublished)
	add("w.unlisted_at IS NULL")
	return add("w.owner_hidden_at IS NULL")
}

// publicWorks 只留下顧客看得到的作品。
func publicWorks(q *bun.SelectQuery) *bun.SelectQuery {
	return addPublic(q.Where)
}

// listWorks 回傳設計師沒置頂的作品，新的在前，最多 limit 個；hasCursor 時只回傳 (created_at, id) 小於 (before, beforeID) 的。
// where 加上篩選條件。
func (s *store) listWorks(ctx context.Context, designerID uuid.UUID, where func(*bun.SelectQuery) *bun.SelectQuery, hasCursor bool, before time.Time, beforeID uuid.UUID, limit int) ([]Work, error) {
	var works []Work
	q := where(s.db.NewSelect().Model(&works).Where("designer_id = ?", designerID).Where("pinned_at IS NULL"))
	if hasCursor {
		q = q.Where("(created_at, id) < (?, ?)", before, beforeID)
	}
	err := q.OrderExpr("created_at DESC, id DESC").Limit(int64(limit)).Scan(ctx)
	return works, err
}

// pinnedWorks 回傳設計師置頂的作品，後置頂的在前。
func (s *store) pinnedWorks(ctx context.Context, designerID uuid.UUID, where func(*bun.SelectQuery) *bun.SelectQuery) ([]Work, error) {
	var works []Work
	err := where(s.db.NewSelect().Model(&works).Where("designer_id = ?", designerID).Where("pinned_at IS NOT NULL")).
		OrderExpr("pinned_at DESC, id DESC").Scan(ctx)
	return works, err
}

// feedWorks 回傳所有設計師顧客看得到的作品，依 published_at 由新到舊。
func (s *store) feedWorks(ctx context.Context, hasCursor bool, before time.Time, beforeID uuid.UUID, limit int) ([]Work, error) {
	var works []Work
	q := publicWorks(s.db.NewSelect().Model(&works))
	if hasCursor {
		q = q.Where("(published_at, id) < (?, ?)", before, beforeID)
	}
	err := q.OrderExpr("published_at DESC, id DESC").Limit(int64(limit)).Scan(ctx)
	return works, err
}

// tagsByID 一次取出 ids 的標籤；沒有 ids 時不查詢。
func (s *store) tagsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]StyleTag, error) {
	byID := make(map[uuid.UUID]StyleTag, len(ids))
	if len(ids) == 0 {
		return byID, nil
	}
	var tags []StyleTag
	if err := s.db.NewSelect().Model(&tags).Where("id IN (?)", bun.In(ids)).Scan(ctx); err != nil {
		return nil, err
	}
	for _, tag := range tags {
		byID[tag.ID] = tag
	}
	return byID, nil
}

// searchTags 回傳 category 裡名稱含 q 的標籤和它們的已發布作品數。
// 用 strpos 比對，q 裡的 % 和 _ 就是一般字元；q 為空時不篩選。
func (s *store) searchTags(ctx context.Context, category, q string, limit int) ([]TagSuggestion, error) {
	var rows []struct {
		StyleTag
		WorkCount int `bun:"work_count"`
	}
	query := s.db.NewSelect().
		TableExpr("style_tags AS t").
		ColumnExpr("t.id, t.category_id, t.name, t.created_at").
		ColumnExpr("count(w.id) AS work_count").
		Join("LEFT JOIN works AS w").
		JoinOn("w.tag_ids @> ARRAY[t.id]")
	query = addPublic(query.JoinOn).
		Where("t.category_id = ?", category).
		GroupExpr("t.id").
		Limit(int64(limit))
	// 有 q 時才篩選，名稱以 q 開頭的排前面。
	if q != "" {
		query = query.
			Where("strpos(t.name, ?) > 0", q).
			OrderExpr("starts_with(t.name, ?) DESC", q)
	}
	if err := query.OrderExpr("work_count DESC, t.name ASC").Scan(ctx, &rows); err != nil {
		return nil, err
	}
	out := make([]TagSuggestion, len(rows))
	for i, r := range rows {
		out[i] = TagSuggestion{Tag: r.StyleTag, WorkCount: r.WorkCount}
	}
	return out, nil
}

// lockWork 鎖住作品並回傳；不存在時回傳 ErrWorkNotFound。鎖到 tx 結束。
func (s *txStore) lockWork(ctx context.Context, id uuid.UUID) (*Work, error) {
	w := new(Work)
	err := s.tx.NewSelect().Model(w).Where("id = ?", id).For("UPDATE").Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkNotFound
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// setStatus 改作品的狀態和下架原因（reason 為 nil 時清掉）。
func (s *store) setStatus(ctx context.Context, id uuid.UUID, status Status, reason *string) error {
	_, err := s.db.NewUpdate().Model((*Work)(nil)).
		Set("status = ?", status).
		Set("hidden_reason = ?", reason).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// hideWork 把作品改成 hidden、記下原因，並取消置頂；unlisted_at 不動。
func (s *store) hideWork(ctx context.Context, id uuid.UUID, reason string) error {
	_, err := s.db.NewUpdate().Model((*Work)(nil)).
		Set("status = ?", StatusHidden).Set("hidden_reason = ?", reason).Set("pinned_at = NULL").
		Where("id = ?", id).Exec(ctx)
	return err
}

// setOwnerHiddenAt 設定（或用 nil 清除）設計師所有作品的 owner_hidden_at。
func (s *store) setOwnerHiddenAt(ctx context.Context, designerID uuid.UUID, at *time.Time) error {
	_, err := s.db.NewUpdate().Model((*Work)(nil)).
		Set("owner_hidden_at = ?", at).
		Where("designer_id = ?", designerID).
		Exec(ctx)
	return err
}

// listedPublishedIDs 回傳設計師已發布、沒有自己下架的作品 id；帳號刪除或取消刪除會改變的就是這些作品的公開狀態。
func (s *store) listedPublishedIDs(ctx context.Context, designerID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.db.NewSelect().Model((*Work)(nil)).
		Column("id").
		Where("designer_id = ?", designerID).
		Where("status = ?", StatusPublished).
		Where("unlisted_at IS NULL").
		Scan(ctx, &ids)
	return ids, err
}

// videoIDsByDesigner 回傳設計師所有作品的影片 id。
func (s *store) videoIDsByDesigner(ctx context.Context, designerID uuid.UUID) ([]string, error) {
	var ids []string
	err := s.db.NewSelect().Model((*Work)(nil)).
		Column("video_id").
		Where("designer_id = ?", designerID).
		Scan(ctx, &ids)
	return ids, err
}

// deleteWorksByDesigner 刪除設計師所有作品；標籤關聯隨外鍵一起刪除。
func (s *store) deleteWorksByDesigner(ctx context.Context, designerID uuid.UUID) error {
	_, err := s.db.NewDelete().Model((*Work)(nil)).Where("designer_id = ?", designerID).Exec(ctx)
	return err
}
