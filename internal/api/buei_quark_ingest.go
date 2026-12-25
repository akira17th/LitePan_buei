package api

import (
	"net/http"
	"strings"

	"litepan/internal/buei/quarkingest"
	"litepan/internal/domain"
)

type bueiQuarkIngestRenameRuleDTO struct {
	Find        string `json:"find"`
	ReplaceWith string `json:"replace_with"`
}

type bueiQuarkIngestRenameReplaceDTO struct {
	Enabled     bool                           `json:"enabled"`
	Find        string                         `json:"find"`
	ReplaceWith string                         `json:"replace_with"`
	Rules       []bueiQuarkIngestRenameRuleDTO `json:"rules,omitempty"`
}

type bueiQuarkIngestPresetDTO struct {
	AccountID     int64                            `json:"account_id"`
	ParentID      string                           `json:"parent_id"`
	BasePath      string                           `json:"base_path"`
	BaseDirs      []string                         `json:"base_dirs,omitempty"`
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
	RenameReplace *bueiQuarkIngestRenameReplaceDTO `json:"rename_replace,omitempty"`
	UpdatedAt     string                           `json:"updated_at,omitempty"`
	// #region buei:quark ingest flash to guangya
	FlashToGuangya bool     `json:"flash_to_guangya"`
	FlashAccountID int64    `json:"flash_account_id"`
	FlashParentID  string   `json:"flash_parent_id"`
	FlashBasePath  string   `json:"flash_base_path"`
	FlashBaseDirs  []string `json:"flash_base_dirs,omitempty"`
	// #endregion buei:quark ingest flash to guangya
}

func bueiQuarkIngestRenameReplaceToDTO(rule quarkingest.RenameReplace) *bueiQuarkIngestRenameReplaceDTO {
	if !rule.Enabled && len(rule.NormalizeRules()) == 0 {
		return nil
	}
	rules := rule.NormalizeRules()
	dtos := make([]bueiQuarkIngestRenameRuleDTO, 0, len(rules))
	for _, item := range rules {
		dtos = append(dtos, bueiQuarkIngestRenameRuleDTO{Find: item.Find, ReplaceWith: item.ReplaceWith})
	}
	return &bueiQuarkIngestRenameReplaceDTO{
		Enabled:     rule.Enabled,
		Find:        rule.Find,
		ReplaceWith: rule.ReplaceWith,
		Rules:       dtos,
	}
}

func bueiQuarkIngestPresetToDTO(preset *quarkingest.Preset) *bueiQuarkIngestPresetDTO {
	if preset == nil {
		return nil
	}
	dto := &bueiQuarkIngestPresetDTO{
		AccountID:     preset.AccountID,
		ParentID:      preset.ParentID,
		BasePath:      preset.BasePath,
		BaseDirs:      preset.BaseDirs,
		Title:         preset.Title,
		Season:        preset.Season,
		IsSeries:      preset.IsSeries,
		AutoStrm:      preset.AutoStrm,
		AutoScrape:    preset.AutoScrape,
		ScrapeTaskID:  preset.ScrapeTaskID,
		RefreshEmby:   preset.RefreshEmby,
		EmbyConfigID:  preset.EmbyConfigID,
		EmbyMode:      preset.EmbyMode,
		EmbyLibraryID: preset.EmbyLibraryID,
		RenameReplace: bueiQuarkIngestRenameReplaceToDTO(preset.RenameReplace),
		UpdatedAt:     FormatAPITime(preset.UpdatedAt),
		// #region buei:quark ingest flash to guangya
		FlashToGuangya: preset.FlashToGuangya,
		FlashAccountID: preset.FlashAccountID,
		FlashParentID:  preset.FlashParentID,
		FlashBasePath:  preset.FlashBasePath,
		FlashBaseDirs:  preset.FlashBaseDirs,
		// #endregion buei:quark ingest flash to guangya
	}
	return dto
}

func (h *Handler) bueiQuarkIngestPreset(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	accountID, err := parseQueryInt64(r, "account_id")
	if err != nil {
		writeErr(w, err)
		return
	}
	if accountID <= 0 {
		writeErr(w, domain.Errorf(domain.CodeValidation, "account_id 不能为空"))
		return
	}
	// 预设按收藏隔离：新收藏不传或传 0 时读该账号的历史键，通常为空 → 前端用默认值。
	var favoriteID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("favorite_id")); raw != "" {
		favoriteID, err = parseQueryInt64(r, "favorite_id")
		if err != nil {
			writeErr(w, err)
			return
		}
	}
	preset, err := h.buei.QuarkIngest.LoadPreset(r.Context(), accountID, favoriteID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, bueiQuarkIngestPresetToDTO(preset))
}

func (h *Handler) bueiQuarkIngestTransfer(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		AccountID            int64    `json:"account_id"`
		FavoriteID           int64    `json:"favorite_id"`
		SourceParentID       string   `json:"source_parent_id"`
		SourceFolderParentID string   `json:"source_folder_parent_id"`
		SourceFolderName     string   `json:"source_folder_name"`
		FileIDs              []string `json:"file_ids"`
		ParentID             string   `json:"parent_id"`
		TargetPath           []string `json:"target_path"`
		BasePath             string   `json:"base_path"`
		BaseDirs             []string `json:"base_dirs"`
		Title                string   `json:"title"`
		Season               int      `json:"season"`
		IsSeries             bool     `json:"is_series"`
		AutoStrm             bool     `json:"auto_strm"`
		AutoScrape           bool     `json:"auto_scrape"`
		ScrapeTaskID         int64    `json:"auto_scrape_task_id"`
		RefreshEmby          bool     `json:"refresh_emby"`
		EmbyConfigID         string   `json:"emby_config_id"`
		EmbyMode             string   `json:"emby_mode"`
		EmbyLibraryID        string   `json:"emby_library_id"`
		ProgressID           string   `json:"progress_id"`
		// #region buei:quark ingest flash to guangya
		FlashToGuangya bool  `json:"flash_to_guangya"`
		FlashAccountID int64 `json:"flash_account_id"`
		// NormalUpload 为 true 时跳过秒传，改用普通上传（秒传未命中后的「普传到光鸭」）。
		NormalUpload bool `json:"normal_upload"`
		// #region buei:quark ingest local dir
		// UseLocalDir 为 true 时不做下载，直接用本地目录里已下载好的文件秒传入库。
		UseLocalDir bool   `json:"use_local_dir"`
		LocalDir    string `json:"local_dir"`
		// #endregion buei:quark ingest local dir
		// #endregion buei:quark ingest flash to guangya
		Files []struct {
			FileID       string `json:"file_id"`
			OriginalName string `json:"original_name"`
			NewName      string `json:"new_name"`
			IsDir        bool   `json:"is_dir"`
			// buei:quark ingest local dir —— 本地目录模式下的文件绝对路径。
			LocalPath string `json:"local_path"`
		} `json:"files"`
		RenameReplace *struct {
			Enabled     bool   `json:"enabled"`
			Find        string `json:"find"`
			ReplaceWith string `json:"replace_with"`
			Rules       []struct {
				Find        string `json:"find"`
				ReplaceWith string `json:"replace_with"`
			} `json:"rules"`
		} `json:"rename_replace"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	files := make([]quarkingest.IngestFile, 0, len(in.Files))
	for _, file := range in.Files {
		files = append(files, quarkingest.IngestFile{
			FileID:       file.FileID,
			OriginalName: file.OriginalName,
			NewName:      file.NewName,
			IsDir:        file.IsDir,
			// buei:quark ingest local dir
			LocalPath: file.LocalPath,
		})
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
	res, err := h.buei.QuarkIngest.Ingest(r.Context(), quarkingest.IngestInput{
		AccountID:            in.AccountID,
		FavoriteID:           in.FavoriteID,
		SourceParentID:       in.SourceParentID,
		SourceFolderParentID: in.SourceFolderParentID,
		SourceFolderName:     in.SourceFolderName,
		FileIDs:              in.FileIDs,
		Files:                files,
		ParentID:             in.ParentID,
		TargetPath:           in.TargetPath,
		BasePath:             in.BasePath,
		BaseDirs:             in.BaseDirs,
		Title:                in.Title,
		Season:               in.Season,
		IsSeries:             in.IsSeries,
		AutoStrm:             in.AutoStrm,
		AutoScrape:           in.AutoScrape,
		ScrapeTaskID:         in.ScrapeTaskID,
		RefreshEmby:          in.RefreshEmby,
		EmbyConfigID:         in.EmbyConfigID,
		EmbyMode:             in.EmbyMode,
		EmbyLibraryID:        in.EmbyLibraryID,
		RenameReplace:        renameReplace,
		ProgressID:           in.ProgressID,
		// #region buei:quark ingest flash to guangya
		FlashToGuangya: in.FlashToGuangya,
		FlashAccountID: in.FlashAccountID,
		NormalUpload:   in.NormalUpload,
		// #region buei:quark ingest local dir
		UseLocalDir: in.UseLocalDir,
		LocalDir:    in.LocalDir,
		// #endregion buei:quark ingest local dir
		// #endregion buei:quark ingest flash to guangya
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{
		"moved":          res.Moved,
		"renamed":        res.Renamed,
		"rename_skipped": res.RenameSkipped,
		"flashed":        res.Flashed,     // buei:quark ingest flash to guangya
		"uploaded":       res.Uploaded,    // buei:quark ingest normal upload fallback
		"missed":         res.Missed,      // buei:quark ingest flash to guangya
		"miss_message":   res.MissMessage, // buei:quark ingest flash to guangya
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

func (h *Handler) bueiQuarkIngestStaged(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	accountID, err := parseQueryInt64(r, "account_id")
	if err != nil {
		writeErr(w, err)
		return
	}
	favoriteID, err := parseQueryInt64(r, "favorite_id")
	if err != nil {
		writeErr(w, err)
		return
	}
	items, err := h.buei.QuarkIngest.FlashStaged(r.Context(), accountID, favoriteID)
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, map[string]any{
			"file_id":       item.FileID,
			"file_name":     item.FileName,
			"original_name": item.OriginalName,
			"size":          item.Size,
			"updated_at":    FormatAPITime(item.UpdatedAt),
		})
	}
	writeOK(w, map[string]any{"items": out})
}

func (h *Handler) bueiQuarkIngestProgress(w http.ResponseWriter, r *http.Request) {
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
		// #region buei:quark ingest flash to guangya
		"file":       progress.File,
		"downloaded": progress.Downloaded,
		"total":      progress.Total,
		"speed":      progress.Speed,
		"files":      progress.Files,
		"file_id":    progress.FileID,
		// #endregion buei:quark ingest flash to guangya
	})
}

// #region buei:quark ingest flash to guangya
func (h *Handler) bueiQuarkIngestCancel(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		ProgressID string `json:"progress_id"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	id := strings.TrimSpace(in.ProgressID)
	if id == "" {
		writeErr(w, domain.Errorf(domain.CodeValidation, "缺少进度标识"))
		return
	}
	writeOK(w, map[string]bool{"canceled": h.buei.QuarkIngest.CancelIngest(id)})
}

// #endregion buei:quark ingest flash to guangya

type bueiQuarkIngestFavoriteDTO struct {
	ID             int64  `json:"id"`
	AccountID      int64  `json:"account_id"`
	Link           string `json:"link"`
	FolderID       string `json:"folder_id"`
	ParentFolderID string `json:"parent_folder_id"`
	FolderName     string `json:"folder_name"`
	Title          string `json:"title"`
	// #region buei:quark ingest local dir
	LocalDir string `json:"local_dir"`
	// #endregion buei:quark ingest local dir
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
	// #region buei:ingest-update
	// 收藏的更新时间：-1 表示不设置，0 每天，1–7 周一–周日。
	UpdateWeekday int `json:"update_weekday"`
	UpdateHour    int `json:"update_hour"`
	UpdateMinute  int `json:"update_minute"`
	// #endregion buei:ingest-update
}

type bueiQuarkIngestFavoriteBody struct {
	AccountID      int64  `json:"account_id"`
	Link           string `json:"link"`
	FolderID       string `json:"folder_id"`
	ParentFolderID string `json:"parent_folder_id"`
	FolderName     string `json:"folder_name"`
	// #region buei:quark ingest local dir
	// LocalDir 非空即「本地目录」模式（与网盘目录二选一）。
	LocalDir string `json:"local_dir"`
	// #endregion buei:quark ingest local dir
	// #region buei:ingest-update
	// 收藏的更新时间；不传 update_weekday 表示不设置。
	UpdateWeekday *int `json:"update_weekday"`
	UpdateHour    int  `json:"update_hour"`
	UpdateMinute  int  `json:"update_minute"`
	// #endregion buei:ingest-update
}

// #region buei:ingest-update
// bueiQuarkIngestFavoriteSchedule 把请求体里的更新时间转成领域结构。
func bueiQuarkIngestFavoriteSchedule(body bueiQuarkIngestFavoriteBody) domain.IngestUpdateSchedule {
	if body.UpdateWeekday == nil {
		return domain.IngestUpdateSchedule{Weekday: domain.IngestUpdateNone}
	}
	return domain.IngestUpdateSchedule{
		Weekday: *body.UpdateWeekday,
		Hour:    body.UpdateHour,
		Minute:  body.UpdateMinute,
	}
}

// #endregion buei:ingest-update

func bueiQuarkIngestFavoriteToDTO(favorite *domain.QuarkIngestFavorite) *bueiQuarkIngestFavoriteDTO {
	if favorite == nil {
		return nil
	}
	return &bueiQuarkIngestFavoriteDTO{
		ID:             favorite.ID,
		AccountID:      favorite.AccountID,
		Link:           favorite.Link,
		FolderID:       favorite.FolderID,
		ParentFolderID: favorite.ParentFolderID,
		FolderName:     favorite.FolderName,
		Title:          favorite.Title,
		// buei:quark ingest local dir
		LocalDir:  favorite.LocalDir,
		CreatedAt: FormatAPITime(favorite.CreatedAt),
		UpdatedAt: FormatAPITime(favorite.UpdatedAt),
		// #region buei:ingest-update
		UpdateWeekday: favorite.UpdateSchedule.Weekday,
		UpdateHour:    favorite.UpdateSchedule.Hour,
		UpdateMinute:  favorite.UpdateSchedule.Minute,
		// #endregion buei:ingest-update
	}
}

func (h *Handler) bueiQuarkIngestFavorites(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	accountID, err := parseQueryInt64(r, "account_id")
	if err != nil {
		writeErr(w, err)
		return
	}
	favorites, err := h.buei.QuarkIngest.ListFavorites(r.Context(), accountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	items := make([]*bueiQuarkIngestFavoriteDTO, 0, len(favorites))
	for _, favorite := range favorites {
		items = append(items, bueiQuarkIngestFavoriteToDTO(favorite))
	}
	writeOK(w, map[string]any{"items": items})
}

func (h *Handler) bueiQuarkIngestFavoriteCreate(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var body bueiQuarkIngestFavoriteBody
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	favorite, err := h.buei.QuarkIngest.CreateFavorite(r.Context(), quarkingest.FavoriteInput{
		AccountID:      body.AccountID,
		Link:           body.Link,
		FolderID:       body.FolderID,
		ParentFolderID: body.ParentFolderID,
		FolderName:     body.FolderName,
		// buei:quark ingest local dir
		LocalDir:       body.LocalDir,
		UpdateSchedule: bueiQuarkIngestFavoriteSchedule(body),
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, bueiQuarkIngestFavoriteToDTO(favorite))
}

func (h *Handler) bueiQuarkIngestFavoriteUpdate(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var body bueiQuarkIngestFavoriteBody
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	favorite, err := h.buei.QuarkIngest.UpdateFavorite(r.Context(), id, quarkingest.FavoriteInput{
		AccountID:      body.AccountID,
		Link:           body.Link,
		FolderID:       body.FolderID,
		ParentFolderID: body.ParentFolderID,
		FolderName:     body.FolderName,
		// buei:quark ingest local dir
		LocalDir:       body.LocalDir,
		UpdateSchedule: bueiQuarkIngestFavoriteSchedule(body),
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, bueiQuarkIngestFavoriteToDTO(favorite))
}

// bueiQuarkIngestFavoriteRename 只更新收藏标题（展示用），不动收藏文件夹。
func (h *Handler) bueiQuarkIngestFavoriteRename(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.buei.QuarkIngest.RenameFavorite(r.Context(), id, body.Title); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"saved": true})
}

// #region buei:quark ingest local dir
// bueiQuarkIngestLocalDirFiles 列出本地目录里的文件（直接作为源文件表格数据）。
func (h *Handler) bueiQuarkIngestLocalDirFiles(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	dir := strings.TrimSpace(r.URL.Query().Get("dir"))
	items, err := h.buei.QuarkIngest.ListLocalDirFiles(dir)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"items": items, "dir": dir})
}

// bueiQuarkIngestLocalDirDelete 删除本地目录里勾选的条目。
func (h *Handler) bueiQuarkIngestLocalDirDelete(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		Dir   string   `json:"dir"`
		Names []string `json:"names"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if len(in.Names) == 0 {
		writeErr(w, domain.Errorf(domain.CodeValidation, "请先勾选要删除的文件"))
		return
	}
	deleted, err := h.buei.QuarkIngest.DeleteLocalDirFiles(in.Dir, in.Names)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"deleted": deleted})
}

// #endregion buei:quark ingest local dir

func (h *Handler) bueiQuarkIngestFavoriteDelete(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	accountID, err := parseQueryInt64(r, "account_id")
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := h.buei.QuarkIngest.DeleteFavorite(r.Context(), id, accountID); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]bool{"deleted": true})
}

func (h *Handler) bueiQuarkIngestFlatten(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.buei.QuarkIngest != nil) {
		return
	}
	var in struct {
		AccountID  int64 `json:"account_id"`
		FavoriteID int64 `json:"favorite_id"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	result, err := h.buei.QuarkIngest.FlattenFavorite(r.Context(), in.AccountID, in.FavoriteID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{
		"moved":           result.Moved,
		"renamed":         result.Renamed,
		"deleted_folders": result.DeletedFolders,
	})
}
