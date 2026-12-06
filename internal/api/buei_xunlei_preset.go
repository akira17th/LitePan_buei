// #region buei:xunlei-share-flash
package api

import (
	"net/http"

	"litepan/internal/buei/quarkingest"
	"litepan/internal/domain"
)

// bueiXunleiPresetGet 读取某个迅雷收藏上次使用的入库选项。
func (h *Handler) bueiXunleiPresetGet(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	favoriteID, err := parseQueryInt64(r, "favorite_id")
	if err != nil || favoriteID <= 0 {
		writeErr(w, domain.Errorf(domain.CodeValidation, "缺少收藏 ID"))
		return
	}
	preset, err := h.buei.QuarkIngest.LoadXunleiPreset(r.Context(), favoriteID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"preset": preset})
}

// bueiXunleiPresetSave 保存某个迅雷收藏的入库选项（点入库时先保存再执行）。
func (h *Handler) bueiXunleiPresetSave(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		FavoriteID    int64                            `json:"favorite_id"`
		AccountID     int64                            `json:"account_id"`
		ParentID      string                           `json:"parent_id"`
		BasePath      string                           `json:"base_path"`
		BaseDirs      []string                         `json:"base_dirs"`
		Title         string                           `json:"title"`
		Season        int                              `json:"season"`
		IsSeries      bool                             `json:"is_series"`
		AutoStrm      bool                             `json:"auto_strm"`
		AutoScrape    bool                             `json:"auto_scrape"`
		ScrapeTaskID  int64                            `json:"auto_scrape_task_id"`
		RefreshEmby   bool                             `json:"refresh_emby"`
		EmbyConfigID  string                           `json:"emby_config_id"`
		EmbyMode      string                           `json:"emby_mode"`
		EmbyLibraryID string                           `json:"emby_library_id"`
		RenameReplace *bueiQuarkIngestRenameReplaceDTO `json:"rename_replace"`
		FlashJSON     string                           `json:"flash_json"`
		CustomTitle   bool                             `json:"custom_title"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	var renameReplace *quarkingest.RenameReplace
	if in.RenameReplace != nil {
		rules := make([]quarkingest.RenameRule, 0, len(in.RenameReplace.Rules))
		for _, rule := range in.RenameReplace.Rules {
			rules = append(rules, quarkingest.RenameRule{Find: rule.Find, ReplaceWith: rule.ReplaceWith})
		}
		renameReplace = &quarkingest.RenameReplace{
			Enabled:     in.RenameReplace.Enabled,
			Find:        in.RenameReplace.Find,
			ReplaceWith: in.RenameReplace.ReplaceWith,
			Rules:       rules,
		}
	}
	err := h.buei.QuarkIngest.SaveXunleiPreset(r.Context(), in.FavoriteID, quarkingest.XunleiPreset{
		AccountID:     in.AccountID,
		ParentID:      in.ParentID,
		BasePath:      in.BasePath,
		BaseDirs:      in.BaseDirs,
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
		RenameReplace: renameReplace,
		FlashJSON:     in.FlashJSON,
		CustomTitle:   in.CustomTitle,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	// #region buei:xunlei-share-flash
	// 目标文件夹名与收藏标题不一致时，把收藏标题同步过去（与光鸭分享改名行为一致）。
	if h.buei.GuangyaShare != nil && in.FavoriteID > 0 && in.Title != "" && !in.CustomTitle {
		_ = h.buei.GuangyaShare.RenameXunleiFavoriteTitle(r.Context(), in.FavoriteID, in.Title)
	}
	writeOK(w, map[string]any{"saved": true})
}

// bueiXunleiPresetJSON 只更新收藏的秒传 JSON，保留已有保存位置 / 重命名 / 联动动作。
func (h *Handler) bueiXunleiPresetJSON(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		FavoriteID  int64  `json:"favorite_id"`
		FlashJSON   string `json:"flash_json"`
		CustomTitle *bool  `json:"custom_title"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.FavoriteID <= 0 {
		writeErr(w, domain.Errorf(domain.CodeValidation, "缺少收藏 ID"))
		return
	}
	preset, err := h.buei.QuarkIngest.LoadXunleiPreset(r.Context(), in.FavoriteID)
	if err != nil {
		writeErr(w, err)
		return
	}
	next := quarkingest.XunleiPreset{Season: 1, IsSeries: true, AutoStrm: true, AutoScrape: true, RefreshEmby: true}
	if preset != nil {
		next = *preset
	}
	next.FlashJSON = in.FlashJSON
	if in.CustomTitle != nil {
		next.CustomTitle = *in.CustomTitle
	}
	if err := h.buei.QuarkIngest.SaveXunleiPreset(r.Context(), in.FavoriteID, next); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"saved": true})
}

// #endregion buei:xunlei-share-flash
