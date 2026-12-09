package auth

import (
	"net/http"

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
)
