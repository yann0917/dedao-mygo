package main

import (
	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 听书合集（名家讲书，/audio-group/{enid}）。对应 webui 的 AudioGroupPage：
// 合集头（封面/讲师/学习人数）+ 统计 + 简介 + 播放整组 + 逐项播放/文稿。
// 数据来自 OutsideDetail(enid)（SPU + items）。

type audioGroupState struct {
	enid    string
	loading bool
	err     string
	detail  *services.OutsideDetail

	items []services.OutsideItem // 渲染列表（detail.Items 兜底截断）
}

func (a *app) audioGroupPage(c *ui.Context, r *ui.Route) {
	s := &a.group
	enid := r.Param("enid")
	t := c.Theme()

	switch {
	case s.err != "":
		ui.Column(c).Fill().Center().Gap(spaceMD).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadAudioGroup(enid) })
		})
	case s.detail == nil && s.loading:
		ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceLG).Children(func() {
			skeletonHeader(c)
			skeletonRows(c, 4)
		})
	case s.detail != nil:
		spu := s.detail.SPU
		extra := spu.Extra
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Fill().Gap(spaceXL).Padding(spaceXL, space2XL, space2XL, space2XL).Children(func() {
				// 合集头
				ui.Row(c).Gap(spaceLG).Children(func() {
					cover(c, a, firstNonEmpty(spu.Icon, extra.TeacherAvatar), 96, 128, 8)
					ui.Column(c).Gap(spaceSM).Grow(1).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Text(c, spu.Title).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
							if extra.GroupTypeName != "" {
								groupBadge(c, extra.GroupTypeName, t)
							}
						})
						if extra.TeacherName != "" {
							ui.Text(c, extra.TeacherName+" · 名家讲书").FontSize(fontBody).TextColor(t.TextMuted)
						}
						ui.Row(c).Gap(spaceMD).Children(func() {
							if extra.RnLearnCountDesc != "" {
								ui.Text(c, extra.RnLearnCountDesc).FontSize(fontCaption).TextColor(t.TextMuted)
							} else if extra.OdobConsumerNum > 0 {
								ui.Textf(c, "%d 人在学", extra.OdobConsumerNum).FontSize(fontCaption).TextColor(t.TextMuted)
							}
							ui.Textf(c, "共 %d 篇", s.detail.Count).FontSize(fontCaption).TextColor(t.TextMuted)
							if spu.Summary != "" {
								ui.Text(c, spu.Summary).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(2)
							}
						})
						// 操作：播放整组
						ui.Row(c).Gap(10).Children(func() {
							ui.PrimaryButton(c, "播放整组").OnClick(func() { a.playAudioGroup() })
						})
					})
				})

				// 逐项列表
				ui.Column(c).Gap(spaceSM).Children(func() {
					sectionHeader(c, icon("headphones"), "本合集内容", nil)
					for i := range s.items {
						it := &s.items[i]
						a.audioGroupRow(c, s, i, it)
					}
					if len(s.items) == 0 {
						ui.Text(c, "暂无内容").FontSize(fontBody).TextColor(t.TextMuted).Padding(16)
					}
				})
			})
		})
	}

	if s.enid != enid && !s.loading && a.win != nil {
		a.loadAudioGroup(enid)
	}
}

// audioGroupRow 合集内单条音频：标题 + 时长 + 播放/文稿。
func (a *app) audioGroupRow(c *ui.Context, s *audioGroupState, i int, it *services.OutsideItem) {
	t := c.Theme()
	alias := it.Extra.AudioAliasID
	odob := it.Extra.OdobAudioDetail
	ui.Box(c.Key(it.Extra.Enid)).Children(func() {
		ui.Row(c).Padding(spaceMD, spaceLG).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "%d", i+1).FontSize(fontBody).TextColor(t.TextMuted).Width(24).TextAlign(ui.Center)
			cover(c, a, firstNonEmpty(odob.Icon, it.Icon), 44, 44, 6)
			ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
				ui.Text(c, it.Title).FontSize(fontTitle).NoWrap()
				ui.Row(c).Gap(spaceMD).Children(func() {
					dur := it.Extra.Duration
					if dur == 0 {
						dur = odob.Duration
					}
					if dur > 0 {
						ui.Textf(c, "%02d:%02d", dur/60, dur%60).FontSize(fontCaption).TextColor(t.TextMuted)
					}
					if odob.ListenFinished {
						ui.Text(c, "已听完").FontSize(fontCaption).TextColor(ui.Hex("#4a9d6e"))
					} else if odob.ListenProgress > 0 {
						ui.Textf(c, "已听 %.0f%%", odob.ListenProgress).FontSize(fontCaption).TextColor(t.TextMuted)
					}
				})
			})
			if odob.MP3PlayURL != "" || alias != "" {
				idx := i
				ui.Button(c, "播放").OnClick(func() { a.playAudioGroupAt(idx) })
			}
			if alias != "" {
				ui.Button(c, "文稿").OnClick(func() {
					a.router.Push("/article/" + alias + "?type=2")
				})
			}
		})
	})
}

func groupBadge(c *ui.Context, text string, t *ui.Theme) {
	ui.Text(c, text).FontSize(fontMicro).FontWeight(weightMedium).TextColor(t.Accent).NoWrap()
}

// playAudioGroup 播放整个合集。
func (a *app) playAudioGroup() { a.playAudioGroupAt(0) }

// playAudioGroupAt 从第 idx 项起播整组合集。
func (a *app) playAudioGroupAt(idx int) {
	s := &a.group
	if s.detail == nil {
		return
	}
	var tracks []playerTrack
	start := -1
	for i := range s.items {
		it := &s.items[i]
		odob := it.Extra.OdobAudioDetail
		if odob.MP3PlayURL == "" {
			continue
		}
		if i == idx {
			start = len(tracks)
		}
		tracks = append(tracks, playerTrack{
			Title:    it.Title,
			Sub:      s.detail.SPU.Title,
			CoverURL: firstNonEmpty(odob.Icon, it.Icon),
			M3U8:     odob.MP3PlayURL,
		})
	}
	if len(tracks) == 0 {
		a.player.err = "合集里没有可播放的音频（可能无播放权限）"
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	if start < 0 {
		start = 0
	}
	a.playerPlay(tracks, start)
}

func (a *app) loadAudioGroup(enid string) {
	if a.win == nil {
		return // Tester 无窗口环境不发请求
	}
	s := &a.group
	s.enid = enid
	s.loading = true
	s.detail = nil
	s.err = ""
	s.items = nil
	a.win.Invalidate()
	go func() {
		detail, err := activeService().OutsideDetail(enid)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			s.loading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			s.detail = detail
			if detail != nil {
				s.items = detail.Items
			}
		})
	}()
}
