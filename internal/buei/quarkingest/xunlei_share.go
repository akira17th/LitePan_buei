// #region buei:xunlei-share-flash
// 迅雷分享链接 → 光鸭秒传入库。
//
// 迅雷的分享接口（api-pan.xunlei.com）是匿名可访问的，但必须带浏览器生成的
// x-captcha-token（反验证码令牌），因此每次解析都需要用户从浏览器粘贴一个。
//
// 流程：分享链接 → 换取 pass_code_token → 递归列出文件（带 hash/gcid 与下载链接）
//
//	→ 选中文件用 gcid + cid（下载链接取 3 段各 20KB 计算）秒传到光鸭目标目录。
package quarkingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"litepan/internal/domain"
)

const (
	xunleiClientID     = "Xqp0kJBXWhwaTpB6"
	xunleiPageSize     = 100
	xunleiShareTimeout = 45 * time.Second
	// xunleiMaxFiles 限制单次解析的文件数，避免超大分享打爆前端。
	xunleiMaxFiles = 3000
)

// xunleiAPIBase 单独放变量，测试里可指向 httptest 服务。
var xunleiAPIBase = "https://api-pan.xunlei.com"

var (
	xunleiShareIDRe = regexp.MustCompile(`(?i)/s/([A-Za-z0-9_-]{6,64})`)
	xunleiPwdRe     = regexp.MustCompile(`(?i)(?:[?&#]|^)(?:pwd|password)=([A-Za-z0-9]{1,16})`)
)

// XunleiShareInput 是一次分享解析的入参。
type XunleiShareInput struct {
	// URL 是迅雷分享链接，可带提取码。
	URL string
	// PassCode 是提取码；为空时从链接里取。
	PassCode string
	// CaptchaToken 是浏览器里的 x-captcha-token。
	CaptchaToken string
	// DeviceID 可选，留空时使用内置稳定设备号。
	DeviceID string
}

// XunleiShareDoc 是解析结果：扁平的文件列表（path 为分享内相对路径）。
type XunleiShareDoc struct {
	ShareID string           `json:"share_id"`
	Files   []XunleiJSONFile `json:"files"`
	// TotalSize 是全部文件大小之和。
	TotalSize int64 `json:"total_size"`
}

// ParseXunleiShareLink 从链接里取出 share_id 与提取码。
func ParseXunleiShareLink(input string) (shareID, passCode string, err error) {
	text := strings.TrimSpace(input)
	if text == "" {
		return "", "", domain.Errorf(domain.CodeValidation, "请粘贴迅雷分享链接")
	}
	if match := xunleiShareIDRe.FindStringSubmatch(text); len(match) > 1 {
		shareID = match[1]
	}
	if shareID == "" {
		return "", "", domain.Errorf(domain.CodeValidation, "链接里没有识别到迅雷分享 ID")
	}
	passCode = strings.TrimSpace(parseQueryOrFragment(text, "pwd"))
	if passCode == "" {
		if match := xunleiPwdRe.FindStringSubmatch(text); len(match) > 1 {
			passCode = match[1]
		}
	}
	return shareID, passCode, nil
}

// parseQueryOrFragment 从完整链接里取查询参数（也兼容 #pwd=xxxx 的写法）。
func parseQueryOrFragment(raw, key string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if value := parsed.Query().Get(key); value != "" {
		return value
	}
	if parsed.Fragment != "" {
		if value := parsed.Query().Get(key); value != "" {
			return value
		}
	}
	return ""
}

// xunleiClient 是迅雷分享接口的极简客户端。
type xunleiClient struct {
	http     *http.Client
	captcha  string
	deviceID string
}

func newXunleiClient(captchaToken, deviceID string) *xunleiClient {
	device := strings.TrimSpace(deviceID)
	if device == "" {
		// 固定兜底设备号：captcha token 自身带客户端信息，设备号仅用于请求头完整性。
		device = "5d2f7c1a8b9e4f30a1c7d6e5f4a3b2c1"
	}
	return &xunleiClient{
		http:     &http.Client{Timeout: xunleiShareTimeout},
		captcha:  strings.TrimSpace(captchaToken),
		deviceID: device,
	}
}

func (c *xunleiClient) headers(extra map[string]string) map[string]string {
	out := map[string]string{
		"x-client-id":     xunleiClientID,
		"x-device-id":     c.deviceID,
		"x-guid":          c.deviceID,
		"Referer":         "https://pan.xunlei.com/",
		"User-Agent":      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36",
		"Accept":          "application/json, text/plain, */*",
		"Accept-Language": "zh-CN,zh;q=0.9",
	}
	if c.captcha != "" {
		out["x-captcha-token"] = c.captcha
	}
	for key, value := range extra {
		out[key] = value
	}
	return out
}

// get 发起 GET 请求并返回原始 JSON；接口错误统一转成可读的中文提示。
func (c *xunleiClient) get(ctx context.Context, path string, query url.Values) (map[string]any, error) {
	target := xunleiAPIBase + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, domain.Wrap(domain.CodeInternal, err)
	}
	for key, value := range c.headers(nil) {
		req.Header.Set(key, value)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, domain.Wrap(domain.CodeDriverError, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, domain.Wrap(domain.CodeDriverError, err)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, domain.Errorf(domain.CodeDriverError, "迅雷返回内容无法解析（HTTP %d）", resp.StatusCode)
	}
	if resp.StatusCode >= 400 || out["error"] != nil {
		return nil, xunleiAPIError(out, resp.StatusCode)
	}
	return out, nil
}

// xunleiAPIError 把迅雷的错误体转成中文提示，验证码类错误给出可操作的说明。
func xunleiAPIError(body map[string]any, status int) error {
	message := stringValue(body, "error_description")
	detail := ""
	if items, ok := body["error_details"].([]any); ok {
		for _, item := range items {
			if entry, ok := item.(map[string]any); ok {
				if text := stringValue(entry, "detail"); text != "" {
					detail = text
					break
				}
			}
		}
	}
	code := intValue(body, "error_code")
	if strings.Contains(detail, "captcha") || strings.Contains(message, "验证码") {
		if strings.Contains(detail, "empty") {
			return domain.Errorf(domain.CodeValidation, "迅雷验证码令牌为空，请在浏览器里复制 x-captcha-token 后重试")
		}
		return domain.Errorf(domain.CodeValidation, "迅雷验证码令牌无效或已过期，请重新从浏览器复制 x-captcha-token")
	}
	if message == "" {
		message = fmt.Sprintf("HTTP %d", status)
	}
	return domain.Errorf(domain.CodeDriverError, "迅雷接口返回错误：%s（错误码 %d）", message, code)
}

// shareInfo 用分享 ID + 提取码换取 pass_code_token。
func (c *xunleiClient) shareInfo(ctx context.Context, shareID, passCode string) (token string, name string, err error) {
	query := url.Values{}
	query.Set("share_id", shareID)
	if passCode != "" {
		query.Set("pass_code", passCode)
	}
	query.Set("thumbnail_size", "SIZE_MEDIUM")
	body, err := c.get(ctx, "/drive/v1/share", query)
	if err != nil {
		return "", "", err
	}
	data := mapValue(body, "data")
	if data == nil {
		data = body
	}
	token = firstNonEmpty(stringValue(data, "pass_code_token"), stringValue(body, "pass_code_token"))
	name = firstNonEmpty(stringValue(data, "share_name"), stringValue(data, "name"), stringValue(body, "share_name"))
	if token == "" && passCode == "" {
		// 无提取码的分享可能不返回 token，此时用空 token 直接请求 detail。
		return "", name, nil
	}
	if token == "" {
		return "", name, domain.Errorf(domain.CodeValidation, "提取码无效或分享已失效")
	}
	return token, name, nil
}

// listFiles 递归列出分享内全部文件；gcid 缺失时单独调 file_info 补全。
func (c *xunleiClient) listFiles(ctx context.Context, shareID, passCodeToken string) ([]XunleiJSONFile, error) {
	out := make([]XunleiJSONFile, 0, 32)
	if err := c.walk(ctx, shareID, passCodeToken, "", "", &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *xunleiClient) walk(ctx context.Context, shareID, passCodeToken, parentID, prefix string, out *[]XunleiJSONFile) error {
	pageToken := ""
	for {
		if len(*out) >= xunleiMaxFiles {
			return nil
		}
		query := url.Values{}
		query.Set("share_id", shareID)
		query.Set("parent_id", parentID)
		query.Set("pass_code_token", passCodeToken)
		query.Set("limit", strconv.Itoa(xunleiPageSize))
		query.Set("with_audit", "true")
		query.Set("thumbnail_size", "SIZE_LARGE")
		query.Set("usage", "CONSUME")
		if pageToken != "" {
			query.Set("page_token", pageToken)
		}
		body, err := c.get(ctx, "/drive/v1/share/detail", query)
		if err != nil {
			return err
		}
		files := anySlice(body, "files")
		if len(files) == 0 {
			if data := mapValue(body, "data"); data != nil {
				files = anySlice(data, "files")
			}
		}
		for _, raw := range files {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			name := strings.TrimSpace(stringValue(entry, "name"))
			if name == "" {
				continue
			}
			path := name
			if prefix != "" {
				path = prefix + "/" + name
			}
			kind := strings.ToLower(stringValue(entry, "kind"))
			if kind == "drive#folder" {
				if err := c.walk(ctx, shareID, passCodeToken, stringValue(entry, "id"), path, out); err != nil {
					return err
				}
				continue
			}
			file := XunleiJSONFile{
				Path:        path,
				Name:        name,
				Size:        int64Value(entry, "size"),
				Gcid:        normalizeHex(firstNonEmpty(stringValue(entry, "hash"), stringValue(entry, "gcid")), 40),
				Md5:         normalizeHex(firstNonEmpty(stringValue(entry, "md5_checksum"), stringValue(entry, "md5")), 32),
				DownloadURL: xunleiDownloadURL(entry),
			}
			if file.Gcid == "" {
				if gcid, _ := c.fileHash(ctx, shareID, passCodeToken, stringValue(entry, "id")); gcid != "" {
					file.Gcid = gcid
				}
			}
			if file.Gcid == "" {
				continue
			}
			*out = append(*out, file)
		}
		next := firstNonEmpty(stringValue(body, "next_page_token"))
		if data := mapValue(body, "data"); next == "" && data != nil {
			next = stringValue(data, "next_page_token")
		}
		if next == "" || next == pageToken {
			return nil
		}
		pageToken = next
	}
}

// fileHash 调迅雷 file_info 补 gcid。
func (c *xunleiClient) fileHash(ctx context.Context, shareID, passCodeToken, fileID string) (string, error) {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return "", nil
	}
	query := url.Values{}
	query.Set("share_id", shareID)
	query.Set("file_id", fileID)
	query.Set("pass_code_token", passCodeToken)
	query.Set("usage", "CONSUME")
	body, err := c.get(ctx, "/drive/v1/share/file_info", query)
	if err != nil {
		return "", err
	}
	// 迅雷这个接口把文件对象包在 file_info 里（实测），其它版本可能叫 file / data。
	file := mapValue(body, "file_info")
	if file == nil {
		file = mapValue(body, "file")
	}
	if file == nil {
		file = mapValue(body, "data")
		if inner := mapValue(file, "file_info"); inner != nil {
			file = inner
		}
	}
	if file == nil {
		file = body
	}
	return normalizeHex(firstNonEmpty(stringValue(file, "hash"), stringValue(file, "gcid")), 40), nil
}

// xunleiDownloadURL 从迅雷文件对象里取下载直链（web_content_link 或 links）。
func xunleiDownloadURL(entry map[string]any) string {
	if link := strings.TrimSpace(stringValue(entry, "web_content_link")); link != "" {
		return link
	}
	links := mapValue(entry, "links")
	if links == nil {
		return ""
	}
	if link := strings.TrimSpace(stringValue(links, "application/octet-stream")); link != "" {
		return link
	}
	// links 可能是 {"application/octet-stream": {"url": "..."}} 结构。
	if node := mapValue(links, "application/octet-stream"); node != nil {
		if link := strings.TrimSpace(stringValue(node, "url")); link != "" {
			return link
		}
	}
	for _, raw := range links {
		if node, ok := raw.(map[string]any); ok {
			if link := strings.TrimSpace(stringValue(node, "url")); link != "" {
				return link
			}
		}
	}
	return ""
}

// ListXunleiShare 解析迅雷分享并返回扁平文件列表。
func (s *Service) ListXunleiShare(ctx context.Context, in XunleiShareInput) (*XunleiShareDoc, error) {
	shareID, passCode, err := ParseXunleiShareLink(in.URL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.PassCode) != "" {
		passCode = strings.TrimSpace(in.PassCode)
	}
	if strings.TrimSpace(in.CaptchaToken) == "" {
		return nil, domain.Errorf(domain.CodeValidation, "请先粘贴迅雷验证码令牌（x-captcha-token）")
	}
	client := newXunleiClient(in.CaptchaToken, in.DeviceID)
	passCodeToken, _, err := client.shareInfo(ctx, shareID, passCode)
	if err != nil {
		return nil, err
	}
	files, err := client.listFiles(ctx, shareID, passCodeToken)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, domain.Errorf(domain.CodeValidation, "该分享里没有可秒传的文件（缺少 hash/gcid）")
	}
	doc := &XunleiShareDoc{ShareID: shareID, Files: files}
	for _, file := range files {
		doc.TotalSize += file.Size
	}
	s.logger().Info("迅雷分享解析完成", "share_id", shareID, "files", len(files))
	return doc, nil
}

// FlashFromShare 解析迅雷分享并把勾选的文件秒传到光鸭目标目录，随后执行联动动作。
func (s *Service) FlashFromShare(ctx context.Context, in XunleiShareInput, flash XunleiFlashInput) (*Result, error) {
	doc, err := s.ListXunleiShare(ctx, in)
	if err != nil {
		return nil, err
	}
	return s.flashEntries(ctx, doc.Files, flash)
}

// ---- 通用取值辅助（迅雷返回结构会随版本变化，这里做容错）----

func stringValue(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	value, ok := m[key]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	case bool:
		return strconv.FormatBool(typed)
	}
	return ""
}

func int64Value(m map[string]any, key string) int64 {
	text := strings.TrimSpace(stringValue(m, key))
	if text == "" {
		return 0
	}
	if number, err := strconv.ParseInt(text, 10, 64); err == nil {
		return number
	}
	if number, err := strconv.ParseFloat(text, 64); err == nil {
		return int64(number)
	}
	return 0
}

func intValue(m map[string]any, key string) int {
	return int(int64Value(m, key))
}

func mapValue(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	if value, ok := m[key].(map[string]any); ok {
		return value
	}
	return nil
}

func anySlice(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	if value, ok := m[key].([]any); ok {
		return value
	}
	return nil
}

// #endregion buei:xunlei-share-flash
