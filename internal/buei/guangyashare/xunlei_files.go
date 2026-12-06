// #region buei:xunlei-share-flash
package guangyashare

import (
	"context"
	"strings"
	"time"

	"litepan/internal/domain"
)

// XunleiFileState 是迅雷收藏里一个文件的状态（已入库 / 已丢弃）。
type XunleiFileState struct {
	FileID       string
	OriginalName string
	NewName      string
	Status       string
	UpdatedAt    time.Time
}

// MarkXunleiTransferred 记录迅雷收藏里已入库的文件（复用光鸭收藏的转存历史表）。
func (s *Service) MarkXunleiTransferred(ctx context.Context, linkID, accountID int64, files []XunleiFileState) {
	if s == nil || s.transfers == nil || linkID <= 0 || len(files) == 0 {
		return
	}
	now := time.Now().UTC()
	records := make([]*domain.GuangyaShareTransferredFile, 0, len(files))
	for _, file := range files {
		fileID := strings.TrimSpace(file.FileID)
		if fileID == "" {
			continue
		}
		records = append(records, &domain.GuangyaShareTransferredFile{
			FileID:       fileID,
			OriginalName: strings.TrimSpace(file.OriginalName),
			NewName:      strings.TrimSpace(file.NewName),
			AccountID:    accountID,
			Status:       domain.GuangyaShareFileTransferred,
			UpdatedAt:    now,
		})
	}
	if len(records) == 0 {
		return
	}
	if err := s.transfers.UpsertMany(ctx, linkID, records); err != nil {
		s.logger().Warn("保存迅雷收藏入库历史失败", "link_id", linkID, "count", len(records), "error", err)
	}
}

// DiscardXunleiFiles 记录迅雷收藏里被丢弃的文件。
func (s *Service) DiscardXunleiFiles(ctx context.Context, linkID, accountID int64, files []XunleiFileState) error {
	if s == nil || s.transfers == nil {
		return domain.Errorf(domain.CodeInternal, "收藏历史服务未就绪")
	}
	if linkID <= 0 {
		return domain.Errorf(domain.CodeValidation, "缺少收藏 ID")
	}
	if len(files) == 0 {
		return domain.Errorf(domain.CodeValidation, "请先选择要丢弃的文件")
	}
	now := time.Now().UTC()
	records := make([]*domain.GuangyaShareTransferredFile, 0, len(files))
	for _, file := range files {
		fileID := strings.TrimSpace(file.FileID)
		if fileID == "" {
			continue
		}
		records = append(records, &domain.GuangyaShareTransferredFile{
			FileID:       fileID,
			OriginalName: strings.TrimSpace(file.OriginalName),
			NewName:      strings.TrimSpace(file.NewName),
			AccountID:    accountID,
			Status:       domain.GuangyaShareFileDiscarded,
			UpdatedAt:    now,
		})
	}
	return s.transfers.UpsertMany(ctx, linkID, records)
}

// ListXunleiFiles 返回某个迅雷收藏的文件状态列表。
func (s *Service) ListXunleiFiles(ctx context.Context, linkID int64) ([]XunleiFileState, error) {
	if s == nil || s.transfers == nil || linkID <= 0 {
		return nil, nil
	}
	records, err := s.transfers.ListByLink(ctx, linkID)
	if err != nil {
		return nil, err
	}
	out := make([]XunleiFileState, 0, len(records))
	for _, record := range records {
		out = append(out, XunleiFileState{
			FileID:       record.FileID,
			OriginalName: record.OriginalName,
			NewName:      record.NewName,
			Status:       record.Status,
			UpdatedAt:    record.UpdatedAt,
		})
	}
	return out, nil
}

// #endregion buei:xunlei-share-flash

// RenameFavoriteTitle 把收藏标题改成指定值（迅雷/光鸭分享收藏通用）；相同则不动。
func (s *Service) RenameFavoriteTitle(ctx context.Context, linkID int64, title string) error {
	return s.RenameXunleiFavoriteTitle(ctx, linkID, title)
}

// RenameXunleiFavoriteTitle 把收藏标题同步为目标文件夹名；相同则不动。
func (s *Service) RenameXunleiFavoriteTitle(ctx context.Context, linkID int64, title string) error {
	if s == nil || s.links == nil || linkID <= 0 {
		return nil
	}
	title = sanitizeFolderName(title)
	if title == "" {
		return nil
	}
	link, err := s.links.Get(ctx, linkID)
	if err != nil || link == nil {
		return err
	}
	if strings.TrimSpace(link.Title) == title {
		return nil
	}
	_, err = s.links.UpdateIdentity(ctx, link.ID, link.ShareID, link.URL, link.Password, title, link.Owner, false)
	if err != nil {
		s.logger().Warn("同步迅雷收藏标题失败", "link_id", linkID, "title", title, "error", err)
		return err
	}
	return nil
}
