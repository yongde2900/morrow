// Package handler 實作 oapi-codegen 產生的 StrictServerInterface，負責 API 型別和領域型別的轉換。
package handler

import (
	"context"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/flow/account"
)

type Config struct {
	MinSupportedAppVersion string
	LatestAppVersion       string
}

type Handler struct {
	cfg      Config
	auth     *auth.Service
	designer *designer.Service
	account  *account.Service
}

var _ gen.StrictServerInterface = (*Handler)(nil)

func (h *Handler) GetAppConfig(ctx context.Context, _ gen.GetAppConfigRequestObject) (gen.GetAppConfigResponseObject, error) {
	return gen.GetAppConfig200JSONResponse{
		MinSupportedVersion: h.cfg.MinSupportedAppVersion,
		LatestVersion:       h.cfg.LatestAppVersion,
	}, nil
}
