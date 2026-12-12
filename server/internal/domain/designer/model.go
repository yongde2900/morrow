package designer

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

// 回給 App 的錯誤。
var (
	ErrInvalidDisplayName = apperr.New("INVALID_DISPLAY_NAME", http.StatusUnprocessableEntity, "姓名或稱呼需要 1 到 30 個字")
	ErrInvalidShopName    = apperr.New("INVALID_SHOP_NAME", http.StatusUnprocessableEntity, "任職店家需要 1 到 50 個字")
	ErrInvalidInstagram   = apperr.New("INVALID_INSTAGRAM", http.StatusUnprocessableEntity, "Instagram 帳號格式不正確")
	ErrInvalidSkills      = apperr.New("INVALID_SKILLS", http.StatusUnprocessableEntity, "請選擇 1 到 5 個擅長項目")
	ErrApplicationPending = apperr.New("APPLICATION_PENDING", http.StatusConflict, "已經有一筆申請在審核中")
	ErrAlreadyDesigner    = apperr.New("ALREADY_DESIGNER", http.StatusConflict, "你已經是設計師")

	ErrApplicationNotFound    = apperr.New("APPLICATION_NOT_FOUND", http.StatusNotFound, "找不到這筆申請")
	ErrApplicationNotPending  = apperr.New("APPLICATION_NOT_PENDING", http.StatusConflict, "這筆申請已經審核過")
	ErrInvalidRejectionReason = apperr.New("INVALID_REJECTION_REASON", http.StatusUnprocessableEntity, "駁回原因需要 1 到 200 個字")

	ErrInvalidLineID     = apperr.New("INVALID_LINE_ID", http.StatusUnprocessableEntity, "LINE ID 格式不正確")
	ErrInvalidPhone      = apperr.New("INVALID_PHONE", http.StatusUnprocessableEntity, "電話格式不正確")
	ErrInvalidBookingURL = apperr.New("INVALID_BOOKING_URL", http.StatusUnprocessableEntity, "請輸入 https:// 開頭的網址")
	ErrNotDesigner       = apperr.New("NOT_DESIGNER", http.StatusForbidden, "你還不是設計師")
	ErrDesignerNotFound  = apperr.New("DESIGNER_NOT_FOUND", http.StatusNotFound, "找不到這位設計師")

	ErrInvalidServiceName     = apperr.New("INVALID_SERVICE_NAME", http.StatusUnprocessableEntity, "服務名稱需要 1 到 40 個字")
	ErrInvalidServiceDuration = apperr.New("INVALID_SERVICE_DURATION", http.StatusUnprocessableEntity, "時間需要 5 到 600 分鐘")
	ErrInvalidServicePrice    = apperr.New("INVALID_SERVICE_PRICE", http.StatusUnprocessableEntity, "價格需要 0 到 1,000,000")
	ErrInvalidServiceOrder    = apperr.New("INVALID_SERVICE_ORDER", http.StatusUnprocessableEntity, "排序需要包含全部的服務項目")
	ErrTooManyServices        = apperr.New("TOO_MANY_SERVICES", http.StatusConflict, "最多 30 個服務項目")
	ErrServiceNotFound        = apperr.New("SERVICE_NOT_FOUND", http.StatusNotFound, "找不到這個服務項目")
)

// Skill 是設計師的擅長項目。
type Skill string

const (
	SkillHair   Skill = "hair"
	SkillNail   Skill = "nail"
	SkillLash   Skill = "lash"
	SkillBrow   Skill = "brow"
	SkillMakeup Skill = "makeup"
)

// AllSkills 是所有擅長項目；存入的順序依它排序。
var AllSkills = []Skill{SkillHair, SkillNail, SkillLash, SkillBrow, SkillMakeup}

// Status 是設計師申請的審核狀態。
type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
)

// ApplicationInput 是申請人填寫的內容。
type ApplicationInput struct {
	DisplayName string
	ShopName    string
	Instagram   string
	Skills      []Skill
}

// Application 是一筆設計師申請。
type Application struct {
	bun.BaseModel `bun:"table:designer_applications"`

	ID              uuid.UUID  `bun:"id,pk,type:uuid"`
	UserID          uuid.UUID  `bun:"user_id,type:uuid,notnull"`
	Status          Status     `bun:"status,notnull"`
	DisplayName     string     `bun:"display_name,notnull"`
	ShopName        string     `bun:"shop_name,notnull"`
	Instagram       string     `bun:"instagram,notnull"`
	Skills          []Skill    `bun:"skills,array,notnull"`
	RejectionReason *string    `bun:"rejection_reason"`
	CreatedAt       time.Time  `bun:"created_at,notnull"`
	ReviewedAt      *time.Time `bun:"reviewed_at"`
	UpdatedAt       time.Time  `bun:"updated_at,notnull"`
}

// Designer 是核准後的設計師身分。
type Designer struct {
	bun.BaseModel `bun:"table:designers"`

	UserID        uuid.UUID `bun:"user_id,pk,type:uuid"`
	ApplicationID uuid.UUID `bun:"application_id,type:uuid,notnull"`
	DisplayName   string    `bun:"display_name,notnull"`
	Instagram     *string   `bun:"instagram"`
	Skills        []Skill   `bun:"skills,array,notnull"`
	LineID        *string   `bun:"line_id"`
	Phone         *string   `bun:"phone"`
	BookingURL    *string   `bun:"booking_url"`
	// HiddenAt 有值表示帳號刪除中，設計師頁不顯示。
	HiddenAt  *time.Time `bun:"hidden_at"`
	CreatedAt time.Time  `bun:"created_at,notnull"`
	UpdatedAt time.Time  `bun:"updated_at,notnull"`
}

// ServiceItem 是設計師的一個服務項目。
type ServiceItem struct {
	bun.BaseModel `bun:"table:designer_services"`

	ID         uuid.UUID `bun:"id,pk,type:uuid"`
	DesignerID uuid.UUID `bun:"designer_id,type:uuid,notnull"`
	Name       string    `bun:"name,notnull"`
	// DurationMinutes 是服務時間，沒填時為 nil。
	DurationMinutes *int `bun:"duration_minutes"`
	// Price 是新台幣整數。
	Price           int       `bun:"price,notnull"`
	PriceIsStarting bool      `bun:"price_is_starting,notnull"`
	Position        int       `bun:"position,notnull"`
	CreatedAt       time.Time `bun:"created_at,notnull"`
	UpdatedAt       time.Time `bun:"updated_at,notnull"`
}

// ServiceItemInput 是設計師填寫的服務項目。
type ServiceItemInput struct {
	Name            string
	DurationMinutes *int
	Price           int
	PriceIsStarting bool
}

// Profile 是設計師頁的內容；Services 依設計師排定的順序。
type Profile struct {
	Designer Designer
	Services []ServiceItem
}

// ContactInput 是設計師填寫的聯繫方式；空字串代表清除。
type ContactInput struct {
	LineID     string
	Instagram  string
	Phone      string
	BookingURL string
}
