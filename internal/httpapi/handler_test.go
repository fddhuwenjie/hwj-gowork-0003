package httpapi

import (
	"encoding/json"
	"fmt"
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

// registerFilterAndCalibrate 登记滤光片并记录一次校准，返回滤光片 ID。
func registerFilterAndCalibrate(h *Handler, name, band, result string, validUntil time.Time) string {
	w := performRequest(h, http.MethodPost, "/filters", `{"name":"`+name+`","band":"`+band+`","description":"测试"}`)
	if w.Code != http.StatusCreated {
		panic(fmt.Sprintf("登记滤光片失败: %d %s", w.Code, w.Body.String()))
	}
	var fr map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &fr); err != nil {
		panic(err)
	}
	filterID := fr["id"].(string)
	calBody := `{"result":"` + result + `","valid_until":"` + validUntil.Format(time.RFC3339) + `"}`
	w = performRequest(h, http.MethodPost, "/filters/"+filterID+"/calibrations", calBody)
	if w.Code != http.StatusCreated {
		panic(fmt.Sprintf("记录校准失败: %d %s", w.Code, w.Body.String()))
	}
	return filterID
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

// TestBorrowGateAcrossCalibrationStates 在 HTTP 层验证领用门禁对三种校准状态的处理：
//   - 合格且有效：领用成功（201）
//   - 校准失败：领用被拒（400）
//   - 合格但刚过期：领用被拒（400）
func TestBorrowGateAcrossCalibrationStates(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Run("合格且有效", func(t *testing.T) {
		h, _ := setupHandler(now)
		filterID := registerFilterAndCalibrate(h, "有效", "V", "pass", now.Add(24*time.Hour))
		w := performRequest(h, http.MethodPost, "/borrows", `{"filter_id":"`+filterID+`","observer":"obs1"}`)
		if w.Code != http.StatusCreated {
			t.Fatalf("合格有效校准应可领用，状态码 %d，响应 %s", w.Code, w.Body.String())
		}
	})

	t.Run("校准失败", func(t *testing.T) {
		h, _ := setupHandler(now)
		filterID := registerFilterAndCalibrate(h, "失败", "B", "fail", now.Add(24*time.Hour))
		w := performRequest(h, http.MethodPost, "/borrows", `{"filter_id":"`+filterID+`","observer":"obs1"}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("校准失败应禁止领用，状态码 %d，响应 %s", w.Code, w.Body.String())
		}
	})

	t.Run("合格但刚过期", func(t *testing.T) {
		h, clk := setupHandler(now)
		filterID := registerFilterAndCalibrate(h, "刚过期", "R", "pass", now.Add(1*time.Hour))
		// 推进时钟到 ValidUntil，使其不再晚于当前时间，视为已过期。
		clk.now = now.Add(1 * time.Hour)
		w := performRequest(h, http.MethodPost, "/borrows", `{"filter_id":"`+filterID+`","observer":"obs1"}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("刚过期应禁止领用，状态码 %d，响应 %s", w.Code, w.Body.String())
		}
	})
}
