package router

import (
	"testing"

	"github.com/AkimioJR/MediaWarp/constants"
)

func TestCleanRequestPath(t *testing.T) {
	testCases := []struct {
		in   string
		want string
	}{
		{"//emby/videos/5880/stream", "/emby/videos/5880/stream"}, // Emby for Kodi 插件产生的双斜杠路径
		{"/emby/videos/5880/stream", "/emby/videos/5880/stream"},  // 单斜杠路径保持不变
		{"//Videos/7750/stream", "/Videos/7750/stream"},
		{"/emby//Items/5880/PlaybackInfo", "/emby/Items/5880/PlaybackInfo"},
		{"//web/modules/htmlvideoplayer/basehtmlplayer.js", "/web/modules/htmlvideoplayer/basehtmlplayer.js"},
		// 入参是已解码的 URL.Path：多字节字符、非法 UTF-8 字节和字面量 %20 都按字节原样复制
		{"//emby/电影/5880/stream", "/emby/电影/5880/stream"},
		{"//emby/\xff\xfe/5880/stream", "/emby/\xff\xfe/5880/stream"},
		{"//emby/a%20b/5880/stream", "/emby/a%20b/5880/stream"},
		{"/v/api/v1/stream", "/v/api/v1/stream"},
		{"/", "/"},
		{"", ""},
	}
	for _, tc := range testCases {
		if got := cleanRequestPath(tc.in); got != tc.want {
			t.Errorf("cleanRequestPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestEmbyForKodiDoubleSlashRouteMatch 验证 Emby for Kodi 插件发送的 //emby/... 双斜杠
// 流请求路径经 cleanRequestPath 规范化后能被 VideosHandler 路由规则命中
func TestEmbyForKodiDoubleSlashRouteMatch(t *testing.T) {
	kodiPath := "//emby/videos/5880/stream" // 与 ctx.Request.URL.Path 相同的形态

	// 修复前：原始双斜杠路径无法被 VideosHandler 命中
	if constants.EmbyRegexp.Router.VideosHandler.MatchString(kodiPath) {
		t.Errorf("原始双斜杠路径不应被 VideosHandler 直接匹配: %q", kodiPath)
	}

	// 修复后：规范化路径必须命中，从而进入 HTTPStrm 302 重定向逻辑
	requestPath := cleanRequestPath(kodiPath)
	if !constants.EmbyRegexp.Router.VideosHandler.MatchString(requestPath) {
		t.Errorf("VideosHandler 未能匹配规范化后的路径: %q", requestPath)
	}
}
