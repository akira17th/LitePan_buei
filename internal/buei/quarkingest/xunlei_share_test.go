// #region buei:xunlei-share-flash
package quarkingest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 迅雷返回结构：分享信息 → 目录分页 → 子目录递归 → file_info 补 hash。
func TestListXunleiShareWalksFoldersAndFillsHash(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-captcha-token"); got != "cap" {
			t.Errorf("应带上验证码令牌，got %q", got)
		}
		switch r.URL.Path {
		case "/drive/v1/share":
			if r.URL.Query().Get("pass_code") != "enbb" {
				t.Errorf("应带上提取码，got %q", r.URL.Query().Get("pass_code"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"share_status":    "OK",
				"pass_code_token": "tok",
			})
		case "/drive/v1/share/detail":
			parent := r.URL.Query().Get("parent_id")
			if parent == "" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"files": []any{
						map[string]any{"id": "f1", "name": "第一集.mp4", "kind": "drive#file", "size": "100",
							"hash":  strings.Repeat("a", 40),
							"links": map[string]any{"application/octet-stream": map[string]any{"url": "https://dl/1"}}},
						map[string]any{"id": "d1", "name": "子目录", "kind": "drive#folder"},
					},
					"next_page_token": "",
				})
				return
			}
			// 子目录：文件没有 hash，需要调 file_info 补。
			_ = json.NewEncoder(w).Encode(map[string]any{
				"files": []any{
					map[string]any{"id": "f2", "name": "第二集.mp4", "kind": "drive#file", "size": 200,
						"web_content_link": "https://dl/2"},
				},
			})
		case "/drive/v1/share/file_info":
			if r.URL.Query().Get("file_id") != "f2" {
				t.Errorf("file_info 应查询缺 hash 的文件，got %q", r.URL.Query().Get("file_id"))
			}
			// 实测结构：文件对象包在 file_info 里。
			_ = json.NewEncoder(w).Encode(map[string]any{"file_info": map[string]any{"hash": strings.Repeat("B", 40)}})
		default:
			t.Errorf("未预期的请求: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	original := xunleiAPIBase
	xunleiAPIBase = server.URL
	defer func() { xunleiAPIBase = original }()

	svc, _ := newFlashTestService(t)
	doc, err := svc.ListXunleiShare(context.Background(), XunleiShareInput{
		URL:          "https://pan.xunlei.com/s/VMabcdefgh1234?pwd=enbb",
		CaptchaToken: "cap",
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(doc.Files) != 2 {
		t.Fatalf("应解析出 2 个文件，got %d", len(doc.Files))
	}
	if doc.Files[0].Path != "第一集.mp4" || doc.Files[0].DownloadURL != "https://dl/1" {
		t.Fatalf("根目录文件异常: %+v", doc.Files[0])
	}
	if doc.Files[1].Path != "子目录/第二集.mp4" {
		t.Fatalf("子目录路径应带前缀，got %q", doc.Files[1].Path)
	}
	if doc.Files[1].Gcid != strings.Repeat("b", 40) {
		t.Fatalf("应由 file_info 补全 gcid，got %q", doc.Files[1].Gcid)
	}
	if doc.TotalSize != 300 {
		t.Fatalf("总大小异常: %d", doc.TotalSize)
	}
}

// 验证码错误要给出可操作提示。
func TestListXunleiShareCaptchaError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": "captcha_invalid", "error_code": 9, "error_description": "验证码无效",
			"error_details": []any{map[string]any{"detail": "captcha_token is empty"}},
		})
	}))
	defer server.Close()
	original := xunleiAPIBase
	xunleiAPIBase = server.URL
	defer func() { xunleiAPIBase = original }()

	svc, _ := newFlashTestService(t)
	_, err := svc.ListXunleiShare(context.Background(), XunleiShareInput{
		URL:          "https://pan.xunlei.com/s/VMabcdefgh1234",
		CaptchaToken: "cap",
	})
	if err == nil || !strings.Contains(err.Error(), "验证码令牌") {
		t.Fatalf("应提示验证码问题，got %v", err)
	}
}

// #endregion buei:xunlei-share-flash
