package services

import (
	"testing"
	"time"
)

// 令牌桶行为：突发容量内立即通过，超出后按回填速率匀速放行。
func TestTokenBucketPacing(t *testing.T) {
	b := newTokenBucket()
	b.tokens = 2 // 重置为小桶便于测试（容量 6 但只灌 2）
	b.last = time.Now()

	start := time.Now()
	for i := 0; i < 4; i++ {
		if err := b.take(); err != nil {
			t.Fatalf("take %d: %v", i, err)
		}
	}
	elapsed := time.Since(start)
	// 前 2 个立即通过，后 2 个按 3 个/秒回填 → 约 0.67s
	if elapsed < 500*time.Millisecond {
		t.Fatalf("限流未生效：4 个请求仅耗时 %s（应 ≥500ms）", elapsed.Round(time.Millisecond))
	}
	if elapsed > 3*time.Second {
		t.Fatalf("限流过慢：4 个请求耗时 %s", elapsed.Round(time.Millisecond))
	}
	t.Logf("4 个请求（桶容量 2）耗时 %s，匀速放行 ✓", elapsed.Round(time.Millisecond))
}

// 并发挤兑：12 个协程同时取令牌，不死锁且总时长有界（6 立即 + 6 回填≈3s）。
func TestTokenBucketConcurrent(t *testing.T) {
	b := newTokenBucket()
	b.tokens = 6
	b.last = time.Now()

	done := make(chan struct{}, 12)
	start := time.Now()
	for i := 0; i < 12; i++ {
		go func() {
			_ = b.take()
			done <- struct{}{}
		}()
	}
	for i := 0; i < 12; i++ {
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			t.Fatalf("并发取令牌死锁（完成 %d/12）", i)
		}
	}
	elapsed := time.Since(start)
	if elapsed > 8*time.Second {
		t.Fatalf("回填过慢：12 个请求耗时 %s", elapsed.Round(time.Millisecond))
	}
	t.Logf("12 并发耗时 %s（6 立即 + 6 次按 %g/s 回填）", elapsed.Round(time.Millisecond), rlRefillPerSec)
}
