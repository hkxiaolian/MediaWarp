package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/AkimioJR/MediaWarp/internal/cache"

	"github.com/gin-gonic/gin"
)

func newTestCache(t *testing.T, maxSizeMB int) *cache.Cache {
	t.Helper()
	testCache, err := cache.New(time.Minute, maxSizeMB)
	if err != nil {
		t.Fatalf("创建缓存失败: %v", err)
	}
	return testCache
}

// TestCacheDataEncodeAndParse 验证编码后的缓存数据能原样解析回来，包括二进制响应体
func TestCacheDataEncodeAndParse(t *testing.T) {
	binary := make([]byte, 4*256)
	for i := range binary {
		binary[i] = byte(i)
	}
	testCases := map[string]struct {
		statusCode int
		header     http.Header
		body       []byte
	}{
		"二进制响应体":    {http.StatusOK, http.Header{"Content-Type": {"image/jpeg"}, "Cache-Control": {"max-age=60"}}, binary},
		"同名响应头有多个值": {http.StatusOK, http.Header{"Set-Cookie": {"a=1", "b=2"}}, []byte("hello")},
		"空响应体":      {http.StatusNoContent, http.Header{}, nil},
	}
	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			encoded, err := (&CacheData{StatusCode: testCase.statusCode, Header: testCase.header, Body: testCase.body}).Encode()
			if err != nil {
				t.Fatalf("编码失败: %v", err)
			}
			got, err := ParseCacheData(encoded)
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if got.StatusCode != testCase.statusCode {
				t.Errorf("响应码为 %d, 期望 %d", got.StatusCode, testCase.statusCode)
			}
			if !reflect.DeepEqual(got.Header, testCase.header) {
				t.Errorf("响应头为 %v, 期望 %v", got.Header, testCase.header)
			}
			if !bytes.Equal(got.Body, testCase.body) {
				t.Errorf("响应体不一致: 长度 %d, 期望 %d", len(got.Body), len(testCase.body))
			}
		})
	}
}

// TestCacheDataEncodedSize 验证编码后的数据只比响应体多出头部，不会被 base64 放大
func TestCacheDataEncodedSize(t *testing.T) {
	body := bytes.Repeat([]byte("a"), 1<<20)
	encoded, err := (&CacheData{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"image/jpeg"}}, Body: body}).Encode()
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if extra := len(encoded) - len(body); extra > 256 {
		t.Errorf("编码后比响应体多出 %d 字节, 期望不超过 256 字节", extra)
	}
}

// TestParseCacheDataRejectsInvalidData 验证残缺的缓存数据不会被解析成错误的响应
func TestParseCacheDataRejectsInvalidData(t *testing.T) {
	valid, err := (&CacheData{StatusCode: http.StatusOK, Header: http.Header{}, Body: []byte("body")}).Encode()
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	testCases := map[string][]byte{
		"空数据":       {},
		"只有长度前缀":    valid[:1],
		"头部被截断":     valid[:len(valid)-6],
		"头部不是 JSON": {1, 'x', 'y'},
	}
	for name, data := range testCases {
		if got, err := ParseCacheData(data); err == nil {
			t.Errorf("%s: 应当解析失败, 实际得到 %+v", name, got)
		}
	}
}

// newWriterWarp 创建一个写入 httptest 录制器的 WriterWarp
func newWriterWarp(t *testing.T, recorder *httptest.ResponseRecorder, limit int) *WriterWarp {
	t.Helper()
	ctx, _ := gin.CreateTestContext(recorder)
	return &WriterWarp{ResponseWriter: ctx.Writer, Limit: limit}
}

// TestWriterWarpStopsBufferingBeyondLimit 验证响应体超过上限后不再缓冲，但仍然完整写给客户端
func TestWriterWarpStopsBufferingBeyondLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	chunks := []string{"0123", "4567", "89"}
	testCases := map[string]struct {
		limit       int
		wantBuffer  string
		wantDropped bool
	}{
		"刚好达到上限":   {10, "0123456789", false},
		"超过上限":     {9, "01234567", true},
		"第一次写入就超过": {2, "", true},
	}
	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writer := newWriterWarp(t, recorder, testCase.limit)
			for _, chunk := range chunks {
				if _, err := writer.Write([]byte(chunk)); err != nil {
					t.Fatalf("写出响应体失败: %v", err)
				}
			}
			if recorder.Body.String() != "0123456789" {
				t.Errorf("写给客户端的内容为 %q, 期望 %q", recorder.Body.String(), "0123456789")
			}
			if got := writer.Body.String(); got != testCase.wantBuffer {
				t.Errorf("缓冲的内容为 %q, 期望 %q", got, testCase.wantBuffer)
			}
			if writer.dropped != testCase.wantDropped {
				t.Errorf("dropped 为 %t, 期望 %t", writer.dropped, testCase.wantDropped)
			}
		})
	}
}

// TestWriterWarpBuffersStringWrites 验证以字符串写出的响应体同样会被缓冲
func TestWriterWarpBuffersStringWrites(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var captured string
	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		writer := &WriterWarp{ResponseWriter: ctx.Writer, Limit: 64}
		ctx.Writer = writer
		ctx.Next()
		captured = writer.Body.String()
	})
	router.GET("/", func(ctx *gin.Context) {
		ctx.String(http.StatusOK, "hello")
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if recorder.Body.String() != "hello" || captured != "hello" {
		t.Errorf("客户端收到 %q, 缓冲到 %q, 期望都是 %q", recorder.Body.String(), captured, "hello")
	}
}

// newCacheRouter 创建带缓存中间件的路由，用于测试图片、字幕这类响应的缓存
func newCacheRouter(t *testing.T, testCache *cache.Cache, downstream gin.HandlerFunc) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/Items/1/Images/Primary", getCacheBaseFunc(testCache, "图片", "reg"), downstream)
	return router
}

func getImage(router *gin.Engine) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/Items/1/Images/Primary?maxWidth=400", nil))
	return recorder
}

// TestResponseCache 验证第二次请求直接命中缓存，不再交给下游处理
func TestResponseCache(t *testing.T) {
	image := bytes.Repeat([]byte("img"), 8<<10)
	calls := 0
	router := newCacheRouter(t, newTestCache(t, 1), func(ctx *gin.Context) {
		calls++
		ctx.Data(http.StatusOK, "image/png", image)
	})

	first := getImage(router)
	second := getImage(router)
	if calls != 1 {
		t.Errorf("下游应只处理一次请求, 实际处理了 %d 次", calls)
	}
	for name, response := range map[string]*httptest.ResponseRecorder{"第一次": first, "第二次": second} {
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" || !bytes.Equal(response.Body.Bytes(), image) {
			t.Errorf("%s请求的响应与下游写出的不一致: 状态码 %d, 响应头 %v, 响应体长度 %d", name, response.Code, response.Header(), response.Body.Len())
		}
	}
}

// TestResponseCacheSkipsOversizedResponse 验证超过单条上限的响应不被缓存，每次都交给下游处理
func TestResponseCacheSkipsOversizedResponse(t *testing.T) {
	testCache := newTestCache(t, 1)
	image := make([]byte, testCache.MaxEntrySize()+1)
	calls := 0
	router := newCacheRouter(t, testCache, func(ctx *gin.Context) {
		calls++
		ctx.Data(http.StatusOK, "image/png", image)
	})

	first := getImage(router)
	second := getImage(router)
	if calls != 2 {
		t.Errorf("下游应处理两次请求, 实际处理了 %d 次", calls)
	}
	for name, response := range map[string]*httptest.ResponseRecorder{"第一次": first, "第二次": second} {
		if !bytes.Equal(response.Body.Bytes(), image) {
			t.Errorf("%s请求的响应不完整: 长度 %d, 期望 %d", name, response.Body.Len(), len(image))
		}
	}
}

// TestResponseCacheSkipsNonSuccessResponse 验证失败的响应不被缓存
func TestResponseCacheSkipsNonSuccessResponse(t *testing.T) {
	calls := 0
	router := newCacheRouter(t, newTestCache(t, 1), func(ctx *gin.Context) {
		calls++
		ctx.Status(http.StatusNotFound)
	})

	getImage(router)
	getImage(router)
	if calls != 2 {
		t.Errorf("下游应处理两次请求, 实际处理了 %d 次", calls)
	}
}
