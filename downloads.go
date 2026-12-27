package main

import (
	"context"
	"errors"

	dedaoapp "dedao-mygo/app"

	"github.com/egoist/mygo/ui"
)

// 下载管理。对应 webui 的下载会话（SSE 流）——native 版改为
// 进程内任务列表：downloader 回调经 win.Update 回主线程刷进度。

type downloadTask struct {
	id      int
	kind    string // 课程 / 听书 / 电子书
	title   string
	status  string // running / done / error / canceled
	pct     int
	current string
	err     string
	logs    []string
	cancel  context.CancelFunc // 运行中可取消；结束后置 nil
}

type downloadManagerState struct {
	tasks  []*downloadTask
	nextID int
}

// runTask 起一个下载任务：setCB 里构造下载器并挂回调，返回后异步执行。
// 每个任务一个可取消的 context，取消按钮经 task.cancel 触发中断。
func (a *app) runTask(kind, title string, build func(prog dedaoapp.DownloadProgressFunc, logf dedaoapp.DownloadLogFunc) dedaoapp.DeDaoDownloader) {
	a.downMgr.nextID++
	task := &downloadTask{id: a.downMgr.nextID, kind: kind, title: title, status: "running"}
	a.downMgr.tasks = append(a.downMgr.tasks, task)
	if a.win != nil {
		a.win.Invalidate()
	}

	prog := dedaoapp.DownloadProgressFunc(func(total, current, pct int, name string) {
		a.win.Update(func() {
			task.pct = pct
			task.current = name
		})
	})
	logf := dedaoapp.DownloadLogFunc(func(level, message string) {
		a.win.Update(func() {
			task.logs = append(task.logs, message)
			if len(task.logs) > 8 {
				task.logs = task.logs[len(task.logs)-8:]
			}
		})
	})

	dl := build(prog, logf)
	ctx, cancel := context.WithCancel(context.Background())
	if setter, ok := dl.(dedaoapp.ContextSetter); ok {
		setter.SetContext(ctx)
	}
	task.cancel = cancel

	go func() {
		err := dl.Download()
		a.win.Update(func() {
			task.cancel = nil
			switch {
			case err == nil:
				task.status = "done"
				task.pct = 100
				task.current = ""
			case errors.Is(err, context.Canceled):
				task.status = "canceled"
				task.current = ""
			default:
				if a.authBounce(err) {
					return // 登录态失效：整站回登录页
				}
				task.status = "error"
				task.err = err.Error()
			}
		})
	}()
}

// cancelTask 取消一个运行中的任务（取消回调只触发中断，状态由下载协程回写）。
func (a *app) cancelTask(task *downloadTask) {
	if task.cancel != nil {
		task.cancel()
	}
}

func (a *app) downloadsPage(c *ui.Context) {
	s := &a.downMgr
	t := c.Theme()

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceLG).Children(func() {
		pageHeader(c, "下载管理", "文件保存在 output/ 目录")

		if len(s.tasks) == 0 {
			emptyState(c, "download", "暂无下载任务", "在课程 / 听书详情页发起下载", nil)
			return
		}

		ui.List(c, nil, len(s.tasks), func(i int) {
			task := s.tasks[len(s.tasks)-1-i] // 最新在上
			ui.Row(c.Key(task.id)).Padding(spaceMD, spaceXS).Gap(spaceLG).Children(func() {
				ui.Column(c).Gap(6).Grow(1).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, task.kind).FontSize(fontCaption).TextColor(t.TextMuted)
						ui.Text(c, task.title).FontSize(fontTitle).Grow(1).NoWrap()
						switch task.status {
						case "done":
							ui.Text(c, "已完成").FontSize(fontCaption).TextColor(ui.Hex("#4a9d6e"))
						case "error":
							ui.Text(c, "失败").FontSize(fontCaption).TextColor(t.Danger)
						case "canceled":
							ui.Text(c, "已取消").FontSize(fontCaption).TextColor(t.TextMuted)
						default:
							ui.Spinner(c)
							if task.cancel != nil {
								tt := task
								textButton(c, "取消", func() { a.cancelTask(tt) })
							}
						}
					})
					if task.status == "running" {
						progressBar(c, float64(task.pct)/100)
						cur := task.current
						if cur == "" {
							cur = "准备中…"
						}
						ui.Textf(c, "%d%% · %s", task.pct, cur).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
					}
					if task.status == "error" && task.err != "" {
						ui.Text(c, task.err).FontSize(fontCaption).TextColor(t.Danger).MaxLines(2)
					}
					if task.status == "canceled" {
						ui.Text(c, "进度已记录，重新发起下载可续传").FontSize(fontCaption).TextColor(t.TextMuted)
					}
					for _, line := range task.logs {
						ui.Text(c, line).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
					}
				})
			})
			ui.Divider(c)
		}).Grow(1)
	})
}

// startCourseDownload 发起课程下载（DownloadType: 1=mp3 2=pdf 3=md）。
// aid>0 时只下载该篇文章；isOrder 固定 true（与 webui 一致，文件名带序号）。
func (a *app) startCourseDownload(enid, title string, dlType int, isMerge bool, aid int) {
	a.runTask("课程", title, func(prog dedaoapp.DownloadProgressFunc, logf dedaoapp.DownloadLogFunc) dedaoapp.DeDaoDownloader {
		return &dedaoapp.CourseDownload{
			DownloadType: dlType,
			EnID:         enid,
			AID:          aid,
			Title:        title,
			IsMerge:      isMerge,
			IsOrder:      true,
			ProgressCB:   prog,
			LogCB:        logf,
		}
	})
}

// startOdobDownload 从听书详情发起下载。
func (a *app) startOdobDownload(enid, title string, dlType int) {
	a.runTask("听书", title, func(prog dedaoapp.DownloadProgressFunc, logf dedaoapp.DownloadLogFunc) dedaoapp.DeDaoDownloader {
		return &dedaoapp.OdobDownload{
			DownloadType: dlType,
			EnID:         enid,
			Title:        title,
			ProgressCB:   prog,
			LogCB:        logf,
		}
	})
}

// startEbookDownload 从电子书详情 / 已购列表发起整本下载（1=HTML 2=PDF 3=EPUB）。
func (a *app) startEbookDownload(enid, title string, dlType int) {
	a.runTask("电子书", title, func(prog dedaoapp.DownloadProgressFunc, logf dedaoapp.DownloadLogFunc) dedaoapp.DeDaoDownloader {
		return &dedaoapp.EBookDownload{
			DownloadType: dlType,
			EnID:         enid,
			Title:        title,
			ProgressCB:   prog,
			LogCB:        logf,
		}
	})
}
