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

// TestCancelReservationThenRebook 覆盖接口层的取消与重新预约流程：
// 首次取消返回 200 且状态为 cancelled；重复取消返回错误；取消后相同时间段重新预约应成功。
func TestCancelReservationThenRebook(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	h, _ := setupHandler(now)

	// 登记滤光片
	w := performRequest(h, http.MethodPost, "/filters", `{"name":"滤光片Y","band":"R","description":"测试"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("登记失败，状态码 %d，响应 %s", w.Code, w.Body.String())
	}
	var filterResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &filterResp)
	filterID := filterResp["id"].(string)

	// 创建预约
	start := now.Add(1 * time.Hour)
	end := now.Add(3 * time.Hour)
	body := `{"filter_id":"` + filterID + `","observer":"obs1","start_time":"` + start.Format(time.RFC3339) + `","end_time":"` + end.Format(time.RFC3339) + `"}`
	w = performRequest(h, http.MethodPost, "/reservations", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建预约失败，状态码 %d，响应 %s", w.Code, w.Body.String())
	}
	var resvResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resvResp)
	resvID := resvResp["id"].(string)

	// 1. 首次取消成功，返回状态 cancelled
	w = performRequest(h, http.MethodDelete, "/reservations/"+resvID, "")
	if w.Code != http.StatusOK {
		t.Fatalf("首次取消失败，状态码 %d，响应 %s", w.Code, w.Body.String())
	}
	var cancelledResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &cancelledResp)
	if cancelledResp["status"] != "cancelled" {
		t.Fatalf("期望取消后状态为 cancelled，实际 %v", cancelledResp["status"])
	}

	// 2. 重复取消应返回错误（状态已持久化为 cancelled）
	w = performRequest(h, http.MethodDelete, "/reservations/"+resvID, "")
	if w.Code == http.StatusOK {
		t.Fatalf("期望重复取消返回错误，但成功，响应 %s", w.Body.String())
	}

	// 3. 取消后相同时间段重新预约应成功
	body2 := `{"filter_id":"` + filterID + `","observer":"obs2","start_time":"` + start.Format(time.RFC3339) + `","end_time":"` + end.Format(time.RFC3339) + `"}`
	w = performRequest(h, http.MethodPost, "/reservations", body2)
	if w.Code != http.StatusCreated {
		t.Fatalf("取消后重新预约失败，状态码 %d，响应 %s", w.Code, w.Body.String())
	}
}
