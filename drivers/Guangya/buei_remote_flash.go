// #region buei:remote-flash
// 凭指纹秒传：文件不在本机，只有 gcid / cid / md5 与大小（如迅雷分享页导出的秒传 JSON）。
// 流程与官方前端一致：
//  1. get_res_center_token 带 res 指纹申请上传任务，code=156 表示瞬时命中；
//  2. 否则用 taskId + gcid/cid(/md5) 调 check_can_flash_upload 探测能否秒传；
//  3. 命中后轮询 get_info_by_task_id 拿到 fileId。
package guangya

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"litepan/internal/domain"
	"litepan/internal/driver"
	"litepan/internal/driver/uploadutil"
)

const (
	// pathDeleteUploadTask 用于秒传未命中时清理已创建的上传任务。
	pathDeleteUploadTask = "/userres/v1/file/delete_upload_task"
	// guangyaCodeResTokenInstant 是 get_res_center_token 的「瞬时命中」业务码。
	guangyaCodeResTokenInstant = 156
)

// normalizeHex40 归一化 40 位 hex 指纹；非法时返回空串。
func normalizeHex40(raw string) string {
	text := strings.TrimSpace(raw)
	if len(text) != 40 {
		return ""
	}
	if _, err := hex.DecodeString(text); err != nil {
		return ""
	}
	return strings.ToLower(text)
}

// normalizeMd5 归一化 32 位 hex；非法时返回空串。
func normalizeMd5(raw string) string {
	text := strings.TrimSpace(raw)
	if len(text) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(text); err != nil {
		return ""
	}
	return strings.ToLower(text)
}

// remoteFlashCids 整理候选 cid：只保留 40 位 hex、去重且排除与 gcid 相同的值。
func remoteFlashCids(gcid string, raws []string) []string {
	out := make([]string, 0, len(raws))
	seen := make(map[string]bool, len(raws))
	for _, raw := range raws {
		cid := normalizeHex40(raw)
		if cid == "" || cid == gcid || seen[cid] {
			continue
		}
		seen[cid] = true
		out = append(out, cid)
	}
	return out
}

// requestResCenterToken 带 res 指纹申请上传任务，返回业务码与任务数据。
func (d *Driver) requestResCenterToken(ctx context.Context, body map[string]any) (int, *uploadTokenData, error) {
	code, data, err := d.rawAPIRequestEnvelope(ctx, pathUploadToken, d.currentToken(), body, 0, guangyaCodeResTokenInstant)
	if err != nil {
		if ae, ok := domain.AsAppError(err); ok && ae.Code == domain.CodeAuthExpired {
			token, rerr := d.doRefresh(ctx)
			if rerr != nil {
				return 0, nil, rerr
			}
			code, data, err = d.rawAPIRequestEnvelope(ctx, pathUploadToken, token, body, 0, guangyaCodeResTokenInstant)
		}
		if err != nil {
			return 0, nil, err
		}
	}
	out := &uploadTokenData{}
	if len(data) > 0 && string(data) != "null" {
		if uerr := json.Unmarshal(data, out); uerr != nil {
			return 0, nil, domain.Wrap(domain.CodeDriverError, uerr)
		}
	}
	out.normalize()
	return code, out, nil
}

// deleteUploadTask 清理秒传未命中留下的上传任务；失败只记忽略。
func (d *Driver) deleteUploadTask(ctx context.Context, taskID string) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return
	}
	var out json.RawMessage
	_ = d.apiRequest(ctx, pathDeleteUploadTask, map[string]any{"taskIds": []string{taskID}}, &out)
}

// FlashUploadByHashes 凭 gcid / cid / md5 + 大小秒传；未命中返回 driver.ErrFlashMiss。
func (d *Driver) FlashUploadByHashes(ctx context.Context, req driver.RemoteFlashRequest) (*driver.RemoteFlashResult, error) {
	targetName := strings.TrimSpace(filepath.Base(strings.TrimSpace(req.FileName)))
	if targetName == "" || targetName == "." {
		return nil, domain.Errorf(domain.CodeValidation, "文件名不能为空")
	}
	if err := uploadutil.ValidateFileName(targetName); err != nil {
		return nil, err
	}
	gcid := normalizeHex40(req.Gcid)
	if gcid == "" {
		return nil, domain.Errorf(domain.CodeValidation, "缺少有效的 gcid，无法秒传")
	}
	if req.Size <= 0 {
		return nil, domain.Errorf(domain.CodeValidation, "文件大小无效，无法秒传")
	}
	cids := remoteFlashCids(gcid, req.Cids)
	md5 := normalizeMd5(req.Md5)
	if md5 == "" {
		// 光鸭资源中心判定要求 res 里必须带 32 位 hex 的 md5（值不参与匹配，仅作占位）；
		// 缺了它接口只回普通上传任务，永远不会瞬时命中。用 gcid 前 32 位兜底。
		md5 = gcid[:32]
	}
	parentID := d.resolveParent(req.ParentID)

	// 第 1 步：带指纹申请资源中心 token，命中即刻落盘。
	res := map[string]any{"gcid": gcid, "md5": md5, "fileSize": req.Size}
	if len(cids) > 0 {
		res["cid"] = cids[0]
	}
	code, tokenData, err := d.requestResCenterToken(ctx, map[string]any{
		"capacity": 2,
		"res":      res,
		"name":     targetName,
		"parentId": parentID,
	})
	if err != nil {
		return nil, err
	}
	taskID := ""
	if tokenData != nil {
		taskID = strings.TrimSpace(tokenData.TaskID)
	}
	// 便于排查：记录资源中心判定结果（不含敏感信息）。
	d.logFlashProbe(targetName, gcid, md5, req.Size, len(cids), code, taskID)
	if code == guangyaCodeResTokenInstant {
		fileID := ""
		if taskID != "" {
			// 有 taskId 时尽力拿到 fileId，拿不到也算命中。
			fileID, _ = d.waitUploadTaskInfo(ctx, taskID, parentID, targetName, req.Size)
		}
		return &driver.RemoteFlashResult{FileID: fileID, ParentID: parentID, FileName: targetName, Size: req.Size}, nil
	}
	if taskID == "" {
		return nil, fmt.Errorf("%w：%s", driver.ErrFlashMiss, targetName)
	}

	// 第 2 步：check_can_flash_upload，cid 逐个尝试，再退化到 md5 / 纯 gcid。
	candidates := make([]map[string]any, 0, len(cids)*2+3)
	for _, cid := range cids {
		candidates = append(candidates, map[string]any{
			"taskId": taskID, "gcid": gcid, "cid": cid, "fileSize": req.Size,
		})
	}
	if md5 != "" {
		for _, cid := range cids {
			candidates = append(candidates, map[string]any{
				"taskId": taskID, "gcid": gcid, "cid": cid, "md5": md5, "fileSize": req.Size,
			})
		}
		candidates = append(candidates, map[string]any{
			"taskId": taskID, "gcid": gcid, "md5": md5, "fileSize": req.Size,
		})
	}
	if len(candidates) == 0 {
		candidates = append(candidates, map[string]any{
			"taskId": taskID, "gcid": gcid, "fileSize": req.Size,
		})
	}

	hit := false
	for _, body := range candidates {
		var out flashUploadData
		// 参数错误（缺 cid 等）或单次接口失败都继续尝试下一种组合，全部失败才算未命中。
		if err := d.apiRequest(ctx, pathCheckFlashUpload, body, &out); err != nil {
			continue
		}
		if out.CanFlashUpload {
			hit = true
			break
		}
	}
	if !hit {
		d.deleteUploadTask(ctx, taskID)
		return nil, fmt.Errorf("%w：%s", driver.ErrFlashMiss, targetName)
	}

	fileID, err := d.waitUploadTaskInfo(ctx, taskID, parentID, targetName, req.Size)
	if err != nil {
		return nil, err
	}
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		d.deleteUploadTask(ctx, taskID)
		return nil, fmt.Errorf("%w：%s", driver.ErrFlashMiss, targetName)
	}
	return &driver.RemoteFlashResult{FileID: fileID, ParentID: parentID, FileName: targetName, Size: req.Size}, nil
}

// logFlashProbe 输出秒传探测的关键参数，便于定位未命中原因。
func (d *Driver) logFlashProbe(name, gcid, md5 string, size int64, cidCount, code int, taskID string) {
	slog.Info("光鸭按指纹秒传探测",
		"name", name, "gcid", gcid, "md5", md5, "size", size,
		"cid_count", cidCount, "token_code", code, "task_id", taskID)
}

var _ driver.RemoteFlashUploader = (*Driver)(nil)

// #endregion buei:remote-flash
