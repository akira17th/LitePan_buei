// #region buei:xunlei-json-flash
// 迅雷分享页导出的「秒传 JSON」直接入光鸭：
// 浏览器脚本从迅雷分享页提取每个文件的 gcid / cid / 大小后导出 JSON，
// 这里解析 JSON → 凭指纹调用光鸭秒传写入目标目录 → 复用入库后的重命名 / STRM / 刮削 / 刷库联动。
// 全程不需要下载文件本体，只有缺少 cid 时才会向 downloadUrl 取 3 段各 20KB 采样计算。
package quarkingest

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"litepan/internal/domain"
	"litepan/internal/driver"
)

const (
	xunleiCIDSampleWindow  = 20480
	xunleiCIDSampleMinFile = 61440
	xunleiCIDFetchTimeout  = 30 * time.Second
	xunleiRemoteFlashMax   = 2000
)

// XunleiJSONFile 是秒传 JSON 里的一个文件条目（已归一化）。
type XunleiJSONFile struct {
	// Path 是导出时的相对路径，作为文件在本次导入中的唯一键。
	Path string `json:"path"`
	// Name 是路径最后一段（文件名）。
	Name string `json:"name"`
	Size int64  `json:"size"`
	Gcid string `json:"gcid"`
	// Cids 是候选 cid（cid / tripleCid / wholeCid 去重后的 40 位 hex）。
	Cids        []string `json:"cids,omitempty"`
	Md5         string   `json:"md5,omitempty"`
	DownloadURL string   `json:"download_url,omitempty"`
}

// XunleiJSONDoc 是一次解析结果。
type XunleiJSONDoc struct {
	Files []XunleiJSONFile `json:"files"`
	// TotalSize 是全部文件大小之和。
	TotalSize int64 `json:"total_size"`
	// SourceTag 是导出脚本写入的来源标记（xunlei / guangya），仅用于展示。
	SourceTag string `json:"source_tag,omitempty"`
}

// rawXunleiEntry 兼容脚本各个版本导出的字段名。
type rawXunleiEntry struct {
	Path       string          `json:"path"`
	Name       string          `json:"name"`
	FileName   string          `json:"fileName"`
	Size       json.RawMessage `json:"size"`
	FileSize   json.RawMessage `json:"fileSize"`
	Gcid       string          `json:"gcid"`
	Hash       string          `json:"hash"`
	Etag       string          `json:"etag"`
	Md5        string          `json:"md5"`
	Md5Sum     string          `json:"md5_checksum"`
	Cid        string          `json:"cid"`
	TripleCid  string          `json:"tripleCid"`
	WholeCid   string          `json:"wholeCid"`
	DownloadUR string          `json:"downloadUrl"`
	DownloadU2 string          `json:"download_url"`
	URL        string          `json:"url"`
}

type rawXunleiDoc struct {
	SourceTag string            `json:"sourceTag"`
	Files     []rawXunleiEntry  `json:"files"`
	Items     []rawXunleiEntry  `json:"items"`
	Extra     map[string]string `json:"-"`
}

// ParseXunleiJSON 解析秒传 JSON；同时兼容脚本导出的对象结构与裸数组。
func ParseXunleiJSON(raw string) (*XunleiJSONDoc, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, domain.Errorf(domain.CodeValidation, "请粘贴秒传 JSON")
	}
	var entries []rawXunleiEntry
	sourceTag := ""
	if strings.HasPrefix(text, "[") {
		if err := json.Unmarshal([]byte(text), &entries); err != nil {
			return nil, domain.Errorf(domain.CodeValidation, "秒传 JSON 格式不正确：%v", err)
		}
	} else {
		var doc rawXunleiDoc
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			return nil, domain.Errorf(domain.CodeValidation, "秒传 JSON 格式不正确：%v", err)
		}
		sourceTag = strings.TrimSpace(doc.SourceTag)
		entries = doc.Files
		if len(entries) == 0 {
			entries = doc.Items
		}
	}
	if len(entries) == 0 {
		return nil, domain.Errorf(domain.CodeValidation, "秒传 JSON 里没有文件记录")
	}
	if len(entries) > xunleiRemoteFlashMax {
		entries = entries[:xunleiRemoteFlashMax]
	}

	doc := &XunleiJSONDoc{SourceTag: sourceTag, Files: make([]XunleiJSONFile, 0, len(entries))}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		path := strings.Trim(strings.TrimSpace(entry.Path), "/")
		name := strings.TrimSpace(entry.FileName)
		if name == "" {
			name = strings.TrimSpace(entry.Name)
		}
		if name == "" && path != "" {
			name = filepath.Base(path)
		}
		if path == "" {
			path = name
		}
		if name == "" || path == "" {
			continue
		}
		// 同一个 path 只保留一条，避免脚本重复导出导致重复秒传。
		key := strings.ToLower(path)
		if seen[key] {
			continue
		}
		seen[key] = true

		file := XunleiJSONFile{
			Path:        path,
			Name:        name,
			Size:        parseXunleiSize(entry.Size, entry.FileSize),
			Gcid:        normalizeHex(entry.Gcid, 40),
			Cids:        xunleiCidCandidates(entry.Cid, entry.TripleCid, entry.WholeCid),
			Md5:         firstNonEmpty(normalizeHex(entry.Md5, 32), normalizeHex(entry.Md5Sum, 32), normalizeHex(entry.Etag, 32)),
			DownloadURL: firstNonEmpty(strings.TrimSpace(entry.DownloadUR), strings.TrimSpace(entry.DownloadU2), strings.TrimSpace(entry.URL)),
		}
		if file.Gcid == "" {
			file.Gcid = normalizeHex(entry.Hash, 40)
		}
		if file.Gcid == "" {
			continue
		}
		doc.TotalSize += file.Size
		doc.Files = append(doc.Files, file)
	}
	if len(doc.Files) == 0 {
		return nil, domain.Errorf(domain.CodeValidation, "秒传 JSON 里没有可用的 gcid 记录")
	}
	return doc, nil
}

// parseXunleiSize 解析 size / fileSize；脚本导出的是字符串。
func parseXunleiSize(values ...json.RawMessage) int64 {
	for _, raw := range values {
		text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
		if text == "" || text == "null" {
			continue
		}
		if number, err := strconv.ParseInt(text, 10, 64); err == nil && number > 0 {
			return number
		}
		if number, err := strconv.ParseFloat(text, 64); err == nil && number > 0 {
			return int64(number)
		}
	}
	return 0
}

// normalizeHex 归一化 hex 指纹；长度不符或非法时返回空串。
func normalizeHex(raw string, length int) string {
	text := strings.TrimSpace(raw)
	if len(text) != length {
		return ""
	}
	if _, err := hex.DecodeString(text); err != nil {
		return ""
	}
	return strings.ToLower(text)
}

// xunleiCidCandidates 收集候选 cid：cid / tripleCid / wholeCid，去重并排除非法值。
func xunleiCidCandidates(raws ...string) []string {
	out := make([]string, 0, len(raws))
	seen := make(map[string]bool, len(raws))
	for _, raw := range raws {
		cid := normalizeHex(raw, 40)
		if cid == "" || seen[cid] {
			continue
		}
		seen[cid] = true
		out = append(out, cid)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// XunleiFlashFile 是本次要秒传的一个文件。
type XunleiFlashFile struct {
	Path string
	// NewName 是重命名后的文件名（不含目录）；为空时沿用原文件名。
	NewName string
}

// XunleiFlashInput 是「秒传 JSON 入库」的入参。
type XunleiFlashInput struct {
	// AccountID 是目标光鸭账号。
	AccountID  int64
	ParentID   string
	BasePath   string
	BaseDirs   []string
	TargetPath []string
	Title      string
	Season     int
	IsSeries   bool
	// Files 是勾选的文件（Path 对应 JSON 里的 path）。
	Files []XunleiFlashFile

	AutoStrm     bool
	AutoScrape   bool
	ScrapeTaskID int64

	RefreshEmby   bool
	EmbyConfigID  string
	EmbyMode      string
	EmbyLibraryID string

	ProgressID string
}

// FlashFromJSON 解析秒传 JSON 并把勾选的文件秒传到目标光鸭目录，随后执行联动动作。
func (s *Service) FlashFromJSON(ctx context.Context, rawJSON string, in XunleiFlashInput) (*Result, error) {
	doc, err := ParseXunleiJSON(rawJSON)
	if err != nil {
		return nil, err
	}
	return s.flashEntries(ctx, doc.Files, in)
}

// FlashEntries 是「凭指纹秒传」的对外入口：迅雷分享与秒传 JSON 都走这里。
func (s *Service) FlashEntries(ctx context.Context, entries []XunleiJSONFile, in XunleiFlashInput) (*Result, error) {
	return s.flashEntries(ctx, entries, in)
}

// flashEntries 是「凭指纹秒传」的公共实现。
func (s *Service) flashEntries(ctx context.Context, entries []XunleiJSONFile, in XunleiFlashInput) (out *Result, err error) {
	if s == nil || s.flash == nil {
		return nil, domain.Errorf(domain.CodeInternal, "秒传服务未就绪")
	}
	if in.AccountID <= 0 {
		return nil, domain.Errorf(domain.CodeValidation, "请选择光鸭云盘账号")
	}
	account, err := s.accounts.Get(ctx, in.AccountID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, domain.Errorf(domain.CodeNotFound, "光鸭账号不存在")
	}
	if account.DriverType != "guangya" {
		return nil, domain.Errorf(domain.CodeValidation, "秒传目标必须是光鸭云盘账号")
	}
	if !account.IsActive {
		return nil, domain.Errorf(domain.CodeValidation, "秒传目标账号已停用")
	}

	byPath := make(map[string]XunleiJSONFile, len(entries))
	for _, file := range entries {
		byPath[strings.ToLower(file.Path)] = file
	}
	selected := make([]XunleiJSONFile, 0, len(in.Files))
	names := make(map[string]string, len(in.Files))
	for _, item := range in.Files {
		key := strings.ToLower(strings.Trim(strings.TrimSpace(item.Path), "/"))
		file, ok := byPath[key]
		if !ok {
			return nil, domain.Errorf(domain.CodeValidation, "秒传 JSON 里找不到文件：%s", item.Path)
		}
		name := sanitizeFolderName(item.NewName)
		if name == "" {
			name = file.Name
		}
		names[key] = name
		selected = append(selected, file)
	}
	if len(selected) == 0 {
		return nil, domain.Errorf(domain.CodeValidation, "请先勾选要入库的文件")
	}

	progressID := strings.TrimSpace(in.ProgressID)
	s.progress.start(progressID)
	asyncPending := false
	defer func() {
		if asyncPending {
			return
		}
		if err != nil {
			s.progress.finish(progressID, err.Error())
			return
		}
		s.progress.finish(progressID, "")
	}()

	targetPath := cleanDirs(in.TargetPath)
	targetParentID, err := s.ensureTargetFolder(ctx, in.AccountID, in.ParentID, targetPath)
	if err != nil {
		return nil, err
	}

	queued := make(map[string]string, len(selected))
	for _, file := range selected {
		queued[file.Path] = names[strings.ToLower(file.Path)]
	}
	s.progress.queueFiles(progressID, queued)
	s.progress.setPhase(progressID, PhaseFlash)

	result := &Result{}
	missed := make([]string, 0, len(selected))
	for _, file := range selected {
		key := strings.ToLower(file.Path)
		name := names[key]
		if s.progress.isCanceled(progressID) {
			s.progress.setFileStage(progressID, file.Path, FileStageFailed, "已取消入库")
			return nil, domain.Errorf(domain.CodeValidation, "已取消入库")
		}
		cids := file.Cids
		if len(cids) == 0 && strings.TrimSpace(file.DownloadURL) != "" {
			// 有下载链接时顺带算一个 cid 作候选；算不出来不影响秒传（光鸭按 gcid+md5 占位即可命中）。
			if cid, cidErr := computeXunleiCID(ctx, file.DownloadURL, file.Size); cidErr == nil {
				cids = []string{cid}
			}
		}
		_, err := s.flash.RemoteFlash(ctx, in.AccountID, driver.RemoteFlashRequest{
			FileName: name,
			ParentID: targetParentID,
			Size:     file.Size,
			Gcid:     file.Gcid,
			Cids:     cids,
			Md5:      file.Md5,
		})
		if err != nil {
			if isFlashMiss(err) {
				s.progress.setFileStage(progressID, file.Path, FileStageFailed, "未命中秒传")
				missed = append(missed, name)
				continue
			}
			s.progress.setFileStage(progressID, file.Path, FileStageFailed, "秒传失败")
			s.logger().Warn("秒传 JSON 入库失败", "account_id", in.AccountID, "file", name, "error", err)
			return nil, domain.Wrap(domain.CodeDriverError, fmt.Errorf("秒传「%s」失败：%w", name, err))
		}
		if name != file.Name {
			result.Renamed++
		}
		result.Flashed++
		s.progress.setFileStage(progressID, file.Path, FileStageFlashed, "")
	}
	result.Moved = result.Flashed

	if len(missed) > 0 {
		result.Missed = len(missed)
		result.MissMessage = fmt.Sprintf("有 %d 个文件未命中光鸭秒传：%s", len(missed), summarizeNames(missed))
		if result.Flashed == 0 {
			return nil, domain.Errorf(domain.CodeValidation, "%s", result.MissMessage)
		}
	}

	followIn := IngestInput{
		AccountID:     in.AccountID,
		ParentID:      in.ParentID,
		BasePath:      in.BasePath,
		BaseDirs:      in.BaseDirs,
		TargetPath:    targetPath,
		Title:         in.Title,
		Season:        in.Season,
		IsSeries:      in.IsSeries,
		AutoStrm:      in.AutoStrm,
		AutoScrape:    in.AutoScrape,
		ScrapeTaskID:  in.ScrapeTaskID,
		RefreshEmby:   in.RefreshEmby,
		EmbyConfigID:  in.EmbyConfigID,
		EmbyMode:      in.EmbyMode,
		EmbyLibraryID: in.EmbyLibraryID,
		ProgressID:    progressID,
	}
	asyncPending = s.runIngestFollowUps(ctx, followIn, in.AccountID, targetParentID, targetPath, progressID, result)
	s.logger().Info("秒传 JSON 入库完成",
		"account_id", in.AccountID,
		"target", targetParentID,
		"flashed", result.Flashed,
		"missed", result.Missed,
	)
	return result, nil
}

// computeXunleiCID 按光鸭 cid 算法取采样：首部 / 1/3 处 / 尾部各 20KB（小文件取整文件）。
func computeXunleiCID(ctx context.Context, rawURL string, size int64) (string, error) {
	downloadURL := strings.TrimSpace(rawURL)
	if downloadURL == "" || size <= 0 {
		return "", domain.Errorf(domain.CodeValidation, "缺少下载链接或文件大小")
	}
	type byteRange struct{ start, end int64 }
	ranges := make([]byteRange, 0, 3)
	if size < xunleiCIDSampleMinFile {
		ranges = append(ranges, byteRange{0, size - 1})
	} else {
		third := size / 3
		ranges = append(ranges,
			byteRange{0, xunleiCIDSampleWindow - 1},
			byteRange{third, third + xunleiCIDSampleWindow - 1},
			byteRange{size - xunleiCIDSampleWindow, size - 1},
		)
	}

	client := &http.Client{Timeout: xunleiCIDFetchTimeout}
	samples := make([]byte, 0, xunleiCIDSampleWindow*3)
	for _, rng := range ranges {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
		if err != nil {
			return "", domain.Wrap(domain.CodeValidation, err)
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", rng.start, rng.end))
		resp, err := client.Do(req)
		if err != nil {
			return "", domain.Wrap(domain.CodeDriverError, err)
		}
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			_ = resp.Body.Close()
			return "", domain.Errorf(domain.CodeDriverError, "取采样失败，HTTP %d", resp.StatusCode)
		}
		limit := rng.end - rng.start + 1
		chunk, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		_ = resp.Body.Close()
		if err != nil {
			return "", domain.Wrap(domain.CodeDriverError, err)
		}
		if int64(len(chunk)) < limit {
			return "", domain.Errorf(domain.CodeDriverError, "取采样长度不足：%d/%d", len(chunk), limit)
		}
		samples = append(samples, chunk...)
	}
	sum := sha1.Sum(samples)
	return strings.ToUpper(hex.EncodeToString(sum[:])), nil
}

// isFlashMiss 判断错误是否为「未命中秒传」。
func isFlashMiss(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, driver.ErrFlashMiss) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "未命中") || strings.Contains(text, "flash miss")
}

// #endregion buei:xunlei-json-flash
