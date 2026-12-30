package main

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"
)

type videoMeta struct {
	Key      string
	URL      string
	Title    string
	Artist   string
	Duration float64
	Err      string
}

func fetchVideoMeta(url string) (videoMeta, error) {
	bin, err := exec.LookPath("ytdlp-go")
	if err != nil {
		return videoMeta{}, err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cmd := exec.CommandContext(ctx, bin, "--dump-json", url)
		cmd.Env = cleanHelperEnv()
		out, err := cmd.Output()
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		var raw struct {
			Title    string  `json:"title"`
			Author   string  `json:"author"`
			Uploader string  `json:"uploader"`
			Duration float64 `json:"duration"`
		}
		if err := json.Unmarshal(out, &raw); err != nil {
			lastErr = err
			continue
		}
		artist := strings.TrimSpace(raw.Author)
		if artist == "" {
			artist = strings.TrimSpace(raw.Uploader)
		}
		return videoMeta{Title: strings.TrimSpace(raw.Title), Artist: artist, Duration: raw.Duration}, nil
	}
	return videoMeta{}, lastErr
}
