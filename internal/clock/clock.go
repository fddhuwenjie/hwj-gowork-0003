package clock

import "time"

// Clock 定义可注入的时钟接口。
type Clock interface {
	Now() time.Time
}

// RealClock 返回真实系统时钟。
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now()
}
