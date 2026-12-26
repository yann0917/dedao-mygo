# dedao-mygo

得到课程下载器（dedao-dl）的 **mygo native UI** 版本。用 [mygo](https://github.com/egoist/mygo)
的纯 Go GPU 渲染界面（无 WebView、无前端构建），核心层（services / request / config /
utils / downloader / app 下载层）自 dedao-dl 同源移植。
框架版本 **mygo v0.11.1**（立即模式 API；1.0 为保留模式重写，未迁移）。

界面为 **Minimalism & Swiss** 风格（与 course-downloader 同一套规范，见
`design-system` 习惯：zinc 双色板、1px 细线分隔、留白分组、圆角 4、
字阶 11/12/13/14/17、字重只 400/500/600），品牌朱砂红只用于强调
（主按钮 / 选中短线 / 进度）。设计令牌与共享组件在 `theme.go` / `widgets.go`。

## 运行

```sh
go tool mygo dev      # 开发模式（改代码自动重编译重启）
go run .              # 直接运行
go tool mygo build    # 打包 .app / dmg，产物在 build/
go test .             # 无窗口视图测试
```

首次运行进入扫码登录页，用得到 App 扫码即可；配置保存在 `~/.dedao-mygo/config.json`，
界面偏好（主题/侧栏/视图/阅读器排版）在 `~/.dedao-mygo/ui.json`。

## 功能（对齐 dedao-dl）

| 模块 | 说明 |
|---|---|
| 登录 | 扫码登录 + 过期重生成，多账号切换 / 退出（用户中心） |
| 首页 | 用户卡 + 免费专区 + 课程 / 电子书推荐（label 分类缓存） |
| 学习记录 | 明细（游标翻页）+ 近 30 天统计（概览卡 / 类型分布 / 近 14 天 / 学习时段） |
| 得到榜单 | 榜单分组 / 类型切换 + 榜单条目 |
| AI 学习圈 | 频道头（VIP 状态）+ 一级/二级分类 + 内容卡（视频/课程路由） |
| 已购列表 | 课程/电子书/听书/锦囊四分类独立页：navbar 筛选 chips、分组模式、卡片/列表视图、逐条操作（详情/阅读/播放/文稿/下载） |
| 已购管理 | 四分类合成一页表格：筛选 + 页大小/页码分页 + 状态列 + 逐条操作 |
| 分类发现 | algo 接口：类型/分类/排序 + 产品网格（id_out 去重、翻页重叠过滤、request_id 回传） |
| 搜索 | 热搜榜 + 输入联想跳详情 |
| 课程详情 | 门控徽标（已购/会员/未报名）+ 讲师/亮点/评价 + 章节/文章列表 + 整课下载 |
| 课程文章列表 | 游标分页 + 正序/倒序 + 播放全部/单篇播放 + 单篇下载（AID）+ 发送到 ima |
| 文章阅读 | aType 1=课程文章 2=听书文稿；标题/摘要头部 + 音频播放 + 上一篇/下一篇 |
| 听书详情 | 播放（隐藏 WebView 引擎，AES-128 HLS）+ 文稿渲染/一键复制 + 书架 + 下载门控 |
| 听书合集 | 名家讲书 OutsideDetail：播放整组 + 逐项播放/文稿 |
| 电子书详情 | 统计卡 + 下载 HTML/PDF/EPUB（单栏版式 get_pages）+ 阅读 + 书评 + 书架 + 笔记预览 |
| 电子书阅读器 | 窗口尺寸+排版设置穿透 get_pages 按版式分页；分批加载 + 分片缓存；字号/行距/字体/主题（夜间反色）/滚动+翻页（←/→） |
| 电子书书评 | 总评论/平均评分 + 笔记 JSON 块转 Markdown 渲染 + 加载更多 |
| 下载管理 | 进程内任务列表，实时进度 + 日志 + 运行中任务取消（downloader/app 全链 context）；断点续传/超时/重试 |
| 发送到 ima | 知识库/笔记双目标，笔记本归档（不放入/已有/新建），去重记录 + 同名预检 + 频控退避；凭证在用户中心设置 |
| 用户中心 | 会员台账 + 账号切换/退出 + ima 设置 |
| 自动更新 | 启动 10s 后后台检查 GitHub Release（[yann0917/dedao-mygo](https://github.com/yann0917/dedao-mygo)），有新版弹窗下载安装并自动重启；更新说明取自 CHANGELOG.md 对应版本小节 |

## 发版

推一个 `v` 开头的 tag 即自动发版（GitHub Actions：测试 → 三平台打包 → 签名更新文件传草稿 → 自动发布）：

```sh
# 1. CHANGELOG.md 写「## [版本号] - 日期」小节（更新弹窗显示的就是它，漏写 CI 会拦下）
# 2. mygo.json 的 version 与 tag 保持一致
git tag v0.0.2 && git push origin v0.0.2
```

签名密钥在仓库 Actions secrets（`MYGO_UPDATER_PRIVATE_KEY`），本地对应
`~/Library/Application Support/mygo/update-keys/`（与 course-downloader 共用同一把）。
本地手工构建：`MYGO_UPDATER_PRIVATE_KEY="$(cat …/mygo-update.key)" go tool mygo build`。

## 调试开关

- `DEDAO_MYGO_DATA`：配置 / 输出目录（默认 `~/.dedao-mygo`）
- `DEDAO_MYGO_FAKE=1`：无登录态下用合成数据看主界面布局，不发请求
- `DEDAO_MYGO_PAGE=/recent`：指定起始页（配合 FAKE 或探针逐页检查）
- `DEDAO_MYGO_UIPROBE=1`：假数据渲染主界面（不碰配置/BadgerDB），配合 PAGE 逐页看版式；`=bar` 单独渲染播放条

## 结构

```
main.go / shell.go   应用状态 / 侧边栏（主题·折叠）/ 路由
login.go             扫码登录
purchased.go         已购四分类列表（共用组件）
manage.go            已购管理表
home.go / algo.go / search.go / rank.go / ai_channel.go   发现
courses 相关: course_detail.go / course_articles.go / article.go
audio.go / audio_group.go / ebook.go / reader.go / ebook_comments.go
recent.go / downloads.go / user.go / ima.go（发送对话框+设置卡片）
uiprefs.go           界面偏好（ui.json：主题/侧栏/视图/阅读器）
theme.go / skeleton.go / remote.go / icons.go              共享 UI 组件
mdconv/              得到文章内容 → Markdown（UI 渲染与 ima 发送共用）
player.go            播放器（隐藏 WebView 引擎）
services/ request/ config/ utils/ downloader/ app/         自 dedao-dl 移植的核心层
app/ima.go           ima 发送后端（串行+限速+去重+频控退避）
```

## 已知边界

- mygo 0.11.x 立即模式 API；上游 1.0 已改为保留模式（迁移工具评估 20 文件/97 处改写），升级另起任务
- 锦囊仅展示；取消已支持（任务级 context，音频走 ffmpeg CommandContext 终止，电子书在下一批 get_pages 前生效）
- ima 笔记目标按名称解析/创建；知识库不支持接口创建（需先在 ima 客户端建）
