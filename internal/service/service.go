package service

import (
	"fmt"
	"sync"
	"time"

	"observatory-filter-service/internal/clock"
	"observatory-filter-service/internal/domain"
	"observatory-filter-service/internal/storage"
)

// Service 包含业务逻辑，依赖存储和时钟。
type Service struct {
	store *storage.MemoryStore
	clock clock.Clock
	mu    sync.Mutex
}

// NewService 创建服务实例。
func NewService(store *storage.MemoryStore, clk clock.Clock) *Service {
	return &Service{store: store, clock: clk}
}

// RegisterFilter 登记一个新的滤光片。
func (s *Service) RegisterFilter(name, band, description string) (domain.Filter, error) {
	if name == "" || band == "" {
		return domain.Filter{}, fmt.Errorf("名称和波段不能为空")
	}
	f := domain.Filter{
		ID:          s.store.NextFilterID(),
		Name:        name,
		Band:        band,
		Description: description,
		CreatedAt:   s.clock.Now(),
	}
	return s.store.AddFilter(f)
}

// RecordCalibration 记录校准结果。calibratedAt 由时钟提供，validUntil 由调用方指定。
func (s *Service) RecordCalibration(filterID, result string, validUntil time.Time) (domain.CalibrationRecord, error) {
	if _, ok := s.store.GetFilter(filterID); !ok {
		return domain.CalibrationRecord{}, fmt.Errorf("滤光片 %s 不存在", filterID)
	}
	if result != "pass" && result != "fail" {
		return domain.CalibrationRecord{}, fmt.Errorf("校准结果必须为 pass 或 fail")
	}
	calibratedAt := s.clock.Now()
	if !validUntil.After(calibratedAt) {
		return domain.CalibrationRecord{}, fmt.Errorf("校准有效期必须晚于校准时间")
	}
	record := domain.CalibrationRecord{
		ID:           s.store.NextCalibrationID(),
		FilterID:     filterID,
		Result:       result,
		CalibratedAt: calibratedAt,
		ValidUntil:   validUntil,
	}
	return s.store.AddCalibration(record)
}

// CreateReservation 创建预约。检查时间合法性、滤光片存在、无重叠预约、无未归还借用冲突。
func (s *Service) CreateReservation(filterID, observer string, start, end time.Time) (domain.Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.store.GetFilter(filterID); !ok {
		return domain.Reservation{}, fmt.Errorf("滤光片 %s 不存在", filterID)
	}
	if !start.Before(end) {
		return domain.Reservation{}, fmt.Errorf("预约开始时间必须早于结束时间")
	}
	if observer == "" {
		return domain.Reservation{}, fmt.Errorf("观测者不能为空")
	}

	// 检查与现有 active 预约的时间重叠
	activeReservations := s.store.ListActiveReservationsForFilter(filterID)
	for _, r := range activeReservations {
		if timeOverlap(start, end, r.StartTime, r.EndTime) {
			return domain.Reservation{}, fmt.Errorf("滤光片 %s 在 %s 至 %s 已被预约，时间段重叠", filterID, r.StartTime.Format(time.RFC3339), r.EndTime.Format(time.RFC3339))
		}
	}

	// 检查是否有未归还的借用记录（如果滤光片当前被借用，则不能在其借用期间创建预约）
	// 简化：假设借用持续到未来，所以只要存在未归还借用即拒绝预约。
	activeBorrows := s.store.ListActiveBorrowsForFilter(filterID)
	if len(activeBorrows) > 0 {
		return domain.Reservation{}, fmt.Errorf("滤光片 %s 当前已被借用，无法预约", filterID)
	}

	reservation := domain.Reservation{
		ID:        s.store.NextReservationID(),
		FilterID:  filterID,
		Observer:  observer,
		StartTime: start,
		EndTime:   end,
		Status:    "active",
		CreatedAt: s.clock.Now(),
	}
	return s.store.AddReservation(reservation)
}

// CancelReservation 取消预约，立即释放占用。
func (s *Service) CancelReservation(id string) (domain.Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.CancelReservation(id)
}

// BorrowFilter 领用滤光片。检查滤光片存在、校准有效、无未归还借用、无覆盖当前时间的 active 预约。
func (s *Service) BorrowFilter(filterID, observer string) (domain.BorrowRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.store.GetFilter(filterID); !ok {
		return domain.BorrowRecord{}, fmt.Errorf("滤光片 %s 不存在", filterID)
	}
	if observer == "" {
		return domain.BorrowRecord{}, fmt.Errorf("观测者不能为空")
	}

	now := s.clock.Now()

	// 校准有效性检查：必须存在校准记录、结果为 pass，且仍在有效期内。
	// 即使最近一次校准合格，一旦 ValidUntil 不再晚于当前时间也视为过期，禁止领用。
	latestCal, ok := s.store.GetLatestCalibration(filterID)
	if !ok || latestCal.Result != "pass" || !latestCal.ValidUntil.After(now) {
		return domain.BorrowRecord{}, fmt.Errorf("滤光片 %s 校准不合格或已过期，不能领用", filterID)
	}

	// 检查是否有未归还借用
	activeBorrows := s.store.ListActiveBorrowsForFilter(filterID)
	if len(activeBorrows) > 0 {
		return domain.BorrowRecord{}, fmt.Errorf("滤光片 %s 已被借用，尚未归还", filterID)
	}

	// 当前预约只允许预约人领用，其他人仍然被占用规则阻止。
	activeReservations := s.store.ListActiveReservationsForFilter(filterID)
	for _, r := range activeReservations {
		if reservationContains(r, now) && r.Observer != observer {
			return domain.BorrowRecord{}, fmt.Errorf("滤光片 %s 在当前时间有预约，不能领用", filterID)
		}
	}

	borrow := domain.BorrowRecord{
		ID:         s.store.NextBorrowID(),
		FilterID:   filterID,
		Observer:   observer,
		BorrowedAt: now,
		ReturnedAt: nil,
	}
	return s.store.AddBorrow(borrow)
}

// ReturnFilter 归还滤光片。检查借用记录存在且未归还，归还时间不早于领用时间。
func (s *Service) ReturnFilter(borrowID string) (domain.BorrowRecord, error) {
	borrow, ok := s.store.GetBorrow(borrowID)
	if !ok {
		return domain.BorrowRecord{}, fmt.Errorf("借用记录 %s 不存在", borrowID)
	}
	if borrow.ReturnedAt != nil {
		return domain.BorrowRecord{}, fmt.Errorf("借用记录 %s 已归还", borrowID)
	}
	now := s.clock.Now()
	if now.Before(borrow.BorrowedAt) {
		return domain.BorrowRecord{}, fmt.Errorf("归还时间不能早于领用时间")
	}
	return s.store.CompleteBorrow(borrowID, now)
}

// ListAvailableFilters 按波段查询当前可用滤光片。
// 可用条件：滤光片存在，最新校准记录为 pass 且 ValidUntil 在当前时间之后，
// 无未归还借用，且当前时间无 active 预约覆盖。
func (s *Service) ListAvailableFilters(band string) ([]domain.Filter, error) {
	allFilters := s.store.ListFilters()
	now := s.clock.Now()
	var available []domain.Filter

	for _, f := range allFilters {
		if band != "" && f.Band != band {
			continue
		}
		// 校准检查
		latestCal, ok := s.store.GetLatestCalibration(f.ID)
		if !ok || latestCal.Result != "pass" || !latestCal.ValidUntil.After(now) {
			continue
		}
		// 未归还借用检查
		activeBorrows := s.store.ListActiveBorrowsForFilter(f.ID)
		if len(activeBorrows) > 0 {
			continue
		}
		// 预约占用检查：当前时间是否在某个 active 预约区间内
		reservationConflict := false
		activeReservations := s.store.ListActiveReservationsForFilter(f.ID)
		for _, r := range activeReservations {
			if reservationContains(r, now) {
				reservationConflict = true
				break
			}
		}
		if reservationConflict {
			continue
		}
		available = append(available, f)
	}
	return available, nil
}

// timeOverlap 判断两个时间段是否重叠（包含边界相等视为不重叠？通常预约边界相等可视为不重叠）。
func timeOverlap(start1, end1, start2, end2 time.Time) bool {
	return start1.Before(end2) && start2.Before(end1)
}

func reservationContains(reservation domain.Reservation, instant time.Time) bool {
	return !instant.Before(reservation.StartTime) && instant.Before(reservation.EndTime)
}
