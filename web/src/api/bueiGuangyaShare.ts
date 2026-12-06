import { http } from "./client";

// buei 定制：后台「辅助工具 / 影视入库」的光鸭接口。

export type GuangyaShareKind =
  | "folder"
  | "video"
  | "audio"
  | "image"
  | "subtitle"
  | "document"
  | "archive"
  | "other";

export interface GuangyaShareItem {
  id: string;
  parent_id: string;
  name: string;
  is_dir: boolean;
  size: number;
  mod_time?: string;
  file_type: number;
  kind: GuangyaShareKind;
  path: string;
  depth: number;
}

export interface GuangyaShareDestination {
  account_id: number;
  parent_id: string;
  base_path: string;
  title: string;
  season: number;
  is_series: boolean;
  base_dirs?: string[];
  auto_strm: boolean;
  auto_scrape: boolean;
  auto_scrape_task_id: number;
  refresh_emby?: boolean;
  emby_config_id?: string;
  emby_mode?: string;
  emby_library_id?: string;
}

export interface GuangyaShareRenameRule {
  find: string;
  replace_with: string;
}

export interface GuangyaShareRenameReplace {
  enabled: boolean;
  /** 第一条规则的镜像，兼容旧版本。 */
  find: string;
  replace_with: string;
  /** 按顺序执行的替换规则。 */
  rules?: GuangyaShareRenameRule[];
}

export interface GuangyaShareBrowseCrumb {
  id: string;
  name: string;
  path: string;
}

export interface GuangyaShareTransferredFile {
  file_id: string;
  original_name: string;
  new_name: string;
  account_id: number;
  target_parent_id: string;
  status: "transferred" | "discarded" | string;
  updated_at: string;
}

export interface GuangyaShareDestinationBase {
  account_id: number;
  parent_id: string;
  path: string;
  dirs?: string[];
}

export interface GuangyaShareParseResult {
  saved_link_id: number;
  share_id: string;
  title: string;
  owner: string;
  need_code: boolean;
  need_password: boolean;
  items: GuangyaShareItem[];
  last_destination?: GuangyaShareDestination | null;
  last_base?: GuangyaShareDestinationBase | null;
  transferred_files?: GuangyaShareTransferredFile[];
  last_browse_path?: GuangyaShareBrowseCrumb[];
  rename_replace?: GuangyaShareRenameReplace | null;
}

export interface GuangyaShareSavedLink {
  id: number;
  share_id: string;
  url: string;
  password: string;
  title: string;
  owner: string;
  created_at: string;
  updated_at: string;
  last_used_at: string;
  // 磁力收藏离线使用的光鸭账号 ID；非磁力为 0。
  magnet_account_id?: number;
  // buei:ingest-update —— 收藏的更新时间：-1 不设置，0 每天，1–7 周一–周日。
  update_weekday?: number;
  update_hour?: number;
  update_minute?: number;
}

export interface GuangyaShareListPayload {
  url: string;
  share_id: string;
  password: string;
  parent_id: string;
  parent_path: string;
}

export interface GuangyaShareTransferFile {
  file_id: string;
  original_name: string;
  new_name: string;
  is_dir: boolean;
}

export interface GuangyaShareTransferPayload {
  url: string;
  share_id: string;
  password: string;
  saved_link_id: number;
  file_ids: string[];
  account_id: number;
  parent_id: string;
  target_path: string[];
  base_path: string;
  base_dirs: string[];
  title: string;
  season: number;
  is_series: boolean;
  files: GuangyaShareTransferFile[];
  browse_path: GuangyaShareBrowseCrumb[];
  rename_replace: GuangyaShareRenameReplace;
  auto_strm: boolean;
  auto_scrape?: boolean;
  auto_scrape_task_id?: number;
  refresh_emby?: boolean;
  emby_config_id?: string;
  emby_mode?: "global" | "library" | string;
  emby_library_id?: string;
  progress_id?: string;
}

export type GuangyaShareTransferPhase =
  | "transfer"
  | "rename"
  | "strm"
  | "scrape"
  | "emby"
  | "done"
  | "failed"
  | "";

export interface GuangyaShareTransferProgress {
  found: boolean;
  phase: GuangyaShareTransferPhase;
  error?: string;
}

export interface GuangyaShareTransferResult {
  task_id: string;
  completed: boolean;
  renamed: number;
  rename_skipped: number;
  rename_scheduled: boolean;
  strm_generated: number;
  strm_matched: boolean;
  strm_scheduled: boolean;
  strm_error?: string;
  scrape_started: boolean;
  scrape_error?: string;
  emby_refreshed: boolean;
  emby_scheduled: boolean;
  emby_error?: string;
}

export const bueiGuangyaShareApi = {
  parse: (
    payload: { url: string; password: string; saved_id?: number; account_id?: number },
    signal?: AbortSignal,
  ) =>
    http.postWithTimeout<GuangyaShareParseResult>(
      "/admin/tools/guangya-share/parse",
      payload,
      180_000,
      signal,
    ),
  list: (payload: GuangyaShareListPayload, signal?: AbortSignal) =>
    http.post<{ items: GuangyaShareItem[] }>(
      "/admin/tools/guangya-share/list",
      payload,
      undefined,
      signal,
    ),
  // #region buei:ingest manual mark
  /** 手动把勾选文件标记为已入库（只写转存历史，不动网盘）。 */
  markTransferred: (savedLinkId: number, files: { file_id: string; original_name: string }[]) =>
    http.post<{ marked: number }>("/admin/tools/guangya-share/mark-transferred", {
      saved_link_id: savedLinkId,
      files,
    }),
  // #endregion buei:ingest manual mark
  saved: () => http.get<{ items: GuangyaShareSavedLink[] }>("/admin/tools/guangya-share/saved"),
  updateSaved: (id: number, payload: { url: string; password: string }) =>
    http.put<GuangyaShareParseResult>(`/admin/tools/guangya-share/saved/${id}`, payload),
  // #region buei:ingest custom title
  /** 把收藏标题改成用户填写的值（光鸭 / 迅雷收藏通用）。 */
  rename: (id: number, title: string) =>
    http.put<{ saved: boolean }>(`/admin/tools/guangya-share/saved/${id}/title`, { title }),
  // #endregion buei:ingest custom title
  // buei:ingest-update —— 保存收藏的更新时间（只用于展示更新节奏）。
  updateSavedSchedule: (id: number, payload: { update_weekday: number; update_hour: number; update_minute: number }) =>
    http.put<GuangyaShareSavedLink>(`/admin/tools/guangya-share/saved/${id}/schedule`, payload),
  progress: (id: string) =>
    http.get<GuangyaShareTransferProgress>("/admin/tools/guangya-share/progress", { id }),
  discard: (savedLinkId: number, files: { file_id: string; original_name: string }[]) =>
    http.post<{ discarded: number }>("/admin/tools/guangya-share/discard", {
      saved_link_id: savedLinkId,
      files,
    }),
  deleteSaved: (id: number) =>
    http.del<{ deleted: boolean }>(`/admin/tools/guangya-share/saved/${id}`),
  // 大文件夹入库需要等待服务端任务；开启自动刮削时还要等索引重建，给足超时时间。
  transfer: (payload: GuangyaShareTransferPayload, signal?: AbortSignal) =>
    http.postWithTimeout<GuangyaShareTransferResult>(
      "/admin/tools/guangya-share/transfer",
      payload,
      300_000,
      signal,
    ),
};
