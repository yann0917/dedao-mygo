package app

// ima 发送（腾讯 ima 知识库 / 笔记）。与 dedao-dl web/api/ima.go 同源移植：
// 严格串行、每篇固定间隔、频控退避重试、成功才写同步记录（BadgerDB，键
// ima_sent:<enid>|<target>|<destID>）。UI 直接调用，无 HTTP 层。

import (
	"context"
	"fmt"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"

	ima "github.com/yann0917/ima-go"

	"dedao-mygo/config"
	"dedao-mygo/mdconv"
	"dedao-mygo/services"
	"dedao-mygo/utils"
)

// imaSendInterval 批量发送逐篇固定间隔（严格串行，无并发）。var 便于测试置零。
var imaSendInterval = time.Second

// ImaStatus ima 凭证状态（给设置卡片用）。
type ImaStatus struct {
	Configured bool
	Source     string // config=本应用设置 / env=环境变量 / file=~/.config/ima
	ClientID   string // 掩码后的 Client ID
}

// GetImaStatus 读取凭证状态：config.Instance → env → ~/.config/ima。
func GetImaStatus() ImaStatus {
	clientID, apiKey := config.Instance.ImaCredentials()
	source := ima.CredentialSource(clientID, apiKey)
	if source == "" {
		return ImaStatus{}
	}
	return ImaStatus{Configured: true, Source: source, ClientID: maskImaClientID(clientID)}
}

// SaveImaSettings 保存凭证。两项都填才保存，都空表示清除，只填一项报错。
func SaveImaSettings(clientID, apiKey string) error {
	clientID = strings.TrimSpace(clientID)
	apiKey = strings.TrimSpace(apiKey)
	if (clientID == "") != (apiKey == "") {
		return fmt.Errorf("Client ID 和 API Key 需要一起填写或一起清空")
	}
	if clientID != "" && !ima.IsConfigured(clientID, apiKey) {
		return fmt.Errorf("凭证格式无效")
	}
	return config.Instance.SetImaCredentials(clientID, apiKey)
}

// maskImaClientID 掩码展示。
func maskImaClientID(clientID string) string {
	if clientID == "" {
		return ""
	}
	if len(clientID) > 8 {
		return clientID[:4] + "****" + clientID[len(clientID)-4:]
	}
	return "****"
}

// resolveImaClient 按 config → env → 配置文件 顺序解析凭证并构造客户端。
func resolveImaClient() (*ima.Client, error) {
	clientID, apiKey := config.Instance.ImaCredentials()
	cred, err := ima.ResolveCredentials(clientID, apiKey)
	if err != nil {
		return nil, err
	}
	return ima.NewClient(cred), nil
}

// ImaKnowledgeBases 列出可发送的知识库（ima 不支持接口创建，需先在客户端建）。
func ImaKnowledgeBases(ctx context.Context) ([]ima.KnowledgeBase, error) {
	client, err := resolveImaClient()
	if err != nil {
		return nil, err
	}
	list, err := client.ListAddableKnowledgeBases(ctx)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []ima.KnowledgeBase{}
	}
	return list, nil
}

// ImaNotebooks 列出可归档的笔记本。
func ImaNotebooks(ctx context.Context) ([]ima.Notebook, error) {
	client, err := resolveImaClient()
	if err != nil {
		return nil, err
	}
	list, err := client.ListNotebooks(ctx)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []ima.Notebook{}
	}
	return list, nil
}

// ImaCreateNotebook 同名复用，否则创建。
func ImaCreateNotebook(ctx context.Context, name string) (ima.Notebook, error) {
	client, err := resolveImaClient()
	if err != nil {
		return ima.Notebook{}, err
	}
	nb, err := client.ResolveOrCreateNotebook(ctx, name)
	if err != nil {
		return ima.Notebook{}, err
	}
	return *nb, nil
}

// ImaSendRequest 一次发送请求。
type ImaSendRequest struct {
	Mode  string // "article"=单篇 / "course"=整门课程
	AType int    // article 模式：1=课程文稿 2=听书文稿
	Enid  string // article：文稿 enid；course：课程 enid
	Title string // 展示与记录用标题

	Target         string // "kb"=知识库 / "note"=笔记（分支判断一律用 Target，不要用 DestID 推断）
	DestID         string // kb: knowledge_base_id；note: 笔记本 folder_id（空=不归档）
	DestName       string // 记录与展示用目标名
	AllowDuplicate bool   // kb: 同名时保留副本
	Resend         bool   // 重发已同步过的文稿
}

// ImaSendEvent 逐篇进度事件。
type ImaSendEvent struct {
	Index   int // 当前篇序号（1 起）
	Total   int
	Title   string
	Skipped bool   // 已同步过，跳过
	Err     string // 本篇失败原因（空=成功）
	Done    bool   // 整体结束，Summary 汇总
	Summary string
}

// imaSendItem 待发送条目。
type imaSendItem struct {
	Enid     string
	Title    string
	AType    int
	OrderNum int
}

// SendToIma 同步执行整次发送（调用方放到协程里），逐篇回调 progress。
// 返回值是前置错误（凭证/参数/目标解析/单篇重发拦截）；单篇失败通过 event.Err 上报不中断。
func SendToIma(ctx context.Context, req ImaSendRequest, progress func(ImaSendEvent)) error {
	req.Target = strings.TrimSpace(req.Target)
	if req.Target != "kb" && req.Target != "note" {
		return fmt.Errorf("发送目标无效，仅支持 知识库(kb) 或 笔记(note)")
	}
	client, err := resolveImaClient()
	if err != nil {
		return err
	}

	// 解析发送目标（记录与展示统一使用）
	destID := strings.TrimSpace(req.DestID)
	destName := strings.TrimSpace(req.DestName)
	if req.Target == "kb" {
		if destID == "" {
			return fmt.Errorf("请先选择要发送到的知识库（ima 暂不支持通过接口创建知识库，请先在 ima 客户端创建）")
		}
		if destName == "" {
			destName = destID
		}
	} else {
		destName = "笔记"
		if name := strings.TrimSpace(req.DestName); name != "" && !looksLikeID(name) {
			nb, nerr := client.ResolveOrCreateNotebook(ctx, name)
			if nerr != nil {
				return fmt.Errorf("解析笔记本失败：%w", nerr)
			}
			destID, destName = nb.ID, nb.Name
		}
	}

	// 收集待发送条目
	var items []imaSendItem
	sendTitle := "ima 发送"
	switch req.Mode {
	case "course":
		enid := strings.TrimSpace(req.Enid)
		if enid == "" {
			return fmt.Errorf("缺少课程 enid")
		}
		items, err = collectImaCourseArticles(enid)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return fmt.Errorf("该课程没有可发送的文稿")
		}
		sendTitle = fmt.Sprintf("%s（%d 篇文稿）", resolveImaSendTitle(req.Title, enid), len(items))
	default: // article
		enid := strings.TrimSpace(req.Enid)
		if enid == "" {
			return fmt.Errorf("缺少文稿 enid 或课程 enid")
		}
		if req.AType != 1 && req.AType != 2 {
			req.AType = 1
		}
		items = []imaSendItem{{Enid: enid, Title: strings.TrimSpace(req.Title), AType: req.AType}}
		sendTitle = req.Title
		if sendTitle == "" {
			sendTitle = "单篇文稿"
		}
		// 单篇发送前查同步记录，避免重复写入 ima
		if !req.Resend {
			if record, exists := config.Instance.GetImaSendRecord(enid, req.Target, destID); exists {
				return fmt.Errorf("该文稿已于 %s 同步到「%s」，重新发送可勾选「忽略同步记录」",
					time.Unix(record.SentAt, 0).Format("2006-01-02 15:04"), record.DestName)
			}
		}
	}

	// 知识库批量发送前统一重名预检（只查未跳过的条目），失败快速终止
	if req.Target == "kb" && len(items) > 1 {
		pendingNames := make([]string, 0, len(items))
		for _, item := range items {
			if !req.Resend {
				if _, exists := config.Instance.GetImaSendRecord(item.Enid, req.Target, destID); exists {
					continue
				}
			}
			pendingNames = append(pendingNames, imaKBFileName(item.Title, item.OrderNum, len(items)))
		}
		if len(pendingNames) > 0 {
			duplicated, cerr := client.CheckRepeatedNames(ctx, destID, pendingNames)
			if cerr != nil {
				return cerr
			}
			if len(duplicated) > 0 && !req.AllowDuplicate {
				return fmt.Errorf("知识库中已存在同名文件：%s。可勾选「同名时保留副本」后重试",
					strings.Join(duplicated, "、"))
			}
		}
	}

	runImaSend(ctx, client, &req, destID, destName, items, progress)
	return nil
}

// looksLikeID 笔记本目标传 ID（folder_ 前缀或纯 ID）时不再按名字创建。
func looksLikeID(s string) bool {
	return strings.HasPrefix(s, "folder_") || strings.HasPrefix(s, "nb_")
}

// resolveImaSendTitle 课程名兜底。
func resolveImaSendTitle(rawTitle, courseEnID string) string {
	if title := strings.TrimSpace(rawTitle); title != "" {
		return title
	}
	if info, err := getService().CourseInfo(courseEnID); err == nil && info != nil && info.ClassInfo.Name != "" {
		return info.ClassInfo.Name
	}
	return "课程文稿"
}

// collectImaCourseArticles 拉取整门课程的全部文章。
func collectImaCourseArticles(courseEnID string) ([]imaSendItem, error) {
	service := getService()
	courseInfo, err := service.CourseInfo(courseEnID)
	if err != nil {
		return nil, err
	}

	count := courseInfo.ClassInfo.CurrentArticleCount
	if count == 0 {
		count = courseInfo.ClassInfo.PhaseNum
	}
	list, err := ArticleListByEnId(courseEnID, count, "")
	if err != nil {
		return nil, err
	}

	items := make([]imaSendItem, 0, len(list.List))
	for _, article := range list.List {
		items = append(items, imaSendItem{
			Enid:     article.Enid,
			Title:    article.Title,
			AType:    1,
			OrderNum: article.OrderNum,
		})
	}
	return items, nil
}

// runImaSend 逐篇抓取文稿并写入 ima。已同步过的默认跳过（Resend 强制重发）。
func runImaSend(ctx context.Context, client *ima.Client, req *ImaSendRequest, destID, destName string, items []imaSendItem, progress func(ImaSendEvent)) {
	total := len(items)
	completed, skipped, failed := 0, 0, 0
	var firstErr string
	failedNames := make([]string, 0)

	for i, item := range items {
		current := i + 1
		if !req.Resend {
			if _, exists := config.Instance.GetImaSendRecord(item.Enid, req.Target, destID); exists {
				skipped++
				progress(ImaSendEvent{Index: current, Total: total, Title: item.Title, Skipped: true})
				continue
			}
		}

		title, markdown, err := fetchImaArticleMarkdown(item)
		if err != nil {
			failed++
			failedNames = append(failedNames, item.Title)
			if firstErr == "" {
				firstErr = err.Error()
			}
			progress(ImaSendEvent{Index: current, Total: total, Title: item.Title, Err: err.Error()})
			continue
		}

		// 发送（串行 + 篇间隔限速），触发 ima 频控时退避自动重试
		var refID, fileName string
		err = ima.RetryOnRateLimit(func() error {
			refID, fileName, err = sendMarkdownToIma(ctx, client, req, destID, item, title, markdown, total)
			return err
		}, nil)
		if err != nil {
			failed++
			failedNames = append(failedNames, item.Title)
			if firstErr == "" {
				firstErr = err.Error()
			}
			progress(ImaSendEvent{Index: current, Total: total, Title: item.Title, Err: err.Error()})
			continue
		}

		// 成功才写记录，失败的篇目下次运行会重试
		_ = config.Instance.SetImaSendRecord(&config.ImaSendRecord{
			Enid:     item.Enid,
			Title:    title,
			Target:   req.Target,
			DestID:   destID,
			DestName: destName,
			RefID:    refID,
			FileName: fileName,
			SentAt:   time.Now().Unix(),
		})
		completed++
		progress(ImaSendEvent{Index: current, Total: total, Title: item.Title})

		// 批量严格串行 + 每篇固定间隔，避免触发 ima 频控（110021）与得到侧风控
		if current < total {
			time.Sleep(imaSendInterval)
		}
	}

	summary := fmt.Sprintf("发送完成：成功 %d 篇", completed)
	if skipped > 0 {
		summary += fmt.Sprintf("，已同步过跳过 %d 篇", skipped)
	}
	if failed > 0 {
		summary += fmt.Sprintf("，失败 %d 篇（%s）", failed, strings.Join(failedNames, "、"))
	}
	if req.Target == "kb" {
		summary += fmt.Sprintf("，知识库「%s」", destName)
	} else if destID != "" {
		summary += fmt.Sprintf("，笔记本「%s」", destName)
	} else {
		summary += "，已保存为 ima 笔记"
	}
	_ = firstErr
	progress(ImaSendEvent{Index: total, Total: total, Done: true, Summary: summary})
}

// fetchImaArticleMarkdown 抓取单篇文稿并转 Markdown，优先请求指定类型，失败回退另一种。
func fetchImaArticleMarkdown(item imaSendItem) (title, markdown string, err error) {
	service := getService()

	fallbackTitle := item.Title
	if fallbackTitle == "" {
		fallbackTitle = "文稿"
	}

	primary, secondary := 1, 2
	if item.AType == 2 {
		primary, secondary = 2, 1
	}
	info, infoErr := service.ArticleInfo(item.Enid, primary)
	if infoErr != nil {
		info2, err2 := service.ArticleInfo(item.Enid, secondary)
		if err2 != nil {
			return "", "", infoErr
		}
		info = info2
	}

	title = info.ArticleInfo.Title
	if title == "" {
		title = fallbackTitle
	}

	detail, err := service.ArticleDetail(info.DdArticleToken, mdconv.ArticleAppID)
	if err != nil {
		return "", "", err
	}
	var contents []services.Content
	if err := jsoniter.UnmarshalFromString(detail.Content, &contents); err != nil {
		return "", "", err
	}
	return title, mdconv.ContentsToMarkdown(contents), nil
}

// sendMarkdownToIma 按目标类型写入 ima，返回引用 ID（media_id/note_id）与最终文件名。
func sendMarkdownToIma(ctx context.Context, client *ima.Client, req *ImaSendRequest, destID string, item imaSendItem, title, markdown string, totalCount int) (string, string, error) {
	if req.Target == "note" {
		noteID, err := sendImaNote(client, destID, title, markdown)
		return noteID, "", err
	}
	fileName := imaKBFileName(title, item.OrderNum, totalCount)
	finalName, mediaID, err := client.UploadMarkdown(ctx, destID, fileName, markdown, req.AllowDuplicate)
	return mediaID, finalName, err
}

// sendImaNote 发送为 ima 笔记：标题写入正文首行（ima 笔记标题取自首个一级标题）。
func sendImaNote(client *ima.Client, destID, title, markdown string) (string, error) {
	content := markdown
	if !strings.HasPrefix(strings.TrimSpace(content), "# ") {
		content = fmt.Sprintf("# %s\n\n%s", title, content)
	}
	return client.ImportDoc(context.Background(), content, destID)
}

// imaKBFileName 知识库文件名：批量发送时加序号前缀保持课程顺序。
func imaKBFileName(title string, orderNum, totalCount int) string {
	name := utils.FileName(title, "md")
	if orderNum > 0 && totalCount > 1 {
		name = fmt.Sprintf("%03d.%s", orderNum, name)
	}
	return name
}
