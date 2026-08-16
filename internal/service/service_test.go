package service

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"observatory-filter-service/internal/storage"
)

// fakeClock 可控时钟
type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time { return f.now }

func setupService(now time.Time) (*Service, *fakeClock) {
	store := storage.NewMemoryStore()
	clk := &fakeClock{now: now}
	svc := NewService(store, clk)
	return svc, clk
}

func createTestFilter(s *Service, name, band string) (string, error) {
	f, err := s.RegisterFilter(name, band, "测试滤光片")
	if err != nil {
		return "", err
	}
	return f.ID, nil
}

func TestCalibrationExpiryPreventsBorrow(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, clk := setupService(now)

	filterID, err := createTestFilter(svc, "滤光片A", "V")
	if err != nil {
		t.Fatalf("创建滤光片失败: %v", err)
	}

	// 记录合格校准，有效期到 now + 1 小时
	validUntil := now.Add(1 * time.Hour)
	_, err = svc.RecordCalibration(filterID, "pass", validUntil)
	if err != nil {
		t.Fatalf("记录校准失败: %v", err)
	}

	// 向后推进时钟 2 小时，校准过期
	clk.now = now.Add(2 * time.Hour)

	_, err = svc.BorrowFilter(filterID, "observer1")
	if err == nil {
		t.Fatal("期望过期校准导致领用失败，但成功领用")
	}
}

func TestReservationOverlapConflict(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := setupService(now)

	filterID, err := createTestFilter(svc, "滤光片B", "B")
	if err != nil {
		t.Fatalf("创建滤光片失败: %v", err)
	}

	start1 := now.Add(1 * time.Hour)
	end1 := now.Add(3 * time.Hour)
	_, err = svc.CreateReservation(filterID, "obs1", start1, end1)
	if err != nil {
		t.Fatalf("第一次预约失败: %v", err)
	}

	// 重叠时间段
	start2 := now.Add(2 * time.Hour)
	end2 := now.Add(4 * time.Hour)
	_, err = svc.CreateReservation(filterID, "obs2", start2, end2)
	if err == nil {
		t.Fatal("期望重叠预约冲突，但预约成功")
	}
}

func TestCancelReservationReleasesSlot(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := setupService(now)

	filterID, err := createTestFilter(svc, "滤光片C", "R")
	if err != nil {
		t.Fatalf("创建滤光片失败: %v", err)
	}

	start := now.Add(1 * time.Hour)
	end := now.Add(3 * time.Hour)
	resv, err := svc.CreateReservation(filterID, "obs1", start, end)
	if err != nil {
		t.Fatalf("创建预约失败: %v", err)
	}

	// 取消预约
	_, err = svc.CancelReservation(resv.ID)
	if err != nil {
		t.Fatalf("取消预约失败: %v", err)
	}

	// 相同时间段再次预约应成功
	_, err = svc.CreateReservation(filterID, "obs2", start, end)
	if err != nil {
		t.Fatalf("取消后重新预约失败: %v", err)
	}
}

// TestCancelReservationFirstRepeatAndRebook 覆盖取消预约的三个核心行为：
// 1. 首次取消成功，返回状态为 cancelled 的预约；
// 2. 重复取消因状态已持久化而返回错误（修复前因状态未写回，重复取消会一直成功）；
// 3. 取消后占用时段被释放，相同时间段可重新预约成功。
func TestCancelReservationFirstRepeatAndRebook(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := setupService(now)

	filterID, err := createTestFilter(svc, "滤光片CR", "V")
	if err != nil {
		t.Fatalf("创建滤光片失败: %v", err)
	}

	start := now.Add(1 * time.Hour)
	end := now.Add(3 * time.Hour)
	resv, err := svc.CreateReservation(filterID, "obs1", start, end)
	if err != nil {
		t.Fatalf("创建预约失败: %v", err)
	}

	// 1. 首次取消成功，且返回的预约状态应为 cancelled。
	cancelled, err := svc.CancelReservation(resv.ID)
	if err != nil {
		t.Fatalf("首次取消失败: %v", err)
	}
	if cancelled.Status != "cancelled" {
		t.Fatalf("期望取消后状态为 cancelled，实际 %s", cancelled.Status)
	}
	// 持久化校验：重新读取应看到 cancelled 状态。
	got, ok := svc.store.GetReservation(resv.ID)
	if !ok {
		t.Fatalf("取消后读取预约失败")
	}
	if got.Status != "cancelled" {
		t.Fatalf("期望持久化状态为 cancelled，实际 %s", got.Status)
	}

	// 2. 重复取消应返回错误（状态已持久化为 cancelled）。
	if _, err := svc.CancelReservation(resv.ID); err == nil {
		t.Fatal("期望重复取消返回错误，但成功")
	}

	// 3. 取消后相同时间段可重新预约成功。
	resv2, err := svc.CreateReservation(filterID, "obs2", start, end)
	if err != nil {
		t.Fatalf("取消后重新预约失败: %v", err)
	}
	if resv2.Status != "active" {
		t.Fatalf("期望重新预约状态为 active，实际 %s", resv2.Status)
	}
}

func TestNormalBorrowAndReturn(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, clk := setupService(now)

	filterID, err := createTestFilter(svc, "滤光片D", "I")
	if err != nil {
		t.Fatalf("创建滤光片失败: %v", err)
	}

	validUntil := now.Add(24 * time.Hour)
	_, err = svc.RecordCalibration(filterID, "pass", validUntil)
	if err != nil {
		t.Fatalf("记录校准失败: %v", err)
	}

	// 领用
	borrow, err := svc.BorrowFilter(filterID, "obs1")
	if err != nil {
		t.Fatalf("领用失败: %v", err)
	}

	// 推进时钟 1 小时后归还
	clk.now = now.Add(1 * time.Hour)
	returned, err := svc.ReturnFilter(borrow.ID)
	if err != nil {
		t.Fatalf("归还失败: %v", err)
	}
	if returned.ReturnedAt == nil || returned.ReturnedAt.Before(borrow.BorrowedAt) {
		t.Fatal("归还时间异常")
	}

	// 再次领用应成功（因为已归还）
	_, err = svc.BorrowFilter(filterID, "obs2")
	if err != nil {
		t.Fatalf("归还后再次领用失败: %v", err)
	}
}

func TestReturnBeforeBorrowFails(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, clk := setupService(now)

	filterID, err := createTestFilter(svc, "滤光片E", "U")
	if err != nil {
		t.Fatalf("创建滤光片失败: %v", err)
	}

	validUntil := now.Add(24 * time.Hour)
	_, err = svc.RecordCalibration(filterID, "pass", validUntil)
	if err != nil {
		t.Fatalf("记录校准失败: %v", err)
	}

	borrow, err := svc.BorrowFilter(filterID, "obs1")
	if err != nil {
		t.Fatalf("领用失败: %v", err)
	}

	// 时钟回拨到领用之前
	clk.now = now.Add(-1 * time.Hour)
	_, err = svc.ReturnFilter(borrow.ID)
	if err == nil {
		t.Fatal("期望归还时间早于领用时间报错，但成功归还")
	}
}

func TestReservationOwnerCanBorrowAtStartBoundary(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := setupService(now)
	filterID, err := createTestFilter(svc, "滤光片F", "V")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecordCalibration(filterID, "pass", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateReservation(filterID, "owner", now, now.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BorrowFilter(filterID, "other"); err == nil {
		t.Fatal("expected another observer to be blocked at the reservation start")
	}
	if _, err := svc.BorrowFilter(filterID, "owner"); err != nil {
		t.Fatalf("reservation owner should be able to borrow: %v", err)
	}
}

func TestCalibrationValidityMustFollowCalibrationTime(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := setupService(now)
	filterID, err := createTestFilter(svc, "滤光片G", "R")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecordCalibration(filterID, "pass", now); err == nil {
		t.Fatal("expected a non-future validity deadline to be rejected")
	}
}

func TestConcurrentOverlappingReservationsRemainExclusive(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := setupService(now)
	filterID, err := createTestFilter(svc, "滤光片H", "B")
	if err != nil {
		t.Fatal(err)
	}

	const workers = 20
	start := make(chan struct{})
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.CreateReservation(filterID, fmt.Sprintf("observer-%d", i), now.Add(time.Hour), now.Add(2*time.Hour))
			results <- err
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("expected one successful reservation, got %d", successes)
	}
}

func TestConcurrentBorrowRemainsExclusive(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := setupService(now)
	filterID, err := createTestFilter(svc, "滤光片I", "I")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecordCalibration(filterID, "pass", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	const workers = 20
	start := make(chan struct{})
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.BorrowFilter(filterID, fmt.Sprintf("observer-%d", i))
			results <- err
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("expected one successful borrow, got %d", successes)
	}
}
