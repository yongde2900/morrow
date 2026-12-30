// Package work 負責設計師的作品（影片）：上傳、轉檔結果、發布。
package work

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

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
	return &Service{db: d, designer: designerSvc, video: video, inserter: inserter, store: &store{db: d.Bun()}}
}

// CreateInput 是設計師建立作品時填寫的內容。
type CreateInput struct {
	// Draft 是 true 時存成草稿：轉檔完成後不審核、不發布，等設計師發布。
	Draft       bool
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

// Create 建立一支處理中（Draft 時是草稿）的作品，並向影片服務取得上傳網址。
// 不是設計師或已隱藏時回傳 designer.ErrNotDesigner，服務不是自己的或不存在時回傳 designer.ErrServiceNotFound。
// 先檢查設計師和服務，再向影片服務取得網址（在交易外，不讓交易和鎖等外部呼叫），最後在交易裡建立標籤和作品。
// 交易裡會用 designer.LockActiveDesigner 鎖住帳號再確認一次：帳號在這之間申請刪除時回傳 designer.ErrNotDesigner，
// 已被刪除時回傳 auth.ErrUnauthenticated。
// 取得網址失敗時不留下作品和新標籤。交易失敗時不刪影片：網址沒有交給 App，不會有人上傳，
// Cloudflare 預扣的儲存額度在網址過期（6 小時）時退回，也不計費。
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

	if _, err := s.designer.ActiveDesigner(ctx, designerID); err != nil {
		return nil, "", err
	}
	item, err := s.ownServiceItem(ctx, designerID, in.ServiceID)
	if err != nil {
		return nil, "", err
	}

	videoID, uploadURL, err := s.video.CreateUpload(ctx, in.SizeBytes, MaxDuration)
	if err != nil {
		return nil, "", err
	}
	var detail *Detail
	err = s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		// 交易外的檢查和這裡之間帳號可能申請刪除；鎖住帳號再確認，寫入期間帳號不會進入刪除中。
		d, err := s.designer.LockActiveDesigner(ctx, tx, designerID)
		if err != nil {
			return err
		}
		st := s.store.withTx(tx)
		tags, err := st.ensureTags(ctx, tagNames)
		if err != nil {
			return err
		}
		tagIDs := make([]uuid.UUID, len(tags))
		for i, tag := range tags {
			tagIDs[i] = tag.ID
		}
		status := StatusProcessing
		if in.Draft {
			status = StatusDraft
		}
		w := Work{
			ID:          id,
			DesignerID:  designerID,
			VideoID:     videoID,
			Status:      status,
			Description: description,
			ServiceID:   in.ServiceID,
			TagIDs:      tagIDs,
			CoverTimeMS: in.CoverTimeMS,
			CreatedAt:   time.Now().UTC().Truncate(time.Microsecond),
		}
		if err := st.insertWork(ctx, &w); err != nil {
			return err
		}
		detail = &Detail{Work: w, Tags: tags, Service: item, Designer: *d}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return detail, uploadURL, nil
}
