package storage

import (
	"fmt"
	"sync"
	"time"

	"observatory-filter-service/internal/domain"
)

// MemoryStore 是线程安全的内存存储实现。
type MemoryStore struct {
	mu                 sync.RWMutex
	filters            map[string]domain.Filter
	calibrations       map[string][]domain.CalibrationRecord // filterID -> records
	reservations       map[string]domain.Reservation
	borrows            map[string]domain.BorrowRecord
	nextFilterID       int
	nextCalibrationID  int
	nextReservationID  int
	nextBorrowID       int
}

// NewMemoryStore 创建一个新的空内存存储。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		filters:      make(map[string]domain.Filter),
		calibrations: make(map[string][]domain.CalibrationRecord),
		reservations: make(map[string]domain.Reservation),
		borrows:      make(map[string]domain.BorrowRecord),
	}
}

// AddFilter 添加滤光片。
func (s *MemoryStore) AddFilter(f domain.Filter) (domain.Filter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.filters[f.ID]; exists {
		return domain.Filter{}, fmt.Errorf("滤光片 %s 已存在", f.ID)
	}
	s.filters[f.ID] = f
	return f, nil
}

// GetFilter 获取滤光片。
func (s *MemoryStore) GetFilter(id string) (domain.Filter, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	f, ok := s.filters[id]
	return f, ok
}

// ListFilters 列出所有滤光片。
func (s *MemoryStore) ListFilters() []domain.Filter {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.Filter, 0, len(s.filters))
	for _, f := range s.filters {
		result = append(result, f)
	}
	return result
}

// AddCalibration 添加校准记录。
func (s *MemoryStore) AddCalibration(record domain.CalibrationRecord) (domain.CalibrationRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.filters[record.FilterID]; !ok {
		return domain.CalibrationRecord{}, fmt.Errorf("滤光片 %s 不存在", record.FilterID)
	}
	s.calibrations[record.FilterID] = append(s.calibrations[record.FilterID], record)
	return record, nil
}

// GetLatestCalibration 获取指定滤光片的最新校准记录。
func (s *MemoryStore) GetLatestCalibration(filterID string) (domain.CalibrationRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	records, ok := s.calibrations[filterID]
	if !ok || len(records) == 0 {
		return domain.CalibrationRecord{}, false
	}
	latest := records[len(records)-1]
	return latest, true
}

// ListCalibrations 列出指定滤光片的所有校准记录。
func (s *MemoryStore) ListCalibrations(filterID string) []domain.CalibrationRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.CalibrationRecord(nil), s.calibrations[filterID]...)
}

// AddReservation 添加预约。
func (s *MemoryStore) AddReservation(r domain.Reservation) (domain.Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.reservations[r.ID]; exists {
		return domain.Reservation{}, fmt.Errorf("预约 %s 已存在", r.ID)
	}
	s.reservations[r.ID] = r
	return r, nil
}

// GetReservation 获取预约。
func (s *MemoryStore) GetReservation(id string) (domain.Reservation, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.reservations[id]
	return r, ok
}

// CancelReservation 取消预约（标记状态）。
func (s *MemoryStore) CancelReservation(id string) (domain.Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.reservations[id]
	if !ok {
		return domain.Reservation{}, fmt.Errorf("预约 %s 不存在", id)
	}
	if r.Status == "cancelled" {
		return domain.Reservation{}, fmt.Errorf("预约 %s 已取消", id)
	}
	r.Status = "cancelled"
	s.reservations[id] = r // 写回变更，确保取消状态持久化，释放占用时段
	return r, nil
}

// ListActiveReservationsForFilter 列出指定滤光片的所有 active 预约。
func (s *MemoryStore) ListActiveReservationsForFilter(filterID string) []domain.Reservation {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []domain.Reservation
	for _, r := range s.reservations {
		if r.FilterID == filterID && r.Status == "active" {
			result = append(result, r)
		}
	}
	return result
}

// AddBorrow 添加借用记录。
func (s *MemoryStore) AddBorrow(b domain.BorrowRecord) (domain.BorrowRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.borrows[b.ID]; exists {
		return domain.BorrowRecord{}, fmt.Errorf("借用记录 %s 已存在", b.ID)
	}
	s.borrows[b.ID] = b
	return b, nil
}

// GetBorrow 获取借用记录。
func (s *MemoryStore) GetBorrow(id string) (domain.BorrowRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.borrows[id]
	return b, ok
}

// CompleteBorrow 完成归还，设置归还时间。
func (s *MemoryStore) CompleteBorrow(id string, returnedAt time.Time) (domain.BorrowRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, ok := s.borrows[id]
	if !ok {
		return domain.BorrowRecord{}, fmt.Errorf("借用记录 %s 不存在", id)
	}
	if b.ReturnedAt != nil {
		return domain.BorrowRecord{}, fmt.Errorf("借用记录 %s 已归还", id)
	}
	b.ReturnedAt = &returnedAt
	s.borrows[id] = b
	return b, nil
}

// ListActiveBorrowsForFilter 列出指定滤光片所有未归还的借用记录。
func (s *MemoryStore) ListActiveBorrowsForFilter(filterID string) []domain.BorrowRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []domain.BorrowRecord
	for _, b := range s.borrows {
		if b.FilterID == filterID && b.ReturnedAt == nil {
			result = append(result, b)
		}
	}
	return result
}

// NextFilterID 生成下一个滤光片 ID。
func (s *MemoryStore) NextFilterID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextFilterID++
	return fmt.Sprintf("F%03d", s.nextFilterID)
}

// NextCalibrationID 生成下一个校准记录 ID。
func (s *MemoryStore) NextCalibrationID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextCalibrationID++
	return fmt.Sprintf("C%03d", s.nextCalibrationID)
}

// NextReservationID 生成下一个预约 ID。
func (s *MemoryStore) NextReservationID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextReservationID++
	return fmt.Sprintf("R%03d", s.nextReservationID)
}

// NextBorrowID 生成下一个借用记录 ID。
func (s *MemoryStore) NextBorrowID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextBorrowID++
	return fmt.Sprintf("B%03d", s.nextBorrowID)
}
