// #region buei:xunlei-share-flash
package quarkingest

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"litepan/internal/domain"
)

// xunleiPresetPrefix 按迅雷收藏保存入库选项（保存位置 / 重命名 / 联动动作）。
const xunleiPresetPrefix = "buei_xunlei_ingest_preset_"

// XunleiPreset 是迅雷收藏上次使用的入库选项。
type XunleiPreset struct {
	AccountID     int64          `json:"account_id"`
	ParentID      string         `json:"parent_id"`
	BasePath      string         `json:"base_path"`
	BaseDirs      []string       `json:"base_dirs,omitempty"`
	Title         string         `json:"title"`
	Season        int            `json:"season"`
	IsSeries      bool           `json:"is_series"`
	AutoStrm      bool           `json:"auto_strm"`
	AutoScrape    bool           `json:"auto_scrape"`
	ScrapeTaskID  int64          `json:"auto_scrape_task_id"`
	RefreshEmby   bool           `json:"refresh_emby"`
	EmbyConfigID  string         `json:"emby_config_id"`
	EmbyMode      string         `json:"emby_mode"`
	EmbyLibraryID string         `json:"emby_library_id"`
	RenameReplace *RenameReplace `json:"rename_replace,omitempty"`
	// FlashJSON 是收藏保存的迅雷秒传 JSON（浏览器脚本导出），打开收藏时据此渲染文件列表。
	FlashJSON string `json:"flash_json,omitempty"`
	// CustomTitle 表示用户在收藏里手写了标题，入库时不再用目标文件夹名覆盖它。
	CustomTitle bool `json:"custom_title,omitempty"`
}

func xunleiPresetKey(favoriteID int64) string {
	return fmt.Sprintf("%s%d", xunleiPresetPrefix, favoriteID)
}

// LoadXunleiPreset 读取某个迅雷收藏的入库选项；没有保存过时返回 nil。
func (s *Service) LoadXunleiPreset(ctx context.Context, favoriteID int64) (*XunleiPreset, error) {
	if s == nil || s.configs == nil || favoriteID <= 0 {
		return nil, nil
	}
	value, ok, err := s.configs.Get(ctx, xunleiPresetKey(favoriteID))
	if err != nil || !ok || strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var preset XunleiPreset
	if uerr := json.Unmarshal([]byte(value), &preset); uerr != nil {
		return nil, nil
	}
	return &preset, nil
}

// SaveXunleiPreset 保存某个迅雷收藏的入库选项。
func (s *Service) SaveXunleiPreset(ctx context.Context, favoriteID int64, preset XunleiPreset) error {
	if s == nil || s.configs == nil {
		return domain.Errorf(domain.CodeInternal, "配置存储未就绪")
	}
	if favoriteID <= 0 {
		return domain.Errorf(domain.CodeValidation, "缺少收藏 ID")
	}
	preset.Title = sanitizeFolderName(preset.Title)
	preset.BasePath = normalizeDestinationBasePath(preset.BasePath)
	preset.BaseDirs = cleanDirs(preset.BaseDirs)
	if preset.RenameReplace != nil {
		normalized := normalizeRenameReplace(*preset.RenameReplace)
		preset.RenameReplace = &normalized
	}
	raw, err := json.Marshal(preset)
	if err != nil {
		return domain.Wrap(domain.CodeInternal, err)
	}
	return s.configs.Set(ctx, xunleiPresetKey(favoriteID), string(raw))
}

// #endregion buei:xunlei-share-flash
