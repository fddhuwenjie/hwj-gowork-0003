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

// TestBorrowCalibrationGate 覆盖领用门禁对校准状态的三种判断：
//   - 合格且有效：可以领用
//   - 校准失败：禁止领用
//   - 合格但刚过期（ValidUntil 恰好等于当前时间，不再晚于 now）：禁止领用
func TestBorrowCalibrationGate(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Run("合格且有效可以领用", func(t *testing.T) {
		svc, _ := setupService(now)
		filterID, err := createTestFilter(svc, "有效滤光片", "V")
		if err != nil {
			t.Fatalf("创建滤光片失败: %v", err)
		}
		if _, err := svc.RecordCalibration(filterID, "pass", now.Add(24*time.Hour)); err != nil {
			t.Fatalf("记录校准失败: %v", err)
		}
		if _, err := svc.BorrowFilter(filterID, "observer1"); err != nil {
			t.Fatalf("合格有效校准应可领用，却失败: %v", err)
		}
	})

	t.Run("校准失败禁止领用", func(t *testing.T) {
		svc, _ := setupService(now)
		filterID, err := createTestFilter(svc, "失败滤光片", "B")
		if err != nil {
			t.Fatalf("创建滤光片失败: %v", err)
		}
		if _, err := svc.RecordCalibration(filterID, "fail", now.Add(24*time.Hour)); err != nil {
			t.Fatalf("记录校准失败: %v", err)
		}
		if _, err := svc.BorrowFilter(filterID, "observer1"); err == nil {
			t.Fatal("校准失败应禁止领用，却领用成功")
		}
	})

	t.Run("合格但刚过期禁止领用", func(t *testing.T) {
		svc, clk := setupService(now)
		filterID, err := createTestFilter(svc, "刚过期滤光片", "R")
		if err != nil {
			t.Fatalf("创建滤光片失败: %v", err)
		}
		// 有效期到 now + 1 小时
		if _, err := svc.RecordCalibration(filterID, "pass", now.Add(1*time.Hour)); err != nil {
			t.Fatalf("记录校准失败: %v", err)
		}
		// 推进时钟到 ValidUntil 恰好等于当前时间：
		// ValidUntil.After(now) 为 false，按规则视为已过期。
		clk.now = now.Add(1 * time.Hour)
		if _, err := svc.BorrowFilter(filterID, "observer1"); err == nil {
			t.Fatal("刚过期（ValidUntil 等于当前时间）应禁止领用，却领用成功")
		}
	})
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
