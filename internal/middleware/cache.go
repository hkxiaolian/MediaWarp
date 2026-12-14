package middleware

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"

	"github.com/AkimioJR/MediaWarp/internal/cache"
	"github.com/AkimioJR/MediaWarp/internal/logging"

	"github.com/gin-gonic/gin"
)

type CacheData struct {
	StatusCode int         // code 响应码
	Header     http.Header // header 响应头信息
	Body       []byte      // body 响应体
}

// cacheHeader 是 CacheData 中除响应体以外的部分
type cacheHeader struct {
	StatusCode int         `json:"status_code"`
	Header     http.Header `json:"header"`
}

// Encode 把状态码、响应头和响应体编码成一个字节切片。
//
// 响应体按原始字节接在头部之后，不经过 JSON 编码，避免 base64 带来的约三分之一的体积膨胀
func (c *CacheData) Encode() ([]byte, error) {
	header, err := json.Marshal(cacheHeader{StatusCode: c.StatusCode, Header: c.Header})
	if err != nil {
		return nil, err
	}
	data := make([]byte, binary.MaxVarintLen64+len(header)+len(c.Body))
	offset := binary.PutUvarint(data, uint64(len(header)))
	offset += copy(data[offset:], header)
	offset += copy(data[offset:], c.Body)
	return data[:offset], nil
}

func (c *CacheData) WriteResponse(ctx *gin.Context) {
	ctx.Status(c.StatusCode)            // 设置响应码
	for key, values := range c.Header { // 设置响应头
		for _, value := range values {
			ctx.Writer.Header().Add(key, value)
		}
	}
	ctx.Writer.Write(c.Body) // 设置响应体
}

// ParseCacheData 解析 Encode 编码的数据
func ParseCacheData(data []byte) (*CacheData, error) {
	headerLength, offset := binary.Uvarint(data)
	if offset <= 0 || headerLength > uint64(len(data)-offset) {
		return nil, errors.New("缓存数据不完整")
	}
	var header cacheHeader
	if err := json.Unmarshal(data[offset:offset+int(headerLength)], &header); err != nil {
		return nil, err
	}
	return &CacheData{
		StatusCode: header.StatusCode,
		Header:     header.Header,
		Body:       data[offset+int(headerLength):],
	}, nil
}

// 自定义的请求响应器
//
// 在写出响应的同时缓冲响应体，用于记录缓存数据
//
// 响应体超过 Limit 后停止缓冲：这样的响应不会被缓存，没有必要继续占用内存
type WriterWarp struct {
	gin.ResponseWriter
	Body  bytes.Buffer
	Limit int // 最多缓冲的响应体字节数

	dropped bool // 响应体已超过 Limit
}

var _ gin.ResponseWriter = (*WriterWarp)(nil)

func (w *WriterWarp) Write(data []byte) (int, error) {
	if w.Body.Len()+len(data) > w.Limit {
		w.dropped = true
	}
	if !w.dropped {
		w.Body.Write(data)
	}
	return w.ResponseWriter.Write(data)
}

// WriteString 同样经过缓冲，否则以字符串写出的响应体不会被记录
func (w *WriterWarp) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

// 计算Key时忽略的查询参数
var CacheKeyIgnoreQuery = []string{
	"api_key",
	"ApiKey", // Jellyfin 12 使用大写 ApiKey

	// Fileball
	"starttimeticks",
	"x-playback-session-id",

	// Emby
	"playsessionid",
	"tag", // 忽略 ImageTag 参数，防止 Emby 重启后缓存失效
}

// 计算Key时忽略的请求头
// var cacheKeyIgnoreHeaders = []string{
// 	"Range",
// 	"Host",
// 	"Referrer",
// 	"Connection",
// 	"Accept",
// 	"Accept-Encoding",
// 	"Accept-Language",
// 	"Cache-Control",
// 	"Upgrade-Insecure-Requests",
// 	"Referer",
// 	"Origin",

// 	// StreamMusic
// 	"X-Streammusic-Audioid",
// 	"X-Streammusic-Savepath",

// 	// IP
// 	"X-Forwarded-For",
// 	"X-Real-IP",
// 	"Forwarded",
// 	"Client-IP",
// 	"True-Client-IP",
// 	"CF-Connecting-IP",
// 	"X-Cluster-Client-IP",
// 	"Fastly-Client-IP",
// 	"X-Client-IP",
// 	"X-ProxyUser-IP",
// 	"Via",
// 	"Forwarded-For",
// 	"X-From-Cdn",
// }

func getCacheKey(ctx *gin.Context) string {
	var (
		path  string     = ctx.Request.URL.Path    // 请求路径
		query url.Values = ctx.Request.URL.Query() // 查询参数
		// header    http.Header = ctx.Request.Header      // 请求头
		// headerStr string      = ""                      // 请求头字符串
	)

	// 将查询参数转化为字符串
	for _, key := range CacheKeyIgnoreQuery {
		query.Del(key)
	}
	for key, values := range query { // 对查询参数的值进行排序
		sort.Strings(values)
		query[key] = values
	}

	// 将请求头转化为字符串
	// for _, key := range cacheKeyIgnoreHeaders {
	// 	header.Del(key)
	// }
	// headKeys := make([]string, 0, len(header))
	// for key := range header {
	// 	headKeys = append(headKeys, key)
	// }
	// sort.Strings(headKeys) // 对请求头的键进行排序
	// for _, key := range headKeys {
	// 	sort.Strings(header[key]) // 对请求头的值进行排序
	// 	headerStr += fmt.Sprintf("%s=%s;", key, strings.Join(header[key], "|"))
	// }

	return path + query.Encode() // + headerStr
}

func getCacheBaseFunc(cachePool *cache.Cache, cacheName string, reg string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		cacheKey := getCacheKey(ctx)
		logging.AccessDebugf(ctx, "命中 %s 缓存正则表达式: %s, CacheKey: %s", cacheName, reg, cacheKey)
		if cacheByte, err := cachePool.Get(cacheKey); err == nil {
			if cacheData, err := ParseCacheData(cacheByte); err == nil {
				logging.AccessDebugf(ctx, "命中 %s 缓存: %s", cacheName, cacheKey)
				cacheData.WriteResponse(ctx)
				ctx.Abort()
				return
			} else {
				logging.AccessWarningf(ctx, "解析 %s 缓存失败: %v", cacheName, err)
			}
		}

		writer := &WriterWarp{
			ResponseWriter: ctx.Writer,
			Limit:          cachePool.MaxEntrySize(),
		}
		ctx.Writer = writer

		ctx.Next() // 处理请求

		code := ctx.Writer.Status()
		if code >= http.StatusOK && code < http.StatusMultipleChoices { // 响应是2xx的成功响应，更新缓存记录
			if writer.dropped {
				logging.AccessDebugf(ctx, "响应体超过 %d 字节, 不进行 %s 缓存", writer.Limit, cacheName)
				return
			}
			cacheData := &CacheData{ // 创建缓存数据
				StatusCode: code, //ctx.Request.Response.StatusCode,
				Header:     ctx.Writer.Header().Clone(),
				Body:       writer.Body.Bytes(),
			}

			cacheByte, err := cacheData.Encode()
			if err != nil {
				logging.AccessWarningf(ctx, "编码 %s 缓存失败: %v", cacheName, err)
				return
			}
			stored, err := cachePool.Set(cacheKey, cacheByte)
			switch {
			case err != nil:
				logging.AccessWarningf(ctx, "写入 %s 缓存失败: %v", cacheName, err)
			case !stored:
				logging.AccessDebugf(ctx, "缓存数据 %d 字节超过单条上限 %d 字节, 不进行 %s 缓存", len(cacheKey)+len(cacheByte), cachePool.MaxEntrySize(), cacheName)
			default:
				logging.AccessDebugf(ctx, "写入 %s 缓存成功", cacheName)
			}
		} else {
			logging.AccessDebugf(ctx, "响应码为: %d, 不进行 %s 缓存", code, cacheName)
		}
	}
}
