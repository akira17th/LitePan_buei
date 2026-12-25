// #region buei:quark ingest local dir
package quarkingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"litepan/internal/domain"
	"litepan/internal/driver"
)

// LocalDirFile 是本地目录里的一个文件/文件夹条目。
type LocalDirFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	RelPath string `json:"rel_path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time"`
}

// ListLocalDirFiles 列出收藏指定本地目录下的直接子项（文件 + 文件夹）。
func (s *Service) ListLocalDirFiles(dir string) ([]LocalDirFile, error) {
	clean := normalizeLocalDir(dir)
	if clean == "" {
		return nil, domain.Errorf(domain.CodeValidation, "请先选择本地目录")
	}
	info, err := os.Stat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, domain.Errorf(domain.CodeNotFound, "本地目录不存在：%s", clean)
		}
		return nil, domain.Wrap(domain.CodeValidation, err)
	}
	if !info.IsDir() {
		return nil, domain.Errorf(domain.CodeValidation, "不是目录：%s", clean)
	}
	entries, err := os.ReadDir(clean)
	if err != nil {
		return nil, domain.Wrap(domain.CodeDriverError, err)
	}
	out := make([]LocalDirFile, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		entryInfo, statErr := entry.Info()
		if statErr != nil {
			continue
		}
		out = append(out, LocalDirFile{
			Name:    name,
			Path:    filepath.Join(clean, name),
			RelPath: name,
			IsDir:   entry.IsDir(),
			Size:    entryInfo.Size(),
			ModTime: entryInfo.ModTime().Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// DeleteLocalDirFiles 删除本地目录里勾选的条目（只删该目录下的直接子项，不递归删除目录）。
func (s *Service) DeleteLocalDirFiles(dir string, relNames []string) (int, error) {
	clean := normalizeLocalDir(dir)
	if clean == "" {
		return 0, domain.Errorf(domain.CodeValidation, "请先选择本地目录")
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return 0, domain.Errorf(domain.CodeValidation, "本地目录不存在：%s", clean)
	}
	deleted := 0
	for _, raw := range relNames {
		name := strings.TrimSpace(raw)
		if name == "" || name == "." || name == ".." {
			continue
		}
		if strings.ContainsAny(name, `/\`) {
			return deleted, domain.Errorf(domain.CodeValidation, "非法的文件名：%s", raw)
		}
		full := filepath.Join(clean, name)
		target, statErr := os.Lstat(full)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				continue
			}
			return deleted, domain.Wrap(domain.CodeDriverError, statErr)
		}
		if target.IsDir() {
			if rmErr := os.RemoveAll(full); rmErr != nil {
				return deleted, domain.Wrap(domain.CodeDriverError, rmErr)
			}
		} else if rmErr := os.Remove(full); rmErr != nil && !os.IsNotExist(rmErr) {
			return deleted, domain.Wrap(domain.CodeDriverError, rmErr)
		}
		deleted++
	}
	return deleted, nil
}

// removeLocalIngestedFile 在文件已成功进入光鸭后删除本地源文件（入库后清理）。
func (s *Service) removeLocalIngestedFile(localPath string) {
	if strings.TrimSpace(localPath) == "" {
		return
	}
	if err := os.Remove(localPath); err != nil && !os.IsNotExist(err) {
		s.logger().Warn("删除本地源文件失败", "path", localPath, "error", err)
	}
}

// ingestLocalDir 是「用本地目录里已经下载好的文件直接秒传入库」的路径：
// 不做下载，直接把本地文件送进秒传（或普传），随后执行同样的联动动作。
func (s *Service) ingestLocalDir(
	ctx context.Context,
	in IngestInput,
	files []IngestFile,
	targetPath []string,
	progressID string,
	asyncPending *bool,
) (out *Result, err error) {
	if s.flash == nil {
		return nil, domain.Errorf(domain.CodeInternal, "秒传入库服务未就绪")
	}
	if in.FlashAccountID <= 0 {
		return nil, domain.Errorf(domain.CodeValidation, "请选择秒传目标光鸭账号")
	}
	target, err := s.accounts.Get(ctx, in.FlashAccountID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, domain.Errorf(domain.CodeNotFound, "光鸭账号不存在")
	}
	if target.DriverType != "guangya" {
		return nil, domain.Errorf(domain.CodeValidation, "秒传目标必须是光鸭云盘账号")
	}
	if !target.IsActive {
		return nil, domain.Errorf(domain.CodeValidation, "秒传目标账号已停用")
	}
	localDir := normalizeLocalDir(in.LocalDir)
	if localDir == "" {
		return nil, domain.Errorf(domain.CodeValidation, "请先选择本地目录")
	}
	if info, statErr := os.Stat(localDir); statErr != nil || !info.IsDir() {
		return nil, domain.Errorf(domain.CodeValidation, "本地目录不存在：%s", localDir)
	}

	targetParentID, err := s.ensureTargetFolder(ctx, in.FlashAccountID, in.ParentID, targetPath)
	if err != nil {
		return nil, err
	}

	result := &Result{}
	queued := make(map[string]string, len(files))
	for _, file := range files {
		name := strings.TrimSpace(file.NewName)
		if name == "" {
			name = strings.TrimSpace(file.OriginalName)
		}
		if name != "" {
			queued[file.FileID] = name
		}
	}
	// 本地文件已经就绪：全部直接标为「已下载」。
	s.progress.setPhase(progressID, PhaseDownload)
	s.progress.queueFiles(progressID, queued)
	for id := range queued {
		s.progress.setFileStage(progressID, id, FileStageDownloaded, "")
	}

	missedNames := make([]string, 0, len(files))
	abort := func(cause error) (*Result, error) {
		if result.Flashed+result.Uploaded > 0 {
			*asyncPending = s.runIngestFollowUps(ctx, in, in.FlashAccountID, targetParentID, targetPath, progressID, result)
			result.Missed++
			result.MissMessage = cause.Error()
			return result, nil
		}
		return nil, cause
	}

	for _, file := range files {
		name := strings.TrimSpace(file.NewName)
		if name == "" {
			name = strings.TrimSpace(file.OriginalName)
		}
		if name == "" {
			return nil, domain.Errorf(domain.CodeValidation, "文件缺少可用名称，无法秒传")
		}
		localPath := strings.TrimSpace(file.LocalPath)
		if localPath == "" {
			localPath = filepath.Join(localDir, strings.TrimSpace(file.OriginalName))
		}
		if info, statErr := os.Stat(localPath); statErr != nil || info.IsDir() {
			return nil, domain.Errorf(domain.CodeValidation, "本地文件不存在：%s", localPath)
		}

		if in.NormalUpload {
			s.progress.setPhase(progressID, PhaseUpload)
			s.progress.setFileStage(progressID, file.FileID, FileStageUploading, "")
			if err := s.flash.Upload(ctx, in.FlashAccountID, localPath, name, targetParentID, func(done, total int64) {
				s.progress.setUpload(progressID, file.FileID, name, done, total)
			}); err != nil {
				s.progress.setFileStage(progressID, file.FileID, FileStageFailed, "上传失败")
				return abort(domain.Wrap(domain.CodeDriverError, fmt.Errorf("上传「%s」失败：%w", name, err)))
			}
			if name != strings.TrimSpace(file.OriginalName) {
				result.Renamed++
			}
			result.Uploaded++
			s.progress.setFileStage(progressID, file.FileID, FileStageUploaded, "")
			// 入库后清理本地源文件。
			s.removeLocalIngestedFile(localPath)
			continue
		}

		s.progress.setPhase(progressID, PhaseFlash)
		if err := s.flash.FlashUpload(ctx, in.FlashAccountID, localPath, name, targetParentID); err != nil {
			if errors.Is(err, driver.ErrFlashMiss) {
				missedNames = append(missedNames, name)
				s.progress.setFileStage(progressID, file.FileID, FileStageFailed, "未命中秒传")
				continue
			}
			s.progress.setFileStage(progressID, file.FileID, FileStageFailed, "秒传失败")
			return abort(domain.Wrap(domain.CodeDriverError, fmt.Errorf("秒传「%s」失败：%w", name, err)))
		}
		if name != strings.TrimSpace(file.OriginalName) {
			result.Renamed++
		}
		result.Flashed++
		s.progress.setFileStage(progressID, file.FileID, FileStageFlashed, "")
		// 入库后清理本地源文件。
		s.removeLocalIngestedFile(localPath)
	}
	result.Moved = result.Flashed + result.Uploaded

	if len(missedNames) > 0 {
		result.Missed = len(missedNames)
		result.MissMessage = fmt.Sprintf(
			"有 %d 个文件未命中光鸭秒传：%s；可改用「普传后入库」继续（文件已在本地目录 %s）",
			len(missedNames), summarizeNames(missedNames), localDir,
		)
		if result.Flashed+result.Uploaded == 0 {
			return nil, domain.Errorf(domain.CodeValidation, "%s", result.MissMessage)
		}
		*asyncPending = s.runIngestFollowUps(ctx, in, in.FlashAccountID, targetParentID, targetPath, progressID, result)
		return result, nil
	}

	*asyncPending = s.runIngestFollowUps(ctx, in, in.FlashAccountID, targetParentID, targetPath, progressID, result)
	s.logger().Info("夸克入库（本地目录秒传）完成",
		"local_dir", localDir,
		"guangya_account_id", in.FlashAccountID,
		"target", targetParentID,
		"flashed", result.Flashed)
	return result, nil
}

// #endregion buei:quark ingest local dir
