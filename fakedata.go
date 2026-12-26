package main

// 调试用合成数据：DEDAO_MYGO_FAKE=1 时填充各页面状态，用于在无登录
// 环境下核对布局（列表 / 卡片 / 图表 / 进度条），不发任何网络请求。

import (
	"fmt"
	"time"

	"dedao-mygo/services"
)

func (a *app) seedFakeData() {
	a.seedPurchased()
	a.seedRecent()
	a.seedDownloads()
}

// seedPurchased 填充已购课程列表（其余分类留空态）。
func (a *app) seedPurchased() {
	s := a.purchasedStateFor(services.CateCourse)
	s.loading = true // 阻止真实请求
	s.filterLoaded = true
	s.filters = []services.NavbarChild{
		{Name: "全部", Filter: services.CatAll},
		{Name: "课程", Filter: "class", ShowCount: true, Count: 3},
		{Name: "听书单本", Filter: "audio", ShowCount: true, Count: 1},
	}
	s.filter = services.CatAll
	s.total = 4
	s.page = 1
	s.items = []services.Course{
		{Enid: "f1", Title: "卓克·科学思维课", Author: "卓克", CourseNum: 120, PublishNum: 96, Progress: 35, Icon: "https://fake.example/f1.jpg"},
		{Enid: "f2", Title: "刘苏·管理的常识", Author: "刘苏", CourseNum: 60, PublishNum: 60, Progress: 100},
		{Enid: "f3", Title: "老浦·识字", Author: "浦寅", CourseNum: 55, Progress: 8, IsGroup: true, GroupID: 9},
		{Enid: "f4", Title: "宁向东的清华管理学课", Author: "宁向东", CourseNum: 260, PublishNum: 260, Progress: 72},
	}
}

func (a *app) seedRecent() {
	s := &a.recent
	s.loading = true
	s.statsLoad = true
	now := time.Now()
	types := []string{"课程", "听书", "电子书"}
	for i := 0; i < 8; i++ {
		s.list = append(s.list, services.RecentItem{
			Title:     fmt.Sprintf("卓克·科学思维课 第%d讲", 30-i),
			TypeName:  types[i%3],
			Timestamp: now.Add(-time.Duration(i*3) * time.Hour).UnixMilli(),
			LastInfo:  "已学 12/120 讲",
		})
	}
	st := &recentStats{
		Total:      128,
		ActiveDays: 21,
		FinishRate: 46,
		TopType:    "课程",
		Types: []recentNameCount{
			{Name: "课程", Count: 72},
			{Name: "听书", Count: 38},
			{Name: "电子书", Count: 18},
		},
	}
	for i := recentDailyDays - 1; i >= 0; i-- {
		st.Daily = append(st.Daily, recentDayCount{
			Date:  now.AddDate(0, 0, -i).Format("01-02"),
			Count: []int{2, 5, 1, 0, 8, 4, 3, 6, 2, 0, 7, 5, 9, 4}[recentDailyDays-1-i],
		})
	}
	for _, h := range []int{7, 8, 12, 13, 21, 22} {
		st.Hours = append(st.Hours, recentHourCount{Hour: h, Count: (h*7)%9 + 2})
	}
	s.stats = st
	s.tab = 1 // 直接展示统计页
}

func (a *app) seedDownloads() {
	a.downMgr.tasks = []*downloadTask{
		{id: 2, kind: "课程", title: "宁向东的清华管理学课", status: "running", pct: 42, current: "第110讲·非正式组织"},
		{id: 1, kind: "听书", title: "置身事内", status: "done", pct: 100},
	}
}
