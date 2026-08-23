package service_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hwj-gowork-108/internal/httpx"
	"hwj-gowork-108/internal/logging"
)

// TestHTTPSmoke HTTP 层冒烟：健康检查、创建与查询、统一错误、404、参数校验。
func TestHTTPSmoke(t *testing.T) {
	e := newEnv(t)
	log := logging.New("error", &bytes.Buffer{})
	srv := httpx.NewServer(0, (&httpx.Handlers{Farm: e.Farm, Batch: e.Batch}).Router(), log, e.clk, e.db.DB().PingContext)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 健康检查
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz 应 200: %d", resp.StatusCode)
	}

	// 创建养殖场
	resp, err = http.Post(ts.URL+"/api/v1/farms", "application/json",
		bytes.NewBufferString(`{"name":"冒烟养殖场","owner":"测试"}`))
	if err != nil {
		t.Fatal(err)
	}
	var farm struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&farm)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || farm.ID == "" {
		t.Fatalf("创建养殖场应 201 且含 id: %d", resp.StatusCode)
	}

	// 查询
	resp, err = http.Get(ts.URL + "/api/v1/farms/" + farm.ID)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("查询应 200")
	}

	// 统一错误：404
	resp, err = http.Get(ts.URL + "/api/v1/farms/nonexistent")
	if err != nil {
		t.Fatal(err)
	}
	var errBody struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&errBody)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || errBody.Error.Code != "not_found" {
		t.Fatalf("统一错误格式错误: %d %+v", resp.StatusCode, errBody)
	}

	// 未注册路由 → 404
	resp, err = http.Get(ts.URL + "/api/v1/unknown")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("未知路由应 404: %d", resp.StatusCode)
	}

	// 参数校验失败 → 400 validation_error
	resp, err = http.Post(ts.URL+"/api/v1/farms", "application/json", bytes.NewBufferString(`{"name":""}`))
	if err != nil {
		t.Fatal(err)
	}
	json.NewDecoder(resp.Body).Decode(&errBody)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || errBody.Error.Code != "validation_error" {
		t.Fatalf("校验失败应 400: %d %+v", resp.StatusCode, errBody)
	}

	// 幂等键通过请求头传递
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/farms", bytes.NewBufferString(`{"name":"幂等场","owner":"甲"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "http-idem-1")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("幂等请求应 201: %d", resp.StatusCode)
	}
}
