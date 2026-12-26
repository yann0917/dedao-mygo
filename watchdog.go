package main

// 主线程看门狗（临时诊断）：每秒探测主线程是否可响应，
// 连续 3s 无响应则把全部 goroutine 栈转储到 /tmp/dedao-mygo-stacks.txt。
// 用于定位"点击菜单卡死"类主线程阻塞问题；定位后可整体删除。

import (
	"fmt"
	"os"
	"runtime/pprof"
	"time"

	"github.com/egoist/mygo"
)

func startWatchdog() {
	go func() {
		stuck := 0
		for range time.Tick(1 * time.Second) {
			done := make(chan struct{})
			go func() {
				mygo.RunOnMain(func() { close(done) })
			}()
			select {
			case <-done:
				stuck = 0
			case <-time.After(3 * time.Second):
				stuck++
				path := "/tmp/dedao-mygo-stacks.txt"
				f, err := os.Create(path)
				if err == nil {
					pprof.Lookup("goroutine").WriteTo(f, 2)
					f.Close()
					fmt.Println("⚠️ 主线程无响应，栈已转储:", path, "连续", stuck, "次")
				}
				// 连续 3 次仍无响应，基本确认卡死，保留最后一次转储即可
				if stuck >= 3 {
					stuck = 3
				}
			}
		}
	}()
}
