package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"observatory-filter-service/internal/service"
)

// Handler 封装 HTTP 处理逻辑。
type Handler struct {
	svc *service.Service
}

// NewHandler 创建 HTTP 处理器。
func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// ServeHTTP 实现 http.Handler 接口。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")

	switch {
	case r.Method == http.MethodPost && path == "filters":
		h.handleRegisterFilter(w, r)
	case r.Method == http.MethodPost && len(parts) == 3 && parts[0] == "filters" && parts[2] == "calibrations":
		h.handleRecordCalibration(w, r, parts[1])
	case r.Method == http.MethodGet && len(parts) >= 2 && parts[0] == "filters" && parts[1] == "available":
		h.handleListAvailable(w, r)
	case r.Method == http.MethodPost && path == "reservations":
		h.handleCreateReservation(w, r)
	case r.Method == http.MethodDelete && len(parts) == 2 && parts[0] == "reservations":
		h.handleCancelReservation(w, r, parts[1])
	case r.Method == http.MethodPost && path == "borrows":
		h.handleBorrowFilter(w, r)
	case r.Method == http.MethodPost && len(parts) == 3 && parts[0] == "returns":
		h.handleReturnFilter(w, r, parts[1])
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		// 编码错误无法再写头部，忽略
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// 请求体结构

type registerFilterRequest struct {
	Name        string `json:"name"`
	Band        string `json:"band"`
	Description string `json:"description"`
}

type calibrationRequest struct {
	Result     string    `json:"result"`
	ValidUntil time.Time `json:"valid_until"`
}

type reservationRequest struct {
	FilterID  string    `json:"filter_id"`
	Observer  string    `json:"observer"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
}

type borrowRequest struct {
	FilterID string `json:"filter_id"`
	Observer string `json:"observer"`
}

func (h *Handler) handleRegisterFilter(w http.ResponseWriter, r *http.Request) {
	var req registerFilterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	filter, err := h.svc.RegisterFilter(req.Name, req.Band, req.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, filter)
}

func (h *Handler) handleRecordCalibration(w http.ResponseWriter, r *http.Request, filterID string) {
	var req calibrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	record, err := h.svc.RecordCalibration(filterID, req.Result, req.ValidUntil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (h *Handler) handleCreateReservation(w http.ResponseWriter, r *http.Request) {
	var req reservationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	reservation, err := h.svc.CreateReservation(req.FilterID, req.Observer, req.StartTime, req.EndTime)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, reservation)
}

func (h *Handler) handleCancelReservation(w http.ResponseWriter, r *http.Request, id string) {
	reservation, err := h.svc.CancelReservation(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, reservation)
}

func (h *Handler) handleBorrowFilter(w http.ResponseWriter, r *http.Request) {
	var req borrowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	borrow, err := h.svc.BorrowFilter(req.FilterID, req.Observer)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, borrow)
}

func (h *Handler) handleReturnFilter(w http.ResponseWriter, r *http.Request, id string) {
	borrow, err := h.svc.ReturnFilter(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, borrow)
}

func (h *Handler) handleListAvailable(w http.ResponseWriter, r *http.Request) {
	band := r.URL.Query().Get("band")
	filters, err := h.svc.ListAvailableFilters(band)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, filters)
}
