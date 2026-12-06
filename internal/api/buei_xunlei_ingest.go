// #region buei:xunlei-share-flash
package api

import (
	"net/http"
	"strings"

	"litepan/internal/buei/guangyashare"
	"litepan/internal/buei/quarkingest"
	"litepan/internal/domain"
)

// bueiXunleiShareFileDTO 是解析结果里的一个文件。
type bueiXunleiShareFileDTO struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Gcid string `json:"gcid"`
	Md5  string `json:"md5,omitempty"`
	// HasCid 表示 JSON/分享里已带 cid；没有时入库阶段会用下载链接采样计算。
	HasCid bool `json:"has_cid"`
	// HasDownloadURL 表示可以自己算 cid。
	HasDownloadURL bool `json:"has_download_url"`
}

// bueiXunleiParse 解析迅雷分享链接，返回扁平文件列表（需要 x-captcha-token）。
func (h *Handler) bueiXunleiParse(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		URL          string `json:"url"`
		PassCode     string `json:"pass_code"`
		CaptchaToken string `json:"captcha_token"`
		DeviceID     string `json:"device_id"`
		// 已有收藏时直接复用（避免重复创建）。
		SavedLinkID int64 `json:"saved_link_id"`
		// JSON 模式：直接提交浏览器导出的秒传 JSON。
		JSON string `json:"json"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if strings.TrimSpace(in.JSON) != "" {
		doc, err := quarkingest.ParseXunleiJSON(in.JSON)
		if err != nil {
			writeErr(w, err)
			return
		}
		var jsonFiles []bueiXunleiFileStateDTO
		if h.buei.GuangyaShare != nil && in.SavedLinkID > 0 {
			if states, lerr := h.buei.GuangyaShare.ListXunleiFiles(r.Context(), in.SavedLinkID); lerr == nil {
				for _, state := range states {
					jsonFiles = append(jsonFiles, bueiXunleiFileStateDTO{
						FileID:       state.FileID,
						OriginalName: state.OriginalName,
						NewName:      state.NewName,
						Status:       state.Status,
					})
				}
			}
		}
		writeOK(w, map[string]any{
			"mode":              "json",
			"saved_link_id":     in.SavedLinkID,
			"transferred_files": jsonFiles,
			"total_size":        doc.TotalSize,
			"files":             bueiXunleiFilesToDTO(doc.Files),
		})
		return
	}
	doc, err := h.buei.QuarkIngest.ListXunleiShare(r.Context(), quarkingest.XunleiShareInput{
		URL:          in.URL,
		PassCode:     in.PassCode,
		CaptchaToken: in.CaptchaToken,
		DeviceID:     in.DeviceID,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	var savedLinkID int64
	if h.buei.GuangyaShare != nil {
		if link, lerr := h.buei.GuangyaShare.EnsureXunleiFavorite(
			r.Context(),
			in.SavedLinkID,
			doc.ShareID,
			in.URL,
			in.PassCode,
			bueiXunleiTitle(doc.Files),
		); lerr == nil && link != nil {
			savedLinkID = link.ID
		}
	}
	var files []bueiXunleiFileStateDTO
	if h.buei.GuangyaShare != nil && savedLinkID > 0 {
		if states, lerr := h.buei.GuangyaShare.ListXunleiFiles(r.Context(), savedLinkID); lerr == nil {
			for _, state := range states {
				files = append(files, bueiXunleiFileStateDTO{
					FileID:       state.FileID,
					OriginalName: state.OriginalName,
					NewName:      state.NewName,
					Status:       state.Status,
				})
			}
		}
	}
	writeOK(w, map[string]any{
		"mode":              "share",
		"share_id":          doc.ShareID,
		"saved_link_id":     savedLinkID,
		"transferred_files": files,
		"total_size":        doc.TotalSize,
		"files":             bueiXunleiFilesToDTO(doc.Files),
	})
}

// bueiXunleiTitle 从文件路径推断收藏标题：顶层目录名，否则取第一个文件名（去扩展名）。
func bueiXunleiTitle(files []quarkingest.XunleiJSONFile) string {
	if len(files) == 0 {
		return ""
	}
	parts := strings.Split(strings.Trim(files[0].Path, "/"), "/")
	if len(parts) > 1 {
		return strings.TrimSpace(parts[0])
	}
	name := strings.TrimSpace(files[0].Name)
	if idx := strings.LastIndex(name, "."); idx > 0 {
		name = name[:idx]
	}
	return name
}

func bueiXunleiFilesToDTO(files []quarkingest.XunleiJSONFile) []bueiXunleiShareFileDTO {
	out := make([]bueiXunleiShareFileDTO, 0, len(files))
	for _, file := range files {
		out = append(out, bueiXunleiShareFileDTO{
			Path:           file.Path,
			Name:           file.Name,
			Size:           file.Size,
			Gcid:           file.Gcid,
			Md5:            file.Md5,
			HasCid:         len(file.Cids) > 0,
			HasDownloadURL: strings.TrimSpace(file.DownloadURL) != "",
		})
	}
	return out
}

// bueiXunleiSave 只保存迅雷分享收藏（凭证非必填时使用，解析留到打开收藏时再做）。
func (h *Handler) bueiXunleiSave(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.GuangyaShare != nil) {
		return
	}
	var in struct {
		URL      string `json:"url"`
		PassCode string `json:"pass_code"`
		// 编辑已有收藏时传 ID，避免重复创建。
		SavedLinkID int64 `json:"saved_link_id"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	shareID, passCode, err := quarkingest.ParseXunleiShareLink(in.URL)
	if err != nil {
		writeErr(w, err)
		return
	}
	if strings.TrimSpace(in.PassCode) != "" {
		passCode = strings.TrimSpace(in.PassCode)
	}
	link, err := h.buei.GuangyaShare.EnsureXunleiFavorite(r.Context(), in.SavedLinkID, shareID, in.URL, passCode, "")
	if err != nil {
		writeErr(w, err)
		return
	}
	id := int64(0)
	if link != nil {
		id = link.ID
	}
	writeOK(w, map[string]any{"saved_link_id": id})
}

// bueiXunleiTransfer 把勾选的文件秒传到光鸭目标目录，并执行联动动作。
func (h *Handler) bueiXunleiTransfer(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		URL          string `json:"url"`
		PassCode     string `json:"pass_code"`
		CaptchaToken string `json:"captcha_token"`
		DeviceID     string `json:"device_id"`
		JSON         string `json:"json"`

		SavedLinkID int64    `json:"saved_link_id"`
		AccountID   int64    `json:"account_id"`
		ParentID    string   `json:"parent_id"`
		BasePath    string   `json:"base_path"`
		BaseDirs    []string `json:"base_dirs"`
		TargetPath  []string `json:"target_path"`
		Title       string   `json:"title"`
		Season      int      `json:"season"`
		IsSeries    bool     `json:"is_series"`

		AutoStrm     bool  `json:"auto_strm"`
		AutoScrape   bool  `json:"auto_scrape"`
		ScrapeTaskID int64 `json:"auto_scrape_task_id"`

		RefreshEmby   bool   `json:"refresh_emby"`
		EmbyConfigID  string `json:"emby_config_id"`
		EmbyMode      string `json:"emby_mode"`
		EmbyLibraryID string `json:"emby_library_id"`

		ProgressID string `json:"progress_id"`

		Files []struct {
			Path    string `json:"path"`
			NewName string `json:"new_name"`
		} `json:"files"`

		// Entries 是解析阶段拿到的文件指纹（秒传只需 path/gcid/size/md5）。
		Entries []struct {
			Path string `json:"path"`
			Name string `json:"name"`
			Size int64  `json:"size"`
			Gcid string `json:"gcid"`
			Md5  string `json:"md5"`
		} `json:"entries"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	files := make([]quarkingest.XunleiFlashFile, 0, len(in.Files))
	for _, file := range in.Files {
		files = append(files, quarkingest.XunleiFlashFile{Path: file.Path, NewName: file.NewName})
	}
	flash := quarkingest.XunleiFlashInput{
		AccountID:     in.AccountID,
		ParentID:      in.ParentID,
		BasePath:      in.BasePath,
		BaseDirs:      in.BaseDirs,
		TargetPath:    in.TargetPath,
		Title:         in.Title,
		Season:        in.Season,
		IsSeries:      in.IsSeries,
		Files:         files,
		AutoStrm:      in.AutoStrm,
		AutoScrape:    in.AutoScrape,
		ScrapeTaskID:  in.ScrapeTaskID,
		RefreshEmby:   in.RefreshEmby,
		EmbyConfigID:  in.EmbyConfigID,
		EmbyMode:      in.EmbyMode,
		EmbyLibraryID: in.EmbyLibraryID,
		ProgressID:    in.ProgressID,
	}
	var (
		res *quarkingest.Result
		err error
	)
	switch {
	case strings.TrimSpace(in.JSON) != "":
		res, err = h.buei.QuarkIngest.FlashFromJSON(r.Context(), in.JSON, flash)
	case len(in.Entries) > 0:
		// 前端已带回解析结果（含 gcid/size），不再二次请求迅雷，避免验证码令牌过期。
		entries := make([]quarkingest.XunleiJSONFile, 0, len(in.Entries))
		for _, entry := range in.Entries {
			entries = append(entries, quarkingest.XunleiJSONFile{
				Path: entry.Path,
				Name: entry.Name,
				Size: entry.Size,
				Gcid: entry.Gcid,
				Md5:  entry.Md5,
			})
		}
		res, err = h.buei.QuarkIngest.FlashEntries(r.Context(), entries, flash)
	default:
		res, err = h.buei.QuarkIngest.FlashFromShare(r.Context(), quarkingest.XunleiShareInput{
			URL:          in.URL,
			PassCode:     in.PassCode,
			CaptchaToken: in.CaptchaToken,
			DeviceID:     in.DeviceID,
		}, flash)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	// #region buei:xunlei-share-flash
	var flashedFiles []guangyashare.XunleiFileState
	// 入库成功后按进度里的「已秒传」文件写一条入库历史，前端据此标记「已入库」。
	if h.buei.GuangyaShare != nil && in.SavedLinkID > 0 && res.Flashed > 0 {
		if snapshot, ok := h.buei.QuarkIngest.TransferProgress(in.ProgressID); ok {
			states := make([]guangyashare.XunleiFileState, 0, len(snapshot.Files))
			names := make(map[string]string, len(in.Files))
			for _, file := range in.Files {
				names[file.Path] = file.NewName
			}
			for path, item := range snapshot.Files {
				if item.Stage != quarkingest.FileStageFlashed {
					continue
				}
				states = append(states, guangyashare.XunleiFileState{
					FileID:       path,
					OriginalName: item.Name,
					NewName:      names[path],
				})
			}
			h.buei.GuangyaShare.MarkXunleiTransferred(r.Context(), in.SavedLinkID, in.AccountID, states)
			flashedFiles = states
		}
	}
	flashedDTO := make([]map[string]string, 0, len(flashedFiles))
	for _, state := range flashedFiles {
		flashedDTO = append(flashedDTO, map[string]string{
			"path":          state.FileID,
			"original_name": state.OriginalName,
			"new_name":      state.NewName,
		})
	}
	writeOK(w, map[string]any{
		"flashed_files":  flashedDTO,
		"moved":          res.Moved,
		"flashed":        res.Flashed,
		"missed":         res.Missed,
		"miss_message":   res.MissMessage,
		"renamed":        res.Renamed,
		"strm_generated": res.StrmGenerated,
		"strm_matched":   res.StrmMatched,
		"strm_error":     res.StrmError,
		"scrape_started": res.ScrapeStarted,
		"scrape_error":   res.ScrapeError,
		"emby_refreshed": res.EmbyRefreshed,
		"emby_scheduled": res.EmbyScheduled,
		"emby_error":     res.EmbyError,
	})
}

// bueiXunleiProgress 返回逐文件进度（复用夸克入库的进度条目）。
func (h *Handler) bueiXunleiProgress(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeErr(w, domain.Errorf(domain.CodeValidation, "缺少进度标识"))
		return
	}
	progress, ok := h.buei.QuarkIngest.TransferProgress(id)
	writeOK(w, map[string]any{
		"found": ok,
		"phase": progress.Phase,
		"error": progress.Error,
		"files": progress.Files,
	})
}

// bueiXunleiFileStateDTO 是迅雷收藏里一个文件的状态。
type bueiXunleiFileStateDTO struct {
	FileID       string `json:"file_id"`
	OriginalName string `json:"original_name"`
	NewName      string `json:"new_name"`
	Status       string `json:"status"`
}

// bueiXunleiDiscard 把勾选的文件标记为「已丢弃」。
func (h *Handler) bueiXunleiDiscard(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.GuangyaShare != nil) {
		return
	}
	var in struct {
		SavedLinkID int64 `json:"saved_link_id"`
		AccountID   int64 `json:"account_id"`
		Files       []struct {
			Path         string `json:"path"`
			OriginalName string `json:"original_name"`
			NewName      string `json:"new_name"`
		} `json:"files"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	states := make([]guangyashare.XunleiFileState, 0, len(in.Files))
	for _, file := range in.Files {
		states = append(states, guangyashare.XunleiFileState{
			FileID:       file.Path,
			OriginalName: file.OriginalName,
			NewName:      file.NewName,
		})
	}
	if err := h.buei.GuangyaShare.DiscardXunleiFiles(r.Context(), in.SavedLinkID, in.AccountID, states); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"discarded": len(states)})
}

// #endregion buei:xunlei-share-flash

// bueiXunleiMarkTransferred 手动把勾选的迅雷文件标记为已入库（只写历史，不动光鸭文件）。
func (h *Handler) bueiXunleiMarkTransferred(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.GuangyaShare != nil) {
		return
	}
	var in struct {
		SavedLinkID int64 `json:"saved_link_id"`
		AccountID   int64 `json:"account_id"`
		Files       []struct {
			Path         string `json:"path"`
			OriginalName string `json:"original_name"`
			NewName      string `json:"new_name"`
		} `json:"files"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.SavedLinkID <= 0 {
		writeErr(w, domain.Errorf(domain.CodeValidation, "收藏 ID 不能为空"))
		return
	}
	states := make([]guangyashare.XunleiFileState, 0, len(in.Files))
	for _, file := range in.Files {
		if strings.TrimSpace(file.Path) == "" {
			continue
		}
		name := strings.TrimSpace(file.NewName)
		if name == "" {
			name = strings.TrimSpace(file.OriginalName)
		}
		states = append(states, guangyashare.XunleiFileState{
			FileID:       file.Path,
			OriginalName: file.OriginalName,
			NewName:      name,
		})
	}
	if len(states) == 0 {
		writeErr(w, domain.Errorf(domain.CodeValidation, "请先勾选要标记的文件"))
		return
	}
	h.buei.GuangyaShare.MarkXunleiTransferred(r.Context(), in.SavedLinkID, in.AccountID, states)
	writeOK(w, map[string]any{"marked": len(states)})
}
