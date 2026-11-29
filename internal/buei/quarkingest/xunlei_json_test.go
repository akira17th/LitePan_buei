// #region buei:xunlei-share-flash
package quarkingest

import (
	"context"
	"strings"
	"testing"

	"litepan/internal/domain"
)

const sampleXunleiJSON = `{
  "scriptVersion": "1.1.2",
  "totalFilesCount": 2,
  "files": [
    {"size":"853492707","path":"/2026.11.28_第8期上纯享.mp4","gcid":"a086d36a11409026b6b386f7b0a336d51df54600",
     "md5":"a086d36a11409026b6b386f7b0a336d5","cid":"","downloadUrl":""},
    {"size":"4226280558","path":"/剧集/第9期.mp4","gcid":"249ec8f603b15c432a9be404709146caee473141",
     "tripleCid":"1111111111111111111111111111111111111111","downloadUrl":"https://example.com/a.mp4"}
  ],
  "sourceTag": "xunlei"
}`

func TestParseXunleiJSONNormalizesFields(t *testing.T) {
	doc, err := ParseXunleiJSON(sampleXunleiJSON)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(doc.Files) != 2 {
		t.Fatalf("应解析出 2 个文件，got %d", len(doc.Files))
	}
	first := doc.Files[0]
	if first.Path != "2026.11.28_第8期上纯享.mp4" {
		t.Fatalf("path 应去掉首尾斜杠，got %q", first.Path)
	}
	if first.Size != 853492707 {
		t.Fatalf("size 应解析字符串数值，got %d", first.Size)
	}
	if first.Gcid != "a086d36a11409026b6b386f7b0a336d51df54600" {
		t.Fatalf("gcid 应转小写，got %q", first.Gcid)
	}
	if doc.Files[1].Name != "第9期.mp4" {
		t.Fatalf("name 应取路径最后一段，got %q", doc.Files[1].Name)
	}
	if len(doc.Files[1].Cids) != 1 {
		t.Fatalf("应保留 tripleCid 作为候选 cid，got %+v", doc.Files[1].Cids)
	}
	if doc.TotalSize != 853492707+4226280558 {
		t.Fatalf("总大小异常: %d", doc.TotalSize)
	}
}

func TestParseXunleiJSONRejectsEmpty(t *testing.T) {
	if _, err := ParseXunleiJSON(""); err == nil {
		t.Fatal("空 JSON 应报错")
	}
	if _, err := ParseXunleiJSON(`{"files":[]}`); err == nil {
		t.Fatal("没有文件应报错")
	}
	if _, err := ParseXunleiJSON(`{"files":[{"path":"a.mp4","size":"1"}]}`); err == nil {
		t.Fatal("缺少 gcid 应报错")
	}
}

func TestParseXunleiShareLink(t *testing.T) {
	cases := []struct {
		input    string
		shareID  string
		passCode string
	}{
		{"https://pan.xunlei.com/s/VMabcdefgh1234?pwd=ab12", "VMabcdefgh1234", "ab12"},
		{"pan.xunlei.com/s/VMabcdefgh1234#pwd=cd34", "VMabcdefgh1234", "cd34"},
		{"https://pan.xunlei.com/s/VMabcdefgh1234", "VMabcdefgh1234", ""},
	}
	for _, c := range cases {
		shareID, passCode, err := ParseXunleiShareLink(c.input)
		if err != nil {
			t.Fatalf("%s 解析失败: %v", c.input, err)
		}
		if shareID != c.shareID || passCode != c.passCode {
			t.Fatalf("%s 解析结果异常: %q %q", c.input, shareID, passCode)
		}
	}
	if _, _, err := ParseXunleiShareLink("https://example.com/xxx"); err == nil {
		t.Fatal("非迅雷分享应报错")
	}
}

// 秒传 JSON / 迅雷分享共用 flashEntries：勾选文件按新名字秒传，未命中要能继续其它文件。
func TestFlashEntriesWithRemoteFlash(t *testing.T) {
	svc, deps := newFlashTestService(t)
	deps.remoteMiss["第二集.mp4"] = true

	entries := []XunleiJSONFile{
		{Path: "剧名/第一集.mp4", Name: "第一集.mp4", Size: 100, Gcid: "a086d36a11409026b6b386f7b0a336d51df54600",
			Cids: []string{"1111111111111111111111111111111111111111"}},
		{Path: "剧名/第二集.mp4", Name: "第二集.mp4", Size: 200, Gcid: "249ec8f603b15c432a9be404709146caee473141",
			Cids: []string{"2222222222222222222222222222222222222222"}},
	}
	result, err := svc.flashEntries(context.Background(), entries, XunleiFlashInput{
		AccountID:  9,
		ParentID:   "guangya-root",
		TargetPath: []string{"剧名", "Season 01"},
		Title:      "剧名",
		Season:     1,
		IsSeries:   true,
		ProgressID: "xunlei-test",
		Files: []XunleiFlashFile{
			{Path: "剧名/第一集.mp4", NewName: "剧名-S01E01.mp4"},
			{Path: "剧名/第二集.mp4"},
		},
	})
	if err != nil {
		t.Fatalf("部分命中应返回结果: %v", err)
	}
	if result.Flashed != 1 || result.Missed != 1 {
		t.Fatalf("结果应为 1 命中 1 未命中: %+v", result)
	}
	if len(deps.remote) != 2 {
		t.Fatalf("两个文件都应尝试秒传，got %d", len(deps.remote))
	}
	if deps.remote[0].FileName != "剧名-S01E01.mp4" || deps.remote[0].Size != 100 {
		t.Fatalf("应按重命名后的名字秒传，got %+v", deps.remote[0])
	}
	if len(deps.remote[0].Cids) != 1 || deps.remote[0].Cids[0] != "1111111111111111111111111111111111111111" {
		t.Fatalf("应带上候选 cid，got %+v", deps.remote[0].Cids)
	}

	progress, ok := svc.TransferProgress("xunlei-test")
	if !ok {
		t.Fatal("应保留进度条目")
	}
	if got := progress.Files["剧名/第一集.mp4"].Stage; got != FileStageFlashed {
		t.Fatalf("第一集应为已秒传，got %q", got)
	}
	if got := progress.Files["剧名/第二集.mp4"].Stage; got != FileStageFailed {
		t.Fatalf("第二集应为失败，got %q", got)
	}
}

// 全部未命中时按失败返回，并带上可读原因。
func TestFlashEntriesAllMissed(t *testing.T) {
	svc, deps := newFlashTestService(t)
	deps.remoteMiss["第一集.mp4"] = true
	_, err := svc.flashEntries(context.Background(), []XunleiJSONFile{
		{Path: "第一集.mp4", Name: "第一集.mp4", Size: 100,
			Gcid: "a086d36a11409026b6b386f7b0a336d51df54600", Cids: []string{strings.Repeat("1", 40)}},
	}, XunleiFlashInput{
		AccountID:  9,
		ParentID:   "root",
		ProgressID: "xunlei-miss",
		Files:      []XunleiFlashFile{{Path: "第一集.mp4"}},
	})
	if err == nil {
		t.Fatal("全部未命中应返回错误")
	}
	if ae, ok := domain.AsAppError(err); !ok || !strings.Contains(ae.Message, "未命中") {
		t.Fatalf("错误信息应说明未命中，got %v", err)
	}
}

// #endregion buei:xunlei-share-flash
