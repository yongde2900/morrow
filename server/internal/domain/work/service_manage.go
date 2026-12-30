package work

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

// ContentInput 是作品的內容；ServiceID 是 nil 時不關聯服務。
type ContentInput struct {
	Description string
	Tags        []string
	ServiceID   *uuid.UUID
	CoverTimeMS int
}

// UpdateContent 更新自己作品的描述、標籤、關聯服務和封面時間。
// 只有 draft、published（含自己下架）和 hidden 可以編輯，其他狀態回傳 ErrWorkStatusConflict；不是自己的作品回傳 ErrWorkNotFound。
// 服務不是自己的或不存在時回傳 designer.ErrServiceNotFound；封面時間不小於影片長度時回傳 ErrCoverAfterEnd。
// 不改狀態、下架、置頂、published_at，也不呼叫影片服務（封面網址只是 time 參數）。
func (s *Service) UpdateContent(ctx context.Context, designerID, workID uuid.UUID, in ContentInput) (*Detail, error) {
	description, err := normalizeDescription(in.Description)
	if err != nil {
		return nil, err
	}
	tagNames, err := normalizeTags(in.Tags)
	if err != nil {
		return nil, err
	}
	if err := validateCoverTime(in.CoverTimeMS); err != nil {
		return nil, err
	}
	if _, err := s.ownServiceItem(ctx, designerID, in.ServiceID); err != nil {
		return nil, err
	}
	var w *Work
	err = s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		var err error
		if w, err = st.lockOwnWork(ctx, designerID, workID); err != nil {
			return err
		}
		if w.Status != StatusPublished && w.Status != StatusHidden && w.Status != StatusDraft {
			return ErrWorkStatusConflict
		}
		// 還沒轉檔完成的草稿沒有長度，只做範圍檢查；轉檔完成時 HandleVideoEvent 會把超過長度的封面往前調。
		if w.DurationMS != nil && in.CoverTimeMS >= *w.DurationMS {
			return ErrCoverAfterEnd
		}
		tags, err := st.ensureTags(ctx, tagNames)
		if err != nil {
			return err
		}
		w.TagIDs = make([]uuid.UUID, len(tags))
		for i, tag := range tags {
			w.TagIDs[i] = tag.ID
		}
		w.Description, w.ServiceID, w.CoverTimeMS = description, in.ServiceID, in.CoverTimeMS
		return st.updateContent(ctx, w)
	})
	if err != nil {
		return nil, err
	}
	return s.ownDetail(ctx, designerID, w)
}

// UpdateInput 是設計師對自己作品的操作；欄位是 nil 時不改。
type UpdateInput struct {
	Unlisted *bool
	Pinned   *bool
	// Draft 只接受 false：發布草稿。
	Draft *bool
}

// Update 下架、重新上架、置頂自己的作品。Unlisted、Pinned 只有 published 可以用，其他狀態回傳 ErrWorkStatusConflict；
// 不是自己的作品回傳 ErrWorkNotFound。下架時同時取消置頂；同時要求下架和置頂回傳 ErrWorkStatusConflict。
// Draft 是 false 時發布草稿，見 publishDraft。
// 公開狀態改變時在同一個交易裡排 SyncVisibilityArgs，commit 之後由 worker 對齊影片服務。
func (s *Service) Update(ctx context.Context, designerID, workID uuid.UUID, in UpdateInput) (*Detail, error) {
	if in.Unlisted != nil && *in.Unlisted && in.Pinned != nil && *in.Pinned {
		return nil, ErrWorkStatusConflict
	}
	if in.Draft != nil {
		if *in.Draft {
			return nil, ErrInvalidDraft
		}
		if in.Unlisted != nil || in.Pinned != nil {
			return nil, ErrWorkStatusConflict
		}
	}
	var w *Work
	err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		var err error
		if w, err = st.lockOwnWork(ctx, designerID, workID); err != nil {
			return err
		}
		if in.Draft != nil {
			return s.publishDraft(ctx, tx, st, w)
		}
		if w.Status != StatusPublished {
			return ErrWorkStatusConflict
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		wasUnlisted := w.UnlistedAt != nil
		// 已經是要求的狀態時保留原本的時間，不改也不排工作。
		if in.Unlisted != nil {
			switch {
			case !*in.Unlisted:
				w.UnlistedAt = nil
			case w.UnlistedAt == nil:
				w.UnlistedAt, w.PinnedAt = &now, nil
			}
		}
		if in.Pinned != nil && w.UnlistedAt == nil {
			switch {
			case !*in.Pinned:
				w.PinnedAt = nil
			case w.PinnedAt == nil:
				w.PinnedAt = &now
			}
		}
		if err := st.updateManaged(ctx, w); err != nil {
			return err
		}
		if wasUnlisted != (w.UnlistedAt != nil) {
			return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: w.ID}, nil)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.ownDetail(ctx, designerID, w)
}

// publishDraft 把草稿送回 processing：已轉檔的在同一個交易裡排審核，還沒轉檔完成的等 HandleVideoEvent 排。
// 審核通過才發布，所以發布前一定會經過審核。
func (s *Service) publishDraft(ctx context.Context, tx bun.Tx, st *txStore, w *Work) error {
	if w.Status != StatusDraft {
		return ErrWorkStatusConflict
	}
	if err := st.publishDraft(ctx, w.ID); err != nil {
		return err
	}
	w.Status = StatusProcessing
	if w.DurationMS == nil {
		return nil
	}
	return s.inserter.InsertTx(ctx, tx, ModerateArgs{WorkID: w.ID}, nil)
}

// Delete 刪除自己的作品（任何狀態），在同一個交易裡排 DeleteVideoArgs 刪影片。
// 不是自己的作品回傳 ErrWorkNotFound。moderation 的紀錄不動。
func (s *Service) Delete(ctx context.Context, designerID, workID uuid.UUID) error {
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		w, err := st.lockOwnWork(ctx, designerID, workID)
		if err != nil {
			return err
		}
		if err := st.deleteWork(ctx, workID); err != nil {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, DeleteVideoArgs{VideoID: w.VideoID}, nil)
	})
}

// ownServiceItem 回傳設計師自己的服務；id 是 nil 時回傳 nil。不是自己的或不存在時回傳 designer.ErrServiceNotFound。
func (s *Service) ownServiceItem(ctx context.Context, designerID uuid.UUID, id *uuid.UUID) (*designer.ServiceItem, error) {
	if id == nil {
		return nil, nil
	}
	items, err := s.designer.ServiceItemsByID(ctx, []uuid.UUID{*id})
	if err != nil {
		return nil, err
	}
	found, ok := items[*id]
	if !ok || found.DesignerID != designerID {
		return nil, designer.ErrServiceNotFound
	}
	return &found, nil
}

// ownDetail 組出設計師自己作品的 Detail。
func (s *Service) ownDetail(ctx context.Context, designerID uuid.UUID, w *Work) (*Detail, error) {
	d, err := s.designer.Designer(ctx, designerID)
	if err != nil {
		return nil, err
	}
	details, err := s.details(ctx, []Work{*w}, map[uuid.UUID]designer.Designer{designerID: *d})
	if err != nil {
		return nil, err
	}
	return &details[0], nil
}
