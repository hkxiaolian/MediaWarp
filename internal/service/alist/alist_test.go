package alist

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// requestLog 记录测试服务器收到的请求，供断言使用。
type requestLog struct {
	mutex      sync.Mutex
	loginCalls int
	tokens     []string // 每个 fs/get 请求携带的 Authorization
}

func (log *requestLog) addLogin() {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	log.loginCalls++
}

func (log *requestLog) addToken(token string) {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	log.tokens = append(log.tokens, token)
}

func (log *requestLog) snapshot() (loginCalls int, tokens []string) {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	return log.loginCalls, append([]string(nil), log.tokens...)
}

// newTestServer 启动一个模拟 Alist 的测试服务器：登录接口签发 fresh-token，fs/get 只接受它。
func newTestServer(t *testing.T, log *requestLog) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			log.addLogin()
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"token":"fresh-token"}}`))
		case "/api/fs/get":
			log.addToken(r.Header.Get("Authorization"))
			if r.Header.Get("Authorization") != "fresh-token" {
				_, _ = w.Write([]byte(`{"code":401,"message":"token is expired","data":null}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"name":"a.mkv","size":123}}`))
		default:
			t.Errorf("意外的请求路径: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// newTestClient 构造一个指向测试服务器的客户端，并预置一个本地尚未过期的令牌。
func newTestClient(t *testing.T, server *httptest.Server, username, password string) *Client {
	t.Helper()
	baseURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("解析测试服务器地址失败: %v", err)
	}
	return &Client{
		baseURL:  baseURL,
		username: username,
		password: password,
		client:   server.Client(),
		token: alistToken{
			value:    "stale-token",
			expireAt: time.Now().Add(time.Hour),
		},
	}
}

func cachedToken(client *Client) string {
	client.token.mutex.RLock()
	defer client.token.mutex.RUnlock()
	return client.token.value
}

// TestFsGetReloginOnExpiredToken 验证令牌被服务端拒绝时，丢弃缓存、重新登录并重试一次。
func TestFsGetReloginOnExpiredToken(t *testing.T) {
	log := &requestLog{}
	client := newTestClient(t, newTestServer(t, log), "user", "pass")

	data, err := client.FsGet(&FsGetRequest{Path: "/a.mkv", Page: 1})
	if err != nil {
		t.Fatalf("FsGet 失败: %v", err)
	}
	if data.Name != "a.mkv" || data.Size != 123 {
		t.Errorf("FsGet 返回的数据不符合预期: %+v", data)
	}

	loginCalls, tokens := log.snapshot()
	if len(tokens) != 2 || tokens[0] != "stale-token" || tokens[1] != "fresh-token" {
		t.Errorf("请求携带的令牌不符合预期（应为 stale-token 后跟 fresh-token）: %v", tokens)
	}
	if loginCalls != 1 {
		t.Errorf("重新登录次数不符合预期: %d", loginCalls)
	}
	if token := cachedToken(client); token != "fresh-token" {
		t.Errorf("缓存的令牌未更新为重新登录得到的令牌: %q", token)
	}
}

// TestFsGetReloginStillRejected 验证重新登录后仍被拒绝时，只重试一次并返回可识别的错误。
func TestFsGetReloginStillRejected(t *testing.T) {
	log := &requestLog{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			log.addLogin()
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"token":"fresh-token"}}`))
		case "/api/fs/get":
			log.addToken(r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"code":401,"message":"token is expired","data":null}`))
		default:
			t.Errorf("意外的请求路径: %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server, "user", "pass")
	_, err := client.FsGet(&FsGetRequest{Path: "/a.mkv", Page: 1})
	if !errors.Is(err, ExpiredTokenError) {
		t.Errorf("错误应能被 errors.Is 识别为 ExpiredTokenError: %v", err)
	}
	if !strings.Contains(err.Error(), "重新登录后令牌仍被拒绝") {
		t.Errorf("错误信息应说明重新登录后仍被拒绝: %v", err)
	}
	loginCalls, tokens := log.snapshot()
	if loginCalls != 1 || len(tokens) != 2 {
		t.Errorf("应只重新登录并重试一次，登录次数: %d, fs/get 请求次数: %d", loginCalls, len(tokens))
	}
}

// TestFsGetExpiredTokenWithoutCredentials 验证未配置登录凭据时，令牌失效直接返回可识别的错误，不重试。
func TestFsGetExpiredTokenWithoutCredentials(t *testing.T) {
	log := &requestLog{}
	client := newTestClient(t, newTestServer(t, log), "", "")

	_, err := client.FsGet(&FsGetRequest{Path: "/a.mkv", Page: 1})
	if !errors.Is(err, ExpiredTokenError) {
		t.Errorf("错误应能被 errors.Is 识别为 ExpiredTokenError: %v", err)
	}
	if !strings.Contains(err.Error(), "请更新配置中的 token") {
		t.Errorf("错误信息应提示更新配置中的 token: %v", err)
	}

	loginCalls, tokens := log.snapshot()
	if len(tokens) != 1 {
		t.Errorf("不应重试，fs/get 请求次数: %d", len(tokens))
	}
	if loginCalls != 0 {
		t.Errorf("不应尝试登录，登录次数: %d", loginCalls)
	}
	if token := cachedToken(client); token != "stale-token" {
		t.Errorf("没有登录凭据时不应丢弃令牌，实际: %q", token)
	}
}

// TestFsGetAPIError 验证其他响应码的错误保持原有格式，且不会被识别为令牌失效。
func TestFsGetAPIError(t *testing.T) {
	log := &requestLog{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		log.addToken(r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":500,"message":"internal error","data":null}`))
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server, "user", "pass")
	_, err := client.FsGet(&FsGetRequest{Path: "/a.mkv", Page: 1})

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("错误应能被 errors.As 识别为 *APIError: %v", err)
	}
	const want = "请求失败, HTTP 状态码: 500, 响应状态码: 500, 响应信息: internal error"
	if apiErr.Error() != want {
		t.Errorf("错误信息不符合预期。期望: %s, 实际: %s", want, apiErr.Error())
	}
	if apiErr.Code != 500 {
		t.Errorf("响应状态码不符合预期: %d", apiErr.Code)
	}
	if errors.Is(err, ExpiredTokenError) {
		t.Errorf("响应码 500 不应被识别为令牌失效: %v", err)
	}
	if _, tokens := log.snapshot(); len(tokens) != 1 {
		t.Errorf("不应重试，fs/get 请求次数: %d", len(tokens))
	}
}

// TestFsGetLoginWithoutToken 验证登录响应中没有令牌时报错，而不是带着空令牌继续请求。
func TestFsGetLoginWithoutToken(t *testing.T) {
	log := &requestLog{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			log.addLogin()
		case "/api/fs/get":
			log.addToken(r.Header.Get("Authorization"))
		default:
			t.Errorf("意外的请求路径: %s", r.URL.Path)
		}
		// Alist 在用户名或密码错误时仍返回 200，只是 data 中没有令牌
		_, _ = w.Write([]byte(`{"code":200,"message":"username or password is wrong","data":null}`))
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server, "user", "wrong-pass")
	client.token = alistToken{} // 没有可用令牌，必须登录

	_, err := client.FsGet(&FsGetRequest{Path: "/a.mkv", Page: 1})
	if err == nil || !strings.Contains(err.Error(), "登录失败") {
		t.Errorf("登录响应中没有令牌时应报错: %v", err)
	}
	if token := cachedToken(client); token != "" {
		t.Errorf("不应缓存空令牌: %q", token)
	}
	loginCalls, tokens := log.snapshot()
	if loginCalls != 1 {
		t.Errorf("登录次数不符合预期: %d", loginCalls)
	}
	if len(tokens) != 0 {
		t.Errorf("登录失败后不应继续请求 fs/get，请求次数: %d", len(tokens))
	}
}
