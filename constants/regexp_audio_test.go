package constants_test

import (
	"testing"

	"github.com/AkimioJR/MediaWarp/constants"
)

func TestStreamHandlerRegexpMatchesAudio(t *testing.T) {
	embyMatch := []string{
		"/Videos/88697/stream",
		"/emby/Videos/88697/stream.strm",
		"/Audio/88697/stream",
		"/emby/Audio/88697/stream.strm",
		"/emby/audio/88697/original.mp3",
	}
	for _, path := range embyMatch {
		if !constants.EmbyRegexp.Router.VideosHandler.MatchString(path) {
			t.Errorf("Emby 流处理路由未匹配: %q", path)
		}
	}
	embyNoMatch := []string{
		"/Audio/88697/stream/extra",
		"/Items/88697/PlaybackInfo",
	}
	for _, path := range embyNoMatch {
		if constants.EmbyRegexp.Router.VideosHandler.MatchString(path) {
			t.Errorf("Emby 流处理路由不应匹配: %q", path)
		}
	}

	jellyfinMatch := []string{
		"/Videos/813a630bcf9c3f693a2ec8c498f868d2/stream",
		"/Audio/813a630bcf9c3f693a2ec8c498f868d2/stream",
		"/Audio/6c252d46-952c-5b0d-5f0e-f6e3036c0a39/original.flac",
	}
	for _, path := range jellyfinMatch {
		if !constants.JellyfinRegexp.Router.VideosHandler.MatchString(path) {
			t.Errorf("Jellyfin 流处理路由未匹配: %q", path)
		}
	}
}
