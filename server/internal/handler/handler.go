// Package handler 實作 oapi-codegen 產生的 StrictServerInterface。
package handler

import (
	"context"

	"github.com/yongde2900/morrow/server/internal/api/gen"
)

type Config struct {
	MinSupportedAppVersion string
	LatestAppVersion       string
}

type Handler struct {
	cfg Config
}

var _ gen.StrictServerInterface = (*Handler)(nil)

func New(cfg Config) *Handler {
	return &Handler{cfg: cfg}
}

func (h *Handler) GetAppConfig(ctx context.Context, _ gen.GetAppConfigRequestObject) (gen.GetAppConfigResponseObject, error) {
	return gen.GetAppConfig200JSONResponse{
		MinSupportedVersion: h.cfg.MinSupportedAppVersion,
		LatestVersion:       h.cfg.LatestAppVersion,
	}, nil
}
