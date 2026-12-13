package alist

import (
	"fmt"
	"strconv"
)

// ErrorCode 是 Alist API 响应中的状态码。
type ErrorCode uint

const (
	// ExpiredTokenError 表示 Alist 拒绝了令牌。
	ExpiredTokenError ErrorCode = 401 // {"code":401,"message":"token is expired","data":null}
)

// Error 返回该状态码对应的错误信息。
func (c ErrorCode) Error() string {
	switch c {
	case ExpiredTokenError:
		return "token is expired"
	default:
		return "unknown error for code: " + strconv.Itoa(int(c))
	}
}

// APIError 表示 Alist API 返回的失败响应。
type APIError struct {
	HTTPStatus int       // HTTP 状态码
	Code       ErrorCode // 响应中的状态码
	Message    string    // 响应中的信息
}

// Error 返回请求失败的错误信息。
func (e *APIError) Error() string {
	return fmt.Sprintf("请求失败, HTTP 状态码: %d, 响应状态码: %d, 响应信息: %s", e.HTTPStatus, e.Code, e.Message)
}

// Unwrap 返回响应状态码，使 errors.Is 能用 [ExpiredTokenError] 识别令牌失效。
func (e *APIError) Unwrap() error {
	return e.Code
}
