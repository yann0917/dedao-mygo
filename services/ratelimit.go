package services

// dedao 接口限流：令牌桶。所有 Service 实例共享一个包级桶，
// 经由 resty OnBeforeRequest 在请求发出前阻塞取令牌——
// UI 层异常（如帧率级重发）到这里被压成匀速，保护上游不被打爆。
//
// 参数按本地单用户校准：桶容量 6 容纳一次页面加载的合法并发
// （课程页 = 分类 + 列表；首页 ≈ 5），回填 2 个/秒为持续上限；
// 排队超过 10s 返回错误而非无限阻塞。

import (
	"fmt"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	rlCapacity     = 6
	rlRefillPerSec = 3.0 // 实测正常使用密度 2-3 次/秒（接口 150-300ms），3/s 无感且远低于风控阈值
	rlMaxWait      = 10 * time.Second
)

// tokenBucket 令牌桶：容量 capacity，按 refillPerSec 匀速回填。
type tokenBucket struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
}

func newTokenBucket() *tokenBucket {
	return &tokenBucket{tokens: rlCapacity, last: time.Now()}
}

// take 按需回填令牌并取一个；桶空时阻塞等待回填，超过 maxWait 报错。
func (b *tokenBucket) take() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	deadline := time.Now().Add(rlMaxWait)
	for {
		now := time.Now()
		if elapsed := now.Sub(b.last); elapsed > 0 {
			b.tokens = min(rlCapacity, b.tokens+elapsed.Seconds()*rlRefillPerSec)
			b.last = now
		}
		if b.tokens >= 1 {
			b.tokens--
			return nil
		}
		if now.After(deadline) {
			return fmt.Errorf("请求过于频繁（限流排队超时），请稍后再试")
		}
		// 距下一个令牌的时间
		wait := time.Duration((1 - b.tokens) / rlRefillPerSec * float64(time.Second))
		b.mu.Unlock()
		time.Sleep(min(wait, time.Until(deadline)))
		b.mu.Lock()
	}
}

// rl 全局限流桶：进程内所有 dedao 请求共享。
var rl = newTokenBucket()

// rateLimitHook 挂到 resty OnBeforeRequest，发出前取令牌。
func rateLimitHook(c *resty.Client, r *resty.Request) error {
	if err := rl.take(); err != nil {
		return err
	}
	return nil
}
