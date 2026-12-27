package main

import (
	"testing"
	"time"
)

// 等在途的信最多 20 秒, 而停得慢时要少等: 停止信号之后一共只有 25 秒, 超过就被强制结束, 日志与追踪都来不及刷出去。
func TestDrainBudget(t *testing.T) {
	const grace, preStop, flush = 30 * time.Second, 5 * time.Second, 3 * time.Second
	for since, want := range map[time.Duration]time.Duration{
		0: 20 * time.Second, time.Second: 20 * time.Second, 5 * time.Second: 16 * time.Second, 10 * time.Second: 11 * time.Second, 40 * time.Second: 0,
	} {
		got := drainBudget(since)
		if got != want {
			t.Errorf("停止信号之后过了 %v: 还能等 %v, 期望 %v", since, got, want)
		}
		if since <= 10*time.Second && preStop+since+got+flush > grace {
			t.Errorf("停止信号之后过了 %v 再等 %v, 刷完日志就超过宽限了", since, got)
		}
	}
}
