// Package handler 實作 oapi-codegen 產生的 StrictServerInterface，負責 API 型別和領域型別的轉換。
package handler

import (
	"context"
	"net/http"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/flow/account"
)

type Config struct {
	MinSupportedAppVersion string
	LatestAppVersion       string
	// VideoWebhookSecret 是驗證影片服務 webhook 簽章的密鑰；空字串時不開放 POST /webhooks/video。
	VideoWebhookSecret string
	// DevVideo 非 nil 時掛在 /dev/video/，本機開發用的假影片服務。
	DevVideo http.Handler
}

// Deps 是 handler 呼叫的領域服務。
type Deps struct {
	Auth     *auth.Service
	Designer *designer.Service
	Account  *account.Service
	Work     *work.Service
}

type Handler struct {
	cfg      Config
	auth     *auth.Service
	designer *designer.Service
	account  *account.Service
	work     *work.Service
}

var _ gen.StrictServerInterface = (*Handler)(nil)

func (h *Handler) GetAppConfig(ctx context.Context, _ gen.GetAppConfigRequestObject) (gen.GetAppConfigResponseObject, error) {
	return gen.GetAppConfig200JSONResponse{
		MinSupportedVersion: h.cfg.MinSupportedAppVersion,
		LatestVersion:       h.cfg.LatestAppVersion,
	}, nil
}
