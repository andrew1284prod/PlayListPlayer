package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
)

type linkInfo struct {
	Raw        string
	Kind       string // playlist, video, video_playlist, dir, m3u, local, unknown
	VideoID    string
	ListID     string
	Normalized string
	HintKey    string
}

func validYouTubeID(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func classifyLink(raw string) linkInfo {
	raw = strings.TrimSpace(raw)
	info := linkInfo{Raw: raw, Kind: "unknown", HintKey: "link_hint_unknown"}
	if raw == "" {
		return info
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		u, err := url.Parse(raw)
		if err != nil {
			return info
		}
		host := strings.ToLower(u.Hostname())
		ytHost := host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") ||
			host == "youtu.be" || host == "youtube-nocookie.com"
		if !ytHost {
			return info
		}
		listID := strings.TrimSpace(u.Query().Get("list"))
		if !validYouTubeID(listID) {
			listID = ""
		}
		vid := ""
		if host == "youtu.be" {
			vid = strings.Trim(u.Path, "/")
			if i := strings.IndexAny(vid, "/?#"); i >= 0 {
				vid = vid[:i]
			}
		} else {
			vid = u.Query().Get("v")
			if vid == "" {
				parts := strings.Split(strings.Trim(u.Path, "/"), "/")
				if len(parts) >= 2 {
					switch parts[0] {
					case "shorts", "live", "embed", "v":
						vid = parts[1]
					}
				}
			}
		}
		if !validYouTubeID(vid) {
			vid = ""
		}
		info.VideoID = vid
		info.ListID = listID
		switch {
		case vid != "" && listID != "":
			info.Kind = "video_playlist"
			info.HintKey = "link_hint_video_playlist"
			info.Normalized = "https://www.youtube.com/watch?v=" + vid + "&list=" + listID
		case vid != "":
			info.Kind = "video"
			info.HintKey = "link_hint_video"
			info.Normalized = "https://www.youtube.com/watch?v=" + vid
		case listID != "":
			info.Kind = "playlist"
			info.HintKey = "link_hint_playlist"
			info.Normalized = "https://www.youtube.com/playlist?list=" + listID
		}
		return info
	}
	exp := expandUser(raw)
	if st, err := os.Stat(exp); err == nil && st.IsDir() {
		info.Kind = "dir"
		info.HintKey = "link_hint_local_dir"
		info.Normalized = raw
		return info
	}
	lower := strings.ToLower(raw)
	if strings.HasSuffix(lower, ".m3u") {
		info.Kind = "m3u"
		info.HintKey = "link_hint_local_m3u"
		info.Normalized = raw
		return info
	}
	if st, err := os.Stat(exp); err == nil && !st.IsDir() {
		info.Kind = "local"
		info.HintKey = "link_hint_local"
		info.Normalized = raw
		return info
	}
	if strings.ContainsAny(raw, "/\\") || strings.HasPrefix(raw, "~") ||
		audioExts[filepath.Ext(lower)] {
		info.Kind = "local"
		info.HintKey = "link_hint_local"
		info.Normalized = raw
	}
	return info
}

func resolveLink(raw, mode string) (target, kind string, single bool) {
	info := classifyLink(raw)
	switch info.Kind {
	case "playlist":
		return info.Normalized, "ytplaylist", false
	case "video":
		return info.Normalized, "ytvideo", true
	case "video_playlist":
		if mode == "playlist" {
			return "https://www.youtube.com/playlist?list=" + info.ListID, "ytplaylist", false
		}
		return "https://www.youtube.com/watch?v=" + info.VideoID, "ytvideo", true
	case "dir", "m3u", "local":
		return info.Normalized, info.Kind, false
	}
	return "", "", false
}

func linkIsPlayable(raw string) bool {
	info := classifyLink(raw)
	return info.Kind != "unknown"
}

func (a *App) openLinkModal() {
	a.showLink = true
	a.linkBuffer = []rune(a.conf.PlaylistURL)
	a.linkMode = a.conf.LinkMode
	if a.linkMode != "video" && a.linkMode != "playlist" {
		a.linkMode = "video"
	}
	a.linkErr = ""
	a.showHelp = false
	a.showLog = false
}

func (a *App) closeLinkModal() {
	a.showLink = false
	a.linkErr = ""
}

func (a *App) linkChanged() {
	urlText := string(a.linkBuffer)
	if a.conf.PlaylistURL == urlText {
		return
	}
	a.conf.PlaylistURL = urlText
	a.linkErr = ""
	info := classifyLink(urlText)
	if info.Kind == "video_playlist" {
		if a.linkMode != "playlist" && a.linkMode != "video" {
			a.linkMode = "video"
		}
		a.conf.LinkMode = a.linkMode
	} else {
		a.conf.LinkMode = ""
	}
	if !a.persistConfig() {
		a.linkErr = a.t("save_error")
	}
}

func (a *App) linkToggleMode() {
	if info := classifyLink(string(a.linkBuffer)); info.Kind != "video_playlist" {
		return
	}
	if a.linkMode == "playlist" {
		a.linkMode = "video"
	} else {
		a.linkMode = "playlist"
	}
	a.conf.LinkMode = a.linkMode
	a.linkErr = ""
	if !a.persistConfig() {
		a.linkErr = a.t("save_error")
	}
}

func (a *App) linkLaunch() {
	raw := string(a.linkBuffer)
	info := classifyLink(raw)
	if info.Kind == "unknown" {
		a.linkErr = a.t("link_hint_unknown")
		return
	}
	if info.Kind == "video_playlist" && a.linkMode != "playlist" {
		a.linkMode = "video"
	}
	target, kind, single := resolveLink(raw, a.linkMode)
	if target == "" || kind == "" {
		a.linkErr = a.t("link_hint_unknown")
		return
	}
	a.conf.PlaylistURL = raw
	if info.Kind == "video_playlist" {
		a.conf.LinkMode = a.linkMode
	} else {
		a.conf.LinkMode = ""
	}
	if !a.persistConfig() {
		a.linkErr = a.t("save_error")
		return
	}
	a.log("link launch: " + info.Kind + " -> " + target)
	a.closeLinkModal()
	a.startLinkTarget(target, kind, single)
}

func (a *App) handleLinkKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEscape:
		a.closeLinkModal()
	case tcell.KeyEnter:
		a.linkLaunch()
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if len(a.linkBuffer) > 0 {
			a.linkBuffer = a.linkBuffer[:len(a.linkBuffer)-1]
			a.linkChanged()
		}
	case tcell.KeyTab, tcell.KeyLeft, tcell.KeyRight:
		a.linkToggleMode()
	case tcell.KeyCtrlU:
		if len(a.linkBuffer) > 0 {
			a.linkBuffer = nil
			a.linkChanged()
		}
	default:
		r := ev.Rune()
		if r >= 32 && r != 127 {
			a.linkBuffer = append(a.linkBuffer, r)
			a.linkChanged()
		}
	}
}

func (a *App) handleLinkMouse(ev *tcell.EventMouse) {
	x, y := ev.Position()
	btns := ev.Buttons()
	if btns&tcell.Button1 == 0 {
		return
	}
	if a.linkLaunchBBox != nil && a.linkLaunchBBox.contains(x, y) {
		a.linkLaunch()
		return
	}
	if a.linkChoiceVideoBBox != nil && a.linkChoiceVideoBBox.contains(x, y) {
		if a.linkMode != "video" {
			a.linkMode = "video"
			a.conf.LinkMode = a.linkMode
			a.linkErr = ""
			if !a.persistConfig() {
				a.linkErr = a.t("save_error")
			}
		}
		return
	}
	if a.linkChoicePlaylistBBox != nil && a.linkChoicePlaylistBBox.contains(x, y) {
		if a.linkMode != "playlist" {
			a.linkMode = "playlist"
			a.conf.LinkMode = a.linkMode
			a.linkErr = ""
			if !a.persistConfig() {
				a.linkErr = a.t("save_error")
			}
		}
		return
	}
}
