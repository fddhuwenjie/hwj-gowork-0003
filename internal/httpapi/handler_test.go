package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"observatory-filter-service/internal/service"
	"observatory-filter-service/internal/storage"
)

func setupHandler(now time.Time) (*Handler, *fakeClock) {
	store := storage.NewMemoryStore()
	clk := &fakeClock{now: now}
	svc := service.NewService(store, clk)
	return NewHandler(svc), clk
}

type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time { return f.now }

func performRequest(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestRegisterAndListAvailable(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	h, _ := setupHandler(now)

	// 登记滤光片
	w := performRequest(h, http.MethodPost, "/filters", `{"name":"滤光片X","band":"V","description":"测试"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("登记失败，状态码 %d，响应 %s", w.Code, w.Body.String())
	}
	var filterResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &filterResp)
	filterID := filterResp["id"].(string)

	// 记录校准
	validUntil := now.Add(24 * time.Hour)
	calBody := `{"result":"pass","valid_until":"` + validUntil.Format(time.RFC3339) + `"}`
	w = performRequest(h, http.MethodPost, "/filters/"+filterID+"/calibrations", calBody)
	if w.Code != http.StatusCreated {
		t.Fatalf("记录校准失败，状态码 %d，响应 %s", w.Code, w.Body.String())
	}

	// 查询可用
	w = performRequest(h, http.MethodGet, "/filters/available?band=V", "")
	if w.Code != http.StatusOK {
		t.Fatalf("查询可用失败，状态码 %d", w.Code)
	}
	var available []map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &available)
	if len(available) != 1 {
		t.Fatalf("期望 1 个可用滤光片，实际 %d", len(available))
	}
	if available[0]["id"] != filterID {
		t.Fatalf("可用滤光片 ID 不匹配")
	}
}
