package handler

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

// videoWebhook 接收影片服務的轉檔結果。本文大小已由 limitBody 限制；簽章用原始本文驗證，所以先整個讀進來。
func (h *Handler) videoWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		requestErrorHandler(w, r, err)
		return
	}
	ev, err := cloudflare.ParseWebhook([]byte(r.Header.Get("Webhook-Signature")), body, h.cfg.VideoWebhookSecret, time.Now())
	switch {
	case errors.Is(err, cloudflare.ErrInvalidSignature):
		writeProblem(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "簽章不正確")
		return
	case err != nil:
		requestErrorHandler(w, r, err)
		return
	}
	if err := h.work.HandleVideoEvent(r.Context(), ev); err != nil {
		slog.ErrorContext(r.Context(), "handle video event", "video_id", ev.VideoID, "err", err)
		writeInternalError(w)
		return
	}
	w.WriteHeader(http.StatusOK)
}
