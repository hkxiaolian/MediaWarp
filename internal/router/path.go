package router

import "strings"

// cleanRequestPath 合并请求路径中重复的斜杠。
//
// 部分客户端（如 Emby for Kodi 插件）在拼接服务器地址与 /emby 前缀时，
// 会产生 //emby/... 这类双斜杠路径，导致锚定（^...$）的路由正则匹配失败，
// 请求被直接透传给上游而绕过 VideosHandler 等处理逻辑。
// 该函数仅用于路由匹配时的路径规范化，不修改原始请求对象。
func cleanRequestPath(path string) string {
	if !strings.Contains(path, "//") {
		return path
	}
	var b strings.Builder
	b.Grow(len(path))
	for i := range len(path) {
		if path[i] == '/' && i > 0 && path[i-1] == '/' {
			continue
		}
		b.WriteByte(path[i])
	}
	return b.String()
}
