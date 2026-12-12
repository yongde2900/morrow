package logtest_test

import (
	"bytes"
	"io"
	"log"
	"log/slog"
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/internal/platform/logtest"
)

func assertBothLogged(t *testing.T, output string) {
	t.Helper()
	for _, want := range []string{"from slog", "from log"} {
		if !strings.Contains(output, want) {
			t.Errorf("log = %q, want %q", output, want)
		}
	}
}

func TestCaptureReceivesSlogAndLog(t *testing.T) {
	buf := logtest.Capture(t)

	slog.Info("from slog")
	log.Print("from log")

	assertBothLogged(t, buf.String())
}

func TestCaptureToWritesToGivenWriter(t *testing.T) {
	var buf bytes.Buffer
	logtest.CaptureTo(t, &buf)

	slog.Info("from slog")
	log.Print("from log")

	assertBothLogged(t, buf.String())
}

func TestCaptureRestoresLoggers(t *testing.T) {
	for name, capture := range map[string]func(*testing.T){
		"Capture":   func(t *testing.T) { logtest.Capture(t) },
		"CaptureTo": func(t *testing.T) { logtest.CaptureTo(t, io.Discard) },
	} {
		t.Run(name, func(t *testing.T) {
			logger, writer, flags := slog.Default(), log.Writer(), log.Flags()

			t.Run("capture", func(t *testing.T) {
				capture(t)
				if slog.Default() == logger || log.Writer() == writer {
					t.Fatal("loggers were not replaced")
				}
			})

			if slog.Default() != logger {
				t.Error("slog.Default() was not restored")
			}
			if log.Writer() != writer {
				t.Errorf("log.Writer() = %v, want %v", log.Writer(), writer)
			}
			if log.Flags() != flags {
				t.Errorf("log.Flags() = %d, want %d", log.Flags(), flags)
			}
		})
	}
}
