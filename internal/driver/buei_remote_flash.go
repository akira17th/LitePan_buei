// #region buei:remote-flash
package driver

import "context"

// RemoteFlashRequest 是「凭内容指纹秒传」的请求：文件不在 LitePan 本地，
// 只有 gcid / cid / md5 与大小（例如从迅雷分享页导出的秒传 JSON）。
type RemoteFlashRequest struct {
	FileName string
	ParentID string
	Size     int64
	// Gcid 是网盘侧的内容指纹（光鸭为 gcid，40 位 hex）。
	Gcid string
	// Cids 是候选 cid 列表（40 位 hex），按优先级排列；可为空。
	Cids []string
	// Md5 是文件 MD5（32 位 hex），可为空。
	Md5 string
}

// RemoteFlashResult 是秒传结果。
type RemoteFlashResult struct {
	FileID   string
	ParentID string
	FileName string
	Size     int64
}

// RemoteFlashUploader 是可选能力：只按指纹秒传，不读取本地文件。
// 未命中时返回包装了 ErrFlashMiss 的错误。
type RemoteFlashUploader interface {
	FlashUploadByHashes(ctx context.Context, req RemoteFlashRequest) (*RemoteFlashResult, error)
}

// #endregion buei:remote-flash
