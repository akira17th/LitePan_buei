package api

import (
	"net/http"
	"strings"

	"litepan/internal/domain"
)

// buei:emby-library-refresh —— 直接刷新当前媒体库（POST /Items/{id}/Refresh）。
// 媒体库 ID 都来自 Emby 同步，不需要再校验库是否存在。

type bueiEmbyLibraryRefreshRequest struct {
	ConfigID  string `json:"config_id"`
	LibraryID string `json:"library_id"`
}

type bueiEmbyLibraryRefreshResult struct {
	Refreshed bool   `json:"refreshed"`
	LibraryID string `json:"library_id"`
}

func (h *Handler) bueiEmbyLibraryRefresh(w http.ResponseWriter, r *http.Request) {
	if h.embyProxy == nil {
		writeErr(w, domain.Errf(domain.CodeNotImplement))
		return
	}
	var req bueiEmbyLibraryRefreshRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	libraryID := strings.TrimSpace(req.LibraryID)
	if libraryID == "" {
		writeErr(w, domain.Errorf(domain.CodeValidation, "请选择 Emby/Jellyfin 媒体库"))
		return
	}
	if err := h.embyProxy.RefreshLibraryDirect(r.Context(), strings.TrimSpace(req.ConfigID), libraryID); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, bueiEmbyLibraryRefreshResult{Refreshed: true, LibraryID: libraryID})
}
