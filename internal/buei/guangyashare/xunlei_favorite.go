// #region buei:xunlei-share-flash
package guangyashare

import (
	"context"
	"strings"
	"time"

	"litepan/internal/domain"
)

// XunleiShareIDPrefix 是迅雷收藏在光鸭收藏表里的 share_id 前缀（与磁力收藏同一套存储）。
const XunleiShareIDPrefix = "xunlei:"

// IsXunleiShareID 判断收藏是否为迅雷分享。
func IsXunleiShareID(shareID string) bool {
	return strings.HasPrefix(strings.TrimSpace(shareID), XunleiShareIDPrefix)
}

// EnsureXunleiFavorite 保存 / 复用一条迅雷分享收藏。
// 迅雷没有「分享者」概念，Owner 留空，标题取分享内容名。
func (s *Service) EnsureXunleiFavorite(ctx context.Context, savedID int64, shareID, rawURL, passCode, title string) (*domain.GuangyaShareLink, error) {
	if s == nil || s.links == nil {
		return nil, nil
	}
	shareID = strings.TrimSpace(shareID)
	if shareID == "" {
		return nil, domain.Errorf(domain.CodeValidation, "缺少迅雷分享 ID")
	}
	storeID := XunleiShareIDPrefix + shareID
	if savedID > 0 {
		if existing, err := s.links.Get(ctx, savedID); err == nil && existing != nil {
			_ = s.links.Touch(ctx, existing.ID)
			return existing, nil
		}
	}
	now := time.Now().UTC()
	created, err := s.links.Create(ctx, &domain.GuangyaShareLink{
		ShareID:   storeID,
		URL:       strings.TrimSpace(rawURL),
		Password:  strings.TrimSpace(passCode),
		Title:     strings.TrimSpace(title),
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		s.logger().Warn("保存迅雷分享收藏失败", "share_id", shareID, "error", err)
		return nil, nil
	}
	return created, nil
}

// #endregion buei:xunlei-share-flash
