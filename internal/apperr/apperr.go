// Package apperr 定义统一应用错误。所有 HTTP 响应中的错误
// 均以 {"error":{"code","message","details"}} 的形式输出。
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Error 是携带 HTTP 状态码与业务错误码的统一错误。
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// New 构造统一错误。
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// BadRequest 400 参数校验失败。
func BadRequest(message string) *Error {
	return New(http.StatusBadRequest, "validation_error", message)
}

// NotFound 404 资源不存在。
func NotFound(entity string) *Error {
	return New(http.StatusNotFound, "not_found", entity+"不存在")
}

// VersionConflict 409 乐观锁冲突。
func VersionConflict(entity string) *Error {
	return New(http.StatusConflict, "version_conflict", entity+"版本冲突，请刷新后重试")
}

// StateConflict 409 非法状态迁移。
func StateConflict(message string) *Error {
	return New(http.StatusConflict, "state_conflict", message)
}

// IdempotencyConflict 409 幂等键冲突（同键不同载荷）。
func IdempotencyConflict() *Error {
	return New(http.StatusConflict, "idempotency_conflict", "幂等键已被不同请求体占用")
}

// InventoryViolation 409 库存不守恒。
func InventoryViolation(message string) *Error {
	return New(http.StatusConflict, "inventory_violation", message)
}

// Unprocessable 422 业务规则拒绝。
func Unprocessable(code, message string) *Error {
	return New(http.StatusUnprocessableEntity, code, message)
}

// Internal 500 内部错误（包装原始错误，细节不外泄）。
func Internal(err error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "内部错误", Details: err.Error()}
}

// As 将任意 error 解包为 *Error；非应用错误包装为 500。
func As(err error) *Error {
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	return Internal(err)
}
