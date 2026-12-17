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
// 寬高是播放時看到的尺寸：串流帶有 90 或 270 度的旋轉（新格式的 displaymatrix，或舊格式的 rotate 標籤）時會交換。
func probe(ctx context.Context, path string) (probeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height:stream_tags=rotate:stream_side_data=rotation:format=duration", "-of", "json", path).Output()
	if err != nil {
		return probeResult{}, fmt.Errorf("ffprobe: %w", err)
	}
	var parsed struct {
		Streams []struct {
			Width    int               `json:"width"`
			Height   int               `json:"height"`
			Tags     map[string]string `json:"tags"`
			SideData []struct {
				Rotation *float64 `json:"rotation"`
			} `json:"side_data_list"`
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
	stream := parsed.Streams[0]
	res := probeResult{
		Duration: time.Duration(math.Round(seconds*1000)) * time.Millisecond,
		Width:    stream.Width,
		Height:   stream.Height,
	}
	if swapsDimensions(rotationOf(stream.Tags["rotate"], stream.SideData)) {
		res.Width, res.Height = res.Height, res.Width
	}
	return res, nil
}

// rotationOf 回傳串流的旋轉角度：優先用 displaymatrix 的 rotation，沒有時用舊格式的 rotate 標籤。
func rotationOf(tag string, sideData []struct {
	Rotation *float64 `json:"rotation"`
}) float64 {
	for _, d := range sideData {
		if d.Rotation != nil {
			return *d.Rotation
		}
	}
	r, _ := strconv.ParseFloat(tag, 64)
	return r
}

// swapsDimensions 回傳旋轉 degrees 度之後寬高會不會對調（90 或 270 度，含負的）。
func swapsDimensions(degrees float64) bool {
	quarter := math.Mod(math.Abs(degrees), 180)
	return quarter == 90
}
