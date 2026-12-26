package services

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"
)

var service *Service

func TestMain(m *testing.M) {
	// cookie := utils.Get(baseURL)
	cookie := ""
	// cookie := ""
	co := &CookieOptions{}
	ParseCookies(cookie, &co)
	service = NewService(co)
	exitCode := m.Run()
	// 退出
	os.Exit(exitCode)
}

func TestGetLoginAccessToken(t *testing.T) {
	result, err := service.reqGetLoginAccessToken()
	if err != nil {
		fmt.Printf("%#v \n", err)
	}
	fmt.Printf("%#v \n", result)
}

func TestGet(t *testing.T) {
	fmt.Println(dedaoCommURL.String())
}

func TestNewService(t *testing.T) {
	resp, err := service.client.R().Get("/api/pc/user/info")
	if err != nil {
		fmt.Printf("%#v \n", err)
	}
	var user User
	data := resp.Body()

	reader := bytes.NewReader(data)
	result := io.NopCloser(reader)
	handleJSONParse(result, &user)
	fmt.Println(user)
}

func TestToken(t *testing.T) {
	result, err := service.Token()
	if err != nil {
		fmt.Printf("%#v \n", err)
	}
	fmt.Printf("%#v \n", result)
}

func TestUser(t *testing.T) {
	result, err := service.User()
	if err != nil {
		fmt.Printf("%#v \n", err)
	}
	fmt.Printf("%#v \n", result)
}

func TestCourseType(t *testing.T) {
	result, err := service.CourseType()
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestCourseInfo(t *testing.T) {
	ID := "OY8PNZj5EavJq1aHO9Jn1eqGDdlgw7"
	result, err := service.CourseInfo(ID)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestArticleList(t *testing.T) {
	ID := "OY8PNZj5EavJq1aHO9Jn1eqGDdlgw7"
	result, err := service.ArticleList(ID, "", 30)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestAudioByAlias(t *testing.T) {
	ID := "zDWMvqA3d2k94LZ9KQ0RVjnxyapBePZ7"
	result, err := service.AudioByAlias(ID)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestArticleDetail(t *testing.T) {
	token := "KWn/CP3W2txbAhtG26cVSr0YwlF3n7LCqzYAOHpyWw3+ft2hqSH+BqlOZTnBur2gXU0ByFmUQmz0tYVxepbdpTy81Gk="
	// sign := "b23a426b357d1b83"
	appID := "1632426125495894021"
	result, err := service.ArticleDetail(token, appID)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestArticleInfo(t *testing.T) {
	enid := "R2Mo65zY4QZ3VnmvraKqEdNAa98jGB"
	result, err := service.ArticleInfo(enid, 1)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

// 电子书用例需真实登录态请求得到接口，账号风控期间已停用，恢复时取消注释
// func TestEbookDetail(t *testing.T) {
// 	enid := "DLnMGAEG7gKLyYmkAbPaEXxD8BM4J0LMedWROrpdZn19VNzv2o5e6lqjQQ1poxqy"
// 	result, err := service.EbookDetail(enid)
// 	if err != nil {
// 		fmt.Printf("err:=%#v \n", err)
// 	}
// 	fmt.Printf("result:=%v \n", result)
// }
//
// func TestEbookReadToken(t *testing.T) {
// 	enid := "DLnMGAEG7gKLyYmkAbPaEXxD8BM4J0LMedWROrpdZn19VNzv2o5e6lqjQQ1poxqy"
// 	result, err := service.EbookReadToken(enid)
// 	if err != nil {
// 		fmt.Printf("err:=%#v \n", err)
// 	}
// 	fmt.Printf("result:=%v \n", result)
// }
//
// func TestEbookVIPInfo(t *testing.T) {
// 	result, err := service.EbookVIPInfo()
// 	if err != nil {
// 		fmt.Printf("err:=%#v \n", err)
// 	}
// 	fmt.Printf("result:=%v \n", result)
// }

func TestTopicAll(t *testing.T) {
	result, err := service.TopicAll(0, 10, false)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestTopicDetail(t *testing.T) {
	id := "4qpo7LxOynVXemeY6pALW1JXrlwG6E"
	result, err := service.TopicDetail(id)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestTopicNotesList(t *testing.T) {
	id := "4qpo7LxOynVXemeY6pALW1JXrlwG6E"
	result, err := service.TopicNotesList(id)
	if err != nil {
		fmt.Printf("err:=%#v \n", err)
	}
	fmt.Printf("result:=%v \n", result)
}

func TestChannelInfoParse(t *testing.T) {
	raw := []byte(`{
        "h": {"c":0, "e":"", "s":1761825177, "t":8, "apm":"e61ea68f2653001"},
        "c": {
          "channel_id": 1000,
          "is_free": false,
          "is_sharable": true,
          "is_show_equity": true,
          "subscription_ptype": 106,
          "theme": "ai",
          "title": "AI 学习圈",
          "description": "desc",
          "logo": "https://example/logo.png",
          "badge": "https://example/badge.png",
          "theme_color": "#000",
          "host": {"uid":19, "name":"host", "title":"t", "bio":"b", "avatar":"a", "v_stat":2},
          "hosts": [{"uid":19, "name":"host", "title":"t", "bio":"b", "avatar":"a", "v_stat":2}],
          "guests": [{"uid":1, "name":"g", "title":"", "bio":"", "avatar":"", "v_stat":2}],
          "equity_title": "et",
          "equity_description": "ed",
          "guests_url": "gu",
          "equity_url": "eu",
          "purchase_url": "pu",
          "guests_ddurl": "gdd",
          "equity_ddurl": "edd",
          "purchase_ddurl": "pdd",
          "statistics": {"total_subscribers":1, "selling_points":[{"count_desc":"1","name":"n"}], "content_quantity":0, "messages":["m"], "tips":["t"]},
          "main_button": "mb",
          "vice_button": "vb",
          "vice_line": "vl",
          "style_sheet": {"host_bg":"bg","host_border":"none"},
          "equity_manage_ddurl": "em",
          "is_vip": true,
          "is_pop": false,
          "show_ai_assistant": false,
          "show_new_classes_layout": true,
          "show_coupon_renewal": true,
          "countdown_tips": ""
        }
    }`)

	reader := bytes.NewReader(raw)
	var out *ChannelInfo
	if err := handleJSONParse(reader, &out); err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if out == nil || out.ChannelID != 1000 || out.Title != "AI 学习圈" {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestChannelHomepageParse(t *testing.T) {
	raw := []byte(`{
        "h": {"c":0, "e":"", "s":1761825177, "t":88, "apm":"e61ea6942032002"},
        "c": [
          {"category_id":1, "category_name":"主题找课", "category_icon":"ic", "category_dark_icon":"dic", "list":[
            {"id":37, "channel_id":1000, "title":"AI办公", "icon":"i", "night_icon":"ni", "intro":"", "description":" ", "status":1, "sort_no":11, "content_type":"video", "show_homepage":1, "dd_url":"u", "items":[
              {"product_type":65, "product_id":117469, "en_id":"e", "class_id":990, "class_en_id":"ce", "title":"t", "cover":"c", "logo":"l", "summary":"s", "difficulty_level":2, "ddurl":"d", "status":"", "has_video":true, "has_live":false, "duration":1925, "progress":0, "publish_time":1760976000, "learn_count":7333, "is_read":false, "live_status":0, "live_playback_status":0, "live_status_tips":"", "source":{"source_name":"sn", "source_type":66, "source_id":990}}
            ], "length":1}
          ]}
        ]
    }`)

	reader := bytes.NewReader(raw)
	var out []ChannelHomepageCategory
	if err := handleJSONParse(reader, &out); err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(out) == 0 || out[0].CategoryID != 1 || len(out[0].List) == 0 || len(out[0].List[0].Items) == 0 {
		t.Fatalf("unexpected result: %#v", out)
	}
}
