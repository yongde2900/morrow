package work

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

// 回給 App 的錯誤。
var (
	ErrInvalidDescription = apperr.New("INVALID_DESCRIPTION", http.StatusUnprocessableEntity, "描述最多 300 個字、10 行，不能包含控制字元")
	ErrInvalidDraft       = apperr.New("INVALID_DRAFT", http.StatusUnprocessableEntity, "草稿只能發布，不能改回草稿")
	ErrInvalidTags        = apperr.New("INVALID_TAGS", http.StatusUnprocessableEntity, "請選擇 1 到 5 個標籤")
	ErrInvalidTag         = apperr.New("INVALID_TAG", http.StatusUnprocessableEntity, "標籤需要 1 到 20 個字，不能包含空白或 #")
	ErrInvalidCoverTime   = apperr.New("INVALID_COVER_TIME", http.StatusUnprocessableEntity, "封面時間需要 0 到 120000 毫秒")
	// ErrCoverAfterEnd 和 ErrInvalidCoverTime 同一個 code：App 不必分辨，只是 title 不同。
	ErrCoverAfterEnd = apperr.New("INVALID_COVER_TIME", http.StatusUnprocessableEntity, "封面時間需要在影片長度以內")
	ErrVideoTooLarge = apperr.New("VIDEO_TOO_LARGE", http.StatusRequestEntityTooLarge, "影片檔案需要在 1 GiB 以內")

	ErrWorkNotFound       = apperr.New("WORK_NOT_FOUND", http.StatusNotFound, "找不到這個作品")
	ErrWorkStatusConflict = apperr.New("WORK_STATUS_CONFLICT", http.StatusConflict, "作品目前的狀態不能做這個操作")

	ErrInvalidFilter       = apperr.New("INVALID_FILTER", http.StatusUnprocessableEntity, "篩選條件不正確")
	ErrInvalidHiddenReason = apperr.New("INVALID_HIDDEN_REASON", http.StatusUnprocessableEntity, "下架原因需要 1 到 200 個字")
)

// Status 是作品的狀態。
type Status string

const (
	StatusProcessing Status = "processing"
	StatusFailed     Status = "failed"
	// 設計師還沒發布；和 processing 一樣會轉檔，但轉檔完成不審核。
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
	StatusHidden    Status = "hidden"
)

// FailureReason 是作品變成 failed 的原因。
type FailureReason string

const (
	FailureTranscodeFailed FailureReason = "transcode_failed"
	FailureUploadExpired   FailureReason = "upload_expired"
	FailureNotVertical     FailureReason = "not_vertical"
	FailureTooLong         FailureReason = "too_long"
)

// CategoryHair 是美髮類別；MVP 的標籤一律屬於它。
const CategoryHair = "hair"

// Work 是設計師的一支作品（影片）。
type Work struct {
	bun.BaseModel `bun:"table:works,alias:w"`

	ID         uuid.UUID `bun:"id,pk,type:uuid"`
	DesignerID uuid.UUID `bun:"designer_id,type:uuid,notnull"`
	// VideoID 是影片服務的 id。
	VideoID     string     `bun:"video_id,notnull"`
	Status      Status     `bun:"status,notnull"`
	Description string     `bun:"description,notnull"`
	ServiceID   *uuid.UUID `bun:"service_id,type:uuid"`
	// TagIDs 是風格標籤的 id，依設計師填寫的順序。
	TagIDs      []uuid.UUID `bun:"tag_ids,array,type:uuid[],notnull"`
	CoverTimeMS int         `bun:"cover_time_ms,notnull"`
	// DurationMS、Width、Height 在轉檔完成時填入。
	DurationMS    *int           `bun:"duration_ms"`
	Width         *int           `bun:"width"`
	Height        *int           `bun:"height"`
	FailureReason *FailureReason `bun:"failure_reason"`
	// HiddenReason 是管理員下架的原因。
	HiddenReason *string `bun:"hidden_reason"`
	// OwnerHiddenAt 有值表示帳號刪除中，作品不顯示。
	OwnerHiddenAt *time.Time `bun:"owner_hidden_at"`
	// UnlistedAt 有值表示設計師自己下架（只有 published 會有），顧客看不到。
	UnlistedAt *time.Time `bun:"unlisted_at"`
	// PinnedAt 有值表示置頂（只有 published 會有），設計師頁排最前面。
	PinnedAt    *time.Time `bun:"pinned_at"`
	CreatedAt   time.Time  `bun:"created_at,notnull"`
	PublishedAt *time.Time `bun:"published_at"`
}

// Public 表示顧客看得到這支作品：已發布、設計師沒有下架、帳號不是刪除中。SQL 版本是 store.go 的 addPublic，兩者要一起改。
func (w *Work) Public() bool {
	return w.Status == StatusPublished && w.UnlistedAt == nil && w.OwnerHiddenAt == nil
}

// StyleTag 是作品的風格標籤。
type StyleTag struct {
	bun.BaseModel `bun:"table:style_tags"`

	ID         uuid.UUID `bun:"id,pk,type:uuid"`
	CategoryID string    `bun:"category_id,notnull"`
	Name       string    `bun:"name,notnull"`
	CreatedAt  time.Time `bun:"created_at,notnull"`
}
