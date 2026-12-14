package localvideo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestProbeReadsDurationAndSize(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not installed", bin)
		}
	}
	path := filepath.Join(t.TempDir(), "in.mp4")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=size=360x640:rate=10:duration=2",
		"-pix_fmt", "yuv420p", "-y", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}

	got, err := probe(context.Background(), path)
	if err != nil {
		t.Fatalf("probe() error = %v", err)
	}
	if got.Width != 360 || got.Height != 640 {
		t.Fatalf("probe() size = %dx%d, want 360x640", got.Width, got.Height)
	}
	if got.Duration < 1900*time.Millisecond || got.Duration > 2200*time.Millisecond {
		t.Fatalf("probe() duration = %v, want about 2s", got.Duration)
	}
}

func TestProbeRejectsAFileThatIsNotAVideo(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	path := filepath.Join(t.TempDir(), "text.mp4")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := probe(context.Background(), path); err == nil {
		t.Fatal("probe() error = nil, want an error")
	}
}
