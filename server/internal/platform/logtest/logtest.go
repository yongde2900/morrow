// Package logtest 讓測試檢查寫出的 log。
package logtest

import (
	"bytes"
	"io"
	"log"
	"log/slog"
	"testing"

	"github.com/yongde2900/morrow/server/internal/platform/logctx"
)

// Capture 把 slog 和 log 的輸出收進回傳的 buffer，測試結束時還原。
// 它改的是全域 logger，不能和 t.Parallel() 併用。
func Capture(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	CaptureTo(t, &buf)
	return &buf
}

// CaptureTo 和 Capture 一樣，但寫進 w，給需要自訂 writer 的測試用。
func CaptureTo(t *testing.T, w io.Writer) {
	t.Helper()
	// slog.SetDefault 也會接管 log package，只換回 slog 的預設值不會復原它。
	logger, writer, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	slog.SetDefault(slog.New(logctx.NewHandler(slog.NewTextHandler(w, nil))))
}
