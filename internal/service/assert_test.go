package service_test

import (
	"testing"

	"hwj-gowork-108/internal/apperr"
)

// assertErrCode 断言错误为指定业务错误码。
func assertErrCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望错误码 %s，实际无错误", code)
	}
	ae, ok := err.(*apperr.Error)
	if !ok {
		t.Fatalf("期望 *apperr.Error(%s)，实际: %v", code, err)
	}
	if ae.Code != code {
		t.Fatalf("期望错误码 %s，实际 %s (%s)", code, ae.Code, ae.Message)
	}
}
