package localvideo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"time"
)

// probeTimeout 是 ffprobe 的時限，避免壞檔卡住上傳完成的處理。
const probeTimeout = 30 * time.Second

type probeResult struct {
	Duration      time.Duration
	Width, Height int
}

// probe 用 ffprobe 讀影片第一個視訊串流的寬高和整個檔案的長度；不是影片時回傳錯誤。
func probe(ctx context.Context, path string) (probeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height:format=duration", "-of", "json", path).Output()
	if err != nil {
		return probeResult{}, fmt.Errorf("ffprobe: %w", err)
	}
	var parsed struct {
		Streams []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return probeResult{}, fmt.Errorf("ffprobe: parse output: %w", err)
	}
	if len(parsed.Streams) == 0 {
		return probeResult{}, errors.New("ffprobe: no video stream")
	}
	seconds, err := strconv.ParseFloat(parsed.Format.Duration, 64)
	if err != nil || seconds < 0 {
		return probeResult{}, fmt.Errorf("ffprobe: invalid duration %q", parsed.Format.Duration)
	}
	return probeResult{
		Duration: time.Duration(math.Round(seconds*1000)) * time.Millisecond,
		Width:    parsed.Streams[0].Width,
		Height:   parsed.Streams[0].Height,
	}, nil
}
