package main

import (
	"context"
	"fmt"
	"strings"
	"sync"

	dedaoapp "dedao-mygo/app"
	ima "github.com/yann0917/ima-go"

	"github.com/egoist/mygo/ui"
)

// 发送到 ima（知识库 / 笔记）。对应 webui 的 SendToImaDialog + ImaSettingsCard：
// 目标（笔记默认选中）+ 笔记本归档（不放入/已有/＋新建）+ 知识库与同名副本 +
// 重发选项 + 逐篇日志。后端逻辑在 app/ima.go（严格串行 + 限速 + 去重记录）。

type imaState struct {
	// 设置卡片
	st                dedaoapp.ImaStatus
	stLoad            bool
	draftID, draftKey string
	stBusy            bool
	stMsg             string

	// 发送对话框
	open  bool
	mode  string // article / course
	enid  string
	title string
	aType int

	target    string // note / kb（笔记默认选中，webui 同款）
	kbs       []ima.KnowledgeBase
	nbList    []ima.Notebook
	kbIdx     int
	nbIdx     int // 0=不放入，其余对应 nbList[nbIdx-1]
	nbDraft   string
	newNb     bool // ＋新建笔记本模式
	listLoad  bool
	kbErr     string
	nbErr     string
	allowDup  bool
	resend    bool
	listsSent bool

	sending   bool
	logs      []string
	summary   string
	dialogErr string
}

// openImaDialog 打开发送对话框并加载目标列表（只加载一次）。
func (a *app) openImaDialog(mode, enid, title string, aType int) {
	s := &a.ima
	s.open = true
	s.mode = mode
	s.enid = enid
	s.title = title
	s.aType = aType
	s.logs = nil
	s.summary = ""
	s.dialogErr = ""
	if !s.listsSent && !s.listLoad {
		a.loadImaTargets()
	}
}

// loadImaTargets 并行拉知识库与笔记本（各自独立错误位，互不拖垮）。
func (a *app) loadImaTargets() {
	if a.win == nil {
		return
	}
	s := &a.ima
	s.listLoad = true
	a.win.Invalidate()
	go func() {
		ctx := context.Background()
		var (
			kbs   []ima.KnowledgeBase
			nbs   []ima.Notebook
			kbErr string
			nbErr string
		)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			list, err := dedaoapp.ImaKnowledgeBases(ctx)
			if err != nil {
				kbErr = err.Error()
				return
			}
			kbs = list
		}()
		go func() {
			defer wg.Done()
			list, err := dedaoapp.ImaNotebooks(ctx)
			if err != nil {
				nbErr = err.Error()
				return
			}
			nbs = list
		}()
		wg.Wait()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			s.listLoad = false
			s.listsSent = true
			s.kbs, s.kbErr = kbs, kbErr
			s.nbList, s.nbErr = nbs, nbErr
		})
	}()
}

// imaTargetLabel 对话框里目标按钮的文案。
func (s *imaState) targetLabel() string {
	if s.target == "kb" {
		if s.kbIdx >= 0 && s.kbIdx < len(s.kbs) {
			return s.kbs[s.kbIdx].Name
		}
		return "选择知识库"
	}
	switch {
	case s.newNb && s.nbDraft != "":
		return "新建「" + s.nbDraft + "」"
	case s.nbIdx > 0 && s.nbIdx-1 < len(s.nbList):
		return s.nbList[s.nbIdx-1].Name
	default:
		return "不放入笔记本"
	}
}

// imaDialogView 发送对话框（ui.Modal 面板内容）。
func (a *app) imaDialogView(c *ui.Context) {
	s := &a.ima
	t := c.Theme()

	ui.Column(c).Gap(spaceMD).Children(func() {
		// 标题 + 目标切换
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			name := s.title
			if name == "" {
				name = "文稿"
			}
			label := "发送到 ima"
			if s.mode == "course" {
				label = fmt.Sprintf("发送整课到 ima（%s）", name)
			} else {
				label = fmt.Sprintf("发送到 ima（%s）", name)
			}
			ui.Text(c, label).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1).NoWrap()
		})

		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "目标").FontSize(fontBody).TextColor(t.TextMuted).Width(64)
			idx := 0
			if s.target == "kb" {
				idx = 1
			}
			ui.Row(c).Children(func() {
				if ui.Segmented(c, &idx, "笔记", "知识库").Changed() {
					s.target = "note"
					if idx == 1 {
						s.target = "kb"
					}
				}
			})
		})

		// 目标选择
		switch {
		case s.listLoad:
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "正在获取目标列表…").FontSize(fontBody).TextColor(t.TextMuted)
				ui.Spinner(c)
			})
		case s.target == "kb":
			switch {
			case s.kbErr != "":
				ui.Text(c, "知识库列表获取失败："+s.kbErr).FontSize(fontCaption).TextColor(t.TextMuted)
			case len(s.kbs) == 0:
				ui.Text(c, "暂无可用知识库，请先在 ima 客户端创建").FontSize(fontCaption).TextColor(t.TextMuted)
			default:
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "知识库").FontSize(fontBody).TextColor(t.TextMuted).Width(64)
					ui.MenuButton(c, s.targetLabel(), func(m *ui.Menu) {
						for i, kb := range s.kbs {
							if m.Item(kb.Name).Checked(i == s.kbIdx).Chosen() {
								s.kbIdx = i
							}
						}
					})
				})
				ui.Checkbox(c, &s.allowDup, "同名时保留副本")
			}
		default:
			switch {
			case s.nbErr != "":
				ui.Text(c, "笔记本列表获取失败："+s.nbErr).FontSize(fontCaption).TextColor(t.TextMuted)
			default:
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "笔记本").FontSize(fontBody).TextColor(t.TextMuted).Width(64)
					ui.MenuButton(c, s.targetLabel(), func(m *ui.Menu) {
						if m.Item("不放入笔记本").Checked(s.nbIdx == 0 && !s.newNb).Chosen() {
							s.nbIdx = 0
							s.newNb = false
						}
						for i, nb := range s.nbList {
							name := fmt.Sprintf("%s（%d 篇）", nb.Name, nb.NoteNumber)
							if m.Item(name).Checked(s.nbIdx == i+1 && !s.newNb).Chosen() {
								s.nbIdx = i + 1
								s.newNb = false
							}
						}
						if m.Item("＋ 新建笔记本…").Checked(s.newNb).Chosen() {
							s.newNb = true
						}
					})
				})
				if s.newNb {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Width(64)
						ui.TextInput(c, &s.nbDraft).Placeholder("笔记本名称")
					})
				}
			}
		}

		if s.mode == "article" {
			ui.Checkbox(c, &s.resend, "重新发送已同步的文稿")
		}

		if s.dialogErr != "" {
			ui.Text(c, s.dialogErr).FontSize(fontCaption).TextColor(t.Danger).MaxWidth(420)
		}
		if s.summary != "" {
			ui.Text(c, s.summary).FontSize(fontCaption).TextColor(t.Accent).MaxWidth(420)
		}
		for _, line := range s.logs {
			ui.Text(c, line).FontSize(fontCaption).TextColor(t.TextMuted).MaxWidth(420).NoWrap()
		}

		// 操作
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1)
			ui.Button(c, "关闭").Disabled(s.sending).OnClick(func() { s.open = false })
			label := "发送"
			if s.sending {
				label = "发送中…"
			}
			ui.PrimaryButton(c, label).Disabled(s.sending || !a.imaReady()).OnClick(func() {
				a.imaSend()
			})
		})
	})
}

// imaReady 发送前置条件是否满足。
func (a *app) imaReady() bool {
	s := &a.ima
	if s.target == "kb" {
		return s.kbIdx >= 0 && s.kbIdx < len(s.kbs)
	}
	if s.newNb {
		return strings.TrimSpace(s.nbDraft) != ""
	}
	return true // 不放入笔记本 / 已有笔记本都合法
}

// imaSend 组装请求并异步发送；进度经 win.Update 回主线程。
func (a *app) imaSend() {
	s := &a.ima
	if s.sending {
		return
	}
	req := dedaoapp.ImaSendRequest{
		Mode:           s.mode,
		AType:          s.aType,
		Enid:           s.enid,
		Title:          s.title,
		Target:         s.target,
		AllowDuplicate: s.allowDup,
		Resend:         s.resend,
	}
	if s.target == "kb" {
		if s.kbIdx < 0 || s.kbIdx >= len(s.kbs) {
			s.dialogErr = "请先选择知识库"
			return
		}
		req.DestID = s.kbs[s.kbIdx].ID
		req.DestName = s.kbs[s.kbIdx].Name
	} else {
		switch {
		case s.newNb:
			req.DestName = strings.TrimSpace(s.nbDraft) // 按名字解析或创建
		case s.nbIdx > 0 && s.nbIdx-1 < len(s.nbList):
			req.DestName = s.nbList[s.nbIdx-1].Name // 按名字解析（同名复用）
		}
	}

	s.sending = true
	s.logs = nil
	s.summary = ""
	s.dialogErr = ""
	a.win.Invalidate()

	go func() {
		ctx := context.Background()
		err := dedaoapp.SendToIma(ctx, req, func(ev dedaoapp.ImaSendEvent) {
			a.win.Update(func() {
				is := &a.ima
				switch {
				case ev.Done:
					is.sending = false
					is.summary = ev.Summary
				case ev.Skipped:
					is.logs = append(is.logs, fmt.Sprintf("已同步过，跳过：%s", ev.Title))
				case ev.Err != "":
					is.logs = append(is.logs, fmt.Sprintf("发送失败：%s，%s", ev.Title, ev.Err))
				default:
					is.logs = append(is.logs, fmt.Sprintf("已发送：%s", ev.Title))
				}
				if len(is.logs) > 8 {
					is.logs = is.logs[len(is.logs)-8:]
				}
			})
		})
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			is := &a.ima
			if err != nil {
				is.sending = false
				is.dialogErr = err.Error()
			} else if !is.summarySet() {
				// 回调已置 summary；这里兜底防止空等
				is.sending = false
			}
		})
	}()
}

// summarySet 防止空等的兜底判断。
func (s *imaState) summarySet() bool { return s.summary != "" || s.dialogErr != "" }

// imaSettingsCard 个人中心的 ima 设置卡片（webui ImaSettingsCard 同款：
// 掩码状态 + 两项一起填写或一起清空 + 验证）。
func (a *app) imaSettingsCard(c *ui.Context) {
	s := &a.ima
	t := c.Theme()

	ui.Column(c).Gap(spaceSM).Children(func() {
		sectionHeader(c, icon("send"), "ima 设置", func() {
			if !s.stLoad && s.st.Source == "" {
				ui.Button(c, "读取状态").OnClick(a.loadImaStatus)
			}
		})
		ui.Column(c).Gap(spaceSM).Padding(spaceSM, 0).Children(func() {
			// 状态行
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if !s.stLoad {
					ui.Text(c, "尚未读取凭证状态").FontSize(fontCaption).TextColor(t.TextMuted)
				} else if !s.st.Configured {
					ui.Text(c, "未配置。凭证在 ima.qq.com/agent-interface 申请").FontSize(fontCaption).TextColor(t.TextMuted)
				} else {
					src := s.st.Source
					switch src {
					case "config":
						src = "本应用设置"
					case "env":
						src = "环境变量"
					case "file":
						src = "~/.config/ima"
					}
					ui.Text(c, "已配置（"+src+"）· Client ID "+s.st.ClientID).FontSize(fontCaption).TextColor(t.TextMuted)
				}
			})
			// 输入行：不回填已保存的值，只留空位输入新凭证
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &s.draftID).Placeholder("Client ID").Width(200)
				ui.TextInput(c, &s.draftKey).Placeholder("API Key").Width(200)
				ui.Button(c, "保存设置").Disabled(s.stBusy).OnClick(a.saveImaSettings)
				ui.Button(c, "验证").Disabled(s.stBusy).OnClick(func() {
					a.loadImaStatus()
					a.loadImaTargets()
					s.stMsg = ""
				})
			})
			ui.Text(c, "两项都填写才会保存；都留空提交表示清除已存凭证").FontSize(fontMicro).TextColor(t.TextMuted)
			if s.stMsg != "" {
				ui.Text(c, s.stMsg).FontSize(fontCaption).TextColor(t.Accent)
			}
		})
	})

	if !s.stLoad && a.win != nil {
		a.loadImaStatus()
	}
}

func (a *app) loadImaStatus() {
	if a.win == nil {
		return
	}
	s := &a.ima
	s.stLoad = true
	a.win.Invalidate()
	go func() {
		st := dedaoapp.GetImaStatus()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.ima.st = st
			a.ima.stLoad = true
		})
	}()
}

func (a *app) saveImaSettings() {
	if a.win == nil {
		return
	}
	s := &a.ima
	if s.stBusy {
		return
	}
	s.stBusy = true
	a.win.Invalidate()
	id, key := s.draftID, s.draftKey
	go func() {
		err := dedaoapp.SaveImaSettings(id, key)
		st := dedaoapp.GetImaStatus()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			is := &a.ima
			is.stBusy = false
			if err != nil {
				is.stMsg = err.Error()
				return
			}
			is.st = st
			is.stLoad = true
			// 保存后清空输入框；状态行显示掩码，不回填
			is.draftID, is.draftKey = "", ""
			if st.Configured {
				is.stMsg = "已保存"
			} else {
				is.stMsg = "已清除凭证"
			}
		})
	}()
}
