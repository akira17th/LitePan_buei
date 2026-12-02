package guangyashare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"litepan/internal/httpx"
)

// 光鸭分享列表是游标分页：忽略 page、必须回传 cursor，否则每页都返回同样内容。
func TestListShareFilesUsesCursorPaging(t *testing.T) {
	total := 250
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Cursor   json.Number `json:"cursor"`
			PageSize int         `json:"pageSize"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("解析请求失败：%v", err)
		}
		start := 0
		if body.Cursor != "" {
			// 数字型游标必须以数字回传（服务端绑定 int32，字符串会 400）。
			value, convErr := body.Cursor.Int64()
			if convErr != nil {
				t.Errorf("cursor 不是数字：%v", convErr)
			}
			start = int(value)
		}
		size := body.PageSize
		if size <= 0 {
			size = 100
		}
		end := start + size
		if end > total {
			end = total
		}
		list := make([]map[string]any, 0, end-start)
		for i := start; i < end; i++ {
			list = append(list, map[string]any{
				"fileId":   "id-" + itoa(i),
				"fileName": "file-" + itoa(i) + ".mkv",
				"resType":  2,
			})
		}
		data := map[string]any{"list": list, "total": total, "hasMore": end < total}
		if end < total {
			// 服务端真实返回的是数字 cursor（也兼容字符串），这里用数字覆盖两种情况。
			data["cursor"] = end
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "success", "data": data})
	}))
	defer server.Close()

	client := &shareClient{http: httpx.NewClient(httpx.ClientOptions{}), baseURL: server.URL, did: "test"}
	entries, err := client.listShareFiles(context.Background(), "token", "parent")
	if err != nil {
		t.Fatalf("listShareFiles 失败：%v", err)
	}
	if len(entries) != total {
		t.Fatalf("文件数量 = %d，期望 %d（游标分页未生效会重复）", len(entries), total)
	}
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if _, ok := seen[entry.FileID]; ok {
			t.Fatalf("出现重复文件：%s", entry.FileID)
		}
		seen[entry.FileID] = struct{}{}
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
