package designer

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

type store struct{ db bun.IDB }

type txStore struct {
	store
	tx bun.Tx
}

func (s *store) withTx(tx bun.Tx) *txStore {
	return &txStore{store: store{db: tx}, tx: tx}
}

// lockUser 取得以使用者為 key 的交易層級 advisory lock，tx 結束時自動釋放。
func (s *txStore) lockUser(ctx context.Context, userID uuid.UUID) error {
	_, err := s.tx.NewRaw("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", userID.String()).Exec(ctx)
	return err
}

// insertApplication 新增申請；已有審核中的申請時回傳 ErrApplicationPending（靠部分唯一索引判斷，不先查詢）。
func (s *store) insertApplication(ctx context.Context, a *Application) error {
	_, err := s.db.NewInsert().Model(a).Exec(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "designer_applications_one_pending" {
		return ErrApplicationPending
	}
	return err
}

// latestApplication 回傳最近一筆申請；沒有時回傳 nil, nil。
func (s *store) latestApplication(ctx context.Context, userID uuid.UUID) (*Application, error) {
	a := new(Application)
	err := s.db.NewSelect().Model(a).Where("user_id = ?", userID).Order("created_at DESC").Limit(1).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// findApplication 依 ID 取申請；不存在時回傳 ErrApplicationNotFound。
func (s *store) findApplication(ctx context.Context, id uuid.UUID) (*Application, error) {
	a := new(Application)
	err := s.db.NewSelect().Model(a).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrApplicationNotFound
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// pendingApplications 回傳審核中的申請，由舊到新。
func (s *store) pendingApplications(ctx context.Context) ([]Application, error) {
	var apps []Application
	err := s.db.NewSelect().Model(&apps).Where("status = ?", StatusPending).Order("created_at ASC", "id ASC").Scan(ctx)
	return apps, err
}

// reviewApplication 把審核中的申請改成 status；沒有這筆審核中的申請時回傳 ErrApplicationNotPending。
// reason 只有駁回時有值。
func (s *store) reviewApplication(ctx context.Context, id uuid.UUID, status Status, reason *string, now time.Time) (*Application, error) {
	a := new(Application)
	err := s.db.NewUpdate().Model(a).
		Set("status = ?", status).
		Set("rejection_reason = ?", reason).
		Set("reviewed_at = ?", now).
		Set("updated_at = ?", now).
		Where("id = ?", id).
		Where("status = ?", StatusPending).
		Returning("*").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrApplicationNotPending
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (s *store) insertDesigner(ctx context.Context, d *Designer) error {
	_, err := s.db.NewInsert().Model(d).Exec(ctx)
	return err
}

func (s *store) designerExists(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.db.NewSelect().Model((*Designer)(nil)).Where("user_id = ?", userID).Exists(ctx)
}

// findDesigner 取設計師，不看 hidden_at；沒有時回傳 ErrDesignerNotFound。
func (s *store) findDesigner(ctx context.Context, userID uuid.UUID) (*Designer, error) {
	d := new(Designer)
	err := s.db.NewSelect().Model(d).Where("user_id = ?", userID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDesignerNotFound
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// findDesignersByUserID 回傳 ids 對應的設計師，不看 hidden_at；ids 是空的時不查詢。
func (s *store) findDesignersByUserID(ctx context.Context, ids []uuid.UUID) ([]Designer, error) {
	designers := []Designer{}
	if len(ids) == 0 {
		return designers, nil
	}
	err := s.db.NewSelect().Model(&designers).Where("user_id IN (?)", bun.In(ids)).Scan(ctx)
	return designers, err
}

// findVisibleDesigner 取沒有被隱藏的設計師；沒有時回傳 ErrDesignerNotFound。
func (s *store) findVisibleDesigner(ctx context.Context, userID uuid.UUID) (*Designer, error) {
	d := new(Designer)
	err := s.db.NewSelect().Model(d).Where("user_id = ?", userID).Where("hidden_at IS NULL").Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDesignerNotFound
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// serviceItems 回傳設計師的服務項目，依 position 排序；沒有時回傳空 slice。
func (s *store) serviceItems(ctx context.Context, designerID uuid.UUID) ([]ServiceItem, error) {
	items := []ServiceItem{}
	err := s.db.NewSelect().Model(&items).Where("designer_id = ?", designerID).Order("position ASC", "id ASC").Scan(ctx)
	return items, err
}

// serviceItemsByID 回傳 ids 對應的服務項目；ids 是空的時不查詢。
func (s *store) serviceItemsByID(ctx context.Context, ids []uuid.UUID) ([]ServiceItem, error) {
	items := []ServiceItem{}
	if len(ids) == 0 {
		return items, nil
	}
	err := s.db.NewSelect().Model(&items).Where("id IN (?)", bun.In(ids)).Scan(ctx)
	return items, err
}

func (s *store) insertServiceItem(ctx context.Context, item *ServiceItem) error {
	_, err := s.db.NewInsert().Model(item).Exec(ctx)
	return err
}

// updateServiceItem 用 item 的內容欄位和 updated_at 更新 item.DesignerID 的 item.ID，並讀回整列；
// 沒有這個服務時回傳 ErrServiceNotFound。
func (s *store) updateServiceItem(ctx context.Context, item *ServiceItem) error {
	err := s.db.NewUpdate().Model(item).
		Column("name", "duration_minutes", "price", "price_is_starting", "updated_at").
		WherePK().
		Where("designer_id = ?", item.DesignerID).
		Returning("*").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrServiceNotFound
	}
	return err
}

// deleteServiceItem 刪除設計師的一個服務；沒有這個服務時回傳 ErrServiceNotFound。
func (s *store) deleteServiceItem(ctx context.Context, designerID, itemID uuid.UUID) error {
	res, err := s.db.NewDelete().Model((*ServiceItem)(nil)).
		Where("id = ?", itemID).
		Where("designer_id = ?", designerID).
		Exec(ctx)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrServiceNotFound
	}
	return nil
}

// reorderServiceItems 用一個 UPDATE 把 designerID 的服務項目依 ids 的順序排成 position 0、1、2…。
func (s *store) reorderServiceItems(ctx context.Context, designerID uuid.UUID, ids []uuid.UUID, now time.Time) error {
	_, err := s.db.NewRaw(`
		UPDATE designer_services AS s
		SET position = v.ord - 1, updated_at = ?
		FROM unnest(?::uuid[]) WITH ORDINALITY AS v(id, ord)
		WHERE s.id = v.id AND s.designer_id = ?`,
		now, pgdialect.Array(ids), designerID,
	).Exec(ctx)
	return err
}

// updateContact 用 d 的聯繫方式欄位和 updated_at 更新 d.UserID 那一列，並讀回整列；
// 不是設計師時回傳 ErrNotDesigner。
func (s *store) updateContact(ctx context.Context, d *Designer) error {
	err := s.db.NewUpdate().Model(d).
		Column("line_id", "instagram", "phone", "booking_url", "updated_at").
		WherePK().
		Returning("*").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotDesigner
	}
	return err
}

// setHiddenAt 設定或清除 hidden_at；沒有這位設計師時不更新任何一列。
func (s *store) setHiddenAt(ctx context.Context, userID uuid.UUID, at *time.Time) error {
	_, err := s.db.NewUpdate().Model((*Designer)(nil)).
		Set("hidden_at = ?", at).
		Where("user_id = ?", userID).
		Exec(ctx)
	return err
}

func (s *store) deleteDesigner(ctx context.Context, userID uuid.UUID) error {
	_, err := s.db.NewDelete().Model((*Designer)(nil)).Where("user_id = ?", userID).Exec(ctx)
	return err
}

func (s *store) deleteApplications(ctx context.Context, userID uuid.UUID) error {
	_, err := s.db.NewDelete().Model((*Application)(nil)).Where("user_id = ?", userID).Exec(ctx)
	return err
}
