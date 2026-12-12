package logtest_test

import (
	"log"
	"log/slog"
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/internal/platform/logtest"
)

func TestCaptureReceivesSlogAndLog(t *testing.T) {
	buf := logtest.Capture(t)

	slog.Info("from slog")
	log.Print("from log")

	for _, want := range []string{"from slog", "from log"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log = %q, want %q", buf, want)
		}
	}
}

func TestCaptureRestoresLoggers(t *testing.T) {
	logger, writer, flags := slog.Default(), log.Writer(), log.Flags()

	t.Run("capture", func(t *testing.T) { logtest.Capture(t) })

	if slog.Default() != logger {
		t.Error("slog.Default() was not restored")
	}
	if log.Writer() != writer {
		t.Errorf("log.Writer() = %v, want %v", log.Writer(), writer)
	}
	if log.Flags() != flags {
		t.Errorf("log.Flags() = %d, want %d", log.Flags(), flags)
	}
}
