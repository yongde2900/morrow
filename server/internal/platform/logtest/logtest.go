// Package logtest 讓測試檢查寫出的 log。
package logtest

import (
	"bytes"
	"log"
	"log/slog"
	"testing"
)

// Capture 把 slog 和 log 的輸出收進回傳的 buffer，測試結束時還原。
// 它改的是全域 logger，不能和 t.Parallel() 併用。
func Capture(t *testing.T) *bytes.Buffer {
	t.Helper()
	// slog.SetDefault 也會接管 log package，只換回 slog 的預設值不會復原它。
	logger, writer, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	return &buf
}
