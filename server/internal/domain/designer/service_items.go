package designer

import (
	"context"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/textutil"
)

const (
	maxServiceItems       = 30
	maxServiceNameLength  = 40
	minServiceDuration    = 5
	maxServiceDuration    = 600
	maxServicePriceAmount = 1_000_000
)

// AddServiceItem 把服務項目加在清單最後。
// 不是設計師時回傳 ErrNotDesigner，已有 30 個時回傳 ErrTooManyServices。
func (s *Service) AddServiceItem(ctx context.Context, userID uuid.UUID, in ServiceItemInput) (*ServiceItem, error) {
	item, err := newServiceItem(userID, in)
	if err != nil {
		return nil, err
	}
	if item.ID, err = uuid.NewV7(); err != nil {
		return nil, err
	}
	err = s.editServiceItems(ctx, userID, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		items, err := st.serviceItems(ctx, userID)
		if err != nil {
			return err
		}
		if len(items) >= maxServiceItems {
			return ErrTooManyServices
		}
		// 刪除會留下空號，所以接在最後一個的 position 之後，不用數量。
		if n := len(items); n > 0 {
			item.Position = items[n-1].Position + 1
		}
		item.CreatedAt = item.UpdatedAt
		return st.insertServiceItem(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

// UpdateServiceItem 整筆取代服務項目的內容，順序不變。
// 不是設計師時回傳 ErrNotDesigner，不是自己的服務或不存在時回傳 ErrServiceNotFound。
func (s *Service) UpdateServiceItem(ctx context.Context, userID, itemID uuid.UUID, in ServiceItemInput) (*ServiceItem, error) {
	item, err := newServiceItem(userID, in)
	if err != nil {
		return nil, err
	}
	item.ID = itemID
	err = s.editServiceItems(ctx, userID, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		return st.updateServiceItem(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

// DeleteServiceItem 刪除服務項目。
// 不是設計師時回傳 ErrNotDesigner，不是自己的服務或不存在時回傳 ErrServiceNotFound。
func (s *Service) DeleteServiceItem(ctx context.Context, userID, itemID uuid.UUID) error {
	return s.editServiceItems(ctx, userID, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		return st.deleteServiceItem(ctx, userID, itemID)
	})
}

// ReorderServiceItems 依 ids 的順序重排服務項目，回傳排序後的清單。
// ids 必須剛好是自己全部服務的 id（不多不少、不重複），否則回傳 ErrInvalidServiceOrder；
// 不是設計師時回傳 ErrNotDesigner。
func (s *Service) ReorderServiceItems(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) ([]ServiceItem, error) {
	var ordered []ServiceItem
	err := s.editServiceItems(ctx, userID, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		items, err := st.serviceItems(ctx, userID)
		if err != nil {
			return err
		}
		if len(ids) != len(items) {
			return ErrInvalidServiceOrder
		}
		remaining := make(map[uuid.UUID]ServiceItem, len(items))
		for _, item := range items {
			remaining[item.ID] = item
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		ordered = make([]ServiceItem, 0, len(ids))
		for position, id := range ids {
			item, ok := remaining[id]
			if !ok {
				return ErrInvalidServiceOrder
			}
			delete(remaining, id)
			item.Position, item.UpdatedAt = position, now
			ordered = append(ordered, item)
		}
		return st.reorderServiceItems(ctx, userID, ids, now)
	})
	if err != nil {
		return nil, err
	}
	return ordered, nil
}

// ServiceItemsByID 回傳 ids 對應的服務項目；不存在的 id 不在結果裡。
func (s *Service) ServiceItemsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ServiceItem, error) {
	items, err := s.store.serviceItemsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]ServiceItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	return byID, nil
}

// editServiceItems 在交易裡鎖住使用者、確認是設計師後執行 fn，fn 收到的 tx 就是這個交易；
// 同一位設計師對服務項目的修改因此依序執行。
func (s *Service) editServiceItems(ctx context.Context, userID uuid.UUID, fn func(ctx context.Context, tx bun.Tx) error) error {
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		if err := st.lockUser(ctx, userID); err != nil {
			return err
		}
		exists, err := st.designerExists(ctx, userID)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotDesigner
		}
		return fn(ctx, tx)
	})
}

// newServiceItem 驗證並正規化輸入，回傳 ID 和 Position 還沒填的 ServiceItem；
// 多個欄位都錯時回傳第一個錯誤。
func newServiceItem(designerID uuid.UUID, in ServiceItemInput) (*ServiceItem, error) {
	name, ok := textutil.Normalize(in.Name)
	if n := utf8.RuneCountInString(name); !ok || n < 1 || n > maxServiceNameLength {
		return nil, ErrInvalidServiceName
	}
	if d := in.DurationMinutes; d != nil && (*d < minServiceDuration || *d > maxServiceDuration) {
		return nil, ErrInvalidServiceDuration
	}
	if in.Price < 0 || in.Price > maxServicePriceAmount {
		return nil, ErrInvalidServicePrice
	}
	return &ServiceItem{
		DesignerID:      designerID,
		Name:            name,
		DurationMinutes: in.DurationMinutes,
		Price:           in.Price,
		PriceIsStarting: in.PriceIsStarting,
		UpdatedAt:       time.Now().UTC().Truncate(time.Microsecond),
	}, nil
}
