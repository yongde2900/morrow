package auth

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

// 回給 App 的錯誤。
var (
	ErrInvalidEmail       = apperr.New("INVALID_EMAIL", http.StatusUnprocessableEntity, "email 格式不正確")
	ErrWeakPassword       = apperr.New("WEAK_PASSWORD", http.StatusUnprocessableEntity, "密碼長度需要 8 到 128 個字元")
	ErrEmailTaken         = apperr.New("EMAIL_TAKEN", http.StatusConflict, "這個 email 已經註冊過")
	ErrInvalidCredentials = apperr.New("INVALID_CREDENTIALS", http.StatusUnauthorized, "email 或密碼不正確")
	ErrTooManyAttempts    = apperr.New("TOO_MANY_ATTEMPTS", http.StatusTooManyRequests, "登入失敗次數過多，請稍後再試")
	ErrUnauthenticated    = apperr.New("UNAUTHENTICATED", http.StatusUnauthorized, "請先登入")
	ErrInvalidPassword    = apperr.New("INVALID_PASSWORD", http.StatusUnprocessableEntity, "密碼不正確")
	ErrInvalidCancelToken = apperr.New("INVALID_CANCEL_TOKEN", http.StatusUnauthorized, "請重新登入")
)

// 登入刪除中的帳號時回給 App 的錯誤碼和 problem title。
const (
	CodeAccountPendingDeletion  = "ACCOUNT_PENDING_DELETION"
	TitleAccountPendingDeletion = "帳號刪除中"
)

// PendingDeletionError 表示密碼正確但帳號刪除中，沒有建立 session。
// CancelToken 是一次性的取消憑證，交給 CancelDeletion 使用；它能換到 session，不能寫進 log。
type PendingDeletionError struct {
	ScheduledAt time.Time
	CancelToken string
}

func (e *PendingDeletionError) Error() string {
	return CodeAccountPendingDeletion + ": " + TitleAccountPendingDeletion
}

// User 是登入用的帳號。
type User struct {
	bun.BaseModel `bun:"table:users"`

	ID              uuid.UUID  `bun:"id,pk,type:uuid"`
	Email           string     `bun:"email,notnull"`
	PasswordHash    string     `bun:"password_hash,notnull"`
	EmailVerifiedAt *time.Time `bun:"email_verified_at"`
	// 刪除帳號的申請時間和預定刪除時間，兩個欄位同時有值或同時為 nil。
	DeletionRequestedAt *time.Time `bun:"deletion_requested_at"`
	DeletionScheduledAt *time.Time `bun:"deletion_scheduled_at"`
	CreatedAt           time.Time  `bun:"created_at,notnull"`
	UpdatedAt           time.Time  `bun:"updated_at,notnull"`
}

// AuthResult 是註冊或登入成功的結果：交給 App 的 token 和使用者。
type AuthResult struct {
	Token string
	User  *User
}
