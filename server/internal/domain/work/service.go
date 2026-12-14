// Package work 負責設計師的作品（影片）：上傳、轉檔結果、發布。
package work

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

// MaxDuration 是影片長度的上限，建立上傳時交給影片服務。
const MaxDuration = 120 * time.Second

// Service 是 work 領域對外的入口。
type Service struct {
	db       *db.DB
	designer *designer.Service
	video    VideoHost
	inserter *river.Inserter
	store    *store
}

// NewService 建立 work.Service。
func NewService(d *db.DB, designerSvc *designer.Service, video VideoHost, inserter *river.Inserter) *Service {
	return &Service{db: d, designer: designerSvc, video: video, inserter: inserter, store: &store{db: d}}
}

// CreateInput 是設計師建立作品時填寫的內容。
type CreateInput struct {
	Description string
	Tags        []string
	ServiceID   *uuid.UUID
	CoverTimeMS int
	SizeBytes   int64
}

// Detail 是作品和它關聯的資料；Tags 依設計師填寫的順序。
type Detail struct {
	Work     Work
	Tags     []StyleTag
	Service  *designer.ServiceItem
	Designer designer.Designer
}

// Create 建立一支處理中的作品，並向影片服務取得上傳網址。
// 不是設計師或已隱藏時回傳 designer.ErrNotDesigner，服務不是自己的或不存在時回傳 designer.ErrServiceNotFound。
// 向影片服務取得網址失敗時整筆回滾，不留下作品和新標籤。
func (s *Service) Create(ctx context.Context, designerID uuid.UUID, in CreateInput) (*Detail, string, error) {
	description, err := normalizeDescription(in.Description)
	if err != nil {
		return nil, "", err
	}
	tagNames, err := normalizeTags(in.Tags)
	if err != nil {
		return nil, "", err
	}
	if err := validateCoverTime(in.CoverTimeMS); err != nil {
		return nil, "", err
	}
	if err := validateSize(in.SizeBytes); err != nil {
		return nil, "", err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, "", err
	}

	var (
		detail    *Detail
		uploadURL string
	)
	err = s.db.RunInTx(ctx, func(ctx context.Context) error {
		d, err := s.designer.ActiveDesigner(ctx, designerID)
		if err != nil {
			return err
		}
		var item *designer.ServiceItem
		if in.ServiceID != nil {
			items, err := s.designer.ServiceItemsByID(ctx, []uuid.UUID{*in.ServiceID})
			if err != nil {
				return err
			}
			found, ok := items[*in.ServiceID]
			if !ok || found.DesignerID != designerID {
				return designer.ErrServiceNotFound
			}
			item = &found
		}

		tags, err := s.store.ensureTags(ctx, tagNames)
		if err != nil {
			return err
		}
		videoID, url, err := s.video.CreateUpload(ctx, in.SizeBytes, MaxDuration)
		if err != nil {
			return err
		}
		w := Work{
			ID:          id,
			DesignerID:  designerID,
			VideoID:     videoID,
			Status:      StatusProcessing,
			Description: description,
			ServiceID:   in.ServiceID,
			CoverTimeMS: in.CoverTimeMS,
			CreatedAt:   time.Now().UTC().Truncate(time.Microsecond),
		}
		if err := s.store.insertWork(ctx, &w, tags); err != nil {
			return err
		}
		detail = &Detail{Work: w, Tags: tags, Service: item, Designer: *d}
		uploadURL = url
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return detail, uploadURL, nil
}

// CancelUpload 取消自己還在處理中的作品：刪除作品，再請影片服務刪除影片。
// 不存在或不是自己的作品回傳 ErrWorkNotFound，不是處理中的回傳 ErrWorkNotCancellable。
// 影片服務刪除失敗只記 log；沒有作品指向的影片，之後也不會有人使用。
func (s *Service) CancelUpload(ctx context.Context, designerID, workID uuid.UUID) error {
	var videoID string
	err := s.db.RunInTx(ctx, func(ctx context.Context) error {
		w, err := s.store.lockOwnWork(ctx, designerID, workID)
		if err != nil {
			return err
		}
		if w.Status != StatusProcessing {
			return ErrWorkNotCancellable
		}
		videoID = w.VideoID
		return s.store.deleteWork(ctx, workID)
	})
	if err != nil {
		return err
	}
	if err := s.video.Delete(ctx, videoID); err != nil {
		slog.WarnContext(ctx, "delete video of cancelled upload", "work_id", workID, "video_id", videoID, "error", err)
	}
	return nil
}
