import { http } from "@/api/client";

// buei 定制：迅雷分享 / 秒传 JSON → 光鸭秒传入库。

export interface XunleiShareFile {
  /** 分享内相对路径，作为选择与匹配的唯一键。 */
  path: string;
  name: string;
  size: number;
  gcid: string;
  md5?: string;
  /** 已带 cid（可直接秒传）。 */
  has_cid: boolean;
  /** 有下载链接（缺 cid 时可由后端采样计算）。 */
  has_download_url: boolean;
}

export interface XunleiParseResult {
  mode: "share" | "json";
  share_id?: string;
  /** 解析会自动保存 / 复用一条「迅雷分享」收藏。 */
  saved_link_id?: number;
  total_size: number;
  files: XunleiShareFile[];
  /** 该收藏里已入库 / 已丢弃的文件（用于表格标记）。 */
  transferred_files?: {
    file_id: string;
    original_name: string;
    new_name: string;
    status: string;
  }[];
}

export interface XunleiParsePayload {
  url?: string;
  pass_code?: string;
  captcha_token?: string;
  device_id?: string;
  json?: string;
  saved_link_id?: number;
}

export interface XunleiTransferFile {
  path: string;
  new_name: string;
}

export interface XunleiTransferEntry {
  path: string;
  name: string;
  size: number;
  gcid: string;
  md5?: string;
}

export interface XunleiTransferPayload extends XunleiParsePayload {
  saved_link_id?: number;
  /** 解析阶段拿到的指纹，入库时直接使用，不再二次请求迅雷。 */
  entries?: XunleiTransferEntry[];
  account_id: number;
  parent_id: string;
  base_path: string;
  base_dirs: string[];
  target_path: string[];
  title: string;
  season: number;
  is_series: boolean;
  auto_strm: boolean;
  auto_scrape: boolean;
  auto_scrape_task_id: number;
  refresh_emby: boolean;
  emby_config_id: string;
  emby_mode: string;
  emby_library_id: string;
  progress_id: string;
  files: XunleiTransferFile[];
}

export interface XunleiTransferResult {
  /** 本次成功入库的文件（用于即时打「已入库」标记）。 */
  flashed_files?: { path: string; original_name: string; new_name: string }[];
  moved: number;
  flashed: number;
  missed: number;
  miss_message: string;
  renamed: number;
  strm_generated: number;
  strm_matched: boolean;
  strm_error: string;
  scrape_started: boolean;
  scrape_error: string;
  emby_refreshed: boolean;
  emby_scheduled: boolean;
  emby_error: string;
}

export interface XunleiProgressFile {
  /** queued | flashed | failed */
  stage: string;
  name: string;
  message?: string;
}

export interface XunleiProgress {
  found: boolean;
  phase: string;
  error: string;
  files?: Record<string, XunleiProgressFile>;
}

export const bueiXunleiApi = {
  parse: (payload: XunleiParsePayload) =>
    http.postWithTimeout<XunleiParseResult>("/admin/tools/xunlei-ingest/parse", payload, 120000),
  transfer: (payload: XunleiTransferPayload) =>
    http.postWithTimeout<XunleiTransferResult>("/admin/tools/xunlei-ingest/transfer", payload, 600000),
  /** 只保存收藏（秒传 JSON 非必填），不解析分享。 */
  save: (payload: { url: string; pass_code?: string; saved_link_id?: number }) =>
    http.post<{ saved_link_id: number }>("/admin/tools/xunlei-ingest/saved", payload),
  /** 手动把勾选的文件标记为已入库（只写历史，不动光鸭文件）。 */
  markTransferred: (payload: { saved_link_id: number; account_id?: number; files: { path: string; original_name: string; new_name: string }[] }) =>
    http.post<{ marked: number }>("/admin/tools/xunlei-ingest/mark-transferred", payload),
  /** 把勾选的文件标记为已丢弃。 */
  discard: (payload: { saved_link_id: number; account_id?: number; files: { path: string; original_name: string; new_name: string }[] }) =>
    http.post<{ discarded: number }>("/admin/tools/xunlei-ingest/discard", payload),
  /** 读取迅雷收藏的入库选项（保存位置 / 重命名 / 联动动作）。 */
  preset: (favoriteId: number) =>
    http.get<{ preset: Record<string, unknown> | null }>(
      `/admin/tools/xunlei-ingest/preset?favorite_id=${favoriteId}`,
    ),
  /** 只更新收藏的秒传 JSON（不影响保存位置 / 重命名 / 联动动作）。 */
  savePresetJSON: (payload: { favorite_id: number; flash_json: string; custom_title?: boolean }) =>
    http.put<{ saved: boolean }>("/admin/tools/xunlei-ingest/preset-json", payload),
  /** 保存迅雷收藏的入库选项（点入库时先保存再执行）。 */
  savePreset: (payload: Record<string, unknown>) =>
    http.put<{ saved: boolean }>("/admin/tools/xunlei-ingest/preset", payload),
  progress: (id: string) =>
    http.get<XunleiProgress>(`/admin/tools/xunlei-ingest/progress?id=${encodeURIComponent(id)}`),
};
