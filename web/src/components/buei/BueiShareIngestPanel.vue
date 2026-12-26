<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import type { FileItem } from "@/api/types";
import {
  bueiGuangyaShareApi,
  type GuangyaShareItem,
  type GuangyaShareKind,
  type GuangyaShareParseResult,
  type GuangyaShareTransferPhase,
  type GuangyaShareBrowseCrumb,
  type GuangyaShareRenameReplace,
  type GuangyaShareSavedLink,
  type GuangyaShareTransferredFile,
} from "@/api/bueiGuangyaShare";
import {
  bueiQuarkIngestApi,
  type QuarkIngestFavorite,
  type QuarkIngestPayload,
  type QuarkIngestPreset,
  type QuarkIngestProgress,
  type QuarkIngestProgressFile,
  type QuarkIngestStagedFile,
  type QuarkIngestLocalDirFile,
} from "@/api/bueiQuarkIngest";
import { ApiError, getApiErrorMessage } from "@/api/client";
import { filesApi } from "@/api/files";
import { fetchStrmTasks, type StrmTask } from "@/api/strm";
import { fetchStrmScrapeProgress, type StrmScrapeProgress } from "@/api/strmScrape";
import {
  searchMediaOrganizeTmdb,
  type MediaOrganizeTmdbSearchHit,
} from "@/api/mediaOrganize";
import {
  fetchEmbyConfigs,
  fetchEmbyLibraries,
  type EmbyConfig,
  type EmbyLibrary,
} from "@/api/emby";
import { buildBrowserLocationQuery } from "@/utils/bueiBrowserLocation";
import { isQuarkShareInboxName } from "@/utils/bueiQuarkShare";
import {
  detectShareLinkProvider,
  isMagnetLink,
  type ShareLinkProvider,
} from "@/utils/bueiShareLink";
import { toast } from "@/composables/useToast";
import { confirm } from "@/composables/useConfirm";
import { formatSize, formatTime, formatTimeShort } from "@/utils/format";
import {
  INGEST_KIND_ICONS as kindIcons,
  INGEST_KIND_LABELS as kindLabels,
  ingestKindFromFile,
} from "@/utils/bueiIngestKinds";
import { useAccountsStore } from "@/stores/accounts";
import AppButton from "@/components/base/AppButton.vue";
import AppModal from "@/components/base/AppModal.vue";
import BusySpinner from "@/components/base/BusySpinner.vue";
import AccountFolderField from "@/components/admin/AccountFolderField.vue";
import AppSelect from "@/components/base/AppSelect.vue";
import FolderPickerModal from "@/components/file/FolderPickerModal.vue";
// #region buei:quark ingest local dir
import LocalDirBrowserModal from "@/components/common/LocalDirBrowserModal.vue";
// #endregion buei:quark ingest local dir
import SvgIcon from "@/components/icons/SvgIcon.vue";
import BueiGuangyaShareConfirm, {
  type RenamePreviewRow,
} from "@/components/buei/BueiGuangyaShareConfirm.vue";
import BueiIngestTargetFiles from "@/components/buei/BueiIngestTargetFiles.vue";
// #region buei:xunlei-share-flash
import { bueiXunleiApi, type XunleiParseResult, type XunleiShareFile } from "@/api/bueiXunlei";

// #endregion buei:xunlei-share-flash

// buei 定制：后台「辅助工具 / 影视入库」统一工作区，同时管理光鸭与夸克。

const router = useRouter();
const accountsStore = useAccountsStore();
const guangyaAccounts = computed(() =>
  accountsStore.accounts.filter((a) => a.driver_type === "guangya" && a.is_active),
);
const quarkAccounts = computed(() =>
  accountsStore.accounts.filter((a) => a.driver_type === "quark" && a.is_active),
);

type Provider = ShareLinkProvider;
type QuarkFavoriteEntry = QuarkIngestFavorite & { accountName: string };
type UnifiedFavorite = {
  key: string;
  provider: Provider;
  id: number;
  title: string;
  subtitle: string;
  link: string;
  createdAt: string;
  accountName?: string;
};

type FolderCrumb = { id: string; name: string; path: string };
type SortKey = "name" | "time" | "size" | "kind";
type DestinationBase = {
  accountId: number;
  accountName: string;
  parentId: string;
  path: string;
  dirs: string[];
};

const QUICK_FILE_KINDS = new Set<GuangyaShareKind>(["video", "image", "subtitle", "document"]);
const FOLDER_TITLE_MAX = 100;
const FAVORITE_PROVIDER_OPTIONS: { value: Provider; label: string }[] = [
  { value: "quark", label: "夸克" },
];

const url = ref("");
const crumbListRef = ref<HTMLElement | null>(null);
const password = ref("");
const parsing = ref(false);
const parseError = ref("");
const passwordPrompt = ref(false);
const result = ref<GuangyaShareParseResult | null>(null);
const parsedURL = ref("");
let parseAbort: AbortController | null = null;

const provider = ref<Provider>("guangya");
const savedLinks = ref<GuangyaShareSavedLink[]>([]);
const savedLoading = ref(false);
const savedError = ref("");
const quarkFavorites = ref<QuarkFavoriteEntry[]>([]);
const quarkFavoritesLoading = ref(false);
const quarkFavoritesError = ref("");
const activeFavoriteKey = ref<string | null>(null);
const activeQuarkFavorite = ref<QuarkFavoriteEntry | null>(null);
const quarkSourceItems = ref<FileItem[]>([]);
const quarkSourceLoading = ref(false);
const quarkSourceError = ref("");
let quarkSourceSeq = 0;
// #region buei:quark ingest local dir
// 夸克收藏的目录来源二选一：填了 local_dir 即「本地目录」模式（直接从本地目录读取已下载好的文件，
// 跳过下载直接秒传到光鸭）；否则是原有的「网盘目录」模式。
const quarkLocalItems = ref<QuarkIngestLocalDirFile[]>([]);
const quarkLocalLoading = ref(false);
const quarkLocalError = ref("");
let quarkLocalSeq = 0;
const quarkLocalDir = computed(() =>
  String(activeQuarkFavorite.value?.local_dir || "").trim(),
);
// #endregion buei:quark ingest local dir

const favoriteDialogOpen = ref(false);
const favoriteEditing = ref<UnifiedFavorite | null>(null);
const favoriteLink = ref("");
const favoritePassword = ref("");
// #region buei:ingest custom title
// 收藏标题（非必填）：填了就以此为准，留空则沿用原逻辑（分享标题 / 收藏文件夹名）。
const favoriteTitle = ref("");
// #endregion buei:ingest custom title
const favoriteProviderManual = ref<Provider>("quark");
const favoriteSaving = ref(false);
const favoriteError = ref("");
const favoriteQuarkAccountId = ref<number | null>(null);
const favoriteQuarkInbox = ref<FileItem | null>(null);
const favoriteQuarkInboxAccountId = ref<number | null>(null);
const favoriteQuarkInboxLoading = ref(false);
const favoriteQuarkInboxError = ref("");
const favoriteQuarkFolderId = ref("");
const favoriteQuarkParentFolderId = ref("");
const favoriteQuarkFolderName = ref("");
// #region buei:quark ingest local dir
// 夸克收藏的目录模式：网盘目录 / 本地目录二选一（不是同时配置再切换）。
const favoriteQuarkDirMode = ref<"cloud" | "local">("cloud");
// 本地目录路径（仅本地目录模式使用）。
const favoriteQuarkLocalDir = ref("");
const favoriteLocalDirPickerOpen = ref(false);
// #endregion buei:quark ingest local dir
const favoriteFolderPickerOpen = ref(false);
// 选择器里锁定浏览范围为当前账号的「来自：分享」（加载完成后生效）。
const favoriteFolderRootAnchor = computed(() =>
  favoriteQuarkInbox.value
    ? {
        parentId: favoriteQuarkInbox.value.id,
        path: `/${favoriteQuarkInbox.value.name}`,
        label: favoriteQuarkInbox.value.name,
      }
    : undefined,
);
// 合并的「夸克账号 + 收藏文件夹」选择器（复用保存位置那套账号+目录选择器）。
const favoriteQuarkFolderDisplay = computed(() => {
  const account = quarkAccounts.value.find((item) => item.id === favoriteQuarkAccountId.value);
  if (!account) return "";
  const path = favoriteQuarkFolderName.value ? `来自：分享/${favoriteQuarkFolderName.value}` : "";
  return path ? `${account.name} /${path}` : account.name;
});
// #region buei:ingest-update
// 收藏的更新时间：-1 表示不设置，0 每天，1–7 周一–周日；只用于收藏打开时提示更新节奏。
const INGEST_UPDATE_NONE = -1;
const favoriteUpdateWeekday = ref(INGEST_UPDATE_NONE);
const favoriteUpdateHour = ref(20);
const favoriteUpdateMinute = ref(0);
const UPDATE_WEEKDAY_OPTIONS = [
  { value: -1, label: "不设置" },
  { value: 0, label: "每天" },
  { value: 1, label: "周一" },
  { value: 2, label: "周二" },
  { value: 3, label: "周三" },
  { value: 4, label: "周四" },
  { value: 5, label: "周五" },
  { value: 6, label: "周六" },
  { value: 7, label: "周日" },
];
const UPDATE_WEEKDAY_NAMES = ["每天", "周一", "周二", "周三", "周四", "周五", "周六", "周日"];

// 格式化成「每天 20:30 左右更新」/「每周一 20:30 左右更新」，未设置时返回空串。
function formatUpdateSchedule(weekday?: number, hour?: number, minute?: number) {
  const day = weekday ?? -1;
  if (day < 0 || day > 7) return "";
  const h = Math.min(23, Math.max(0, Math.trunc(hour ?? 0)));
  const m = Math.min(59, Math.max(0, Math.trunc(minute ?? 0)));
  return `${day === 0 ? "每天" : `每${UPDATE_WEEKDAY_NAMES[day]}`} ${pad2(h)}:${pad2(m)} 左右更新`;
}

// 当前打开收藏的更新时间，显示在名称后面。
const activeUpdateText = computed(() => {
  if (provider.value === "quark") {
    const favorite = activeQuarkFavorite.value;
    if (!favorite) return "";
    return formatUpdateSchedule(favorite.update_weekday, favorite.update_hour, favorite.update_minute);
  }
  const id = Number(String(activeFavoriteKey.value ?? "").replace(/^g:/, ""));
  if (!id) return "";
  const link = savedLinks.value.find((item) => item.id === id);
  if (!link) return "";
  return formatUpdateSchedule(link.update_weekday, link.update_hour, link.update_minute);
});

function clampUpdateHour() {
  const next = Math.trunc(Number(favoriteUpdateHour.value) || 0);
  favoriteUpdateHour.value = Math.min(23, Math.max(0, next));
}

function clampUpdateMinute() {
  const next = Math.trunc(Number(favoriteUpdateMinute.value) || 0);
  favoriteUpdateMinute.value = Math.min(59, Math.max(0, next));
}
// #endregion buei:ingest-update
const quarkFlattening = ref(false);
const quarkDeleting = ref(false);
// #region buei:quark ingest local dir
const quarkLocalDeleting = ref(false);
// #endregion buei:quark ingest local dir

// 当前目录与按目录缓存的子项；只加载用户实际进入的文件夹。
const pathStack = ref<FolderCrumb[]>([{ id: "", name: "全部文件", path: "" }]);
const folderCache = ref<Record<string, GuangyaShareItem[]>>({});
const loadingFolders = ref<Record<string, boolean>>({});
const folderErrors = ref<Record<string, string>>({});
let folderGeneration = 0;

const currentFolderID = computed(() => pathStack.value[pathStack.value.length - 1]?.id ?? "");
const currentFolderPath = computed(() => pathStack.value[pathStack.value.length - 1]?.path ?? "");
const currentItems = computed(() => folderCache.value[currentFolderID.value] ?? []);
const currentFolderLoading = computed(() => !!loadingFolders.value[currentFolderID.value]);
const currentFolderError = computed(() => folderErrors.value[currentFolderID.value] ?? "");

function quarkToShareItem(item: FileItem, favorite: QuarkFavoriteEntry): GuangyaShareItem {
  return {
    id: String(item.id),
    parent_id: favorite.folder_id,
    name: item.name,
    is_dir: item.is_dir,
    size: item.size,
    mod_time: item.mod_time,
    file_type: 0,
    kind: ingestKindFromFile(item),
    path: `/${favorite.folder_name}/${item.name}`,
    depth: 1,
  };
}

const quarkMappedItems = computed(() => {
  const favorite = activeQuarkFavorite.value;
  if (!favorite) return [];
  return quarkSourceItems.value.map((item) => quarkToShareItem(item, favorite));
});

// #region buei:quark ingest local dir
const quarkLocalMappedItems = computed(() => {
  const favorite = activeQuarkFavorite.value;
  if (!favorite) return [];
  return quarkLocalItems.value.map((item) => ({
    id: item.path,
    parent_id: favorite.folder_id,
    name: item.name,
    is_dir: item.is_dir,
    size: item.size,
    mod_time: item.mod_time ? new Date(item.mod_time * 1000).toISOString() : "",
    file_type: 0,
    kind: item.is_dir
      ? ("folder" as GuangyaShareKind)
      : ingestKindFromFile({ id: item.path, name: item.name, size: item.size, is_dir: false }),
    path: `${quarkLocalDir.value}/${item.name}`,
    depth: 1,
  })) as GuangyaShareItem[];
});
// 当前夸克收藏是否处于本地目录模式（本地目录与网盘目录二选一，由收藏自身决定）。
const quarkInLocalMode = computed(() => provider.value === "quark" && !!quarkLocalDir.value);
// 实际生效的「秒传到光鸭」：本地目录模式固定为开启且不可关闭。
const quarkFlashOn = computed(() => flashToGuangya.value || quarkInLocalMode.value);
// #endregion buei:quark ingest local dir

const sourceItems = computed(() =>
  provider.value === "quark"
    ? quarkInLocalMode.value
      ? quarkLocalMappedItems.value
      : quarkMappedItems.value
    : currentItems.value,
);
const sourceLoading = computed(() =>
  provider.value === "quark"
    ? quarkInLocalMode.value
      ? quarkLocalLoading.value
      : quarkSourceLoading.value
    : currentFolderLoading.value,
);
const sourceError = computed(() =>
  provider.value === "quark"
    ? quarkInLocalMode.value
      ? quarkLocalError.value
      : quarkSourceError.value
    : currentFolderError.value,
);
const hasSource = computed(() =>
  provider.value === "quark"
    ? !!activeQuarkFavorite.value
    : !!result.value && !result.value.need_password,
);
// #region buei:ingest custom title
// 收藏标题优先：用户手写过标题（或改名后的收藏）在浏览区顶部也显示同一个名字。
const activeFavoriteTitle = computed(() => {
  if (provider.value === "quark") return "";
  const key = activeFavoriteKey.value;
  if (!key?.startsWith("g:")) return "";
  const id = Number(key.slice(2));
  return savedLinks.value.find((item) => item.id === id)?.title?.trim() || "";
});
// #endregion buei:ingest custom title

const sourceTitle = computed(() =>
  provider.value === "quark"
    ? activeQuarkFavorite.value?.title ||
      (quarkInLocalMode.value
        ? localDirBaseName(quarkLocalDir.value)
        : activeQuarkFavorite.value?.folder_name) ||
      "收藏文件夹"
    : activeFavoriteTitle.value || result.value?.title || "分享文件",
);
const sourceSubtitle = computed(() =>
  provider.value === "quark"
    ? `夸克 · ${activeQuarkFavorite.value?.accountName || "未选择账号"}${
        quarkInLocalMode.value ? " · 本地目录" : ""
      }`
    : result.value?.owner || "光鸭",
);
// #region buei:guangya magnet ingest
// 当前打开的光鸭收藏是否为磁力；磁力收藏固定离线账号，保存位置只能选该账号。
const currentMagnetAccountID = computed(() => {
  if (provider.value !== "guangya") return 0;
  const key = activeFavoriteKey.value;
  if (!key?.startsWith("g:")) return 0;
  const id = Number(key.slice(2));
  const link = savedLinks.value.find((item) => item.id === id);
  return link && link.share_id?.startsWith("magnet:") ? Number(link.magnet_account_id || 0) : 0;
});
// #endregion buei:guangya magnet ingest

// #region buei:quark-favorite-path
// 夸克收藏文件夹在账号内的路径：根目录 → 来自：分享 → 收藏文件夹。
const quarkFavoritePath = computed(() => {
  if (provider.value !== "quark") return "";
  // #region buei:quark ingest local dir
  if (quarkInLocalMode.value) return quarkLocalDir.value;
  // #endregion buei:quark ingest local dir
  const name = String(activeQuarkFavorite.value?.folder_name || "").trim();
  // 根目录直接用「/」表示，不再写「全部文件」。
  const parts = ["来自：分享", name].filter(Boolean);
  return parts.length ? `/${parts.join("/")}` : "/";
});
// #endregion buei:quark-favorite-path

// 当前收藏的原始链接，标题旁提供新窗口快捷跳转。
const activeFavoriteLink = computed(() => {
  if (provider.value === "quark") {
    return activeQuarkFavorite.value?.link?.trim() || "";
  }
  const key = activeFavoriteKey.value;
  if (!key?.startsWith("g:")) return "";
  const id = Number(key.slice(2));
  const link = savedLinks.value.find((item) => item.id === id);
  if (!link) return "";
  return (link.url || (link.share_id ? `https://www.guangyapan.com/s/${link.share_id}` : "")).trim();
});

const unifiedFavorites = computed<UnifiedFavorite[]>(() => {
  const list: UnifiedFavorite[] = [
    ...savedLinks.value.map((link) => ({
      key: `g:${link.id}`,
      // 迅雷分享与光鸭分享存在同一张表里，靠 share_id 前缀区分。
      provider: link.share_id?.startsWith("xunlei:") ? ("xunlei" as const) : ("guangya" as const),
      id: link.id,
      title: link.title || link.share_id || "未命名分享",
      subtitle: link.share_id?.startsWith("xunlei:")
        ? `迅雷 · ${formatTimeShort(link.last_used_at) || "刚刚"}`
        : `${link.owner || "光鸭"} · ${formatTimeShort(link.last_used_at) || "刚刚"}`,
      link: link.url || link.share_id,
      createdAt: link.created_at || link.updated_at,
      accountName: "",
    })),
    ...quarkFavorites.value.map((favorite) => ({
      key: `q:${favorite.id}`,
      provider: "quark" as const,
      id: favorite.id,
      // buei:quark ingest local dir —— 本地目录模式没有链接/收藏文件夹，用目录名兜底。
      title: favorite.title || favorite.folder_name || localDirBaseName(favorite.local_dir) || "未命名文件夹",
      subtitle: `${favorite.accountName} · ${favorite.link}`,
      link: favorite.link,
      createdAt: favorite.created_at || favorite.updated_at || "",
      accountName: favorite.accountName,
    })),
  ];
  // 按添加时间固定排序；使用收藏 ID 兜底，避免时间相同或缺失时顺序漂移。
  return list.sort((a, b) => {
    const createdDiff = (Date.parse(a.createdAt) || 0) - (Date.parse(b.createdAt) || 0);
    if (createdDiff !== 0) return createdDiff;
    if (a.provider !== b.provider) return a.provider.localeCompare(b.provider);
    return a.id - b.id;
  });
});

// #region buei:ingest favorite group
// 收藏按手写标题归类：标题相同（非空）合并成一行，点开默认用最新添加的那个，
// 组内其它收藏以顶部 tab 切换；每个收藏各自的保存位置 / 重命名 / 联动设置互不影响。
type FavoriteGroup = { key: string; title: string; favorites: UnifiedFavorite[] };

// #region buei:quark ingest local dir
// 本地目录的末段目录名，用作没有标题/收藏文件夹名时的兜底显示。
function localDirBaseName(dir?: string) {
  const parts = String(dir || "")
    .trim()
    .split(/[\\/]/)
    .filter(Boolean);
  return parts[parts.length - 1] || "";
}
// #endregion buei:quark ingest local dir

function favoriteCreatedAt(favorite: UnifiedFavorite) {
  return Date.parse(favorite.createdAt) || 0;
}

const favoriteGroups = computed<FavoriteGroup[]>(() => {
  const groups = new Map<string, FavoriteGroup>();
  const list: FavoriteGroup[] = [];
  for (const favorite of unifiedFavorites.value) {
    const title = (favorite.title || "").trim();
    // 空白标题不参与归类，各自单独占一行。
    if (!title) {
      list.push({ key: `solo:${favorite.key}`, title: favorite.title, favorites: [favorite] });
      continue;
    }
    const existed = groups.get(title);
    if (existed) {
      existed.favorites.push(favorite);
      continue;
    }
    const group: FavoriteGroup = { key: `title:${title}`, title, favorites: [favorite] };
    groups.set(title, group);
    list.push(group);
  }
  // 组内按添加时间倒序，第一个就是最新添加的收藏。
  for (const group of list) {
    if (group.favorites.length > 1) group.favorites.sort((a, b) => favoriteCreatedAt(b) - favoriteCreatedAt(a));
  }
  return list;
});

const activeFavorite = computed(
  () => unifiedFavorites.value.find((favorite) => favorite.key === activeFavoriteKey.value) ?? null,
);

// 当前收藏所在的组（≥2 个收藏时才需要顶部 tab）。
const activeFavoriteGroup = computed<UnifiedFavorite[]>(() => {
  const active = activeFavorite.value;
  if (!active) return [];
  const title = (active.title || "").trim();
  if (!title) return [];
  const group = favoriteGroups.value.find((item) => item.title === title);
  if (!group || group.favorites.length < 2) return [];
  // tab 从左到右按添加时间升序，最新添加的在最后。
  return [...group.favorites].sort((a, b) => favoriteCreatedAt(a) - favoriteCreatedAt(b));
});

function providerLabel(provider: UnifiedFavorite["provider"]) {
  if (provider === "quark") return "夸克";
  if (provider === "xunlei") return "迅雷";
  return "光鸭";
}

function isFavoriteGroupActive(group: FavoriteGroup) {
  return group.favorites.some((favorite) => favorite.key === activeFavoriteKey.value);
}

// 组内「当前这个」：已选中项优先，否则用最新添加的那个（列表默认点击目标）。
function favoriteGroupTarget(group: FavoriteGroup) {
  return group.favorites.find((favorite) => favorite.key === activeFavoriteKey.value) ?? group.favorites[0];
}

function openFavoriteGroup(group: FavoriteGroup) {
  const target = group.favorites[0];
  if (target) void selectFavorite(target);
}

function editFavoriteGroup(group: FavoriteGroup) {
  const target = favoriteGroupTarget(group);
  if (target) openEditFavorite(target);
}
// #endregion buei:ingest favorite group

const favoritesLoading = computed(() => savedLoading.value || quarkFavoritesLoading.value);
const favoritesError = computed(() => savedError.value || quarkFavoritesError.value);
const favoriteDetectedProvider = computed(() => detectShareLinkProvider(favoriteLink.value));
// buei 定制：磁力链接走光鸭离线下载解析，收藏后与光鸭分享同一入库流程。
const favoriteIsMagnet = computed(() => !favoriteEditing.value && isMagnetLink(favoriteLink.value));
// 多个启用光鸭账号时由用户选择磁力离线执行账号。
const favoriteMagnetAccountId = ref<number | null>(null);
// 磁力解析进行中：显示等待提示与已用时间，让用户知道任务在跑。
const favoriteMagnetWaiting = ref(false);
const favoriteMagnetWaitSeconds = ref(0);
let favoriteMagnetWaitTimer: ReturnType<typeof setInterval> | null = null;

function startMagnetWaitHint() {
  stopMagnetWaitHint();
  favoriteMagnetWaiting.value = true;
  favoriteMagnetWaitSeconds.value = 0;
  favoriteMagnetWaitTimer = setInterval(() => {
    favoriteMagnetWaitSeconds.value += 1;
  }, 1000);
}

function stopMagnetWaitHint() {
  if (favoriteMagnetWaitTimer) {
    clearInterval(favoriteMagnetWaitTimer);
    favoriteMagnetWaitTimer = null;
  }
  favoriteMagnetWaiting.value = false;
}
const favoriteMagnetAccountOptions = computed(() =>
  guangyaAccounts.value.map((account) => ({ value: account.id, label: account.name })),
);
const showFavoriteMagnetAccount = computed(
  () => favoriteIsMagnet.value && favoriteMagnetAccountOptions.value.length > 1,
);
// 添加收藏时只识别光鸭；其余链接一律归入手动选择的云盘，不校验域名。
const showFavoriteProviderSelect = computed(
  () =>
    !favoriteEditing.value &&
    !favoriteIsMagnet.value &&
    // 迅雷分享已确定目标云盘（光鸭），不再显示云盘下拉。
    !favoriteIsXunlei.value &&
    favoriteDetectedProvider.value !== "guangya",
);
const favoriteProvider = computed<Provider>(() => {
  if (favoriteEditing.value) return favoriteEditing.value.provider;
  // #region buei:xunlei-share-flash
  if (favoriteIsXunlei.value) return "xunlei";
  // #endregion buei:xunlei-share-flash
  if (favoriteIsMagnet.value) return "guangya";
  return favoriteDetectedProvider.value === "guangya" ? "guangya" : favoriteProviderManual.value;
});
// #region buei:ingest custom title
// 标题对所有收藏都可用：夸克收藏的标题存独立字段，不改收藏文件夹名。
const showFavoriteTitleField = computed(() => true);
// #endregion buei:ingest custom title

const selectedIds = ref<Set<string>>(new Set());
const selectedMap = ref<Map<string, GuangyaShareItem>>(new Map());
// Shift 连选的锚点：记录上一次点击在当前页中的位置。
const anchorIndex = ref(-1);
const keyword = ref("");
const sortKey = ref<SortKey | null>("name");
const sortDir = ref<"asc" | "desc">("asc");
const page = ref(1);
const pageSize = 100;

const destination = ref<DestinationBase>({ accountId: 0, accountName: "", parentId: "", path: "", dirs: [] });
// #region buei:quark ingest flash to guangya
// 秒传到光鸭：仅夸克收藏可用，默认关闭；打开后保存位置改为光鸭账号内的目录。
const flashToGuangya = ref(false);
// 已下载到服务器临时目录的源文件（秒传未命中时保留，下一次入库无需重新下载）。
const quarkStagedFiles = ref<Map<string, QuarkIngestStagedFile>>(new Map());
// #endregion buei:quark ingest flash to guangya
const folderTitle = ref("");
const isSeries = ref(true);
const season = ref(1);
// 联动动作：生成 STRM 后可选刮削元数据与 Emby 刷库。
const autoStrm = ref(true);
const autoScrape = ref(true);
const scrapeTaskId = ref<number | null>(null);
const scrapeTasks = ref<StrmTask[]>([]);
const scrapeTasksLoading = ref(false);
const scrapeTasksError = ref("");
// 刮削元数据的实时进度（后端只保留一份刮削进度快照）。
const scrapeProgress = ref<StrmScrapeProgress | null>(null);
// 联动动作 3：Emby 刷库。
const embyRefresh = ref(true);
const embyConfigId = ref("");
// #region buei:ingest emby library default
// 默认按媒体库扫描（媒体库加载完成后自动选中第一项）。
const embyMode = ref<"global" | "library">("library");
// #endregion buei:ingest emby library default
const embyLibraryId = ref("");
const embyConfigs = ref<EmbyConfig[]>([]);
const embyLibraries = ref<EmbyLibrary[]>([]);
const embyConfigsLoading = ref(false);
const embyConfigsLoaded = ref(false);
const embyLibrariesLoading = ref(false);
const embyError = ref("");
// 恢复预设时不要触发配置/范围的 watch 清空已保存的媒体库。
let restoringEmby = false;
let scrapePollTimer: number | undefined;
let scrapeWatchId = 0;
let scrapePollDeadline = 0;
const pickerOpen = ref(false);
const transferring = ref(false);
const discarding = ref(false);

// 重命名规则：prefix=加 U- 前缀，episode=补 SxxEnn，replace=正则替换。
const SEASON_EPISODE_RE = /S\d+E\d+/i;
const renamePrefixOn = ref(false);
const renamePrefixTouched = ref(false);
const renameEpisodeOn = ref(false);
const renameEpisodeTouched = ref(false);
const renameReplaceOn = ref(false);
// 替换文本支持多条规则，按顺序执行。
type RenameReplaceRule = { find: string; replaceWith: string };
const renameReplaceRules = ref<RenameReplaceRule[]>([{ find: "", replaceWith: "" }]);
const renameStartEpisode = ref(1);
// #region buei:ingest episode autofill
// 目标文件夹现有内容（由「目标文件夹浏览」组件加载后回传），用于自动推断起始集数。
const targetFiles = ref<FileItem[]>([]);
const TARGET_EPISODE_RE = /S\d+E(\d+)/i;

// 目标文件夹里已有文件的最大集数；没有 SxxEnn 时返回 0。
function maxTargetEpisodeNumber(items: FileItem[]) {
  let max = 0;
  for (const item of items) {
    if (item.is_dir) continue;
    const match = item.name.match(TARGET_EPISODE_RE);
    if (!match) continue;
    const number = Number(match[1]);
    if (Number.isFinite(number) && number > max) max = number;
  }
  return max;
}

// 勾选「补季数集数」时按目标文件夹已有集数接续；目标文件夹没有可识别集数时保持原值。
function syncStartEpisodeFromTarget() {
  if (!renameEpisodeActive.value) return;
  const max = maxTargetEpisodeNumber(targetFiles.value);
  if (max <= 0) return;
  renameStartEpisode.value = max + 1;
}

function onTargetFilesLoaded(items: FileItem[]) {
  targetFiles.value = items;
  syncStartEpisodeFromTarget();
}
// #endregion buei:ingest episode autofill

// TMDB 匹配：复用系统「目录整理」里的 TMDB 设置。
const tmdbResults = ref<MediaOrganizeTmdbSearchHit[]>([]);
const tmdbLoading = ref(false);
const tmdbError = ref("");
const tmdbSearched = ref(false);
let tmdbSearchSeq = 0;
const transferConfirmOpen = ref(false);
const pendingTransfer = ref<PendingTransfer | null>(null);
// 入库完成后的结果直接展示在同一个确认弹窗里。
const transferDone = ref(false);
const targetFilesRefreshKey = ref(0);
// #region buei:quark ingest flash to guangya
// 弹窗里每个文件一行下载进度（key 为夸克文件 id），以及取消状态。
const transferFiles = ref<Record<string, QuarkIngestProgressFile>>({});
const ingestCanceling = ref(false);
// #region buei:xunlei-share-flash
// 迅雷收藏改为「秒传 JSON」模式：收藏里保存浏览器脚本导出的 JSON，打开时据此渲染文件列表。
const xunleiFlashJSON = ref("");
// 编辑收藏弹窗里的 JSON 输入框。
const xunleiFlashJSONInput = ref("");
// 没有 JSON / JSON 无效时表格区的提示。
const xunleiFlashJSONError = ref("");

// 迅雷分享解析结果（扁平文件列表，带 gcid / size，入库时直接秒传）。
const xunleiFiles = ref<XunleiShareFile[]>([]);
// 用户手动改过标题后，异步回来的预设不再覆盖它。
const xunleiTitleTouched = ref(false);
// 收藏是否手写过标题：手写过时「目标文件夹」不再跟着收藏标题走。
const xunleiCustomTitle = ref(false);
const favoriteIsXunlei = computed(
  () => favoriteDetectedProvider.value === "xunlei" || favoriteEditing.value?.provider === "xunlei",
);
// 补填 JSON 时记住原收藏，保存时复用而不是新建。
const xunleiPendingFavorite = ref<GuangyaShareSavedLink | null>(null);
// #endregion buei:xunlei-share-flash
// 有文件未命中秒传（含部分成功），可改用「普传后入库」。
const flashMissed = ref(false);
// #endregion buei:quark ingest flash to guangya
const transferResult = ref({
  renamed: 0,
  renameSkipped: 0,
  // #region buei:quark ingest normal upload fallback
  missed: 0,
  uploaded: 0,
  // #endregion buei:quark ingest normal upload fallback
  strmGenerated: 0,
  strmMatched: false,
  strmError: "",
  scrapeStarted: false,
  scrapeError: "",
  embyRefreshed: false,
  embyScheduled: false,
  embyError: "",
});

const scrapeAvailable = computed(() => scrapeTasks.value.length > 0);

const embyAvailable = computed(() => embyConfigs.value.length > 0);
const embyConfigOptions = computed(() =>
  embyConfigs.value.map((config) => ({
    value: config.id,
    label: config.name || config.emby_url || "未命名配置",
  })),
);
const embyLibraryOptions = computed(() =>
  embyLibraries.value.map((library) => ({ value: library.id, label: library.name || library.id })),
);
const embyModeOptions = [
  { value: "global", label: "全局扫描" },
  { value: "library", label: "指定媒体库扫描" },
];
// 未配置 Emby、未选配置，或库扫描模式未选媒体库时不刷库。
const embyEffective = computed(
  () =>
    embyRefresh.value &&
    embyAvailable.value &&
    !!embyConfigId.value &&
    (embyMode.value !== "library" || !!embyLibraryId.value),
);

function ensureEmbyConfig() {
  // 配置列表还没加载时保留已保存的配置，等加载完成再兜底。
  if (!embyConfigsLoaded.value) return;
  const current = embyConfigId.value;
  if (current && embyConfigs.value.some((config) => config.id === current)) return;
  embyConfigId.value = embyConfigs.value[0]?.id || "";
}

async function loadEmbyConfigs() {
  if (embyConfigsLoading.value) return;
  embyConfigsLoading.value = true;
  embyError.value = "";
  try {
    const state = await fetchEmbyConfigs();
    embyConfigs.value = Array.isArray(state?.items) ? state.items : [];
    embyConfigsLoaded.value = true;
    ensureEmbyConfig();
    if (embyMode.value === "library") void loadEmbyLibraries();
  } catch (error) {
    embyConfigs.value = [];
    embyConfigsLoaded.value = true;
    embyError.value = getApiErrorMessage(error, "加载 Emby/Jellyfin 配置失败");
  } finally {
    embyConfigsLoading.value = false;
  }
}

async function loadEmbyLibraries() {
  if (embyLibrariesLoading.value) return;
  const configId = embyConfigId.value;
  if (!configId) {
    embyLibraries.value = [];
    embyLibraryId.value = "";
    return;
  }
  embyLibrariesLoading.value = true;
  embyError.value = "";
  try {
    const list = await fetchEmbyLibraries(configId);
    if (embyConfigId.value !== configId) return;
    embyLibraries.value = Array.isArray(list) ? list : [];
    if (!embyLibraries.value.some((library) => library.id === embyLibraryId.value)) {
      embyLibraryId.value = embyLibraries.value[0]?.id || "";
    }
  } catch (error) {
    embyLibraries.value = [];
    embyLibraryId.value = "";
    embyError.value = getApiErrorMessage(error, "加载 Emby/Jellyfin 媒体库失败");
  } finally {
    embyLibrariesLoading.value = false;
  }
}

watch(embyConfigId, () => {
  if (restoringEmby) return;
  embyLibraries.value = [];
  embyLibraryId.value = "";
  if (embyMode.value === "library") void loadEmbyLibraries();
});

watch(embyMode, (mode) => {
  if (restoringEmby) return;
  if (mode === "library") {
    void loadEmbyLibraries();
  } else {
    embyLibraries.value = [];
    embyLibraryId.value = "";
  }
});

function stopScrapePolling() {
  if (scrapePollTimer !== undefined) {
    window.clearTimeout(scrapePollTimer);
    scrapePollTimer = undefined;
  }
}

// 轮询刮削进度；只关心本次触发的 STRM 任务，完成后保留最终结果用于展示。
async function pollScrapeProgress(taskId: number) {
  stopScrapePolling();
  if (!taskId || scrapeWatchId !== taskId) return;
  try {
    const progress = await fetchStrmScrapeProgress();
    if (scrapeWatchId !== taskId) return;
    if (Number(progress.strm_task_id) === taskId) {
      scrapeProgress.value = progress;
      if (!progress.running) {
        scrapeWatchId = 0;
        return;
      }
    }
  } catch {
    // 进度只是辅助展示，失败后继续重试。
  }
  if (scrapeWatchId !== taskId) return;
  if (Date.now() > scrapePollDeadline) {
    scrapeWatchId = 0;
    return;
  }
  scrapePollTimer = window.setTimeout(() => void pollScrapeProgress(taskId), 2000);
}

function watchScrapeProgress(taskId: number) {
  if (!taskId) return;
  scrapeWatchId = taskId;
  scrapePollDeadline = Date.now() + 30 * 60 * 1000;
  void pollScrapeProgress(taskId);
}

const scrapeStatus = computed(() => {
  const progress = scrapeProgress.value;
  const taskId = Number(scrapeTaskId.value || 0);
  if (!progress || !taskId || Number(progress.strm_task_id) !== taskId) return null;
  const total = Number(progress.total || 0);
  const done = Number(progress.done || 0);
  if (progress.running) {
    const percent = total > 0 ? Math.min(100, Math.round((done * 100) / total)) : 0;
    return {
      running: true,
      failed: false,
      percent,
      text: total > 0 ? `刮削中 ${done}/${total}` : "刮削准备中…",
      message: progress.message || "",
    };
  }
  if (progress.error) {
    return { running: false, failed: true, percent: 100, text: `刮削失败：${progress.error}`, message: "" };
  }
  const parts: string[] = [];
  const success = Math.max(0, done - Number(progress.skipped || 0) - Number(progress.failed || 0));
  if (success) parts.push(`成功 ${success}`);
  if (progress.skipped) parts.push(`跳过 ${progress.skipped}`);
  if (progress.failed) parts.push(`失败 ${progress.failed}`);
  return {
    running: false,
    failed: false,
    percent: 100,
    text: parts.length ? `刮削完成：${parts.join("，")}` : "刮削完成",
    message: "",
  };
});

const scrapeTaskValue = computed({
  get: () => (scrapeTaskId.value ? String(scrapeTaskId.value) : ""),
  set: (value: string | number | boolean) => {
    const text = String(value ?? "");
    scrapeTaskId.value = text ? Number(text) : null;
    // #region buei:ingest emby library auto match
    // 手动切换刮削任务时，按任务名称自动匹配媒体库。
    if (scrapeTaskId.value) void matchEmbyLibraryForTask(scrapeTaskId.value);
    // #endregion buei:ingest emby library auto match
  },
});

// #region buei:ingest emby library auto match
// 媒体库名称含「归档」时永不参与匹配；任务名称与媒体库名称互相包含即视为匹配，
// 多个命中时取名称最长的那个（更具体），避免「电影」抢过「电影动画」。
const EMBY_LIBRARY_ARCHIVE_KEYWORD = "归档";

async function matchEmbyLibraryForTask(taskId: number) {
  const task = scrapeTasks.value.find((item) => Number(item.id) === taskId);
  const name = (task?.name || "").trim();
  if (!name) return;
  if (!embyLibraries.value.length) {
    if (!embyConfigId.value) return;
    await loadEmbyLibraries();
  }
  const candidates = embyLibraries.value.filter((library) => {
    const libraryName = (library.name || "").trim();
    return libraryName.length >= 2 && !libraryName.includes(EMBY_LIBRARY_ARCHIVE_KEYWORD);
  });
  let best: EmbyLibrary | null = null;
  for (const library of candidates) {
    const libraryName = (library.name || "").trim();
    if (!name.includes(libraryName) && !libraryName.includes(name)) continue;
    if (!best || libraryName.length > (best.name || "").trim().length) best = library;
  }
  if (!best) return;
  embyLibraryId.value = best.id;
}
// #endregion buei:ingest emby library auto match

const scrapeTaskOptions = computed(() =>
  scrapeTasks.value.map((task) => ({
    value: String(task.id),
    label: task.name || `任务 #${task.id}`,
  })),
);

function ensureScrapeTask() {
  const current = scrapeTaskId.value;
  if (current && scrapeTasks.value.some((task) => Number(task.id) === current)) return;
  const first = scrapeTasks.value[0];
  scrapeTaskId.value = first ? Number(first.id) : null;
}

async function loadScrapeTasks() {
  if (scrapeTasksLoading.value) return;
  scrapeTasksLoading.value = true;
  scrapeTasksError.value = "";
  try {
    const list = await fetchStrmTasks();
    scrapeTasks.value = Array.isArray(list) ? list : [];
    ensureScrapeTask();
  } catch (error) {
    scrapeTasks.value = [];
    scrapeTasksError.value = getApiErrorMessage(error, "加载 STRM 任务失败");
  } finally {
    scrapeTasksLoading.value = false;
  }
}

// 生成 STRM 打开时，刮削元数据跟随打开（用户仍可再单独关闭）。
watch(autoStrm, (on) => {
  if (on) autoScrape.value = true;
});
// 入库阶段进度：由后端记录，前端轮询展示「入库中 → 重命名 → 生成 STRM」。
// #region buei:quark ingest flash to guangya
// 夸克入库多了「下载」「秒传」两个阶段，这里统一成超集。
type TransferPhase = GuangyaShareTransferPhase | "download" | "flash" | "upload";
const transferPhase = ref<TransferPhase>("");
// #endregion buei:quark ingest flash to guangya
let progressTimer: number | undefined;
let progressIdRef = "";

interface PendingTransfer {
  provider: Provider;
  target: string;
  count: number;
  renames: RenamePreviewRow[];
  files: {
    fileId: string;
    originalName: string;
    newName: string;
    isDir: boolean;
    // buei:quark ingest local dir
    localPath?: string;
  }[];
  browsePath: GuangyaShareBrowseCrumb[];
  renameReplace: {
    enabled: boolean;
    find: string;
    replaceWith: string;
    rules: { find: string; replaceWith: string }[];
  };
  autoStrm: boolean;
  autoScrape: boolean;
  scrapeTaskId: number;
  refreshEmby: boolean;
  embyConfigId: string;
  embyMode: "global" | "library";
  embyLibraryId: string;
  unchangedCount: number;
  segments: string[];
  base: DestinationBase;
  title: string;
  season: number;
  series: boolean;
  quarkFavoriteId?: number;
  quarkAccountId?: number;
  quarkSourceParentId?: string;
  quarkSourceFolderParentId?: string;
  quarkSourceFolderName?: string;
  // #region buei:quark ingest flash to guangya
  flashToGuangya?: boolean;
  flashAccountId?: number;
  // normalUpload: 跳过秒传，直接用已下载文件普通上传（秒传未命中后的「普传后入库」）。
  normalUpload?: boolean;
  // #region buei:quark ingest local dir
  // useLocalDir: 直接用本地目录里已下载好的文件入库，跳过下载步骤。
  useLocalDir?: boolean;
  localDir?: string;
  // #endregion buei:quark ingest local dir
  // #endregion buei:quark ingest flash to guangya
}

const quickKinds: { key: GuangyaShareKind; label: string; icon: string }[] = [
  { key: "video", label: "视频", icon: "film" },
  { key: "image", label: "图片", icon: "image" },
  { key: "subtitle", label: "字幕", icon: "closed-captioning-regular" },
  { key: "document", label: "文档", icon: "file-lines" },
  { key: "other", label: "其他", icon: "file" },
];

function isQuickKind(item: GuangyaShareItem, kind: GuangyaShareKind) {
  if (item.is_dir) return false;
  if (kind === "other") return !QUICK_FILE_KINDS.has(item.kind);
  return item.kind === kind;
}

// 当前目录是否已被上层选中的文件夹覆盖；覆盖后子项默认“已包含”，不允许再单独勾选。
const ancestorSelected = computed(
  () =>
    provider.value === "guangya" &&
    pathStack.value.slice(1).some((crumb) => selectedIds.value.has(crumb.id)),
);

function scrollCrumbsToEnd() {
  void nextTick(() => {
    const el = crumbListRef.value;
    if (el) el.scrollLeft = el.scrollWidth;
  });
}

function setFolderLoading(id: string, loading: boolean) {
  const next = { ...loadingFolders.value };
  if (loading) next[id] = true;
  else delete next[id];
  loadingFolders.value = next;
}

function setFolderError(id: string, message: string) {
  const next = { ...folderErrors.value };
  if (message) next[id] = message;
  else delete next[id];
  folderErrors.value = next;
}

function addSelection(item: GuangyaShareItem, ids: Set<string>, map: Map<string, GuangyaShareItem>) {
  ids.add(item.id);
  map.set(item.id, item);
  if (!item.is_dir) return;
  const prefix = item.path.endsWith("/") ? item.path : `${item.path}/`;
  for (const [id, selected] of [...map]) {
    if (id !== item.id && selected.path.startsWith(prefix)) {
      ids.delete(id);
      map.delete(id);
    }
  }
}

function isAllSelected(list: GuangyaShareItem[]) {
  const selectable = list.filter((item) => !item.is_dir && !isProcessed(item));
  return selectable.length > 0 && selectable.every((item) => selectedIds.value.has(item.id));
}

function selectRange(endIndex: number) {
  const anchor = anchorIndex.value;
  const list = sortedItems.value;
  if (anchor < 0 || anchor >= list.length || endIndex < 0 || endIndex >= list.length) return false;
  const start = Math.min(anchor, endIndex);
  const end = Math.max(anchor, endIndex);
  const nextIds = new Set(selectedIds.value);
  const nextMap = new Map(selectedMap.value);
  for (let index = start; index <= end; index++) {
    const item = list[index];
    if (item.is_dir || isProcessed(item)) continue;
    addSelection(item, nextIds, nextMap);
  }
  selectedIds.value = nextIds;
  selectedMap.value = nextMap;
  return true;
}

function toggleSelect(item: GuangyaShareItem, event?: MouseEvent, fromCheckbox = false) {
  if (ancestorSelected.value) return;
  // 文件夹不可选中：点击文件夹只会进入内部。
  if (item.is_dir) return;
  // 已入库文件只允许通过复选框重新选中，点击整行不触发。
  if (isProcessed(item) && !fromCheckbox) return;
  const index = sortedItems.value.findIndex((entry) => entry.id === item.id);
  // Shift + 点击：从上次点击处连选到当前位置，锚点保持不变便于继续扩展。
  if (event?.shiftKey && selectRange(index)) return;
  const nextIds = new Set(selectedIds.value);
  const nextMap = new Map(selectedMap.value);
  if (nextIds.has(item.id)) {
    nextIds.delete(item.id);
    nextMap.delete(item.id);
  } else {
    addSelection(item, nextIds, nextMap);
  }
  selectedIds.value = nextIds;
  selectedMap.value = nextMap;
  anchorIndex.value = index;
}

const kindCounts = computed(() => {
  const counts: Record<string, number> = {};
  // 搜索时跟随可见列表统计，避免关键词过滤后数量还是整目录的。
  for (const item of sourceItems.value) {
    if (keyword.value.trim() && !item.name.toLowerCase().includes(keyword.value.trim().toLowerCase())) continue;
    if (item.is_dir || isProcessed(item)) continue;
    if (QUICK_FILE_KINDS.has(item.kind)) counts[item.kind] = (counts[item.kind] ?? 0) + 1;
    else counts.other = (counts.other ?? 0) + 1;
  }
  return counts;
});

function quickSelect(kind: GuangyaShareKind) {
  if (ancestorSelected.value) {
    toast.info("当前目录已包含在所选文件夹中");
    return;
  }
  // 搜索时只在搜索结果里批量勾选。
  const candidates = filteredItems.value.filter((item) => !isProcessed(item) && isQuickKind(item, kind));
  if (!candidates.length) {
    toast.info(
      keyword.value.trim()
        ? `搜索结果里没有${kindLabels[kind]}文件`
        : `当前目录没有${kindLabels[kind]}文件`,
    );
    return;
  }
  const remove = isAllSelected(candidates);
  const nextIds = new Set(selectedIds.value);
  const nextMap = new Map(selectedMap.value);
  for (const item of candidates) {
    if (remove) {
      nextIds.delete(item.id);
      nextMap.delete(item.id);
    } else {
      addSelection(item, nextIds, nextMap);
    }
  }
  selectedIds.value = nextIds;
  selectedMap.value = nextMap;
}

function selectAllCurrent() {
  if (ancestorSelected.value) return;
  // 全选作用于当前可见列表（搜索中即搜索结果），不是整个目录。
  const list = selectableCurrentItems.value;
  if (!list.length) return;
  const remove = isAllSelected(list);
  const nextIds = new Set(selectedIds.value);
  const nextMap = new Map(selectedMap.value);
  for (const item of list) {
    if (item.is_dir || isProcessed(item)) continue;
    if (remove) {
      nextIds.delete(item.id);
      nextMap.delete(item.id);
    } else {
      addSelection(item, nextIds, nextMap);
    }
  }
  selectedIds.value = nextIds;
  selectedMap.value = nextMap;
}

function clearSelection() {
  selectedIds.value = new Set();
  selectedMap.value = new Map();
  anchorIndex.value = -1;
}

const filteredItems = computed(() => {
  const query = keyword.value.trim().toLowerCase();
  if (!query) return sourceItems.value;
  return sourceItems.value.filter((item) => item.name.toLowerCase().includes(query));
});

// 分组顺序（自上而下）：普通文件 → 已入库 → 文件夹 → 已丢弃；组内再按选定字段排序。
const ITEM_GROUP = { normal: 0, transferred: 1, folder: 2, discarded: 3 } as const;

function itemGroup(item: GuangyaShareItem): number {
  const record = processedMap.value.get(item.id);
  if (record?.status === "discarded") return ITEM_GROUP.discarded;
  if (item.is_dir) return ITEM_GROUP.folder;
  if (record) return ITEM_GROUP.transferred;
  return ITEM_GROUP.normal;
}

const sortedItems = computed(() => {
  return [...filteredItems.value].sort((a, b) => {
    const groupDiff = itemGroup(a) - itemGroup(b);
    if (groupDiff !== 0) return groupDiff;
    if (!sortKey.value) return 0;
    const direction = sortDir.value === "asc" ? 1 : -1;
    let diff = 0;
    switch (sortKey.value) {
      case "time":
        diff = (Date.parse(a.mod_time ?? "") || 0) - (Date.parse(b.mod_time ?? "") || 0);
        break;
      case "size":
        diff = a.size - b.size;
        break;
      case "kind":
        diff = a.kind.localeCompare(b.kind);
        break;
      default:
        diff = a.name.localeCompare(b.name, "zh-CN", { numeric: true, sensitivity: "base" });
    }
    if (diff === 0) diff = a.name.localeCompare(b.name, "zh-CN", { numeric: true });
    return diff * direction;
  });
});

const totalPages = computed(() => Math.max(1, Math.ceil(sortedItems.value.length / pageSize)));
const pageItems = computed(() => sortedItems.value.slice((page.value - 1) * pageSize, page.value * pageSize));

watch([keyword, sortKey, sortDir, currentFolderID], () => {
  page.value = 1;
  anchorIndex.value = -1;
});
watch(totalPages, (total) => {
  if (page.value > total) page.value = total;
});

const selectedItems = computed(() => [...selectedMap.value.values()]);
const selectedFiles = computed(() => selectedItems.value.filter((item) => !item.is_dir));
const selectedFileCount = computed(() => selectedFiles.value.length);

// 表头复选框：只统计「当前可见列表」里可批量选择的文件（文件夹不可选中，已入库文件需单独勾选）。
// 用 sortedItems（已按关键词过滤 + 排序）而不是 sourceItems，搜索后全选只选搜索结果。
const selectableCurrentItems = computed(() =>
  sortedItems.value.filter((item) => !item.is_dir && !isProcessed(item)),
);
const allCurrentSelected = computed(
  () =>
    selectableCurrentItems.value.length > 0 &&
    selectableCurrentItems.value.every((item) => selectedIds.value.has(item.id)),
);
const someCurrentSelected = computed(() =>
  selectableCurrentItems.value.some((item) => selectedIds.value.has(item.id)),
);

// 已入库文件：按 file_id 置灰，并显示持久化的新名称。
const processedMap = computed(() => {
  const map = new Map<string, GuangyaShareTransferredFile>();
  for (const file of result.value?.transferred_files ?? []) {
    if (file?.file_id) map.set(file.file_id, file);
  }
  return map;
});

function isProcessed(item: GuangyaShareItem) {
  return !item.is_dir && processedMap.value.has(item.id);
}

function processedStatus(item: GuangyaShareItem) {
  return processedMap.value.get(item.id)?.status === "discarded" ? "discarded" : "transferred";
}

function processedNewName(item: GuangyaShareItem) {
  const record = processedMap.value.get(item.id);
  if (!record) return "";
  return record.new_name && record.new_name !== item.name ? record.new_name : "";
}
const selectedFileSize = computed(() =>
  selectedItems.value.reduce((sum, item) => sum + (item.is_dir ? 0 : item.size), 0),
);

const destinationDisplay = computed(() => {
  if (!destination.value.accountId) return "";
  const path = destination.value.path && destination.value.path !== "/" ? destination.value.path : "/";
  return `${destination.value.accountName} ${path}`;
});

// 目录选择器的入参走 computed，避免模板里直接对 ref 做深层属性访问。
const pickerAccountId = computed(() => destination.value?.accountId || null);
const pickerInitialPath = computed(() => destination.value?.path || "/");
const pickerAccounts = computed(() => {
  if (provider.value === "quark") {
    // #region buei:quark ingest flash to guangya
    if (quarkFlashOn.value) return guangyaAccounts.value;
    // #endregion buei:quark ingest flash to guangya
    const accountId = activeQuarkFavorite.value?.account_id;
    return quarkAccounts.value.filter((account) => account.id === accountId);
  }
  // #region buei:xunlei-share-flash
  // 迅雷分享入库到光鸭：保存位置只能选光鸭账号。
  if (provider.value === "xunlei") return guangyaAccounts.value;
  // #endregion buei:xunlei-share-flash
  // #region buei:guangya magnet ingest
  // 磁力收藏固定离线账号：保存位置只能选该账号下的目录。
  if (currentMagnetAccountID.value > 0) {
    return guangyaAccounts.value.filter((account) => account.id === currentMagnetAccountID.value);
  }
  // #endregion buei:guangya magnet ingest
  return guangyaAccounts.value;
});
const pickerTitle = computed(() => {
  if (provider.value === "quark") {
    // #region buei:quark ingest flash to guangya
    if (quarkFlashOn.value) return "选择光鸭账号内的目录";
    // #endregion buei:quark ingest flash to guangya
    return "选择当前夸克账号内的目录";
  }
  return "选择入库目录";
});



function clampSeason(value: number) {
  if (String(value ?? "").trim() === "") return 1;
  const number = Number(value);
  if (!Number.isFinite(number)) return 1;
  return Math.max(0, Math.trunc(number));
}

function seasonFolderName(value: number) {
  return `Season ${String(clampSeason(value)).padStart(2, "0")}`;
}

// 分享标题常带全角括号，派生文件夹名时统一成半角，便于在媒体库里检索。
function toHalfWidthBrackets(value: string) {
  return value.replace(/（/g, "(").replace(/）/g, ")");
}

function sanitizeFolderName(value: string) {
  return String(value ?? "")
    .replace(/[\\/:*?"<>|]/g, " ")
    .replace(/[\x00-\x1f\x7f]/g, "")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, FOLDER_TITLE_MAX)
    .replace(/^\.+|\.+$/g, "")
    .trim();
}

function joinPath(base: string, segments: string[]) {
  const parts = [base, ...segments]
    .map((part) => String(part ?? "").replace(/^\/+|\/+$/g, ""))
    .filter(Boolean);
  return parts.length ? `/${parts.join("/")}` : "/";
}

const sanitizedFolderTitle = computed(() => sanitizeFolderName(folderTitle.value));
// #region buei:xunlei-share-flash
const xunleiJSONBlocked = computed(
  () => provider.value === "xunlei" && !!xunleiFlashJSONError.value && !xunleiFiles.value.length,
);
// #endregion buei:xunlei-share-flash
const seasonNumber = computed(() => clampSeason(season.value));

function stripTmdbTags(value: string) {
  return String(value ?? "")
    .replace(/\s*\{\s*tmdb\s*-\s*\d+\s*\}\s*/gi, " ")
    .replace(/\s+/g, " ")
    .trim();
}

function stripTrailingYear(value: string) {
  return String(value ?? "").replace(/\s*[（(]\s*\d{4}\s*[）)]\s*$/g, "").trim();
}

// TMDB 搜索名：取目标文件夹名，去掉末尾年份和 {tmdb-ID}。
const tmdbSearchTitle = computed(() => {
  let base = stripTmdbTags(sanitizedFolderTitle.value);
  let previous = "";
  while (base && base !== previous) {
    previous = base;
    base = stripTrailingYear(base);
  }
  return base;
});

const tmdbSelectedID = computed(() => {
  const match = sanitizedFolderTitle.value.match(/\{\s*tmdb\s*-\s*(\d+)\s*\}/i);
  return match?.[1] || "";
});

// #region buei:guangya-rename
// 前缀基名 U：剧集去掉“(年份)”与首尾空格；电影保留年份；两者都去掉 {tmdb-ID}。
const renamePrefixBase = computed(() => {
  let base = stripTmdbTags(sanitizedFolderTitle.value);
  if (isSeries.value) {
    base = base.replace(/\s*[（(]\s*\d{4}\s*[）)]\s*/g, " ").replace(/\s+/g, " ").trim();
  }
  return base;
});

function resetTmdbMatch() {
  tmdbSearchSeq += 1;
  tmdbResults.value = [];
  tmdbLoading.value = false;
  tmdbError.value = "";
  tmdbSearched.value = false;
}

function tmdbResultType(item: MediaOrganizeTmdbSearchHit): "movie" | "tv" {
  if (item.media_type === "movie") return "movie";
  if (item.media_type === "tv") return "tv";
  return isSeries.value ? "tv" : "movie";
}

function tmdbResultTypeLabel(item: MediaOrganizeTmdbSearchHit) {
  return tmdbResultType(item) === "tv" ? "剧集" : "电影";
}

function tmdbResultTitle(item: MediaOrganizeTmdbSearchHit) {
  return String(item.title || item.name || item.original_title || item.original_name || "未命名").trim();
}

function tmdbResultOriginal(item: MediaOrganizeTmdbSearchHit) {
  const title = tmdbResultTitle(item);
  const original = String(item.original_title || item.original_name || "").trim();
  return original && original.toLowerCase() !== title.toLowerCase() ? original : "";
}

function tmdbResultYear(item: MediaOrganizeTmdbSearchHit) {
  const type = tmdbResultType(item);
  const raw = type === "movie" ? item.release_date : item.first_air_date;
  const date = raw || item.release_date || item.first_air_date || "";
  return String(date).match(/^(\d{4})/)?.[1] || "";
}

function tmdbWebURL(item: MediaOrganizeTmdbSearchHit) {
  return `https://www.themoviedb.org/${tmdbResultType(item)}/${encodeURIComponent(String(item.id ?? ""))}`;
}

function isTmdbSelected(item: MediaOrganizeTmdbSearchHit) {
  return !!tmdbSelectedID.value && String(item.id ?? "") === tmdbSelectedID.value;
}

// 搜索结果按年份倒序；无年份的条目排在最后，同年保持接口原始顺序。
const sortedTmdbResults = computed(() =>
  [...tmdbResults.value].sort((a, b) => {
    const aYear = Number(tmdbResultYear(a)) || 0;
    const bYear = Number(tmdbResultYear(b)) || 0;
    return bYear - aYear;
  }),
);

async function searchTMDB() {
  const query = tmdbSearchTitle.value.trim();
  if (!query) {
    tmdbError.value = "请先填写目标文件夹";
    return;
  }
  if (tmdbLoading.value) return;
  const seq = ++tmdbSearchSeq;
  tmdbLoading.value = true;
  tmdbError.value = "";
  tmdbSearched.value = false;
  try {
    const results = await searchMediaOrganizeTmdb({
      query,
      media_type: isSeries.value ? "tv" : "movie",
    });
    if (seq !== tmdbSearchSeq) return;
    tmdbResults.value = results.filter(
      (item) => item && item.id !== undefined && item.id !== null && String(item.id).trim() !== "",
    );
    tmdbSearched.value = true;
  } catch (error) {
    if (seq !== tmdbSearchSeq) return;
    tmdbResults.value = [];
    const message = getApiErrorMessage(error, "TMDB 搜索失败");
    tmdbError.value = /TMDB API Key|未配置.*TMDB|TMDB.*未配置/i.test(message)
      ? "系统未配置 TMDB API Key，请先在「任务管理 / 目录整理」的 TMDB 设置中填写"
      : message;
  } finally {
    if (seq === tmdbSearchSeq) tmdbLoading.value = false;
  }
}

function selectTMDBResult(item: MediaOrganizeTmdbSearchHit) {
  const id = String(item.id ?? "").trim();
  if (!id) return;
  const base = tmdbResultTitle(item);
  if (!base || base === "未命名") {
    tmdbError.value = "该 TMDB 结果没有可用标题";
    return;
  }
  const year = tmdbResultYear(item);
  const suffix = `${year ? ` (${year})` : ""} {tmdb-${id}}`;
  const safeBase = base.slice(0, Math.max(1, FOLDER_TITLE_MAX - suffix.length)).trim();
  folderTitle.value = sanitizeFolderName(`${safeBase}${suffix}`);
  tmdbError.value = "";
}

watch(isSeries, resetTmdbMatch);

function splitFileName(name: string) {
  const index = name.lastIndexOf(".");
  if (index <= 0) return { stem: name, ext: "" };
  return { stem: name.slice(0, index), ext: name.slice(index) };
}

const PREFIX_CONNECTORS = [".", "-", "_", " "] as const;

// #region buei:ingest prefix connector
// 目标文件夹里已有文件名中出现次数最多的连接符；没有则回落到按当前文件名判断。
const targetPrefixConnector = computed(() => {
  const counts = new Map<string, number>();
  for (const item of targetFiles.value) {
    if (item.is_dir) continue;
    const { stem } = splitFileName(item.name);
    for (const char of stem) {
      if (!(PREFIX_CONNECTORS as readonly string[]).includes(char)) continue;
      counts.set(char, (counts.get(char) ?? 0) + 1);
    }
  }
  let best = "";
  let bestCount = 0;
  for (const char of PREFIX_CONNECTORS) {
    const count = counts.get(char) ?? 0;
    if (count > bestCount) {
      best = char;
      bestCount = count;
    }
  }
  return best;
});
// #endregion buei:ingest prefix connector

function detectPrefixConnector(stem: string) {
  // #region buei:ingest prefix connector
  const fromTarget = targetPrefixConnector.value;
  if (fromTarget) return fromTarget;
  // #endregion buei:ingest prefix connector
  // 沿用原文件名中最先出现的连接符；没有则使用短横线。
  const match = stem.match(/[.\-_ ]/);
  return match ? match[0] : "-";
}

function connectorAfterPrefix(base: string, prefix: string) {
  if (!base.startsWith(prefix)) return "";
  const first = base.slice(prefix.length, prefix.length + 1);
  return (PREFIX_CONNECTORS as readonly string[]).includes(first) ? first : "";
}

function pad2(value: number) {
  const number = Math.trunc(Number(value));
  if (!Number.isFinite(number)) return "00";
  return String(Math.max(0, number)).padStart(2, "0");
}

const renameStartEpisodeNumber = computed(() => {
  const number = Math.trunc(Number(renameStartEpisode.value));
  if (!Number.isFinite(number)) return 1;
  return Math.max(1, number);
});

// 序号按当前目录的表格顺序依次递增；跨目录选中的文件追加在末尾并按路径排序。
const orderedSelectedFiles = computed(() => {
  const files: GuangyaShareItem[] = [];
  const seen = new Set<string>();
  for (const item of sortedItems.value) {
    if (item.is_dir || !selectedIds.value.has(item.id)) continue;
    files.push(item);
    seen.add(item.id);
  }
  const rest = selectedItems.value
    .filter((item) => !item.is_dir && !seen.has(item.id))
    .sort(
      (a, b) =>
        a.path.localeCompare(b.path, "zh-CN", { numeric: true }) ||
        a.name.localeCompare(b.name, "zh-CN", { numeric: true }),
    );
  return [...files, ...rest];
});

const episodeIndexByID = computed(() => {
  const map = new Map<string, number>();
  orderedSelectedFiles.value.forEach((item, index) => map.set(item.id, index));
  return map;
});

const renameRuleErrors = computed(() =>
  renameReplaceRules.value.map((rule) => {
    if (!rule.find) return "";
    try {
      new RegExp(rule.find, "g");
      return "";
    } catch (error) {
      return error instanceof Error ? error.message : "正则表达式无效";
    }
  }),
);

const renameReplaceError = computed(() => {
  if (!renameReplaceOn.value) return "";
  return renameRuleErrors.value.find(Boolean) ?? "";
});

// 启用替换时需要至少填一条“查找”。
const renameReplaceReady = computed(
  () => renameReplaceOn.value && renameReplaceRules.value.some((rule) => !!rule.find),
);

const renameEpisodeActive = computed(() => renameEpisodeOn.value && isSeries.value);

// #region buei:ingest episode autofill
// 勾选「补季数集数」时立即按目标文件夹已有集数填一次起始集数。
watch(renameEpisodeActive, (active) => {
  if (active) syncStartEpisodeFromTarget();
});

// #endregion buei:ingest episode autofill

const renameActive = computed(
  () =>
    (renamePrefixOn.value && !!renamePrefixBase.value) ||
    renameEpisodeActive.value ||
    (renameReplaceReady.value && !renameReplaceError.value),
);

function renamedNameFor(item: GuangyaShareItem) {
  if (item.is_dir) return "";
  const { stem, ext } = splitFileName(item.name);
  let base = stem;
  const prefix = renamePrefixBase.value;
  if (renamePrefixOn.value && prefix && !base.startsWith(prefix)) {
    base = `${prefix}${detectPrefixConnector(stem)}${base}`;
  }
  if (renameEpisodeActive.value) {
    const token = `S${pad2(seasonNumber.value)}E${pad2(renameStartEpisodeNumber.value + (episodeIndexByID.value.get(item.id) ?? 0))}`;
    if (SEASON_EPISODE_RE.test(base)) {
      base = base.replace(SEASON_EPISODE_RE, token);
    } else {
      const sep = renamePrefixOn.value && prefix ? connectorAfterPrefix(base, prefix) : "";
      if (sep) {
        base = `${prefix}${sep}${token}${sep}${base.slice(prefix.length + 1)}`;
      } else {
        base = `${token}-${base}`;
      }
    }
  }
  if (renameReplaceOn.value && !renameReplaceError.value) {
    for (const rule of renameReplaceRules.value) {
      if (!rule.find) continue;
      try {
        base = base.replace(new RegExp(rule.find, "g"), rule.replaceWith);
      } catch {
        // 正则已在上方校验，这里只兜底。
      }
    }
  }
  // 规则可能把名称整段删空，这种情况下保留原文件名更安全。
  base = base.replace(/^[-\s]+|[-\s]+$/g, "");
  if (!base) return item.name;
  return `${base}${ext}`;
}

function displayNameParts(name: string, isDir: boolean) {
  return isDir ? { stem: name, ext: "" } : splitFileName(name);
}

function itemNewName(item: GuangyaShareItem) {
  return renamedDisplay(item) || processedNewName(item);
}

function renamedDisplay(item: GuangyaShareItem) {
  if (!renameActive.value || item.is_dir || !selectedIds.value.has(item.id)) return "";
  const name = renamedNameFor(item);
  return name && name !== item.name ? name : "";
}

const renamePreviewRows = computed<RenamePreviewRow[]>(() =>
  orderedSelectedFiles.value.map((item) => ({
    oldName: item.name,
    newName: renamedNameFor(item),
    path: item.path,
  })),
);

function applyRenameReplace(rule?: GuangyaShareRenameReplace | null) {
  if (!rule) return;
  const rawRules =
    rule.rules?.length
      ? rule.rules
      : rule.find
        ? [{ find: rule.find, replace_with: rule.replace_with }]
        : [];
  const rules = rawRules
    .filter((item) => !!item.find)
    .map((item) => ({ find: item.find, replaceWith: item.replace_with || "" }));
  renameReplaceRules.value = rules.length ? rules : [{ find: "", replaceWith: "" }];
  renameReplaceOn.value = !!rule.enabled && rules.length > 0;
}

function resetRenameRules() {
  renamePrefixOn.value = false;
  renamePrefixTouched.value = false;
  renameEpisodeOn.value = false;
  renameEpisodeTouched.value = false;
  renameReplaceOn.value = false;
  renameReplaceRules.value = [{ find: "", replaceWith: "" }];
  renameStartEpisode.value = 1;
}

// 第一个选中文件的文件名（不含扩展名），方便在“替换文本”里直接取用。
function firstSelectedFileName(): string {
  const item = orderedSelectedFiles.value[0] ?? selectedItems.value.find((it) => !it.is_dir);
  if (!item) return "";
  return splitFileName(item.name).stem || item.name;
}

function onRenameReplaceToggle() {
  if (!renameReplaceOn.value) return;
  if (!renameReplaceRules.value.length) {
    renameReplaceRules.value = [{ find: "", replaceWith: "" }];
  }
  const first = renameReplaceRules.value[0];
  if (!first.find) first.find = firstSelectedFileName();
}

function addRenameReplaceRule() {
  renameReplaceRules.value.push({ find: firstSelectedFileName(), replaceWith: "" });
}

function removeRenameReplaceRule(index: number) {
  if (renameReplaceRules.value.length <= 1) {
    renameReplaceRules.value = [{ find: "", replaceWith: "" }];
    return;
  }
  renameReplaceRules.value.splice(index, 1);
}

// 选中的文件缺前缀/缺 SxxEnn 时自动勾选对应规则；用户手动改过之后不再覆盖。
function applyAutoRenameRules() {
  const files = selectedItems.value.filter((item) => !item.is_dir);
  if (!files.length) return;
  const prefix = renamePrefixBase.value;
  if (!renamePrefixTouched.value) {
    renamePrefixOn.value = !!prefix && files.some((item) => !splitFileName(item.name).stem.startsWith(prefix));
  }
  if (!renameEpisodeTouched.value) {
    renameEpisodeOn.value = isSeries.value && files.some((item) => !SEASON_EPISODE_RE.test(item.name));
  }
}

watch([selectedItems, isSeries, renamePrefixBase], applyAutoRenameRules, { flush: "post" });
// #endregion buei:guangya-rename
const targetSegments = computed(() => {
  if (!sanitizedFolderTitle.value) return [];
  return isSeries.value ? [sanitizedFolderTitle.value, seasonFolderName(seasonNumber.value)] : [sanitizedFolderTitle.value];
});
const targetPath = computed(() => joinPath(destination.value.path, targetSegments.value));

// #region buei:ingest episode autofill
// 目标文件夹（账号 + 完整路径）变动时先清空旧目录的文件，等新目录加载完再回填。
watch(
  () => `${destination.value.accountId}:${targetPath.value}`,
  () => {
    targetFiles.value = [];
  },
);
// #endregion buei:ingest episode autofill
const targetPathDisplay = computed(() => {
  const account = destination.value.accountName || "未选择账号";
  return `${account} · ${targetPath.value}`;
});

function destinationBaseFromAPI(
  accountID: number,
  parentID: string,
  path: string,
  dirs?: string[],
): DestinationBase | null {
  if (!Number.isFinite(accountID) || accountID <= 0) return null;
  return {
    accountId: accountID,
    accountName: "",
    parentId: parentID || "",
    path: path || "/",
    dirs: Array.isArray(dirs) ? [...dirs] : [],
  };
}

function applyDestinationBase(base: DestinationBase | null) {
  if (!base) return false;
  const accounts = provider.value === "quark" ? quarkAccounts.value : guangyaAccounts.value;
  const account = accounts.find((item) => item.id === base.accountId);
  if (!account) return false;
  destination.value = {
    accountId: account.id,
    accountName: account.name,
    parentId: base.parentId || "",
    path: base.path || "/",
    dirs: [...base.dirs],
  };
  return true;
}

function applyDestinationForShare(res: GuangyaShareParseResult) {
  // #region buei:guangya magnet ingest
  // 磁力收藏固定离线账号：保存位置只能预填该账号的目录，其它账号的预设直接忽略。
  if (currentMagnetAccountID.value > 0) {
    const account = guangyaAccounts.value.find((item) => item.id === currentMagnetAccountID.value);
    const draft = res.last_destination ?? null;
    const sameAccount = (base: DestinationBase | null | undefined) => !!base && base.accountId === currentMagnetAccountID.value;
    const draftBase = draft ? destinationBaseFromAPI(draft.account_id, draft.parent_id, draft.base_path, draft.base_dirs) : null;
    const lastBase = res.last_base
      ? destinationBaseFromAPI(res.last_base.account_id, res.last_base.parent_id, res.last_base.path, res.last_base.dirs)
      : null;
    const base = sameAccount(draftBase) ? draftBase : sameAccount(lastBase) ? lastBase : null;
    if (base) {
      destination.value = {
        accountId: base.accountId,
        accountName: account?.name || base.accountName,
        parentId: base.parentId || "",
        path: base.path || "/",
        dirs: [...base.dirs],
      };
    } else {
      destination.value = {
        accountId: currentMagnetAccountID.value,
        accountName: account?.name || "",
        parentId: "",
        path: "/",
        dirs: [],
      };
    }
    folderTitle.value = toHalfWidthBrackets(draft?.title || res.title || res.items[0]?.name || "").trim();
    isSeries.value = draft ? draft.is_series : true;
    season.value = draft ? draft.season : 1;
    autoStrm.value = draft ? draft.auto_strm !== false : true;
    autoScrape.value = draft ? draft.auto_scrape !== false : true;
    scrapeTaskId.value = draft && draft.auto_scrape_task_id > 0 ? Number(draft.auto_scrape_task_id) : null;
    // #region buei:ingest emby library default
    applyEmbyPreset(draft ? {
      refresh_emby: draft.refresh_emby,
      emby_config_id: draft.emby_config_id,
      emby_mode: draft.emby_mode,
      emby_library_id: draft.emby_library_id,
    } : null);
    // #endregion buei:ingest emby library default
    return;
  }
  // #endregion buei:guangya magnet ingest
  const draft = res.last_destination ?? null;
  const draftBase = draft
    ? destinationBaseFromAPI(draft.account_id, draft.parent_id, draft.base_path, draft.base_dirs)
    : null;
  const lastBase = res.last_base
    ? destinationBaseFromAPI(
        res.last_base.account_id,
        res.last_base.parent_id,
        res.last_base.path,
        res.last_base.dirs,
      )
    : null;
  if (!applyDestinationBase(draftBase) && !applyDestinationBase(lastBase)) {
    ensureDestination();
  }
  folderTitle.value = toHalfWidthBrackets(draft?.title || res.title || res.items[0]?.name || "").trim();
  isSeries.value = draft ? draft.is_series : true;
  season.value = draft ? draft.season : 1;
  // 未保存过预设时保持默认开启。
  autoStrm.value = draft ? draft.auto_strm !== false : true;
  autoScrape.value = draft ? draft.auto_scrape !== false : true;
  scrapeTaskId.value = draft && draft.auto_scrape_task_id > 0 ? Number(draft.auto_scrape_task_id) : null;
  // 任务列表可能还没加载完成，加载完成后 loadScrapeTasks 会再兜底选中。
  if (scrapeTasks.value.length) ensureScrapeTask();
  // Emby 刷库预设：开关 / 配置 / 范围 / 媒体库。
  applyEmbyPreset(draft ? {
    refresh_emby: draft.refresh_emby,
    emby_config_id: draft.emby_config_id,
    emby_mode: draft.emby_mode,
    emby_library_id: draft.emby_library_id,
  } : null);
  resetTmdbMatch();
}

// #region buei:ingest emby library default
// Emby 刷库预设统一入口：有保存过的预设就还原，没有（新收藏）就用默认值——
// 开启刷库 + 指定媒体库扫描 + 媒体库留空后由加载逻辑选中第一项。
function applyEmbyPreset(preset: {
  refresh_emby?: boolean;
  emby_config_id?: string;
  emby_mode?: string;
  emby_library_id?: string;
} | null) {
  restoringEmby = true;
  embyRefresh.value = preset ? preset.refresh_emby !== false : true;
  embyConfigId.value = preset?.emby_config_id || "";
  embyMode.value = preset ? (preset.emby_mode === "library" ? "library" : "global") : "library";
  embyLibraryId.value = preset?.emby_library_id || "";
  if (embyConfigsLoaded.value) ensureEmbyConfig();
  if (embyMode.value === "library" && embyConfigId.value) void loadEmbyLibraries();
  void nextTick(() => {
    restoringEmby = false;
  });
}
// #endregion buei:ingest emby library default

// 失焦时统一处理：全角括号转半角、去首尾空格，再按文件名校验规则清洗。
function normalizeFolderTitle() {
  const previousSearchTitle = tmdbSearchTitle.value;
  folderTitle.value = sanitizeFolderName(toHalfWidthBrackets(folderTitle.value).replace(/^\s+|\s+$/g, ""));
  if (tmdbSearchTitle.value !== previousSearchTitle) resetTmdbMatch();
}

function onFolderTitleInput(event: Event) {
  const input = event.target as HTMLInputElement;
  // 输入过程中只同步值（含输入法组合期），不改写输入框：
  // 全角括号转半角、去首尾空格统一放到失焦时处理。
  xunleiTitleTouched.value = true;
  const previousSearchTitle = tmdbSearchTitle.value;
  folderTitle.value = input.value;
  if (tmdbSearchTitle.value !== previousSearchTitle) resetTmdbMatch();
}

function normalizeSeasonInput() {
  season.value = seasonNumber.value;
}

const interactionBusy = computed(
  () =>
    transferring.value ||
    discarding.value ||
    quarkFlattening.value ||
    quarkDeleting.value,
);

const canTransfer = computed(() => {
  if (provider.value === "quark") {
    // #region buei:quark ingest flash to guangya
    // 秒传（含本地目录模式）下保存位置属于光鸭账号，不能再用"与收藏账号相同"作为条件。
    if (quarkFlashOn.value) {
      return (
        !!activeQuarkFavorite.value &&
        selectedFileCount.value > 0 &&
        guangyaAccounts.value.some((account) => account.id === destination.value.accountId) &&
        !!sanitizedFolderTitle.value &&
        !interactionBusy.value
      );
    }
    // #endregion buei:quark ingest flash to guangya
    return (
      !!activeQuarkFavorite.value &&
      selectedFileCount.value > 0 &&
      destination.value.accountId === activeQuarkFavorite.value.account_id &&
      !!sanitizedFolderTitle.value &&
      !interactionBusy.value
    );
  }
  // #region buei:guangya magnet ingest
  // 磁力收藏的保存位置必须在离线账号内；普通分享不限制账号。
  const accountIdOK =
    currentMagnetAccountID.value > 0
      ? destination.value.accountId === currentMagnetAccountID.value
      : destination.value.accountId > 0;
  // #endregion buei:guangya magnet ingest
  return (
    !!result.value &&
    !result.value.need_password &&
    selectedItems.value.length > 0 &&
    accountIdOK &&
    !!sanitizedFolderTitle.value &&
    !interactionBusy.value
  );
});

// 手动标记已入库：与丢弃同一组收藏（夸克收藏没有这一步）。
const canMark = computed(
  () =>
    (provider.value === "guangya" || provider.value === "xunlei") &&
    !!result.value &&
    !result.value.need_password &&
    selectedFileCount.value > 0 &&
    !interactionBusy.value,
);
const marking = ref(false);

const canDiscard = computed(
  () =>
    (provider.value === "guangya" || provider.value === "xunlei") &&
    !!result.value &&
    !result.value.need_password &&
    selectedFileCount.value > 0 &&
    !interactionBusy.value,
);

function selectDestination(accountID: number, accountName: string) {
  destination.value = { accountId: accountID, accountName, parentId: "", path: "/", dirs: [] };
}

// #region buei:quark ingest flash to guangya
// 切换「秒传到光鸭」：保存位置所属账号变了，需要重新选择目录。
function setFlashToGuangya(on: boolean) {
  if (provider.value !== "quark" || transferring.value) return;
  // #region buei:quark ingest local dir
  // 本地目录模式只能向光鸭入库，开关不可关闭。
  if (!on && quarkInLocalMode.value) return;
  // #endregion buei:quark ingest local dir
  if (on && !guangyaAccounts.value.length) {
    toast.info("请先在「存储管理」添加光鸭云盘账号");
    return;
  }
  flashToGuangya.value = on;
  destination.value = { accountId: 0, accountName: "", parentId: "", path: "/", dirs: [] };
  ensureDestination();
}
// #endregion buei:quark ingest flash to guangya

function ensureDestination() {
  if (provider.value === "quark") {
    // #region buei:quark ingest flash to guangya
    if (quarkFlashOn.value) {
      if (guangyaAccounts.value.some((account) => account.id === destination.value.accountId)) return;
      const firstGuangya = guangyaAccounts.value[0];
      if (firstGuangya) {
        selectDestination(firstGuangya.id, firstGuangya.name);
      } else {
        destination.value = { accountId: 0, accountName: "", parentId: "", path: "/", dirs: [] };
      }
      return;
    }
    // #endregion buei:quark ingest flash to guangya
    const favorite = activeQuarkFavorite.value;
    if (!favorite) return;
    if (destination.value.accountId === favorite.account_id) return;
    selectDestination(favorite.account_id, favorite.accountName);
    return;
  }
  if (guangyaAccounts.value.some((account) => account.id === destination.value.accountId)) return;
  const first = guangyaAccounts.value[0];
  if (first) {
    selectDestination(first.id, first.name);
  } else {
    destination.value = { accountId: 0, accountName: "", parentId: "", path: "/", dirs: [] };
  }
}

function openPicker() {
  if (interactionBusy.value) return;
  if (provider.value === "quark") {
    // #region buei:quark ingest flash to guangya
    if (quarkFlashOn.value) {
      if (!guangyaAccounts.value.length) {
        toast.info("请先在「存储管理」添加光鸭云盘账号");
        return;
      }
      pickerOpen.value = true;
      return;
    }
    // #endregion buei:quark ingest flash to guangya
    if (!activeQuarkFavorite.value) {
      toast.info("请先从左侧选择夸克收藏");
      return;
    }
    pickerOpen.value = true;
    return;
  }
  if (!guangyaAccounts.value.length) {
    toast.info("请先在「存储管理」添加光鸭云盘账号");
    return;
  }
  pickerOpen.value = true;
}

function onFolderResolved(payload: {
  accountId: number;
  accountName: string;
  parentId: string;
  path: string;
  dirs?: string[];
}) {
  if (
    provider.value === "quark" &&
    // #region buei:quark ingest flash to guangya
    !quarkFlashOn.value &&
    // #endregion buei:quark ingest flash to guangya
    payload.accountId !== activeQuarkFavorite.value?.account_id
  ) {
    toast.error("夸克入库只能在收藏所属账号内进行");
    return;
  }
  // #region buei:guangya magnet ingest
  if (provider.value === "guangya" && currentMagnetAccountID.value > 0 && payload.accountId !== currentMagnetAccountID.value) {
    toast.error("磁力入库只能在离线时使用的光鸭账号内进行");
    return;
  }
  // #endregion buei:guangya magnet ingest
  // #region buei:quark ingest flash to guangya
  if (provider.value === "quark" && quarkFlashOn.value) {
    if (!guangyaAccounts.value.some((account) => account.id === payload.accountId)) {
      toast.error("秒传目标必须是光鸭云盘账号");
      return;
    }
  }
  // #endregion buei:quark ingest flash to guangya
  const accountName =
    provider.value === "quark" && !quarkFlashOn.value
      ? activeQuarkFavorite.value?.accountName || payload.accountName
      : payload.accountName;
  destination.value = {
    accountId: payload.accountId,
    accountName,
    parentId: payload.parentId,
    path: payload.path || "/",
    dirs: Array.isArray(payload.dirs) ? [...payload.dirs] : [],
  };
  pickerOpen.value = false;
}

async function loadSavedLinks(silent = false) {
  // buei: silent 静默刷新（不触发列表 loading，避免收藏列表闪烁）。
  if (!silent) {
    savedLoading.value = true;
    savedError.value = "";
  }
  try {
    savedLinks.value = (await bueiGuangyaShareApi.saved()).items;
  } catch (error) {
    if (!silent) savedError.value = getApiErrorMessage(error, "加载光鸭收藏失败");
  } finally {
    if (!silent) savedLoading.value = false;
  }
}

async function loadQuarkFavorites() {
  quarkFavoritesLoading.value = true;
  quarkFavoritesError.value = "";
  const entries: QuarkFavoriteEntry[] = [];
  const failedAccounts: string[] = [];
  await Promise.all(
    quarkAccounts.value.map(async (account) => {
      try {
        const res = await bueiQuarkIngestApi.favorites(account.id);
        for (const favorite of res.items) {
          entries.push({ ...favorite, accountName: account.name });
        }
      } catch {
        failedAccounts.push(account.name);
      }
    }),
  );
  quarkFavorites.value = entries;
  if (failedAccounts.length) {
    quarkFavoritesError.value = `部分夸克账号收藏加载失败：${failedAccounts.join("、")}`;
  }
  if (activeQuarkFavorite.value) {
    const current = entries.find((item) => item.id === activeQuarkFavorite.value?.id);
    if (current) activeQuarkFavorite.value = current;
  }
  quarkFavoritesLoading.value = false;
}

async function loadAllFavorites() {
  await Promise.all([loadSavedLinks(), loadQuarkFavorites()]);
}

async function selectFavorite(favorite: UnifiedFavorite) {
  if (interactionBusy.value) return;
  activeFavoriteKey.value = favorite.key;
  // #region buei:xunlei-share-flash
  // 迅雷收藏与光鸭收藏同一张表，按 provider 走同一个入口（内部再按 share_id 前缀分流）。
  if (favorite.provider === "guangya" || favorite.provider === "xunlei") {
    const link = savedLinks.value.find((item) => item.id === favorite.id);
    if (link) await selectGuangyaFavorite(link);
    return;
  }
  // #endregion buei:xunlei-share-flash
  const quarkFavorite = quarkFavorites.value.find((item) => item.id === favorite.id);
  if (quarkFavorite) await selectQuarkFavorite(quarkFavorite);
}

function resetQuarkSource() {
  quarkSourceSeq += 1;
  activeQuarkFavorite.value = null;
  quarkSourceItems.value = [];
  quarkSourceLoading.value = false;
  quarkSourceError.value = "";
  // #region buei:quark ingest flash to guangya
  flashToGuangya.value = false;
  quarkStagedFiles.value = new Map();
  // #endregion buei:quark ingest flash to guangya
}

// #region buei:xunlei-share-flash
// 打开编辑弹窗补填秒传 JSON（不会新建收藏）。
function promptXunleiFlashJSON(link: GuangyaShareSavedLink, message: string) {
  xunleiFlashJSONError.value = message;
  xunleiPendingFavorite.value = link;
  favoriteEditing.value = {
    key: `g:${link.id}`,
    provider: "xunlei",
    id: link.id,
    title: link.title || "",
    subtitle: "",
    link: (link.url || "").trim(),
    createdAt: link.created_at || "",
    accountName: "",
  };
  favoriteLink.value = (link.url || "").trim();
  favoritePassword.value = link.password || "";
  favoriteTitle.value = link.title || "";
  xunleiFlashJSONInput.value = xunleiFlashJSON.value;
  favoriteError.value = "";
  favoriteDialogOpen.value = true;
}

// 没有可用 JSON 时照常打开收藏：表格给出提示，保存位置 / 重命名 / 联动动作正常显示。
function openXunleiFavoriteWithoutJSON(link: GuangyaShareSavedLink, message: string) {
  xunleiPendingFavorite.value = link;
  applyParsedXunlei(
    { saved_link_id: link.id, share_id: link.share_id, files: [], transferred_files: [] } as unknown as XunleiParseResult,
    link,
  );
  xunleiFlashJSONError.value = message;
}

function editXunleiFlashJSON() {
  const link = savedLinks.value.find((item) => item.id === Number(activeFavoriteKey.value?.slice(2)));
  if (!link) return;
  promptXunleiFlashJSON(link, xunleiFlashJSONError.value || "请填写秒传 JSON");
}

// 打开迅雷收藏：读取收藏里保存的秒传 JSON，有就解析成文件列表，没有就给提示。
async function parseXunleiFavorite(link: GuangyaShareSavedLink) {
  let json = "";
  try {
    const { preset } = await bueiXunleiApi.preset(link.id);
    const value = preset as Record<string, unknown> | null;
    json = String(value?.flash_json ?? "");
    xunleiCustomTitle.value = !!value?.custom_title;
  } catch {
    json = "";
    xunleiCustomTitle.value = false;
  }
  xunleiFlashJSON.value = json;
  if (!json.trim()) {
    openXunleiFavoriteWithoutJSON(link, "该收藏还没有秒传 JSON，点「填写 JSON」粘贴后再浏览文件");
    return;
  }
  parsing.value = true;
  parseError.value = "";
  xunleiFlashJSONError.value = "";
  try {
    const res = await bueiXunleiApi.parse({ json, saved_link_id: link.id });
    applyParsedXunlei(res, link);
  } catch (error) {
    openXunleiFavoriteWithoutJSON(link, getApiErrorMessage(error, "解析秒传 JSON 失败"));
  } finally {
    parsing.value = false;
  }
}

// 把迅雷解析结果套用成与光鸭分享一致的浏览结构（扁平文件列表）。
function applyParsedXunlei(res: XunleiParseResult, link?: GuangyaShareSavedLink) {
  provider.value = "xunlei";
  activeQuarkFavorite.value = null;
  quarkSourceItems.value = [];
  quarkSourceError.value = "";
  xunleiFlashJSONError.value = "";
  xunleiFiles.value = res.files || [];
  if (res.saved_link_id) activeFavoriteKey.value = `g:${res.saved_link_id}`;
  const items: GuangyaShareItem[] = xunleiFiles.value.map((file, index) => ({
    id: file.path,
    parent_id: "",
    name: file.name,
    is_dir: false,
    size: file.size,
    file_type: 2,
    kind: "video" as GuangyaShareKind,
    path: file.path,
    depth: index,
  }));
  result.value = {
    saved_link_id: res.saved_link_id || link?.id || 0,
    share_id: res.share_id || link?.share_id || "",
    title: link?.title || "",
    owner: "迅雷",
    need_code: false,
    need_password: false,
    items,
    last_destination: null,
    last_base: null,
    transferred_files: (res.transferred_files || []).map((file) => ({
      file_id: file.file_id,
      original_name: file.original_name,
      new_name: file.new_name,
      account_id: 0,
      target_parent_id: "",
      status: file.status,
      updated_at: "",
    })),
    last_browse_path: [],
    rename_replace: null,
  };
  parsedURL.value = link?.url || "";
  password.value = link?.password || "";
  folderGeneration += 1;
  folderCache.value = { "": items };
  loadingFolders.value = {};
  folderErrors.value = {};
  pathStack.value = [{ id: "", name: "全部文件", path: "" }];
  selectedIds.value = new Set();
  selectedMap.value = new Map();
  anchorIndex.value = -1;
  resetRenameRules();
  keyword.value = "";
  page.value = 1;
  sortKey.value = "name";
  sortDir.value = "asc";
  resetTmdbMatch();
  // 新解析：先按收藏标题重置，再等预设异步覆盖（用户改过则不再覆盖）。
  // 手写过标题的收藏不把标题灌进「目标文件夹」，等预设里的文件夹名。
  xunleiTitleTouched.value = false;
  if (!xunleiCustomTitle.value) folderTitle.value = link?.title || "";
  void applyXunleiPreset(res.saved_link_id || link?.id || 0);
}

// #region buei:xunlei-share-flash
// 载入该迅雷收藏上次使用的保存位置 / 重命名 / 联动动作。
async function applyXunleiPreset(favoriteId: number) {
  if (!favoriteId) return;
  try {
    const { preset } = await bueiXunleiApi.preset(favoriteId);
    if (!preset) return;
    const value = preset as Record<string, unknown>;
    if (typeof value.flash_json === "string" && value.flash_json.trim()) {
      xunleiFlashJSON.value = value.flash_json;
    }
    xunleiCustomTitle.value = !!value.custom_title;
    restoringEmby = true;
    if (Number(value.account_id) > 0) {
      destination.value = {
        accountId: Number(value.account_id),
        accountName:
          guangyaAccounts.value.find((account) => account.id === Number(value.account_id))?.name || "",
        parentId: String(value.parent_id || ""),
        path: String(value.base_path || "/"),
        dirs: Array.isArray(value.base_dirs) ? [...(value.base_dirs as string[])] : [],
      };
    }
    if (value.title && !xunleiTitleTouched.value) folderTitle.value = String(value.title);
    if (value.season != null) season.value = Number(value.season) || 1;
    if (value.is_series != null) isSeries.value = !!value.is_series;
    if (value.auto_strm != null) autoStrm.value = !!value.auto_strm;
    if (value.auto_scrape != null) autoScrape.value = !!value.auto_scrape;
    if (Number(value.auto_scrape_task_id) > 0) scrapeTaskId.value = Number(value.auto_scrape_task_id);
    if (value.refresh_emby != null) embyRefresh.value = !!value.refresh_emby;
    if (value.emby_config_id) embyConfigId.value = String(value.emby_config_id);
    if (value.emby_mode) embyMode.value = String(value.emby_mode) === "global" ? "global" : "library";
    if (value.emby_library_id) embyLibraryId.value = String(value.emby_library_id);
    const rename = value.rename_replace as { enabled?: boolean; rules?: { find: string; replace_with: string }[] } | null;
    if (rename?.rules?.length) {
      renameReplaceRules.value = rename.rules.map((rule) => ({ find: rule.find, replaceWith: rule.replace_with }));
    }
    renameReplaceOn.value = !!rename?.enabled;
    if (embyMode.value === "library" && embyConfigId.value) void loadEmbyLibraries();
    void nextTick(() => {
      restoringEmby = false;
    });
  } catch {
    // 预设读取失败不影响解析。
  }
}

// 点入库时先把当前选项落库，入库失败也能保留。
async function saveXunleiPreset(favoriteId: number) {
  if (!favoriteId) return;
  const title = sanitizedFolderTitle.value;
  await bueiXunleiApi.savePreset({
    favorite_id: favoriteId,
    flash_json: xunleiFlashJSON.value,
    custom_title: xunleiCustomTitle.value,
    account_id: destination.value.accountId,
    parent_id: destination.value.parentId,
    base_path: destination.value.path,
    base_dirs: destination.value.dirs,
    title,
    season: seasonNumber.value,
    is_series: isSeries.value,
    auto_strm: autoStrm.value,
    auto_scrape: autoScrape.value,
    auto_scrape_task_id: scrapeTaskId.value || 0,
    refresh_emby: embyRefresh.value,
    emby_config_id: embyConfigId.value,
    emby_mode: embyMode.value,
    emby_library_id: embyLibraryId.value,
    rename_replace: {
      enabled: renameReplaceOn.value,
      find: renameReplaceRules.value[0]?.find ?? "",
      replace_with: renameReplaceRules.value[0]?.replaceWith ?? "",
      rules: renameReplaceRules.value
        .filter((rule) => !!rule.find)
        .map((rule) => ({ find: rule.find, replace_with: rule.replaceWith })),
    },
  });
  // 后端会把收藏标题同步为目标文件夹名，这里同步本地列表，避免要刷新才看到。
  const link = savedLinks.value.find((item) => item.id === favoriteId);
  if (link && title && link.title !== title) {
    link.title = title;
    savedLinks.value = [...savedLinks.value];
  }
}
// #endregion buei:xunlei-share-flash

async function selectGuangyaFavorite(link: GuangyaShareSavedLink) {
  // #region buei:xunlei-share-flash
  if (link.share_id?.startsWith("xunlei:")) {
    resetQuarkSource();
    provider.value = "xunlei";
    activeFavoriteKey.value = `g:${link.id}`;
    url.value = (link.url || "").trim();
    password.value = link.password || "";
    await parseXunleiFavorite(link);
    return;
  }
  // #endregion buei:xunlei-share-flash
  resetQuarkSource();
  provider.value = "guangya";
  activeFavoriteKey.value = `g:${link.id}`;
  url.value = (link.url || link.share_id).trim();
  password.value = link.password || "";
  await parseShare(false, link.id);
}

function applyQuarkPreset(preset: QuarkIngestPreset | null, favorite: QuarkFavoriteEntry) {
  destination.value = {
    accountId: favorite.account_id,
    accountName: favorite.accountName,
    parentId: preset?.parent_id || "",
    path: preset?.base_path || "/",
    dirs: Array.isArray(preset?.base_dirs) ? [...(preset?.base_dirs ?? [])] : [],
  };
  // #region buei:quark ingest flash to guangya
  flashToGuangya.value = !!preset?.flash_to_guangya || quarkInLocalMode.value;
  if (flashToGuangya.value) {
    const flashAccount = guangyaAccounts.value.find(
      (account) => account.id === Number(preset?.flash_account_id || 0),
    );
    if (flashAccount) {
      destination.value = {
        accountId: flashAccount.id,
        accountName: flashAccount.name,
        parentId: preset?.flash_parent_id || "",
        path: preset?.flash_base_path || "/",
        dirs: Array.isArray(preset?.flash_base_dirs) ? [...(preset?.flash_base_dirs ?? [])] : [],
      };
    } else {
      flashToGuangya.value = false;
    }
  }
  // #endregion buei:quark ingest flash to guangya
  folderTitle.value = sanitizeFolderName(
    toHalfWidthBrackets(preset?.title || favorite.folder_name || ""),
  );
  isSeries.value = preset ? preset.is_series !== false : true;
  season.value = clampSeason(preset?.season ?? 1);
  autoStrm.value = preset ? preset.auto_strm !== false : true;
  autoScrape.value = preset ? preset.auto_scrape !== false : true;
  scrapeTaskId.value = preset && preset.auto_scrape_task_id > 0 ? Number(preset.auto_scrape_task_id) : null;
  // #region buei:ingest emby library default
  applyEmbyPreset(preset ? {
    refresh_emby: preset.refresh_emby,
    emby_config_id: preset.emby_config_id,
    emby_mode: preset.emby_mode,
    emby_library_id: preset.emby_library_id,
  } : null);
  // #endregion buei:ingest emby library default
  resetRenameRules();
  applyRenameReplace(preset?.rename_replace ?? null);
  if (scrapeTasks.value.length) ensureScrapeTask();
  void nextTick(() => {
    restoringEmby = false;
  });
  resetTmdbMatch();
}

async function selectQuarkFavorite(favorite: QuarkFavoriteEntry) {
  if (interactionBusy.value) return;
  parseAbort?.abort();
  parseAbort = null;
  parsing.value = false;
  parseError.value = "";
  provider.value = "quark";
  activeFavoriteKey.value = `q:${favorite.id}`;
  activeQuarkFavorite.value = favorite;
  result.value = null;
  parsedURL.value = "";
  password.value = "";
  passwordPrompt.value = false;
  folderGeneration += 1;
  folderCache.value = {};
  loadingFolders.value = {};
  folderErrors.value = {};
  pathStack.value = [{ id: "", name: "全部文件", path: "" }];
  selectedIds.value = new Set();
  selectedMap.value = new Map();
  anchorIndex.value = -1;
  keyword.value = "";
  page.value = 1;
  sortKey.value = "name";
  sortDir.value = "asc";
  resetTmdbMatch();
  resetRenameRules();
  destination.value = {
    accountId: favorite.account_id,
    accountName: favorite.accountName,
    parentId: "",
    path: "/",
    dirs: [],
  };
  folderTitle.value = sanitizeFolderName(
    toHalfWidthBrackets(
      // #region buei:quark ingest local dir
      String(favorite.local_dir || "").trim()
        ? localDirBaseName(favorite.local_dir)
        : // #endregion buei:quark ingest local dir
          favorite.folder_name,
    ),
  );
  // #region buei:quark ingest local dir
  quarkLocalItems.value = [];
  quarkLocalError.value = "";
  quarkLocalLoading.value = false;
  quarkLocalSeq += 1;
  // #endregion buei:quark ingest local dir
  isSeries.value = true;
  season.value = 1;
  autoStrm.value = true;
  autoScrape.value = true;
  scrapeTaskId.value = null;
  embyRefresh.value = true;
  // #region buei:ingest emby library default
  embyMode.value = "library";
  // #endregion buei:ingest emby library default
  embyLibraryId.value = "";
  embyLibraries.value = [];

  const seq = ++quarkSourceSeq;
  quarkSourceLoading.value = true;
  quarkSourceError.value = "";
  quarkSourceItems.value = [];
  try {
    const [preset, listing] = await Promise.all([
      bueiQuarkIngestApi.preset(favorite.account_id, favorite.id).catch(() => null),
      // #region buei:quark ingest local dir
      // 本地目录模式不看网盘收藏文件夹。
      String(favorite.local_dir || "").trim()
        ? Promise.resolve({ parent_id: favorite.folder_id, items: [] })
        : filesApi.list(favorite.account_id, favorite.folder_id, { forceRefresh: true }),
      // #endregion buei:quark ingest local dir
    ]);
    if (seq !== quarkSourceSeq || activeQuarkFavorite.value?.id !== favorite.id) return;
    applyQuarkPreset(preset, favorite);
    quarkSourceItems.value = listing.items;
    void loadQuarkStaged();
    // #region buei:quark ingest local dir
    // 本地目录模式：固定只能秒传到光鸭（开关不可关闭）。
    if (quarkInLocalMode.value) {
      if (!flashToGuangya.value) {
        flashToGuangya.value = true;
        const flashAccount = guangyaAccounts.value[0];
        if (flashAccount && !guangyaAccounts.value.some((a) => a.id === destination.value.accountId)) {
          selectDestination(flashAccount.id, flashAccount.name);
        }
      }
      void loadQuarkLocalFiles();
    }
    // #endregion buei:quark ingest local dir
  } catch (error) {
    if (seq !== quarkSourceSeq) return;
    quarkSourceItems.value = [];
    quarkSourceError.value = getApiErrorMessage(error, "读取夸克收藏文件夹失败");
  } finally {
    if (seq === quarkSourceSeq) quarkSourceLoading.value = false;
  }
}

// #region buei:quark ingest local dir
async function loadQuarkLocalFiles() {
  const favorite = activeQuarkFavorite.value;
  const dir = quarkLocalDir.value;
  if (!favorite || !dir) {
    quarkLocalItems.value = [];
    quarkLocalError.value = "";
    return;
  }
  const seq = ++quarkLocalSeq;
  quarkLocalLoading.value = true;
  quarkLocalError.value = "";
  try {
    const res = await bueiQuarkIngestApi.localDirFiles(dir);
    if (seq !== quarkLocalSeq || activeQuarkFavorite.value?.id !== favorite.id) return;
    quarkLocalItems.value = res.items || [];
  } catch (error) {
    if (seq !== quarkLocalSeq) return;
    quarkLocalItems.value = [];
    quarkLocalError.value = getApiErrorMessage(error, "读取本地目录失败");
  } finally {
    if (seq === quarkLocalSeq) quarkLocalLoading.value = false;
  }
}

// #endregion buei:quark ingest local dir

async function loadQuarkStaged() {
  const favorite = activeQuarkFavorite.value;
  if (!favorite) {
    quarkStagedFiles.value = new Map();
    return;
  }
  try {
    const res = await bueiQuarkIngestApi.staged(favorite.account_id, favorite.id);
    const map = new Map<string, QuarkIngestStagedFile>();
    for (const item of res.items) {
      if (item?.file_id) map.set(item.file_id, item);
    }
    quarkStagedFiles.value = map;
  } catch {
    quarkStagedFiles.value = new Map();
  }
}

function isFlashStaged(item: GuangyaShareItem) {
  return !item.is_dir && provider.value === "quark" && quarkStagedFiles.value.has(item.id);
}

// 已暂存文件的本地文件名（与源文件名不同时才有意义）。
function stagedLocalName(item: GuangyaShareItem) {
  if (!isFlashStaged(item)) return "";
  const name = String(quarkStagedFiles.value.get(item.id)?.file_name || "").trim();
  return name && name !== item.name ? name : "";
}

// #region buei:quark ingest flash to guangya
// 已下载的文件把计算出的新文件名单独占一行，放在「已下载」标记上方。
function showNewNameAbove(item: GuangyaShareItem) {
  return isFlashStaged(item) && !!itemNewName(item);
}
// #endregion buei:quark ingest flash to guangya

async function refreshQuarkFavoriteFiles() {
  const favorite = activeQuarkFavorite.value;
  if (!favorite) return;
  const seq = ++quarkSourceSeq;
  quarkSourceLoading.value = true;
  quarkSourceError.value = "";
  try {
    const res = await filesApi.list(favorite.account_id, favorite.folder_id, {
      forceRefresh: true,
    });
    if (seq !== quarkSourceSeq || activeQuarkFavorite.value?.id !== favorite.id) return;
    quarkSourceItems.value = res.items;
    const valid = new Set(res.items.filter((item) => !item.is_dir).map((item) => String(item.id)));
    const nextIds = new Set(selectedIds.value);
    const nextMap = new Map(selectedMap.value);
    for (const id of [...nextIds]) {
      if (!valid.has(id)) {
        nextIds.delete(id);
        nextMap.delete(id);
      }
    }
    selectedIds.value = nextIds;
    selectedMap.value = nextMap;
  } catch (error) {
    if (seq !== quarkSourceSeq) return;
    quarkSourceItems.value = [];
    quarkSourceError.value = getApiErrorMessage(error, "读取夸克收藏文件夹失败");
  } finally {
    if (seq === quarkSourceSeq) quarkSourceLoading.value = false;
  }
}

// 删除按钮从收藏行移到编辑弹窗（弹窗内删除后直接关闭）。
async function deleteFavoriteFromEditor() {
  const editing = favoriteEditing.value;
  if (!editing) return;
  const favorite =
    unifiedFavorites.value.find((item) => item.key === editing.key) ??
    ({
      key: editing.key,
      provider: editing.provider === "quark" ? "quark" : editing.provider === "xunlei" ? "xunlei" : "guangya",
      id: editing.id,
      title: editing.title,
      subtitle: editing.subtitle,
      link: editing.link,
      createdAt: editing.createdAt,
      accountName: editing.accountName,
    } as UnifiedFavorite);
  const removed = await removeFavorite(favorite);
  if (removed) favoriteDialogOpen.value = false;
}

async function removeFavorite(favorite: UnifiedFavorite) {
  if (interactionBusy.value) return false;
  const isQuark = favorite.provider === "quark";
  // #region buei:quark ingest local dir
  // 本地目录模式的夸克收藏没有网盘收藏文件夹，只删收藏记录。
  const quarkLocalFavorite =
    isQuark && !String(quarkFavorites.value.find((item) => item.id === favorite.id)?.folder_id || "").trim();
  // #endregion buei:quark ingest local dir
  const ok = await confirm({
    title: isQuark ? (quarkLocalFavorite ? "删除收藏？" : "删除收藏和文件夹？") : "取消收藏？",
    message: isQuark
      ? // #region buei:quark ingest local dir
        quarkLocalFavorite
        ? `确定删除收藏「${favorite.title}」吗？只移除收藏记录，本地文件不受影响。`
        : `确定删除收藏「${favorite.title}」吗？会同时删除夸克「来自：分享」中的收藏文件夹及其内容。`
      : // #endregion buei:quark ingest local dir
        `将移除「${favorite.title}」的收藏记录，不影响网盘文件和分享本身。`,
    confirmText: "删除",
    cancelText: "保留",
    danger: true,
  }).catch(() => false);
  if (!ok) return false;
  try {
    if (isQuark) {
      const quarkFavorite = quarkFavorites.value.find((item) => item.id === favorite.id);
      if (!quarkFavorite) return false;
      await bueiQuarkIngestApi.deleteFavorite(quarkFavorite.id, quarkFavorite.account_id);
      quarkFavorites.value = quarkFavorites.value.filter((item) => item.id !== favorite.id);
      if (activeFavoriteKey.value === favorite.key) {
        activeFavoriteKey.value = null;
        activeQuarkFavorite.value = null;
        quarkSourceItems.value = [];
        quarkSourceError.value = "";
      }
      toast.success("收藏及文件夹已删除");
      return true;
    }
    await bueiGuangyaShareApi.deleteSaved(favorite.id);
    savedLinks.value = savedLinks.value.filter((item) => item.id !== favorite.id);
    if (activeFavoriteKey.value === favorite.key) {
      activeFavoriteKey.value = null;
      resetParse();
    }
    toast.success("已取消收藏");
    return true;
  } catch (error) {
    toast.error(getApiErrorMessage(error, isQuark ? "删除收藏失败" : "取消收藏失败"));
    return false;
  }
}

let favoriteInboxSeq = 0;

function resetFavoriteDialog() {
  favoriteEditing.value = null;
  favoriteLink.value = "";
  favoritePassword.value = "";
  // #region buei:ingest custom title
  favoriteTitle.value = "";
  // #endregion buei:ingest custom title
  // #region buei:xunlei-share-flash
  xunleiFlashJSONInput.value = "";
  // #endregion buei:xunlei-share-flash
  // #region buei:guangya magnet ingest
  // 默认选带 VIP 标记的光鸭账号（多个时优先第一个 VIP）。
  const vipAccount = guangyaAccounts.value.find((a) => (a.profile_vip || "").trim() !== "");
  favoriteMagnetAccountId.value = vipAccount?.id ?? null;
  // #endregion buei:guangya magnet ingest
  favoriteProviderManual.value = "quark";
  favoriteError.value = "";
  favoriteQuarkAccountId.value = quarkAccounts.value[0]?.id ?? null;
  favoriteQuarkInbox.value = null;
  favoriteQuarkInboxAccountId.value = null;
  favoriteQuarkInboxLoading.value = false;
  favoriteQuarkInboxError.value = "";
  favoriteQuarkFolderId.value = "";
  favoriteQuarkParentFolderId.value = "";
  favoriteQuarkFolderName.value = "";
  // #region buei:quark ingest local dir
  favoriteQuarkDirMode.value = "cloud";
  favoriteQuarkLocalDir.value = "";
  favoriteLocalDirPickerOpen.value = false;
  // #endregion buei:quark ingest local dir
  favoriteFolderPickerOpen.value = false;
  // #region buei:ingest-update
  favoriteUpdateWeekday.value = INGEST_UPDATE_NONE;
  favoriteUpdateHour.value = 20;
  favoriteUpdateMinute.value = 0;
  // #endregion buei:ingest-update
}

function openAddFavorite() {
  if (interactionBusy.value) return;
  resetFavoriteDialog();
  favoriteDialogOpen.value = true;
}

function closeFavoriteDialog() {
  if (favoriteSaving.value) return;
  // #region buei:guangya magnet ingest
  stopMagnetWaitHint();
  // #endregion buei:guangya magnet ingest
  // #region buei:xunlei-share-flash
  xunleiPendingFavorite.value = null;
  xunleiFlashJSONInput.value = "";
  // #endregion buei:xunlei-share-flash
  favoriteDialogOpen.value = false;
  favoriteFolderPickerOpen.value = false;
}

function openEditQuarkFavorite(favorite: UnifiedFavorite) {
  if (interactionBusy.value || favorite.provider !== "quark") return;
  const entry = quarkFavorites.value.find((item) => item.id === favorite.id);
  if (!entry) return;
  resetFavoriteDialog();
  favoriteEditing.value = favorite;
  favoriteLink.value = entry.link;
  favoriteQuarkAccountId.value = entry.account_id;
  favoriteQuarkFolderId.value = entry.folder_id;
  favoriteQuarkParentFolderId.value = entry.parent_folder_id;
  favoriteQuarkFolderName.value = entry.folder_name;
  // #region buei:quark ingest local dir
  favoriteQuarkLocalDir.value = entry.local_dir || "";
  favoriteQuarkDirMode.value = entry.local_dir ? "local" : "cloud";
  // #endregion buei:quark ingest local dir
  // #region buei:ingest custom title
  favoriteTitle.value = entry.title || "";
  // #endregion buei:ingest custom title
  favoriteError.value = "";
  // #region buei:ingest-update
  applyFavoriteUpdateSchedule(entry.update_weekday, entry.update_hour, entry.update_minute);
  // #endregion buei:ingest-update
  favoriteDialogOpen.value = true;
  void ensureFavoriteQuarkInbox();
}

function openEditGuangyaFavorite(favorite: UnifiedFavorite) {
  if (interactionBusy.value) return;
  const link = savedLinks.value.find((item) => item.id === favorite.id);
  if (!link) return;
  resetFavoriteDialog();
  favoriteEditing.value = favorite;
  favoriteLink.value = link.url || link.share_id;
  favoritePassword.value = link.password || "";
  // #region buei:ingest custom title
  favoriteTitle.value = link.title || "";
  // #endregion buei:ingest custom title
  favoriteError.value = "";
  // #region buei:xunlei-share-flash
  // 迅雷收藏回填已保存的秒传 JSON（列表里直接编辑时也要能带出来）。
  xunleiFlashJSONInput.value = "";
  if (link.share_id?.startsWith("xunlei:")) {
    xunleiFlashJSONInput.value = xunleiFlashJSON.value;
    void bueiXunleiApi
      .preset(link.id)
      .then(({ preset }) => {
        const json = String((preset as Record<string, unknown> | null)?.flash_json ?? "");
        if (!json.trim()) return;
        xunleiFlashJSON.value = json;
        if (!xunleiFlashJSONInput.value.trim()) xunleiFlashJSONInput.value = json;
      })
      .catch(() => {
        // 读取失败时保持空，用户可重新粘贴。
      });
  }
  // #endregion buei:xunlei-share-flash
  // #region buei:ingest-update
  applyFavoriteUpdateSchedule(link.update_weekday, link.update_hour, link.update_minute);
  // #endregion buei:ingest-update
  favoriteDialogOpen.value = true;
}

// #region buei:ingest-update
// 编辑收藏时回填已保存的更新时间；没有设置时保持「不设置」，同时保留默认的 20:00。
function applyFavoriteUpdateSchedule(weekday?: number, hour?: number, minute?: number) {
  const day = weekday ?? INGEST_UPDATE_NONE;
  if (day < 0 || day > 7) {
    favoriteUpdateWeekday.value = INGEST_UPDATE_NONE;
    return;
  }
  favoriteUpdateWeekday.value = day;
  favoriteUpdateHour.value = Math.min(23, Math.max(0, Math.trunc(Number(hour) || 0)));
  favoriteUpdateMinute.value = Math.min(59, Math.max(0, Math.trunc(Number(minute) || 0)));
}

// 保存收藏时提交的更新时间；未设置时按 -1 提交（后端会清空），空输入按 0 处理。
function favoriteUpdatePayload() {
  const hour = Math.min(23, Math.max(0, Math.trunc(Number(favoriteUpdateHour.value) || 0)));
  const minute = Math.min(59, Math.max(0, Math.trunc(Number(favoriteUpdateMinute.value) || 0)));
  return {
    update_weekday: favoriteUpdateWeekday.value,
    update_hour: hour,
    update_minute: minute,
  };
}
// #endregion buei:ingest-update

function openEditFavorite(favorite: UnifiedFavorite) {
  if (favorite.provider === "quark") {
    openEditQuarkFavorite(favorite);
  } else {
    openEditGuangyaFavorite(favorite);
  }
}

async function ensureFavoriteQuarkInbox() {
  const accountId = favoriteQuarkAccountId.value;
  if (!accountId) {
    favoriteQuarkInbox.value = null;
    favoriteQuarkInboxError.value = "请先选择夸克账号";
    return;
  }
  if (
    favoriteQuarkInboxAccountId.value === accountId &&
    (favoriteQuarkInbox.value || favoriteQuarkInboxLoading.value)
  ) {
    // 已加载或正在加载同一账号的「来自：分享」，直接复用。
    return;
  }
  const seq = ++favoriteInboxSeq;
  favoriteQuarkInboxAccountId.value = accountId;
  favoriteQuarkInboxLoading.value = true;
  favoriteQuarkInboxError.value = "";
  try {
    const root = await filesApi.list(accountId, "", { forceRefresh: true });
    if (seq !== favoriteInboxSeq) return;
    const inbox = root.items.find((item) => item.is_dir && isQuarkShareInboxName(item.name));
    if (!inbox) {
      favoriteQuarkInbox.value = null;
      favoriteQuarkInboxError.value = "未找到「来自：分享」，请先在夸克 App 中转存分享内容";
      return;
    }
    favoriteQuarkInbox.value = inbox;
    favoriteQuarkInboxAccountId.value = accountId;
  } catch (error) {
    if (seq !== favoriteInboxSeq) return;
    favoriteQuarkInbox.value = null;
    favoriteQuarkInboxAccountId.value = null;
    favoriteQuarkInboxError.value = getApiErrorMessage(error, "读取夸克「来自：分享」失败");
  } finally {
    if (seq === favoriteInboxSeq) favoriteQuarkInboxLoading.value = false;
  }
}

function onFavoriteLinkInput(event?: Event) {
  favoriteError.value = "";
  if (favoriteEditing.value) return;
  const target = event?.target as HTMLInputElement | null;
  const value = target?.value ?? favoriteLink.value;
  if (!value.trim() || isMagnetLink(value)) return;
  if (detectShareLinkProvider(value) !== "guangya") void ensureFavoriteQuarkInbox();
}

function onFavoriteProviderChange(value: string | number | boolean) {
  if (value !== "quark") return;
  favoriteProviderManual.value = "quark";
  favoriteError.value = "";
  if (!favoriteEditing.value && favoriteDetectedProvider.value !== "guangya") {
    void ensureFavoriteQuarkInbox();
  }
}

function openFavoriteFolderPicker() {
  if (!quarkAccounts.value.length) {
    toast.info("请先在「存储管理」添加夸克云盘账号");
    return;
  }
  if (!favoriteQuarkAccountId.value) favoriteQuarkAccountId.value = quarkAccounts.value[0]?.id ?? null;
  favoriteFolderPickerOpen.value = true;
}

// 选择器里切换了账号：清空已选收藏文件夹并重新定位「来自：分享」。
function onFavoriteQuarkAccountChange(next: number | string | boolean) {
  if (!next || Number(next) === favoriteQuarkAccountId.value) return;
  favoriteQuarkAccountId.value = Number(next);
  favoriteQuarkInbox.value = null;
  favoriteQuarkInboxAccountId.value = null;
  favoriteQuarkFolderId.value = "";
  favoriteQuarkParentFolderId.value = "";
  favoriteQuarkFolderName.value = "";
  void ensureFavoriteQuarkInbox();
}

function onFavoriteFolderResolved(payload: {
  accountId: number;
  accountName: string;
  parentId: string;
  parentDirId?: string;
  path: string;
  dirs?: string[];
}) {
  // 选择器里可能切换过账号：账号与收藏文件夹一起落定。
  if (payload.accountId) favoriteQuarkAccountId.value = payload.accountId;
  favoriteQuarkFolderId.value = payload.parentId;
  favoriteQuarkParentFolderId.value = payload.parentDirId || favoriteQuarkInbox.value?.id || "";
  const name = payload.path.split("/").filter(Boolean).pop() || "";
  favoriteQuarkFolderName.value = name;
  favoriteFolderPickerOpen.value = false;
  favoriteError.value = "";
}

async function submitFavorite() {
  if (favoriteSaving.value) return;
  const link = favoriteLink.value.trim();
  // #region buei:quark ingest local dir
  // 夸克 + 本地目录模式不需要分享链接。
  const quarkLocalOnly = favoriteProvider.value === "quark" && favoriteQuarkDirMode.value === "local";
  if (!link && !quarkLocalOnly) {
    // #endregion buei:quark ingest local dir
    favoriteError.value = "请填写分享链接";
    return;
  }
  const targetProvider = favoriteProvider.value;
  favoriteSaving.value = true;
  favoriteError.value = "";
  // #region buei:guangya magnet ingest
  const magnetWait = favoriteIsMagnet.value;
  if (magnetWait) startMagnetWaitHint();
  // #endregion buei:guangya magnet ingest
  try {
    if (targetProvider === "guangya") {
      const editingFavorite = favoriteEditing.value;
      const res = editingFavorite
        ? await bueiGuangyaShareApi.updateSaved(editingFavorite.id, {
            url: link,
            password: favoritePassword.value.trim(),
          })
        : await bueiGuangyaShareApi.parse({
            url: link,
            password: favoritePassword.value.trim(),
            // buei: 磁力解析可指定光鸭账号执行离线下载。
            account_id: favoriteIsMagnet.value ? favoriteMagnetAccountId.value || undefined : undefined,
          });
      if (res.need_password) {
        favoriteError.value = "该分享需要提取码";
        return;
      }
      // #region buei:guangya magnet ingest
      // 磁力收藏：先静默刷新收藏列表，保存位置才能按离线账号锁定（不能等套用后再刷新）。
      if (favoriteIsMagnet.value) await loadSavedLinks(true);
      // #endregion buei:guangya magnet ingest
      // #region buei:ingest-update
      // 更新时间单独保存，不重新解析分享链接；编辑时始终提交一次，便于清空。
      const scheduleTarget = res.saved_link_id || editingFavorite?.id || 0;
      if (scheduleTarget && (editingFavorite || favoriteUpdateWeekday.value >= 0)) {
        await bueiGuangyaShareApi.updateSavedSchedule(scheduleTarget, favoriteUpdatePayload());
      }
      // #endregion buei:ingest-update
      // #region buei:ingest custom title
      const guangyaTitle = favoriteTitle.value.trim();
      const guangyaLinkID = res.saved_link_id || editingFavorite?.id || 0;
      if (guangyaTitle && guangyaLinkID) {
        await bueiGuangyaShareApi.rename(guangyaLinkID, guangyaTitle);
      }
      // #endregion buei:ingest custom title
      applyParsedGuangya(res, link);
      if (!favoriteIsMagnet.value) await loadSavedLinks();
      if (guangyaTitle && guangyaLinkID) {
        const patched = savedLinks.value.find((item) => item.id === guangyaLinkID);
        if (patched) patched.title = guangyaTitle;
      }
      if (res.saved_link_id > 0) {
        activeFavoriteKey.value = `g:${res.saved_link_id}`;
      } else if (editingFavorite) {
        activeFavoriteKey.value = `g:${editingFavorite.id}`;
      }
      favoriteDialogOpen.value = false;
      toast.success(editingFavorite ? "光鸭收藏已更新" : "已添加光鸭收藏");
      return;
    }

    // #region buei:ingest custom title
    const customTitle = favoriteTitle.value.trim();
    // 收藏标题：只在手写了标题时改成它（留空保持原逻辑）。
    const applyFavoriteTitle = async (linkID: number) => {
      if (!linkID || !customTitle) return;
      await bueiGuangyaShareApi.rename(linkID, customTitle);
    };
    // #endregion buei:ingest custom title

    // #region buei:xunlei-share-flash
    if (targetProvider === "xunlei") {
      // 秒传 JSON 非必填：有就保存并立刻解析出文件列表，没有就只保存收藏。
      const jsonText = xunleiFlashJSONInput.value.trim();
      const editingId = xunleiPendingFavorite.value?.id || favoriteEditing.value?.id || 0;
      const saved = await bueiXunleiApi.save({ url: link, saved_link_id: editingId });
      const favoriteId = Number(saved.saved_link_id || 0) || editingId;
      xunleiPendingFavorite.value = null;
      xunleiFlashJSONInput.value = "";
      await loadSavedLinks();
      const link_ = savedLinks.value.find((item) => item.id === favoriteId);
      favoriteEditing.value = null;
      favoriteDialogOpen.value = false;
      if (!favoriteId) {
        toast.error("保存迅雷收藏失败");
        return;
      }
      if (!link_) {
        toast.success("已收藏迅雷分享");
        return;
      }
      if (!jsonText) {
        await applyFavoriteTitle(favoriteId);
        xunleiCustomTitle.value = !!customTitle;
        await bueiXunleiApi.savePresetJSON({
          favorite_id: favoriteId,
          flash_json: "",
          custom_title: !!customTitle,
        });
        xunleiFlashJSON.value = "";
        openXunleiFavoriteWithoutJSON(link_, "该收藏还没有秒传 JSON，点「填写 JSON」粘贴后再浏览文件");
        await loadSavedLinks();
        toast.success("已收藏迅雷分享");
        return;
      }
      await applyFavoriteTitle(favoriteId);
      // 手写了标题就记下来：入库时不再用目标文件夹名覆盖它，目标文件夹也保持原值。
      xunleiCustomTitle.value = !!customTitle;
      await bueiXunleiApi.savePresetJSON({
        favorite_id: favoriteId,
        flash_json: jsonText,
        custom_title: !!customTitle,
      });
      xunleiFlashJSON.value = jsonText;
      activeFavoriteKey.value = `g:${favoriteId}`;
      await parseXunleiFavorite(link_);
      await loadSavedLinks();
      toast.success("迅雷分享收藏已保存");
      return;
    }

    const accountId = favoriteQuarkAccountId.value;
    if (!accountId) {
      favoriteError.value = "请选择夸克账号";
      return;
    }
    // #region buei:quark ingest local dir
    const quarkLocalMode = favoriteQuarkDirMode.value === "local";
    if (quarkLocalMode) {
      if (!favoriteQuarkLocalDir.value.trim()) {
        favoriteError.value = "请选择本地目录";
        return;
      }
    } else if (!favoriteQuarkFolderId.value || !favoriteQuarkFolderName.value) {
      // #endregion buei:quark ingest local dir
      favoriteError.value = "请选择「来自：分享」下的收藏文件夹";
      return;
    }
    const payload = {
      account_id: accountId,
      // #region buei:quark ingest local dir
      // 本地目录模式没有链接与收藏文件夹；网盘目录模式保持原有逻辑。
      link: quarkLocalMode ? "" : link,
      folder_id: quarkLocalMode ? "" : favoriteQuarkFolderId.value,
      parent_folder_id: quarkLocalMode ? "" : favoriteQuarkParentFolderId.value,
      folder_name: quarkLocalMode ? "" : favoriteQuarkFolderName.value,
      local_dir: quarkLocalMode ? favoriteQuarkLocalDir.value.trim() : "",
      // #endregion buei:quark ingest local dir
      // #region buei:ingest-update
      ...favoriteUpdatePayload(),
      // #endregion buei:ingest-update
    };
    let saved: QuarkIngestFavorite;
    if (favoriteEditing.value) {
      saved = await bueiQuarkIngestApi.updateFavorite(favoriteEditing.value.id, payload);
    } else {
      saved = await bueiQuarkIngestApi.createFavorite(payload);
    }
    // #region buei:ingest custom title
    const quarkTitle = favoriteTitle.value.trim();
    if (quarkTitle && saved.id) {
      await bueiQuarkIngestApi.renameFavorite(saved.id, quarkTitle);
    }
    // #endregion buei:ingest custom title
    favoriteDialogOpen.value = false;
    await loadQuarkFavorites();
    const target = quarkFavorites.value.find((item) => item.id === saved.id);
    if (target) await selectQuarkFavorite(target);
    toast.success(favoriteEditing.value ? "收藏已更新" : "已添加夸克收藏");
  } catch (error) {
    favoriteError.value = getApiErrorMessage(error, "保存收藏失败");
  } finally {
    favoriteSaving.value = false;
    // #region buei:guangya magnet ingest
    if (magnetWait) stopMagnetWaitHint();
    // #endregion buei:guangya magnet ingest
  }
}

function errorText(error: unknown, fallback: string) {
  if (error instanceof ApiError && error.errorType === "aborted") return "";
  return getApiErrorMessage(error, fallback);
}

async function restoreBrowsePath(crumbs?: GuangyaShareBrowseCrumb[]) {
  if (!crumbs || crumbs.length <= 1) return;
  const root = { id: "", name: "全部文件", path: "" };
  const list: FolderCrumb[] = [];
  for (const crumb of crumbs) {
    const id = String(crumb?.id ?? "");
    if (list.length === 0 && id !== "") list.push({ ...root });
    if (!id && list.length > 0) break;
    const path = String(crumb?.path ?? "");
    const name = String(crumb?.name ?? "").trim() || path.split("/").filter(Boolean).pop() || "未命名目录";
    list.push({ id, name, path });
  }
  if (list.length <= 1) {
    pathStack.value = [{ ...root }];
    return;
  }
  const target = list[list.length - 1];
  if (!target.id) return;
  pathStack.value = list;
  scrollCrumbsToEnd();
  await loadFolder(target.id, target.path);
  if (folderErrors.value[target.id]) {
    pathStack.value = [{ ...root }];
    scrollCrumbsToEnd();
  }
}

function applyParsedGuangya(res: GuangyaShareParseResult, input: string) {
  provider.value = "guangya";
  activeQuarkFavorite.value = null;
  quarkSourceItems.value = [];
  quarkSourceError.value = "";
  if (res.saved_link_id > 0) activeFavoriteKey.value = `g:${res.saved_link_id}`;
  result.value = res;
  parsedURL.value = input;
  if (!res.need_code) password.value = "";
  folderGeneration += 1;
  folderCache.value = { "": res.items };
  loadingFolders.value = {};
  folderErrors.value = {};
  pathStack.value = [{ id: "", name: "全部文件", path: "" }];
  scrollCrumbsToEnd();
  if (!res.need_password) {
    void restoreBrowsePath(res.last_browse_path);
  }
  selectedIds.value = new Set();
  selectedMap.value = new Map();
  anchorIndex.value = -1;
  resetRenameRules();
  keyword.value = "";
  page.value = 1;
  sortKey.value = "name";
  sortDir.value = "asc";
  resetTmdbMatch();
  if (!res.need_password) {
    applyRenameReplace(res.rename_replace);
    applyDestinationForShare(res);
    passwordPrompt.value = false;
  }
}

async function parseShare(refreshSaved = true, savedID?: number) {
  if (interactionBusy.value) {
    toast.info("正在入库，请稍候");
    return;
  }
  const input = url.value.trim();
  if (!input) {
    toast.info("请先粘贴光鸭分享链接");
    return;
  }
  parseAbort?.abort();
  if (input !== parsedURL.value) {
    result.value = null;
    selectedIds.value = new Set();
    selectedMap.value = new Map();
    anchorIndex.value = -1;
  }
  const controller = new AbortController();
  parseAbort = controller;
  parsing.value = true;
  parseError.value = "";
  try {
    const res = await bueiGuangyaShareApi.parse(
      { url: input, password: password.value.trim(), saved_id: savedID },
      controller.signal,
    );
    if (controller.signal.aborted) return;
    // #region buei:guangya magnet ingest
    // 磁力收藏解析后静默刷新收藏列表，让 currentMagnetAccountID 能取到离线账号（锁定保存位置）。
    if (isMagnetLink(input)) await loadSavedLinks(true);
    // #endregion buei:guangya magnet ingest
    applyParsedGuangya(res, input);
    if (refreshSaved && activeFavoriteKey.value === null) void loadAllFavorites();
  } catch (error) {
    if (controller.signal.aborted) return;
    const message = errorText(error, "解析分享失败");
    parseError.value = message;
    if (message.includes("提取码")) passwordPrompt.value = true;
  } finally {
    if (parseAbort === controller) {
      parsing.value = false;
      parseAbort = null;
    }
  }
}

function resetParse() {
  parseAbort?.abort();
  parseAbort = null;
  parsing.value = false;
  parseError.value = "";
  result.value = null;
  parsedURL.value = "";
  password.value = "";
  passwordPrompt.value = false;
  activeFavoriteKey.value = null;
  folderGeneration += 1;
  folderCache.value = {};
  loadingFolders.value = {};
  folderErrors.value = {};
  pathStack.value = [{ id: "", name: "全部文件", path: "" }];
  selectedIds.value = new Set();
  selectedMap.value = new Map();
  anchorIndex.value = -1;
  resetRenameRules();
  keyword.value = "";
  page.value = 1;
  folderTitle.value = "";
  isSeries.value = true;
  season.value = 1;
  autoStrm.value = true;
  autoScrape.value = true;
  scrapeTaskId.value = null;
  embyRefresh.value = true;
  // #region buei:ingest emby library default
  embyMode.value = "library";
  // #endregion buei:ingest emby library default
  embyLibraryId.value = "";
  embyLibraries.value = [];
  sortKey.value = "name";
  sortDir.value = "asc";
  resetTmdbMatch();
}

async function loadFolder(parentID: string, parentPath: string) {
  if (!result.value || folderCache.value[parentID] || loadingFolders.value[parentID]) return;
  const generation = folderGeneration;
  setFolderLoading(parentID, true);
  setFolderError(parentID, "");
  try {
    const res = await bueiGuangyaShareApi.list({
      url: parsedURL.value || url.value.trim(),
      share_id: result.value.share_id,
      password: password.value.trim(),
      parent_id: parentID,
      parent_path: parentPath,
    });
    if (generation !== folderGeneration) return;
    folderCache.value = { ...folderCache.value, [parentID]: res.items };
  } catch (error) {
    if (generation !== folderGeneration) return;
    setFolderError(parentID, getApiErrorMessage(error, "加载文件夹失败"));
  } finally {
    if (generation === folderGeneration) setFolderLoading(parentID, false);
  }
}

async function enterFolder(item: GuangyaShareItem) {
  if (!item.is_dir) return;
  pathStack.value = [...pathStack.value, { id: item.id, name: item.name, path: item.path }];
  scrollCrumbsToEnd();
  keyword.value = "";
  page.value = 1;
  setFolderError(item.id, "");
  if (!folderCache.value[item.id]) {
    await loadFolder(item.id, item.path);
  }
}

async function navigateToCrumb(index: number) {
  if (index < 0 || index >= pathStack.value.length - 1) return;
  pathStack.value = pathStack.value.slice(0, index + 1);
  scrollCrumbsToEnd();
  keyword.value = "";
  page.value = 1;
  const crumb = pathStack.value[index];
  setFolderError(crumb.id, "");
  if (!folderCache.value[crumb.id]) {
    await loadFolder(crumb.id, crumb.path);
  }
}

function goUp() {
  void navigateToCrumb(pathStack.value.length - 2);
}

function onRowClick(item: GuangyaShareItem, event: MouseEvent) {
  if (provider.value === "quark") {
    if (!item.is_dir) toggleSelect(item, event);
    return;
  }
  if (item.is_dir) {
    void enterFolder(item);
    return;
  }
  if (isProcessed(item)) return;
  toggleSelect(item, event);
}

// 文件夹没有复选框，点击复选框列直接进入文件夹，避免出现“点了没反应”的死区。
function onCheckCellClick(item: GuangyaShareItem, event: MouseEvent) {
  if (item.is_dir) onRowClick(item, event);
}

async function refreshCurrentFolder() {
  // #region buei:xunlei-share-flash
  // 迅雷收藏是扁平文件列表：刷新 = 重新解析收藏里保存的秒传 JSON。
  if (provider.value === "xunlei") {
    anchorIndex.value = -1;
    const link = savedLinks.value.find((item) => item.id === Number(activeFavoriteKey.value?.slice(2)));
    if (link) await parseXunleiFavorite(link);
    return;
  }
  // #endregion buei:xunlei-share-flash
  if (provider.value === "quark") {
    anchorIndex.value = -1;
    // #region buei:quark ingest local dir
    if (quarkInLocalMode.value) {
      await loadQuarkLocalFiles();
      return;
    }
    // #endregion buei:quark ingest local dir
    await refreshQuarkFavoriteFiles();
    return;
  }
  anchorIndex.value = -1;
  const id = currentFolderID.value;
  const nextCache = { ...folderCache.value };
  delete nextCache[id];
  folderCache.value = nextCache;
  setFolderError(id, "");
  await loadFolder(id, currentFolderPath.value);
}

// 修改时间拆成「日期 / 时分秒」两行显示（与目标文件夹表格、项目目录对照表一致）。
function timeParts(value?: string) {
  const [date, clock] = (value ? formatTime(value) : "-").split(" ");
  return { date: date || "-", clock: clock || "" };
}

function toggleSort(key: SortKey) {
  if (sortKey.value !== key) {
    sortKey.value = key;
    sortDir.value = "asc";
    return;
  }
  // 同一列循环：升序 → 降序 → 取消排序。
  if (sortDir.value === "asc") {
    sortDir.value = "desc";
    return;
  }
  sortKey.value = null;
}

async function resolveDirectoryCrumbs(
  accountId: number,
  basePath: string,
  baseDirs: string[],
  segments: string[],
) {
  const crumbs: { id: string; name: string }[] = [{ id: "", name: "根目录" }];
  const baseParts = baseDirs.length
    ? [...baseDirs]
    : basePath
        .split("/")
        .map((part) => part.trim())
        .filter(Boolean);
  const parts = [...baseParts, ...segments];
  const forceFrom = Math.max(0, baseParts.length - 1);
  let parentId = "";
  for (let index = 0; index < parts.length; index++) {
    const name = parts[index];
    // 基础目录前面的层级优先用缓存；最后一级基础目录和新建的标题/季数目录强制刷新。
    const res = await filesApi.list(accountId, parentId, { forceRefresh: index >= forceFrom });
    const folder = res.items.find((item) => item.is_dir && item.name === name);
    if (!folder) throw new Error(`未找到目录：${name}`);
    parentId = folder.id;
    crumbs.push({ id: folder.id, name: folder.name });
  }
  return crumbs;
}

async function openTransferLocation(base: DestinationBase, segments: string[]) {
  if (!base.accountId) return;
  let crumbs: { id: string; name: string }[];
  let fallback = false;
  try {
    crumbs = await resolveDirectoryCrumbs(base.accountId, base.path, base.dirs, segments);
  } catch {
    try {
      crumbs = await resolveDirectoryCrumbs(base.accountId, base.path, base.dirs, []);
      fallback = true;
    } catch {
      toast.error("无法定位保存位置，请到前台文件页手动打开目标目录");
      return;
    }
  }
  if (fallback) {
    toast.info("目标文件夹暂未出现，已打开基础目录");
  }
  try {
    const failure = await router.push({
      path: "/",
      query: buildBrowserLocationQuery({ accountId: base.accountId, crumbs }),
    });
    if (failure) {
      toast.info("已取消跳转，可稍后手动打开前台页面");
    }
  } catch {
    toast.error("打开前台页面失败");
  }
}

async function flattenQuarkFavorite() {
  const favorite = activeQuarkFavorite.value;
  if (!favorite || interactionBusy.value) return;
  const ok = await confirm({
    title: "平铺目录",
    message:
      "将递归移动收藏文件夹内所有子文件夹中的文件到当前目录，并删除所有子文件夹。文件名冲突时会自动追加 (1)、(2)…。是否继续？",
    confirmText: "开始平铺",
    danger: true,
  }).catch(() => false);
  if (!ok) return;
  quarkFlattening.value = true;
  try {
    const res = await bueiQuarkIngestApi.flatten(favorite.account_id, favorite.id);
    clearSelection();
    const extra = res.renamed ? `，重命名 ${res.renamed} 个` : "";
    toast.success(`已移动 ${res.moved} 个文件，删除 ${res.deleted_folders} 个文件夹${extra}`);
    await refreshQuarkFavoriteFiles();
  } catch (error) {
    toast.error(getApiErrorMessage(error, "平铺目录失败"));
  } finally {
    quarkFlattening.value = false;
  }
}

async function deleteQuarkSelectedFiles() {
  const favorite = activeQuarkFavorite.value;
  const ids = selectedFiles.value.map((item) => item.id).filter(Boolean);
  if (!favorite || !ids.length || interactionBusy.value) return;
  const ok = await confirm({
    title: "确认删除",
    message: `确定要将选中的 ${ids.length} 个文件移入回收站吗？`,
    confirmText: "删除",
    danger: true,
  }).catch(() => false);
  if (!ok) return;
  quarkDeleting.value = true;
  try {
    await filesApi.deleteFiles({
      account_id: favorite.account_id,
      file_ids: ids,
      parent_id: favorite.folder_id,
    });
    clearSelection();
    toast.success(`已删除到回收站 ${ids.length} 个文件`);
    await refreshQuarkFavoriteFiles();
  } catch (error) {
    toast.error(getApiErrorMessage(error, "删除文件失败"));
  } finally {
    quarkDeleting.value = false;
  }
}

// #region buei:quark ingest local dir
// 删除本地目录里勾选的条目（只删本地文件，不动光鸭网盘）。
async function deleteQuarkLocalSelectedFiles() {
  const dir = quarkLocalDir.value;
  const files = selectedFiles.value;
  if (!dir || !files.length || interactionBusy.value) return;
  const ok = await confirm({
    title: "确认删除本地文件",
    message: `确定要删除本地目录里的 ${files.length} 个文件吗？删除后无法恢复。`,
    confirmText: "删除",
    danger: true,
  }).catch(() => false);
  if (!ok) return;
  quarkLocalDeleting.value = true;
  try {
    await bueiQuarkIngestApi.localDirDelete(dir, files.map((file) => file.name));
    clearSelection();
    toast.success(`已删除本地文件 ${files.length} 个`);
    await loadQuarkLocalFiles();
  } catch (error) {
    toast.error(getApiErrorMessage(error, "删除本地文件失败"));
  } finally {
    quarkLocalDeleting.value = false;
  }
}
// #endregion buei:quark ingest local dir

// 手动把勾选的文件标记为已入库（不动网盘，只写收藏的入库历史）。
async function markTransferredSelected() {
  if (!result.value || marking.value || transferring.value) return;
  const files = selectedFiles.value;
  if (!files.length) {
    toast.info("请先勾选要标记的文件");
    return;
  }
  if (!result.value.saved_link_id) {
    toast.error("收藏记录不存在，请重新打开收藏");
    return;
  }
  marking.value = true;
  try {
    if (provider.value === "xunlei") {
      await bueiXunleiApi.markTransferred({
        saved_link_id: result.value.saved_link_id,
        files: files.map((file) => ({
          path: file.id,
          original_name: file.name,
          new_name: file.name,
        })),
      });
    } else {
      await bueiGuangyaShareApi.markTransferred(
        result.value.saved_link_id,
        files.map((file) => ({ file_id: file.id, original_name: file.name })),
      );
    }
    if (result.value) {
      const now = new Date().toISOString();
      const merged = new Map((result.value.transferred_files ?? []).map((file) => [file.file_id, file]));
      for (const file of files) {
        merged.set(file.id, {
          file_id: file.id,
          original_name: file.name,
          new_name: file.name,
          account_id: 0,
          target_parent_id: "",
          status: "transferred",
          updated_at: now,
        });
      }
      result.value = { ...result.value, transferred_files: [...merged.values()] };
    }
    const nextIds = new Set(selectedIds.value);
    const nextMap = new Map(selectedMap.value);
    for (const file of files) {
      nextIds.delete(file.id);
      nextMap.delete(file.id);
    }
    selectedIds.value = nextIds;
    selectedMap.value = nextMap;
    toast.success(`已标记 ${files.length} 个文件为已入库`);
  } catch (error) {
    toast.error(getApiErrorMessage(error, "标记已入库失败"));
  } finally {
    marking.value = false;
  }
}

async function discardSelected() {
  if (!result.value || discarding.value || transferring.value) return;
  const files = selectedFiles.value;
  if (!files.length) {
    toast.info("请先勾选要丢弃的文件");
    return;
  }
  const ok = await confirm({
    title: "标记为已丢弃？",
    message: `将 ${files.length} 个文件标记为已丢弃。行会置灰并跳过批量选择，但仍可通过复选框单独选中后入库。`,
    confirmText: "标记丢弃",
    cancelText: "取消",
    danger: false,
  }).catch(() => false);
  if (!ok) return;

  discarding.value = true;
  try {
    if (!result.value.saved_link_id) {
      toast.error("收藏记录不存在，请重新打开收藏");
      return;
    }
    // #region buei:xunlei-share-flash
    // 迅雷收藏走自己的丢弃接口（同样写光鸭收藏的转存历史表）。
    if (provider.value === "xunlei") {
      await bueiXunleiApi.discard({
        saved_link_id: result.value.saved_link_id,
        files: files.map((file) => ({
          path: file.id,
          original_name: file.name,
          new_name: file.name,
        })),
      });
    } else {
      // #endregion buei:xunlei-share-flash
      await bueiGuangyaShareApi.discard(
        result.value.saved_link_id,
        files.map((file) => ({ file_id: file.id, original_name: file.name })),
      );
      // #region buei:xunlei-share-flash
    }
    // #endregion buei:xunlei-share-flash
    if (result.value) {
      const now = new Date().toISOString();
      const merged = new Map((result.value.transferred_files ?? []).map((file) => [file.file_id, file]));
      for (const file of files) {
        merged.set(file.id, {
          file_id: file.id,
          original_name: file.name,
          new_name: file.name,
          account_id: 0,
          target_parent_id: "",
          status: "discarded",
          updated_at: now,
        });
      }
      result.value = { ...result.value, transferred_files: [...merged.values()] };
    }
    const nextIds = new Set(selectedIds.value);
    const nextMap = new Map(selectedMap.value);
    for (const file of files) {
      nextIds.delete(file.id);
      nextMap.delete(file.id);
    }
    selectedIds.value = nextIds;
    selectedMap.value = nextMap;
    toast.success(`已丢弃 ${files.length} 个文件`);
  } catch (error) {
    toast.error(getApiErrorMessage(error, "标记丢弃失败"));
  } finally {
    discarding.value = false;
  }
}

function submitTransfer() {
  if (interactionBusy.value) return;
  if (provider.value === "quark") {
    submitQuarkTransfer();
    return;
  }
  if (!result.value) return;
  if (!selectedItems.value.length) {
    toast.info("请先勾选要入库的文件");
    return;
  }
  if (!destination.value.accountId) {
    toast.info("请先选择入库账号和目录");
    return;
  }
  if (!sanitizedFolderTitle.value) {
    toast.info("请填写目标文件夹名");
    return;
  }
  if (renameReplaceError.value) {
    toast.error(`替换规则的正则表达式无效：${renameReplaceError.value}`);
    return;
  }
  const base = { ...destination.value };
  const previews = renamePreviewRows.value;
  const changedRows = previews.filter((row) => row.newName !== row.oldName);
  const files = orderedSelectedFiles.value.map((item) => ({
    fileId: item.id,
    originalName: item.name,
    newName: renamedNameFor(item),
    isDir: false,
  }));
  const browsePath = pathStack.value.map((crumb) => ({ id: crumb.id, name: crumb.name, path: crumb.path }));
  const renameRules = renameReplaceRules.value
    .filter((rule) => !!rule.find)
    .map((rule) => ({ find: rule.find, replaceWith: rule.replaceWith }));
  const renameReplace = {
    enabled: renameReplaceOn.value && renameRules.length > 0 && !renameReplaceError.value,
    find: renameRules[0]?.find ?? "",
    replaceWith: renameRules[0]?.replaceWith ?? "",
    rules: renameRules,
  };
  pendingTransfer.value = {
    // #region buei:xunlei-share-flash
    // 迅雷分享走自己的入库接口，其余仍走光鸭分享/夸克入库。
    provider: provider.value === "xunlei" ? "xunlei" : "guangya",
    // #endregion buei:xunlei-share-flash
    target: `${base.accountName || "未选择账号"} · ${targetPath.value}`,
    count: selectedItems.value.length,
    renames: changedRows,
    files,
    browsePath,
    renameReplace,
    autoStrm: autoStrm.value,
    // 保存用户偏好；真正是否刮削由后端结合 STRM 开关判断。
    autoScrape: autoScrape.value && scrapeAvailable.value,
    scrapeTaskId: scrapeTaskId.value ? Number(scrapeTaskId.value) : 0,
    refreshEmby: embyEffective.value,
    embyConfigId: embyConfigId.value,
    embyMode: embyMode.value,
    embyLibraryId: embyLibraryId.value,
    unchangedCount: previews.length - changedRows.length,
    segments: [...targetSegments.value],
    base,
    title: sanitizedFolderTitle.value,
    season: seasonNumber.value,
    series: isSeries.value,
  };
  transferDone.value = false;
  transferConfirmOpen.value = true;
}

function submitQuarkTransfer() {
  const favorite = activeQuarkFavorite.value;
  if (!favorite) {
    toast.info("请先从左侧选择夸克收藏");
    return;
  }
  if (!selectedFiles.value.length) {
    toast.info("请先勾选要入库的文件");
    return;
  }
  // #region buei:quark ingest flash to guangya
  if (quarkFlashOn.value) {
    if (!destination.value.accountId) {
      toast.info("请选择秒传目标光鸭账号内的保存位置");
      return;
    }
    if (!guangyaAccounts.value.some((account) => account.id === destination.value.accountId)) {
      toast.info("秒传目标必须是光鸭云盘账号");
      return;
    }
  } else if (destination.value.accountId !== favorite.account_id) {
    toast.info("请选择当前夸克账号内的保存位置");
    return;
  }
  // #endregion buei:quark ingest flash to guangya
  if (!sanitizedFolderTitle.value) {
    toast.info("请填写目标文件夹名称");
    return;
  }
  if (renameReplaceError.value) {
    toast.error(`替换规则的正则表达式无效：${renameReplaceError.value}`);
    return;
  }
  const base = { ...destination.value, dirs: [...destination.value.dirs] };
  const previews = renamePreviewRows.value;
  const changedRows = previews.filter((row) => row.newName !== row.oldName);
  const files = orderedSelectedFiles.value.map((item) => ({
    fileId: item.id,
    originalName: item.name,
    newName: renamedNameFor(item),
    isDir: false,
    // #region buei:quark ingest local dir
    localPath: quarkInLocalMode.value ? item.id : "",
    // #endregion buei:quark ingest local dir
  }));
  const renameRules = renameReplaceRules.value
    .filter((rule) => !!rule.find)
    .map((rule) => ({ find: rule.find, replaceWith: rule.replaceWith }));
  const renameReplace = {
    enabled: renameReplaceOn.value && renameRules.length > 0 && !renameReplaceError.value,
    find: renameRules[0]?.find ?? "",
    replaceWith: renameRules[0]?.replaceWith ?? "",
    rules: renameRules,
  };
  pendingTransfer.value = {
    provider: "quark",
    target: `${base.accountName || favorite.accountName} · ${targetPath.value}`,
    count: files.length,
    renames: changedRows,
    files,
    browsePath: [],
    renameReplace,
    autoStrm: autoStrm.value,
    autoScrape: autoScrape.value && scrapeAvailable.value,
    scrapeTaskId: scrapeTaskId.value ? Number(scrapeTaskId.value) : 0,
    refreshEmby: embyEffective.value,
    embyConfigId: embyConfigId.value,
    embyMode: embyMode.value,
    embyLibraryId: embyLibraryId.value,
    unchangedCount: Math.max(0, files.length - changedRows.length),
    segments: [...targetSegments.value],
    base,
    title: sanitizedFolderTitle.value,
    season: seasonNumber.value,
    series: isSeries.value,
    quarkFavoriteId: favorite.id,
    quarkAccountId: favorite.account_id,
    quarkSourceParentId: favorite.folder_id,
    quarkSourceFolderParentId: favorite.parent_folder_id,
    quarkSourceFolderName: favorite.folder_name,
    // #region buei:quark ingest flash to guangya
    flashToGuangya: quarkFlashOn.value,
    flashAccountId: quarkFlashOn.value ? destination.value.accountId : 0,
    // #region buei:quark ingest local dir
    useLocalDir: quarkInLocalMode.value,
    localDir: quarkInLocalMode.value ? quarkLocalDir.value : "",
    // #endregion buei:quark ingest local dir
    // #endregion buei:quark ingest flash to guangya
  };
  transferDone.value = false;
  transferConfirmOpen.value = true;
}

function resetTransferDialog() {
  transferConfirmOpen.value = false;
  transferDone.value = false;
  pendingTransfer.value = null;
  // 进度只在这一个弹窗里展示，关闭后停止轮询。
  stopScrapePolling();
  stopProgressPolling();
  progressIdRef = "";
  transferPhase.value = "";
  scrapeWatchId = 0;
  // #region buei:quark ingest flash to guangya
  resetTransferFiles();
  ingestCanceling.value = false;
  flashMissed.value = false;
  // #endregion buei:quark ingest flash to guangya
}

// #region buei:quark ingest flash to guangya
function resetTransferFiles() {
  transferFiles.value = {};
}

// 按后端进度更新逐文件状态（后端每次都返回完整 files 表）。
function applyQuarkProgress(progress: QuarkIngestProgress) {
  if (progress.files) transferFiles.value = progress.files;
}

// 入库请求结束后再取一次进度，确保「已秒传」/未命中提示一定展示出来。
async function syncQuarkTransferRows(id: string) {
  if (!id) return;
  try {
    const progress = await bueiQuarkIngestApi.progress(id);
    if (progress.found) applyQuarkProgress(progress);
  } catch {
    // 忽略：轮询或本地状态兜底
  }
}

type TransferDownloadRow = {
  id: string;
  name: string;
  detail: string;
  percent: number;
  tone: "active" | "done" | "failed";
};

// 每个文件一行：等待下载 / 下载中 / 100% 等待秒传 / 已秒传 / 未命中提示；
// 普传模式下改为：等待上传 / 上传中 / 已上传。
const transferDownloadRows = computed<TransferDownloadRow[]>(() => {
  const pending = pendingTransfer.value;
  if (!pending?.flashToGuangya) return [];
  // 秒传未命中后改普传：文件已在本地，不再有下载与秒传阶段。
  const uploadOnly = pending.normalUpload === true;
  // #region buei:quark ingest local dir
  // 本地目录模式：文件已经在本地目录里，没有下载步骤。
  const localReady = pending.useLocalDir === true;
  // #endregion buei:quark ingest local dir
  return pending.files.map((file) => {
    const state = transferFiles.value[file.fileId];
    const stage = state?.stage || "queued";
    const name = state?.name || file.newName || file.originalName;
    const total = state?.total || 0;
    const downloaded = state?.downloaded || 0;
    const speed = state?.speed || 0;

    let percent = 0;
    if (
      stage === "flashed" ||
      stage === "uploaded" ||
      stage === "failed" ||
      stage === "downloaded"
    ) {
      percent = 100;
    } else if (total > 0) {
      percent = Math.min(100, Math.max(0, Math.round((downloaded / total) * 100)));
    }

    let detail = uploadOnly ? "等待上传" : localReady ? "等待秒传" : "等待下载";
    if (stage === "flashed") {
      detail = "已秒传";
    } else if (stage === "uploaded") {
      detail = "已上传";
    } else if (stage === "failed") {
      detail = state?.message || "入库失败";
    } else if (stage === "downloaded") {
      detail = uploadOnly ? "等待上传" : localReady ? "等待秒传" : "100% · 等待秒传";
    } else if (stage === "uploading") {
      const parts: string[] = [];
      if (total > 0) {
        parts.push(`${Math.round((downloaded / total) * 100)}%`);
        parts.push(`${formatSize(downloaded)} / ${formatSize(total)}`);
      } else if (downloaded > 0) {
        parts.push(formatSize(downloaded));
      }
      if (speed > 0) parts.push(`${formatSize(speed)}/s`);
      detail = ["上传中", ...parts].join(" · ");
    } else if (stage === "downloading" && uploadOnly) {
      detail = "等待上传";
    } else if (stage === "downloading") {
      const parts: string[] = [];
      if (total > 0) {
        parts.push(`${formatSize(downloaded)} / ${formatSize(total)}`);
      } else if (downloaded > 0) {
        parts.push(formatSize(downloaded));
      }
      if (speed > 0) parts.push(`${formatSize(speed)}/s`);
      detail = parts.join(" · ") || "下载中…";
    }

    const tone: TransferDownloadRow["tone"] =
      stage === "flashed" || stage === "uploaded"
        ? "done"
        : stage === "failed"
          ? "failed"
          : "active";
    return { id: file.fileId, name, detail, percent, tone };
  });
});

const canCancelTransfer = computed(
  () =>
    transferDownloadRows.value.length > 0 &&
    (transferPhase.value === "download" || transferPhase.value === "upload") &&
    !ingestCanceling.value,
);

async function cancelQuarkIngest() {
  const id = progressIdRef;
  if (!id || ingestCanceling.value) return;
  ingestCanceling.value = true;
  try {
    await bueiQuarkIngestApi.cancel(id);
  } catch (error) {
    toast.error(getApiErrorMessage(error, "取消入库失败"));
    ingestCanceling.value = false;
  }
}
// #endregion buei:quark ingest flash to guangya

function cancelTransferConfirm() {
  if (transferring.value) return;
  resetTransferDialog();
}

function stayAfterTransfer() {
  targetFilesRefreshKey.value += 1;
  resetTransferDialog();
  toast.success("入库完成");
}

async function openAfterTransfer() {
  const pending = pendingTransfer.value;
  resetTransferDialog();
  if (pending) await openTransferLocation(pending.base, pending.segments);
}

const transferPhaseLabel = computed(() => {
  switch (transferPhase.value) {
    case "rename":
      return "重命名中…";
    // #region buei:quark ingest flash to guangya
    case "download":
      return "下载中…";
    case "flash":
      return "秒传中…";
    // #endregion buei:quark ingest flash to guangya
    case "strm":
      return "生成 STRM 中…";
    case "scrape":
      return "启动刮削中…";
    case "emby":
      return "刷库中…";
    case "done":
      return "即将完成…";
    case "failed":
      return "处理失败";
    default:
      return "入库中…";
  }
});

function newProgressId() {
  const cryptoApi = globalThis.crypto;
  if (cryptoApi && typeof cryptoApi.randomUUID === "function") return cryptoApi.randomUUID();
  return `gys-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function stopProgressPolling() {
  if (progressTimer !== undefined) {
    window.clearTimeout(progressTimer);
    progressTimer = undefined;
  }
}

function isProgressFinished(phase: string) {
  return phase === "done" || phase === "failed";
}

// 轮询入库阶段；请求返回后如果刮削/刷库还在后台跑，继续轮询到真正结束。
async function pollTransferProgress(id: string, source: Provider) {
  stopProgressPolling();
  try {
    const progress =
      source === "quark"
        ? await bueiQuarkIngestApi.progress(id)
        : source === "xunlei"
          ? await bueiXunleiApi.progress(id)
          : await bueiGuangyaShareApi.progress(id);
    if (progressIdRef !== id) return;
    if (progress.found && progress.phase) {
      transferPhase.value = progress.phase as TransferPhase;
      // 只有刷库阶段的错误才落到 Emby 步骤；未命中秒传的长文案留在下载行里。
      if (progress.error && progress.phase === "emby") {
        transferResult.value.embyError = progress.error;
      }
      // #region buei:quark ingest flash to guangya
      if (source === "quark") applyQuarkProgress(progress as QuarkIngestProgress);
      // #endregion buei:quark ingest flash to guangya
    }
  } catch {
    // 忽略单次失败，下一轮继续。
  } finally {
    if (progressIdRef === id && !isProgressFinished(transferPhase.value)) {
      progressTimer = window.setTimeout(() => void pollTransferProgress(id, source), 800);
    }
  }
}

async function confirmTransfer() {
  const pending = pendingTransfer.value;
  if (!pending || transferring.value || interactionBusy.value) return;
  if (pending.provider === "quark") {
    await confirmQuarkTransfer(pending);
    return;
  }
  // #region buei:xunlei-share-flash
  if (pending.provider === "xunlei") {
    await confirmXunleiTransfer(pending);
    return;
  }
  // #endregion buei:xunlei-share-flash
  if (!result.value) return;
  transferring.value = true;
  transferPhase.value = "transfer";
  const progressId = newProgressId();
  progressIdRef = progressId;
  void pollTransferProgress(progressId, "guangya");
  let completed = false;
  let renamed = 0;
  let renameSkipped = 0;
  let renameScheduled = false;
  let strmGenerated = 0;
  let strmMatched = false;
  let strmScheduled = false;
  let strmError = "";
  try {
    const res = await bueiGuangyaShareApi.transfer({
      url: parsedURL.value || url.value.trim(),
      share_id: result.value.share_id,
      password: password.value.trim(),
      saved_link_id: result.value.saved_link_id,
      file_ids: selectedItems.value.map((item) => item.id),
      account_id: pending.base.accountId,
      parent_id: pending.base.parentId,
      target_path: pending.segments,
      base_path: pending.base.path || "/",
      base_dirs: pending.base.dirs,
      title: pending.title,
      season: pending.season,
      is_series: pending.series,
      files: pending.files.map((file) => ({
        file_id: file.fileId,
        original_name: file.originalName,
        new_name: file.newName,
        is_dir: file.isDir,
        // #region buei:quark ingest local dir
        ...(pending.useLocalDir ? { local_path: file.localPath || "" } : {}),
        // #endregion buei:quark ingest local dir
      })),
      browse_path: pending.browsePath,
      rename_replace: {
        enabled: pending.renameReplace.enabled,
        find: pending.renameReplace.find,
        replace_with: pending.renameReplace.replaceWith,
        rules: pending.renameReplace.rules.map((rule) => ({
          find: rule.find,
          replace_with: rule.replaceWith,
        })),
      },
      auto_strm: pending.autoStrm,
      auto_scrape: pending.autoScrape,
      auto_scrape_task_id: pending.scrapeTaskId,
      refresh_emby: pending.refreshEmby,
      emby_config_id: pending.embyConfigId,
      emby_mode: pending.embyMode,
      emby_library_id: pending.embyLibraryId,
      progress_id: progressId,
    });
    completed = res.completed;
    renamed = res.renamed;
    renameSkipped = res.rename_skipped;
    renameScheduled = res.rename_scheduled;
    strmGenerated = res.strm_generated || 0;
    strmMatched = !!res.strm_matched;
    strmScheduled = !!res.strm_scheduled;
    strmError = res.strm_error || "";
    transferResult.value = {
      renamed,
      renameSkipped,
      // 光鸭分享入库没有秒传/普传统计。
      missed: 0,
      uploaded: 0,
      strmGenerated,
      strmMatched,
      strmError,
      scrapeStarted: !!res.scrape_started,
      scrapeError: res.scrape_error || "",
      embyRefreshed: !!res.emby_refreshed,
      embyScheduled: !!res.emby_scheduled,
      embyError: res.emby_error || "",
    };
    if (res.scrape_started && pending.scrapeTaskId) {
      scrapeProgress.value = null;
      watchScrapeProgress(Number(pending.scrapeTaskId));
    }
    if (completed && result.value && pending.files.length) {
      const now = new Date().toISOString();
      const merged = new Map((result.value.transferred_files ?? []).map((file) => [file.file_id, file]));
      for (const file of pending.files) {
        merged.set(file.fileId, {
          file_id: file.fileId,
          original_name: file.originalName,
          new_name: file.newName,
          account_id: pending.base.accountId,
          target_parent_id: pending.base.parentId,
          status: "transferred",
          updated_at: now,
        });
      }
      result.value = { ...result.value, transferred_files: [...merged.values()] };
    }
    clearSelection();
    if (!completed) {
      const followUps = [
        renameScheduled ? "重命名" : "",
        strmScheduled ? "STRM 生成" : "",
        strmScheduled && pending.autoScrape ? "刮削" : "",
        pending.refreshEmby ? "Emby 刷库" : "",
      ].filter(Boolean);
      toast.info(
        followUps.length
          ? `入库任务已提交，完成后会自动执行${followUps.join("与")}，请稍后查看`
          : "入库任务已提交，内容较多时可能需要稍等片刻",
      );
    }
  } catch (error) {
    toast.error(getApiErrorMessage(error, "入库失败"));
    return;
  } finally {
    transferring.value = false;
    if (completed) {
      transferDone.value = true;
      targetFilesRefreshKey.value += 1;
      // 刮削/刷库仍在后台时保留轮询，弹窗里能看到它们的真实状态。
      const asyncPending = !!(transferResult.value.scrapeStarted || transferResult.value.embyScheduled);
      if (!asyncPending) {
        stopProgressPolling();
        progressIdRef = "";
        transferPhase.value = "";
      }
    } else {
      resetTransferDialog();
    }
  }
}

async function refreshQuarkAfterIngest() {
  await loadQuarkFavorites();
  const favorite = activeQuarkFavorite.value;
  if (!favorite) return;
  const current = quarkFavorites.value.find((item) => item.id === favorite.id);
  if (current) {
    activeQuarkFavorite.value = current;
    // #region buei:quark ingest local dir
    if (quarkInLocalMode.value) {
      await loadQuarkLocalFiles();
      return;
    }
    // #endregion buei:quark ingest local dir
    await refreshQuarkFavoriteFiles();
  }
}

// #region buei:xunlei-share-flash
// 迅雷分享入库：用解析阶段拿到的 gcid/size 直接秒传到光鸭，再走重命名后的联动动作。
async function confirmXunleiTransfer(pending: PendingTransfer) {
  transferring.value = true;
  transferPhase.value = "transfer";
  const progressId = newProgressId();
  progressIdRef = progressId;
  void pollTransferProgress(progressId, "xunlei");
  try {
    // 先保存选项，入库失败也不会丢。
    await saveXunleiPreset(Number(activeFavoriteKey.value?.slice(2) || 0)).catch(() => undefined);
    const res = await bueiXunleiApi.transfer({
      account_id: pending.base.accountId,
      parent_id: pending.base.parentId,
      base_path: pending.base.path || "/",
      base_dirs: pending.base.dirs,
      target_path: pending.segments,
      title: pending.title,
      season: pending.season,
      is_series: pending.series,
      auto_strm: pending.autoStrm,
      auto_scrape: pending.autoScrape,
      auto_scrape_task_id: pending.scrapeTaskId,
      refresh_emby: pending.refreshEmby,
      emby_config_id: pending.embyConfigId,
      emby_mode: pending.embyMode,
      emby_library_id: pending.embyLibraryId,
      progress_id: progressId,
      saved_link_id: Number(activeFavoriteKey.value?.slice(2) || 0),
      entries: xunleiFiles.value.map((file) => ({
        path: file.path,
        name: file.name,
        size: file.size,
        gcid: file.gcid,
        md5: file.md5 || "",
      })),
      files: pending.files.map((file) => ({ path: file.fileId, new_name: file.newName })),
    });
    transferResult.value = {
      renamed: res.renamed || 0,
      renameSkipped: 0,
      missed: res.missed || 0,
      uploaded: 0,
      strmGenerated: res.strm_generated || 0,
      strmMatched: !!res.strm_matched,
      strmError: res.strm_error || "",
      scrapeStarted: !!res.scrape_started,
      scrapeError: res.scrape_error || "",
      embyRefreshed: !!res.emby_refreshed,
      embyScheduled: !!res.emby_scheduled,
      embyError: res.emby_error || "",
    };
    if (res.scrape_started && pending.scrapeTaskId) {
      scrapeProgress.value = null;
      watchScrapeProgress(Number(pending.scrapeTaskId));
    }
    flashMissed.value = (res.missed || 0) > 0;
    // 回填「已入库」标记，无需重新解析分享。
    const flashed = (res as { flashed_files?: { path: string; original_name: string; new_name: string }[] }).flashed_files || [];
    if (result.value && flashed.length) {
      const now = new Date().toISOString();
      const merged = new Map((result.value.transferred_files ?? []).map((file) => [file.file_id, file]));
      for (const file of flashed) {
        merged.set(file.path, {
          file_id: file.path,
          original_name: file.original_name,
          new_name: file.new_name,
          account_id: 0,
          target_parent_id: "",
          status: "transferred",
          updated_at: now,
        });
      }
      result.value = { ...result.value, transferred_files: [...merged.values()] };
    }
    clearSelection();
    transferDone.value = true;
    targetFilesRefreshKey.value += 1;
    const asyncPending = !!(res.scrape_started || res.emby_scheduled);
    if (!asyncPending) {
      stopProgressPolling();
      progressIdRef = "";
      transferPhase.value = "";
    }
  } catch (error) {
    const message = getApiErrorMessage(error, "入库失败");
    // 迅雷没有普传兜底，未命中也要明确提示。
    toast.error(message);
    flashMissed.value = false;
    stopProgressPolling();
    progressIdRef = "";
    transferPhase.value = "failed";
    parseError.value = message;
  } finally {
    transferring.value = false;
  }
}
// #endregion buei:xunlei-share-flash

async function confirmQuarkTransfer(pending: PendingTransfer) {
  if (!pending.quarkFavoriteId || !pending.quarkAccountId) return;
  // #region buei:quark ingest local dir
  // 本地目录模式没有夸克收藏文件夹。
  if (!pending.useLocalDir && !pending.quarkSourceParentId) return;
  // #endregion buei:quark ingest local dir
  transferring.value = true;
  transferPhase.value = "transfer";
  // #region buei:quark ingest flash to guangya
  resetTransferFiles();
  ingestCanceling.value = false;
  flashMissed.value = false;
  // #endregion buei:quark ingest flash to guangya
  const progressId = newProgressId();
  progressIdRef = progressId;
  void pollTransferProgress(progressId, "quark");
  try {
    const payload: QuarkIngestPayload = {
      // 源账号始终是收藏所属的夸克账号；秒传模式下 base 指向光鸭账号。
      account_id: pending.quarkAccountId || pending.base.accountId,
      favorite_id: pending.quarkFavoriteId,
      source_parent_id: pending.quarkSourceParentId || "",
      source_folder_parent_id: pending.quarkSourceFolderParentId || "",
      source_folder_name: pending.quarkSourceFolderName || "",
      file_ids: pending.files.map((file) => file.fileId),
      parent_id: pending.base.parentId,
      target_path: pending.segments,
      base_path: pending.base.path || "/",
      base_dirs: pending.base.dirs,
      title: pending.title,
      season: pending.season,
      is_series: pending.series,
      files: pending.files.map((file) => ({
        file_id: file.fileId,
        original_name: file.originalName,
        new_name: file.newName,
        is_dir: file.isDir,
      })),
      rename_replace: {
        enabled: pending.renameReplace.enabled,
        find: pending.renameReplace.find,
        replace_with: pending.renameReplace.replaceWith,
        rules: pending.renameReplace.rules.map((rule) => ({
          find: rule.find,
          replace_with: rule.replaceWith,
        })),
      },
      auto_strm: pending.autoStrm,
      auto_scrape: pending.autoScrape,
      auto_scrape_task_id: pending.scrapeTaskId,
      refresh_emby: pending.refreshEmby,
      emby_config_id: pending.embyConfigId,
      emby_mode: pending.embyMode,
      emby_library_id: pending.embyLibraryId,
      progress_id: progressId,
      // #region buei:quark ingest flash to guangya
      flash_to_guangya: pending.flashToGuangya === true,
      flash_account_id: pending.flashToGuangya ? pending.flashAccountId || 0 : 0,
      normal_upload: pending.flashToGuangya === true && pending.normalUpload === true,
      // #region buei:quark ingest local dir
      use_local_dir: pending.useLocalDir === true,
      local_dir: pending.useLocalDir ? pending.localDir || "" : "",
      // #endregion buei:quark ingest local dir
      // #endregion buei:quark ingest flash to guangya
    };
    const res = await bueiQuarkIngestApi.transfer(payload);
    transferResult.value = {
      renamed: res.renamed || 0,
      renameSkipped: res.rename_skipped || 0,
      // #region buei:quark ingest normal upload fallback
      missed: res.missed || 0,
      uploaded: res.uploaded || 0,
      // #endregion buei:quark ingest normal upload fallback
      strmGenerated: res.strm_generated || 0,
      strmMatched: !!res.strm_matched,
      strmError: res.strm_error || "",
      scrapeStarted: !!res.scrape_started,
      scrapeError: res.scrape_error || "",
      embyRefreshed: !!res.emby_refreshed,
      embyScheduled: !!res.emby_scheduled,
      embyError: res.emby_error || "",
    };
    if (res.scrape_started && pending.scrapeTaskId) {
      scrapeProgress.value = null;
      watchScrapeProgress(Number(pending.scrapeTaskId));
    }
    // #region buei:quark ingest normal upload fallback
    // 部分文件未命中秒传：已秒传的照常走完联动，后续步骤结束后再提供「普传后入库」。
    if (pending.flashToGuangya && (res.missed || 0) > 0) flashMissed.value = true;
    // #endregion buei:quark ingest normal upload fallback
    clearSelection();
    transferDone.value = true;
    targetFilesRefreshKey.value += 1;
    // 入库成功的源文件已从收藏文件夹删除，刷新后列表里只会剩下未入库的文件。
    await refreshQuarkAfterIngest();
    void loadQuarkStaged();
    void syncQuarkTransferRows(progressId);
    const asyncPending = !!(transferResult.value.scrapeStarted || transferResult.value.embyScheduled);
    if (!asyncPending) {
      stopProgressPolling();
      progressIdRef = "";
      transferPhase.value = "";
    }
  } catch (error) {
    // #region buei:quark ingest flash to guangya
    // 未命中秒传的详细原因已经显示在弹窗的下载行里，这里不再重复弹长文案。
    const message = getApiErrorMessage(error, "入库失败");
    if (!message.includes("未命中")) toast.error(message);
    // 全部文件都没入库且原因是未命中秒传：保留弹窗，提供「普传后入库」。
    flashMissed.value = pending.flashToGuangya === true && message.includes("未命中");
    // #endregion buei:quark ingest flash to guangya
    stopProgressPolling();
    progressIdRef = "";
    transferPhase.value = "failed";
    // 秒传未命中时后端保留了已下载文件，重新读取标记再重试可省去下载。
    void loadQuarkStaged();
    void syncQuarkTransferRows(progressId);
    // #region buei:quark ingest flash to guangya
    ingestCanceling.value = false;
    // #endregion buei:quark ingest flash to guangya
  } finally {
    transferring.value = false;
  }
}

// #region buei:quark ingest normal upload fallback
// 「普传后入库」：复用已下载的本地文件做普通上传，只提交尚未入库的文件。
function retryWithNormalUpload() {
  const pending = pendingTransfer.value;
  if (!pending || transferring.value) return;
  const remaining = pending.files.filter((file) => {
    const stage = transferFiles.value[file.fileId]?.stage;
    return stage !== "flashed" && stage !== "uploaded";
  });
  if (!remaining.length) {
    toast.info("没有需要普传的文件");
    return;
  }
  const names = new Set(remaining.map((file) => file.newName || file.originalName));
  pending.files = remaining;
  pending.count = remaining.length;
  pending.renames = pending.renames.filter((row) => names.has(row.newName));
  pending.normalUpload = true;
  flashMissed.value = false;
  transferDone.value = false;
  transferPhase.value = "";
  void confirmQuarkTransfer(pending);
}
// #endregion buei:quark ingest normal upload fallback

function goPage(delta: number) {
  page.value = Math.min(totalPages.value, Math.max(1, page.value + delta));
}

// 「辅助工具」tab 顶部按钮通过 ref 读取这些状态。
const transferHint = computed(() => {
  if (!hasSource.value) return "先从左侧收藏选择要入库的内容";
  if (!selectedItems.value.length) return "先在文件列表勾选要入库的内容";
  return `文件合计 ${formatSize(selectedFileSize.value)}`;
});

defineExpose({
  selectedCount: computed(() => selectedItems.value.length),
  canTransfer,
  transferring,
  transferPhaseLabel,
  transferHint,
  submitTransfer,
});

watch(guangyaAccounts, () => {
  ensureDestination();
});

onMounted(async () => {
  // 进入 tab 即初始化工作区；收藏列表仍在左侧，等待手动选择。
  if (!accountsStore.accounts.length) {
    await accountsStore.loadAccounts().catch(() => undefined);
  }
  resetParse();
  url.value = "";
  activeFavoriteKey.value = null;
  parseError.value = "";
  await loadAllFavorites();
  void loadScrapeTasks();
  void loadEmbyConfigs();
  ensureDestination();
});

watch(quarkAccounts, () => {
  void loadQuarkFavorites();
});

onBeforeUnmount(() => {
  parseAbort?.abort();
  quarkSourceSeq += 1;
  stopProgressPolling();
  stopScrapePolling();
});
</script>

<template>
  <!-- 单一根节点：父级 tab 用 v-show 控制显隐，多根节点会让指令属性无法透传。 -->
  <div class="gys-page">
    <div class="gys">
      <div class="gys__body">
        <div class="gys__left">
          <section class="gys__pair gys__pair--source">
          <aside class="gys__savedcol">
            <section class="gys__panel gys__panel--saved">
              <div class="gys__panel-head">
                <h4>收藏</h4>
                <!-- #region buei:ingest favorite group -->
                <span
                  class="gys__panel-count"
                  :title="favoriteGroups.length !== unifiedFavorites.length
                    ? `${favoriteGroups.length} 组收藏，共 ${unifiedFavorites.length} 个`
                    : undefined"
                >{{ favoriteGroups.length }}</span>
                <!-- #endregion buei:ingest favorite group -->
                <button
                  type="button"
                  class="gys__icon-btn gys__icon-btn--add"
                  title="添加收藏"
                  :disabled="interactionBusy"
                  @click="openAddFavorite"
                >
                  <SvgIcon name="plus" :size="14" />
                </button>
                <button
                  type="button"
                  class="gys__icon-btn"
                  title="刷新收藏"
                  :disabled="favoritesLoading"
                  @click="loadAllFavorites"
                >
                  <SvgIcon name="rotate" :size="13" />
                </button>

              </div>
              <div class="gys__saved-body">
                <div v-if="favoritesLoading" class="gys__saved-state">
                  <BusySpinner variant="notch" :size="16" />
                  加载中…
                </div>
                <div v-else-if="favoritesError && !unifiedFavorites.length" class="gys__saved-state is-error">
                  <span>{{ favoritesError }}</span>
                  <button type="button" @click="loadAllFavorites">重试</button>
                </div>
                <div v-else-if="!unifiedFavorites.length" class="gys__saved-state">
                  点击右上角 + 添加分享链接
                </div>
                <div v-else class="gys__saved-list">
                  <div v-if="favoritesError" class="gys__saved-warning">
                    {{ favoritesError }}
                    <button type="button" @click="loadAllFavorites">重试</button>
                  </div>
                  <!-- #region buei:ingest favorite group -->
                  <div
                    v-for="group in favoriteGroups"
                    :key="group.key"
                    class="gys__saved-row"
                    :class="{ 'is-active': isFavoriteGroupActive(group) }"
                  >
                    <button
                      type="button"
                      class="gys__saved-main"
                      :title="favoriteGroupTarget(group).link"
                      :disabled="interactionBusy"
                      @click="openFavoriteGroup(group)"
                    >
                      <SvgIcon name="hand-star-solid" :size="14" class="gys__saved-star" />
                      <span class="gys__saved-meta">
                        <span class="gys__saved-title">
                          {{ group.title || "未命名分享" }}
                          <span v-if="group.favorites.length > 1" class="gys__saved-badge">
                            {{ group.favorites.length }}
                          </span>
                        </span>
                        <span class="gys__saved-sub">
                          <span
                            class="gys__provider"
                            :class="`is-${favoriteGroupTarget(group).provider}`"
                          >
                            {{ providerLabel(favoriteGroupTarget(group).provider) }}
                          </span>
                          {{ favoriteGroupTarget(group).subtitle }}
                        </span>
                      </span>
                    </button>
                    <div class="gys__saved-actions">
                      <button
                        type="button"
                        class="gys__saved-edit"
                        title="修改收藏"
                        :disabled="interactionBusy"
                        @click.stop="editFavoriteGroup(group)"
                      >
                        <SvgIcon name="hand-edit" :size="12" />
                      </button>
                    </div>
                  </div>
                  <!-- #endregion buei:ingest favorite group -->
                </div>
              </div>
            </section>
          </aside>
        <div class="gys__main">
          <div v-if="hasSource" class="gys__sharehead">
            <span class="gys__sharetitle" :title="sourceTitle">{{ sourceTitle }}</span>
            <!-- #region buei:ingest-update -->
            <span v-if="activeUpdateText" class="gys__shareupdate">{{ activeUpdateText }}</span>
            <!-- #endregion buei:ingest-update -->
            <span class="gys__sharesub">{{ sourceSubtitle }}</span>
            <a
              v-if="activeFavoriteLink"
              class="gys__sharejump"
              :href="activeFavoriteLink"
              target="_blank"
              rel="noopener noreferrer"
              title="在新窗口打开收藏链接"
              aria-label="在新窗口打开收藏链接"
            >
              <SvgIcon name="arrow-up-right-from-square" :size="13" />
            </a>
          </div>

          <!-- #region buei:ingest favorite group -->
          <!-- 同名收藏：点开后在这排 tab 里切换，各自的保存位置 / 重命名 / 联动互不影响 -->
          <div v-if="hasSource && activeFavoriteGroup.length > 1" class="gys__favtabs">
            <button
              v-for="favorite in activeFavoriteGroup"
              :key="favorite.key"
              type="button"
              class="gys__favtab"
              :class="{ 'is-active': favorite.key === activeFavoriteKey }"
              :disabled="interactionBusy"
              @click="selectFavorite(favorite)"
            >
              <span class="gys__favtab-text">{{ providerLabel(favorite.provider) }}</span>
            </button>
          </div>
          <!-- #endregion buei:ingest favorite group -->

          <!-- #region buei:quark-favorite-path -->
          <div
            v-if="hasSource && provider === 'quark' && quarkFavoritePath"
            class="gys__favpath"
            :title="quarkFavoritePath"
          >
            <SvgIcon name="folder" :size="12" />
            <span class="gys__favpath-text">{{ quarkFavoritePath }}</span>
          </div>
          <!-- #endregion buei:quark-favorite-path -->

          <div v-if="hasSource && provider === 'guangya'" class="gys__crumbs">
            <button
              type="button"
              class="gys__up"
              title="返回上级"
              aria-label="返回上级"
              :disabled="pathStack.length <= 1"
              @click="goUp"
            >
              <SvgIcon name="chevron-left" :size="15" />
            </button>
            <div ref="crumbListRef" class="gys__crumb-list">
              <template v-for="(crumb, index) in pathStack" :key="crumb.id || 'root'">
                <span v-if="index > 0" class="gys__crumb-sep">/</span>
                <button
                  type="button"
                  class="gys__crumb"
                  :class="{ 'is-current': index === pathStack.length - 1 }"
                  :disabled="index === pathStack.length - 1"
                  :title="crumb.name"
                  @click="navigateToCrumb(index)"
                >
                  {{ crumb.name }}
                </button>
              </template>
            </div>
          </div>

          <div v-if="hasSource" class="gys__quickbar">
            <span class="gys__quick-label" :class="{ 'is-hint': ancestorSelected }">
              {{ ancestorSelected ? "当前目录已包含在所选文件夹" : "快速勾选" }}
            </span>
            <div class="gys__quick">
              <button
                v-for="kind in quickKinds"
                :key="kind.key"
                type="button"
                class="gys__quick-btn"
                :title="`勾选当前目录的${kind.label}`"
                :disabled="ancestorSelected || !kindCounts[kind.key]"
                @click="quickSelect(kind.key)"
              >
                <SvgIcon :name="kind.icon" :size="14" />
                {{ kind.label }}
                <span class="gys__quick-count">{{ kindCounts[kind.key] ?? 0 }}</span>
              </button>
            </div>
          </div>

          <div v-if="hasSource" class="gys__toolbar">
            <div class="gys__search">
              <SvgIcon name="magnifying-glass" :size="14" />
              <input v-model="keyword" type="text" placeholder="搜索当前目录" />
            </div>
            <span class="gys__folder-count">
              <template v-if="sourceLoading">加载中…</template>
              <template v-else-if="keyword.trim()">
                {{ sortedItems.length }} / {{ sourceItems.length }} 项
              </template>
              <template v-else>{{ sourceItems.length }} 项</template>
            </span>
            <button
              type="button"
              class="gys__refresh"
              title="刷新当前目录"
              :disabled="sourceLoading || interactionBusy"
              @click="refreshCurrentFolder"
            >
              <SvgIcon name="rotate" :size="13" />
              刷新
            </button>
            <template v-if="provider === 'quark' && !quarkInLocalMode">
              <button
                type="button"
                class="gys__discard"
                title="递归移动子文件夹文件到当前目录并删除子文件夹"
                :disabled="sourceLoading || interactionBusy"
                @click="flattenQuarkFavorite"
              >
                <SvgIcon name="folder-tree" :size="13" />
                {{ quarkFlattening ? "平铺中…" : "平铺目录" }}
              </button>
              <button
                type="button"
                class="gys__discard"
                title="将选中的文件移到回收站"
                :disabled="!selectedFileCount || interactionBusy"
                @click="deleteQuarkSelectedFiles"
              >
                <SvgIcon name="trash" :size="13" />
                {{ quarkDeleting ? "删除中…" : "删除" }}
              </button>
            </template>
            <!-- #region buei:quark ingest local dir -->
            <button
              v-else-if="quarkInLocalMode"
              type="button"
              class="gys__discard"
              title="删除本地目录里勾选的文件"
              :disabled="!selectedFileCount || interactionBusy"
              @click="deleteQuarkLocalSelectedFiles"
            >
              <SvgIcon name="trash" :size="13" />
              {{ quarkLocalDeleting ? "删除中…" : "删除" }}
            </button>
            <!-- #endregion buei:quark ingest local dir -->
            <template v-else>
              <button
                type="button"
                class="gys__discard"
                title="将选中的文件标记为已丢弃"
                :disabled="!canDiscard"
                @click="discardSelected"
              >
                <SvgIcon name="trash" :size="13" />
                {{ discarding ? "丢弃中…" : "丢弃" }}
              </button>
              <button
                type="button"
                class="gys__discard gys__mark"
                title="将选中的文件标记为已入库（只记录状态，不动网盘文件）"
                :disabled="!canMark"
                @click="markTransferredSelected"
              >
                <SvgIcon name="circle-check" :size="13" />
                {{ marking ? "标记中…" : "标记已入库" }}
              </button>
            </template>
          </div>

          <p v-if="parseError && provider === 'guangya'" class="gys__error">{{ parseError }}</p>

          <div
            v-if="provider === 'guangya' && (result?.need_password || passwordPrompt)"
            class="gys__password-inline"
          >
            <SvgIcon name="hand-lock" :size="18" />
            <span>该分享需要提取码</span>
            <input
              v-model="password"
              class="gys__password-input"
              type="text"
              maxlength="12"
              placeholder="提取码"
              :disabled="parsing"
              @keydown.enter.prevent="parseShare(false, result?.saved_link_id || undefined)"
            />
            <AppButton size="sm" variant="primary" :disabled="parsing" @click="parseShare(false, result?.saved_link_id || undefined)">
              {{ parsing ? "提取中…" : "提取文件" }}
            </AppButton>
          </div>

          <div v-else-if="parsing" class="gys__empty">
            <BusySpinner variant="notch" :size="34" />
            <!-- #region buei:guangya magnet ingest -->
            <p>{{ isMagnetLink(url) ? "正在让光鸭离线解析磁力… 可能需要 1–2 分钟" : "正在解析分享内容…" }}</p>
            <!-- #endregion buei:guangya magnet ingest -->
            <small>目录较多时可能需要几十秒，请稍候</small>
          </div>

          <div v-else-if="xunleiJSONBlocked" class="gys__empty">
            <SvgIcon name="triangle-exclamation" :size="36" />
            <p>{{ xunleiFlashJSONError }}</p>
            <small>在收藏里粘贴迅雷脚本导出的秒传 JSON 后即可浏览文件并入库</small>
            <AppButton size="sm" variant="secondary" @click="editXunleiFlashJSON">填写 JSON</AppButton>
          </div>

          <div v-else-if="!hasSource" class="gys__empty">
            <SvgIcon name="hand-cloud" :size="44" />
            <p>从左侧收藏选择，或点击 + 添加分享链接</p>
            <small>支持光鸭与夸克分享，添加时自动识别网盘类型</small>
          </div>

          <div v-else-if="sourceLoading" class="gys__empty">
            <BusySpinner variant="notch" :size="30" />
            <p>正在加载文件…</p>
          </div>

          <div v-else-if="sourceError" class="gys__empty">
            <SvgIcon name="triangle-exclamation" :size="36" />
            <p>{{ sourceError }}</p>
            <AppButton size="sm" variant="secondary" @click="refreshCurrentFolder">重试</AppButton>
          </div>

          <div v-else class="gys__tablewrap">
            <table class="gys__table">
              <thead>
                <tr>
                  <th class="gys__col-check">
                    <button
                      type="button"
                      class="gys__check"
                      :class="{ 'is-checked': allCurrentSelected, 'is-partial': someCurrentSelected && !allCurrentSelected }"
                      role="checkbox"
                      :aria-checked="allCurrentSelected ? 'true' : someCurrentSelected ? 'mixed' : 'false'"
                      :disabled="!selectableCurrentItems.length"
                      :title="
                        keyword.trim()
                          ? allCurrentSelected
                            ? '取消全选搜索结果'
                            : '全选搜索结果'
                          : allCurrentSelected
                            ? '取消全选当前目录'
                            : '全选当前目录'
                      "
                      @click="selectAllCurrent"
                    >
                      <SvgIcon v-if="allCurrentSelected" name="check" :size="10" />
                      <span v-else-if="someCurrentSelected" class="gys__check-dash" />
                    </button>
                  </th>
                  <th class="gys__th-sort" :class="{ 'is-sorted': sortKey === 'name' }" @click="toggleSort('name')">
                    名称
                    <SvgIcon v-if="sortKey === 'name'" :name="sortDir === 'asc' ? 'chevron-up' : 'chevron-down'" :size="11" />
                  </th>
                  <th
                    class="gys__col-kindsize gys__th-sort"
                    :class="{ 'is-sorted': sortKey === 'kind' || sortKey === 'size' }"
                    @click="toggleSort('size')"
                  >
                    类型 / 大小
                    <SvgIcon
                      v-if="sortKey === 'size' || sortKey === 'kind'"
                      :name="sortDir === 'asc' ? 'chevron-up' : 'chevron-down'"
                      :size="11"
                    />
                  </th>
                  <th class="gys__col-time gys__th-sort" :class="{ 'is-sorted': sortKey === 'time' }" @click="toggleSort('time')">
                    修改时间
                    <SvgIcon v-if="sortKey === 'time'" :name="sortDir === 'asc' ? 'chevron-up' : 'chevron-down'" :size="11" />
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in pageItems"
                  :key="item.id"
                  class="gys__row"
                  :class="{
                    'is-selected': selectedIds.has(item.id),
                    'is-included': ancestorSelected,
                    'is-folder': item.is_dir,
                    'is-static': provider === 'quark' && item.is_dir,
                    'is-processed': isProcessed(item),
                  }"
                  @click="onRowClick(item, $event)"
                >
                  <td class="gys__col-check" @click.stop="onCheckCellClick(item, $event)">
                    <!-- buei:share-ingest 文件夹不可选中，只能点击进入内部 -->
                    <button
                      v-if="!item.is_dir"
                      type="button"
                      class="gys__check"
                      :class="{ 'is-checked': selectedIds.has(item.id) || ancestorSelected }"
                      role="checkbox"
                      :aria-checked="selectedIds.has(item.id) || ancestorSelected"
                      :disabled="ancestorSelected"
                      @click="toggleSelect(item, $event, true)"
                    >
                      <SvgIcon
                        v-if="selectedIds.has(item.id) || ancestorSelected"
                        name="check"
                        :size="10"
                      />
                    </button>
                  </td>
                  <td class="gys__col-name">
                    <div class="gys__namecell">
                      <span class="gys__fileicon" :class="`is-${item.kind}`">
                        <SvgIcon :name="item.is_dir ? 'folder' : kindIcons[item.kind]" :size="16" />
                      </span>
                      <span class="gys__namebody">
                        <span
                          class="gys__name"
                          :title="item.is_dir && provider === 'guangya' ? `进入 ${item.name}` : item.name"
                        >
                          <span class="gys__name-stem">{{ displayNameParts(item.name, item.is_dir).stem }}</span>
                          <span class="gys__name-ext">{{ displayNameParts(item.name, item.is_dir).ext }}</span>
                        </span>
                        <!-- #region buei:quark ingest flash to guangya -->
                        <span
                          v-if="showNewNameAbove(item)"
                          class="gys__name-new gys__name-new--solo"
                          :title="itemNewName(item)"
                        >
                          <span class="gys__name-stem">{{ splitFileName(itemNewName(item)).stem }}</span>
                          <span class="gys__name-ext">{{ splitFileName(itemNewName(item)).ext }}</span>
                        </span>
                        <!-- #endregion buei:quark ingest flash to guangya -->
                        <span
                          v-if="
                            itemNewName(item) ||
                            isProcessed(item) ||
                            isFlashStaged(item) ||
                            stagedLocalName(item)
                          "
                          class="gys__name-sub"
                        >
                          <span v-if="isProcessed(item)" class="gys__transferred-tag">
                            {{ processedStatus(item) === "discarded" ? "已丢弃" : "已入库" }}
                          </span>
                          <!-- #region buei:quark ingest flash to guangya -->
                          <span
                            v-if="isFlashStaged(item)"
                            class="gys__staged-tag"
                            title="已下载到服务器临时目录，再次入库无需重新下载"
                          >
                            已下载
                          </span>
                          <span
                            v-if="stagedLocalName(item)"
                            class="gys__localname"
                            :title="`服务器临时文件名：${stagedLocalName(item)}`"
                          >
                            <SvgIcon name="server" :size="10" />
                            <span class="gys__localname-text">{{ stagedLocalName(item) }}</span>
                          </span>
                          <!-- #endregion buei:quark ingest flash to guangya -->
                          <span
                            v-if="itemNewName(item) && !showNewNameAbove(item)"
                            class="gys__name-new"
                            :class="{ 'is-done': isProcessed(item) && !selectedIds.has(item.id) }"
                            :title="itemNewName(item)"
                          >
                            <span class="gys__name-stem">{{ splitFileName(itemNewName(item)).stem }}</span>
                            <span class="gys__name-ext">{{ splitFileName(itemNewName(item)).ext }}</span>
                          </span>
                        </span>
                      </span>
                      <span v-if="item.is_dir && provider === 'guangya'" class="gys__enter">
                        <SvgIcon name="chevron-right" :size="13" />
                      </span>
                      <span v-if="ancestorSelected" class="gys__included-tag">已包含</span>
                    </div>
                  </td>
                  <td class="gys__col-kindsize">
                    <span class="gys__kind">{{ kindLabels[item.kind] }}</span>
                    <span class="gys__size">{{ item.is_dir ? "-" : formatSize(item.size) }}</span>
                  </td>
                  <td class="gys__col-time">
                    <span class="gys__date">{{ timeParts(item.mod_time).date }}</span>
                    <span class="gys__clock">{{ timeParts(item.mod_time).clock }}</span>
                  </td>
                </tr>
                <tr v-if="!pageItems.length">
                  <td colspan="4" class="gys__noresult">
                    {{ keyword ? "没有匹配的文件" : provider === "quark" ? "收藏文件夹为空" : "此文件夹为空" }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <div v-if="hasSource && sortedItems.length > pageSize" class="gys__pager">
            <span>共 {{ sortedItems.length }} 项</span>
            <div class="gys__pager-btns">
              <button type="button" :disabled="page <= 1" @click="goPage(-1)">
                <SvgIcon name="chevron-left" :size="13" />
              </button>
              <span>{{ page }} / {{ totalPages }}</span>
              <button type="button" :disabled="page >= totalPages" @click="goPage(1)">
                <SvgIcon name="chevron-right" :size="13" />
              </button>
            </div>
          </div>

        </div>
          </section>
          <section class="gys__pair gys__pair--dest">
            <aside class="gys__destcol">
            <section
              v-if="hasSource"
              class="gys__panel gys__panel--dest"
              :class="{ 'is-busy': transferring }"
            >
              <div class="gys__panel-head">
                <h4>保存位置</h4>
                <span class="gys__panel-hint">不存在时自动创建</span>
              </div>
              <!-- #region buei:quark ingest flash to guangya -->
              <div
                v-if="provider === 'quark'"
                class="gys__switch-row"
                :class="{ 'is-disabled': !guangyaAccounts.length }"
              >
                <span class="gys__switch-text">
                  <span class="gys__switch-title">秒传到光鸭</span>
                  <span class="gys__switch-desc">
                    {{
                      quarkInLocalMode
                        ? "本地目录模式只能向光鸭入库（固定开启）"
                        : "先下载到服务器，再仅秒传入库到光鸭"
                    }}
                  </span>
                </span>
                <button
                  type="button"
                  class="gys__switch"
                  :class="{ 'is-on': quarkFlashOn }"
                  role="switch"
                  :aria-checked="quarkFlashOn"
                  aria-label="秒传到光鸭"
                  :disabled="transferring || quarkInLocalMode"
                  :title="quarkInLocalMode ? '本地目录模式只能向光鸭入库' : undefined"
                  @click="setFlashToGuangya(!flashToGuangya)"
                >
                  <span class="gys__switch-knob" />
                </button>
              </div>
              <!-- #endregion buei:quark ingest flash to guangya -->
              <AccountFolderField
                class="gys__basefield"
                :display="destinationDisplay"
                :placeholder="
                  provider === 'quark'
                    ? quarkFlashOn
                      ? '选择光鸭账号内的目录'
                      : '选择当前夸克账号内的目录'
                    : '选择入库账号和目录'
                "
                browse-label="选择"
                :title="destinationDisplay || '选择入库账号和目录'"
                @browse="openPicker"
              />
              <label class="gys__field">
                <span class="gys__field-label">目标文件夹</span>
                <input
                  :value="folderTitle"
                  class="gys__field-input"
                  type="text"
                  maxlength="120"
                  :placeholder="provider === 'quark' ? '默认取收藏文件夹名' : '默认为分享标题，可修改'"
                  :disabled="transferring"
                  @input="onFolderTitleInput"
                  @compositionend="onFolderTitleInput"
                  @blur="normalizeFolderTitle"
                />
              </label>
              <p v-if="provider === 'quark'" class="gys__field-tip">
                <template v-if="flashToGuangya">
                  勾选的文件先下载到服务器临时目录，未命中秒传会中止并保留临时文件。
                </template>
                <template v-else>入库时会同步重命名「来自：分享」中的收藏文件夹。</template>
              </p>
              <div class="gys__field-row">
                <div class="gys__type-toggle" role="group" aria-label="内容类型">
                  <button
                    type="button"
                    class="gys__type-btn"
                    :class="{ 'is-active': isSeries }"
                    :disabled="transferring"
                    :aria-pressed="isSeries"
                    @click="isSeries = true"
                  >
                    剧集
                  </button>
                  <button
                    type="button"
                    class="gys__type-btn"
                    :class="{ 'is-active': !isSeries }"
                    :disabled="transferring"
                    :aria-pressed="!isSeries"
                    @click="isSeries = false"
                  >
                    电影
                  </button>
                </div>
                <div v-if="isSeries" class="gys__season-box">
                  <span>Season</span>
                  <input
                    v-model.number="season"
                    class="gys__season-input"
                    type="number"
                    min="0"
                    step="1"
                    :disabled="transferring"
                    @blur="normalizeSeasonInput"
                  />
                </div>
              </div>
              <div class="gys__preview" :title="targetPathDisplay">
                <span class="gys__preview-label">预览</span>
                <span class="gys__preview-path">{{ targetPathDisplay }}</span>
              </div>
            </section>
              <div v-if="!hasSource" class="gys__empty gys__empty--small">
                <SvgIcon name="hand-folder" :size="34" />
                <p>选择收藏后设置保存位置</p>
              </div>
            </aside>
            <div class="gys__targetcol">
              <BueiIngestTargetFiles
                v-if="hasSource && targetSegments.length"
                show-missing
                title="目标文件夹浏览"
                :account-id="destination.accountId"
                :path="targetPath"
                :refresh-key="targetFilesRefreshKey"
                @loaded="onTargetFilesLoaded"
              />
              <div v-else class="gys__empty gys__empty--small">
                <SvgIcon name="folder" :size="34" />
                <p>{{ hasSource ? "填写目标文件夹后显示" : "选择收藏后显示目标文件夹" }}</p>
              </div>
            </div>
          </section>
        </div>
        <aside class="gys__sidecol">
        <section class="gys__side gys__side--tmdb">
          <div class="gys__side-scroll">
            <div v-if="!hasSource" class="gys__empty gys__empty--small">
              <SvgIcon name="film" :size="36" />
              <p>选择收藏后匹配 TMDB</p>
            </div>
            <section
              v-if="hasSource"
              class="gys__panel gys__panel--tmdb"
              :class="{ 'is-busy': transferring }"
            >
              <div class="gys__panel-head">
                <h4>TMDB</h4>
                <span class="gys__panel-hint">
                  {{ tmdbLoading ? "匹配中…" : tmdbSelectedID ? "已应用" : "可选" }}
                </span>
              </div>

              <div class="gys__tmdb-queryrow">
                <span class="gys__tmdb-query" :title="tmdbSearchTitle || '请先填写目标文件夹'">
                  <span class="gys__tmdb-query-type">{{ isSeries ? "剧集" : "电影" }}</span>
                  <span class="gys__tmdb-query-name">{{ tmdbSearchTitle || "请先填写目标文件夹" }}</span>
                </span>
                <AppButton
                  class="gys__tmdb-match"
                  size="sm"
                  variant="secondary"
                  :disabled="!tmdbSearchTitle || transferring || tmdbLoading"
                  @click="searchTMDB"
                >
                  {{ tmdbLoading ? "匹配中…" : "匹配" }}
                </AppButton>
              </div>

              <p v-if="tmdbError" class="gys__rule-error gys__tmdb-error">{{ tmdbError }}</p>
              <p v-else-if="!tmdbSearchTitle" class="gys__tmdb-empty">填写目标文件夹后可匹配 TMDB。</p>

              <div v-if="tmdbResults.length" class="gys__tmdb-results">
                <div
                  v-for="item in sortedTmdbResults"
                  :key="`${tmdbResultType(item)}:${item.id}`"
                  class="gys__tmdb-result"
                  :class="{ 'is-selected': isTmdbSelected(item) }"
                >
                  <a
                    class="gys__tmdb-result-link"
                    :href="tmdbWebURL(item)"
                    target="_blank"
                    rel="noopener noreferrer"
                    :title="`在 TMDB 打开 ${tmdbResultTitle(item)}`"
                  >
                    <span class="gys__tmdb-result-body">
                      <span class="gys__tmdb-result-title">
                        {{ tmdbResultTitle(item) }}
                        <span v-if="tmdbResultYear(item)" class="gys__tmdb-year">({{ tmdbResultYear(item) }})</span>
                      </span>
                      <span class="gys__tmdb-result-sub">
                        {{ tmdbResultTypeLabel(item) }}
                        <template v-if="tmdbResultOriginal(item)"> · {{ tmdbResultOriginal(item) }}</template>
                      </span>
                    </span>
                    <SvgIcon name="arrow-up-right-from-square" :size="11" />
                  </a>
                  <button
                    type="button"
                    class="gys__tmdb-pick"
                    :class="{ 'is-selected': isTmdbSelected(item) }"
                    :disabled="transferring"
                    @click="selectTMDBResult(item)"
                  >
                    {{ isTmdbSelected(item) ? "已选" : "选择" }}
                  </button>
                </div>
              </div>
              <p v-else-if="tmdbSearched && !tmdbLoading" class="gys__tmdb-empty">没有找到匹配项。</p>
            </section>
          </div>
        </section>
        <section class="gys__side gys__side--rename">
          <div class="gys__side-scroll">
            <div v-if="!hasSource" class="gys__empty gys__empty--small">
              <SvgIcon name="wand-magic-sparkles" :size="36" />
              <p>选择收藏后设置重命名</p>
            </div>
            <section
              v-if="hasSource"
              class="gys__panel gys__panel--rename"
              :class="{ 'is-busy': transferring }"
            >
              <div class="gys__panel-head">
                <h4>重命名</h4>
                <span class="gys__panel-hint">{{ renameActive ? "入库后自动应用" : "可选" }}</span>
              </div>

              <label class="gys__rule" :class="{ 'is-disabled': !renamePrefixBase }">
                <input
                  v-model="renamePrefixOn"
                  type="checkbox"
                  :disabled="transferring || !renamePrefixBase"
                  @change="renamePrefixTouched = true"
                />
                <span class="gys__rule-body">
                  <span class="gys__rule-title">
                    添加前缀
                    <code>{{ renamePrefixBase || "U" }} + 连接符</code>
                  </span>
                  <span class="gys__rule-desc">
                    {{ isSeries ? "剧集去年份与首尾空格" : "电影保留年份" }}；均去掉 {tmdb-ID}；连接符沿用原名中的 . - _ 空格，否则用 -
                  </span>
                </span>
              </label>

              <label class="gys__rule" :class="{ 'is-disabled': !isSeries }">
                <input
                  v-model="renameEpisodeOn"
                  type="checkbox"
                  :disabled="transferring || !isSeries"
                  @change="renameEpisodeTouched = true"
                />
                <span class="gys__rule-body">
                  <span class="gys__rule-title">
                    补季数集数
                    <code>{{ `S${pad2(seasonNumber)}Enn` }}</code>
                  </span>
                  <span class="gys__rule-desc">{{ isSeries ? "原名没有 SxxEnn 时补在名称前" : "仅剧集可用" }}</span>
                </span>
              </label>

              <div v-if="renameEpisodeActive" class="gys__rule-extra">
                <span class="gys__rule-label">起始集数</span>
                <input
                  v-model.number="renameStartEpisode"
                  class="gys__ep-input"
                  type="number"
                  min="1"
                  step="1"
                  :disabled="transferring"
                />
                <span class="gys__rule-desc">按表格顺序递增；目标文件夹已有剧集时自动接续</span>
              </div>

              <label class="gys__rule">
                <input
                  v-model="renameReplaceOn"
                  type="checkbox"
                  :disabled="transferring"
                  @change="onRenameReplaceToggle"
                />
                <span class="gys__rule-body">
                  <span class="gys__rule-title">替换文本</span>
                  <span class="gys__rule-desc">支持正则、可多组按顺序替换，替换内容可留空</span>
                </span>
              </label>

              <div v-if="renameReplaceOn" class="gys__replace-list">
                <div
                  v-for="(rule, index) in renameReplaceRules"
                  :key="index"
                  class="gys__replace"
                >
                  <div class="gys__replace-head">
                    <span class="gys__replace-no">{{ index + 1 }}</span>
                    <span class="gys__replace-title">第 {{ index + 1 }} 组</span>
                    <button
                      type="button"
                      class="gys__replace-del"
                      :title="renameReplaceRules.length > 1 ? '删除这组' : '清空这组'"
                      :disabled="transferring"
                      @click="removeRenameReplaceRule(index)"
                    >
                      <SvgIcon name="trash" :size="12" />
                    </button>
                  </div>
                  <div class="gys__replace-row">
                    <input
                      v-model="rule.find"
                      class="gys__replace-input"
                      type="text"
                      placeholder="查找（正则）"
                      :disabled="transferring"
                    />
                    <input
                      v-model="rule.replaceWith"
                      class="gys__replace-input"
                      type="text"
                      placeholder="替换为（可留空）"
                      :disabled="transferring"
                    />
                  </div>
                  <p v-if="renameRuleErrors[index]" class="gys__rule-error">{{ renameRuleErrors[index] }}</p>
                </div>
                <button
                  type="button"
                  class="gys__replace-add"
                  :disabled="transferring"
                  @click="addRenameReplaceRule"
                >
                  <SvgIcon name="plus" :size="12" />
                  增加一组替换
                </button>
              </div>
            </section>

          </div>
        </section>
        <section class="gys__side gys__side--post">
          <div class="gys__side-scroll">
            <div v-if="!hasSource" class="gys__empty gys__empty--small">
              <SvgIcon name="bolt" :size="36" />
              <p>选择收藏后设置联动动作</p>
            </div>
            <section
              v-if="hasSource"
              class="gys__panel gys__panel--post"
              :class="{ 'is-busy': transferring }"
            >
              <div class="gys__panel-head">
                <h4>联动动作</h4>
                <span class="gys__panel-hint">按顺序执行</span>
              </div>
              <div class="gys__switch-row">
                <span class="gys__switch-text">
                  <span class="gys__switch-title">
                    <span class="gys__action-no">1</span>生成 STRM
                  </span>
                  <span class="gys__switch-desc">按目标目录命中的 STRM 任务生成/更新 STRM 文件</span>
                </span>
                <button
                  type="button"
                  class="gys__switch"
                  :class="{ 'is-on': autoStrm }"
                  role="switch"
                  :aria-checked="autoStrm"
                  aria-label="生成 STRM"
                  :disabled="transferring"
                  @click="autoStrm = !autoStrm"
                >
                  <span class="gys__switch-knob" />
                </button>
              </div>

              <div class="gys__switch-row" :class="{ 'is-disabled': !autoStrm || !scrapeAvailable }">
                <span class="gys__switch-text">
                  <span class="gys__switch-title">
                    <span class="gys__action-no">2</span>刮削元数据
                  </span>
                  <span class="gys__switch-desc">
                    <template v-if="!autoStrm">需先开启「生成 STRM」</template>
                    <template v-else-if="!scrapeAvailable">暂无 STRM 任务可刮削</template>
                    <template v-else>入库后重建刮削索引，只刮本次入库的作品</template>
                  </span>
                </span>
                <button
                  type="button"
                  class="gys__switch"
                  :class="{ 'is-on': autoScrape && autoStrm && scrapeAvailable }"
                  role="switch"
                  :aria-checked="autoScrape && autoStrm && scrapeAvailable"
                  aria-label="刮削元数据"
                  :disabled="transferring || !autoStrm || !scrapeAvailable"
                  @click="autoScrape = !autoScrape"
                >
                  <span class="gys__switch-knob" />
                </button>
              </div>

              <div v-if="autoStrm && autoScrape && scrapeAvailable" class="gys__scrape">
                <span class="gys__field-label">
                  刮削任务
                  <span class="gys__field-hint">（对应「STRM 刮削 - 海报墙」中的任务）</span>
                </span>
                <AppSelect
                  v-model="scrapeTaskValue"
                  class="gys__scrape-select"
                  :options="scrapeTaskOptions"
                  :placeholder="scrapeTasksLoading ? '加载中…' : '选择刮削任务'"
                  :disabled="transferring || scrapeTasksLoading"
                />
                <p v-if="scrapeTasksError" class="gys__rule-error">{{ scrapeTasksError }}</p>
              </div>

              <div class="gys__switch-row" :class="{ 'is-disabled': !embyAvailable }">
                <span class="gys__switch-text">
                  <span class="gys__switch-title">
                    <span class="gys__action-no">3</span>Emby 刷库
                  </span>
                  <span class="gys__switch-desc">
                    <template v-if="embyConfigsLoading">正在加载 Emby/Jellyfin 配置…</template>
                    <template v-else-if="!embyAvailable">系统内还没有配置 Emby/Jellyfin</template>
                    <template v-else-if="autoStrm && autoScrape && scrapeAvailable">
                      等刮削完成后触发，避免刷到未刮削的内容
                    </template>
                    <template v-else>入库后触发一次媒体库扫描</template>
                  </span>
                </span>
                <button
                  type="button"
                  class="gys__switch"
                  :class="{ 'is-on': embyRefresh && embyAvailable }"
                  role="switch"
                  :aria-checked="embyRefresh && embyAvailable"
                  aria-label="Emby 刷库"
                  :disabled="transferring || !embyAvailable || embyConfigsLoading"
                  @click="embyRefresh = !embyRefresh"
                >
                  <span class="gys__switch-knob" />
                </button>
              </div>

              <div v-if="embyRefresh && embyAvailable" class="gys__scrape">
                <span class="gys__field-label">Emby 配置</span>
                <AppSelect
                  v-model="embyConfigId"
                  class="gys__scrape-select"
                  :options="embyConfigOptions"
                  :placeholder="embyConfigsLoading ? '加载中…' : '选择 Emby/Jellyfin 配置'"
                  :disabled="transferring || embyConfigsLoading"
                />
                <span class="gys__field-label">执行范围</span>
                <AppSelect
                  v-model="embyMode"
                  class="gys__scrape-select"
                  :options="embyModeOptions"
                  :disabled="transferring"
                />
                <template v-if="embyMode === 'library'">
                  <span class="gys__field-label">媒体库</span>
                  <AppSelect
                    v-model="embyLibraryId"
                    class="gys__scrape-select"
                    :options="embyLibraryOptions"
                    :placeholder="embyLibrariesLoading ? '加载中…' : '选择媒体库'"
                    :disabled="transferring || embyLibrariesLoading || !embyConfigId"
                  />
                </template>
              </div>
              <p v-if="embyError" class="gys__rule-error">{{ embyError }}</p>
            </section>
          </div>
        </section>
        </aside>
      </div>
  </div>

  <BueiGuangyaShareConfirm
    :open="transferConfirmOpen"
    :target="pendingTransfer?.target || ''"
    :count="pendingTransfer?.count || 0"
    :renames="pendingTransfer?.renames || []"
    :unchanged-count="pendingTransfer?.unchangedCount || 0"
    :loading="transferring"
    :phase="transferPhase"
    :auto-strm="pendingTransfer?.autoStrm !== false"
    :done="transferDone"
    :renamed="transferResult.renamed"
    :rename-skipped="transferResult.renameSkipped"
    :strm-generated="transferResult.strmGenerated"
    :strm-matched="transferResult.strmMatched"
    :strm-error="transferResult.strmError"
    :auto-scrape="pendingTransfer?.autoScrape !== false"
    :scrape-task-id="pendingTransfer?.scrapeTaskId || 0"
    :scrape-started="transferResult.scrapeStarted"
    :scrape-error="transferResult.scrapeError"
    :scrape-progress="scrapeStatus"
    :refresh-emby="pendingTransfer?.refreshEmby !== false"
    :emby-refreshed="transferResult.embyRefreshed"
    :emby-scheduled="transferResult.embyScheduled"
    :emby-error="transferResult.embyError"
    :hint="
      pendingTransfer?.provider === 'quark'
        ? pendingTransfer?.flashToGuangya
          ? '勾选的文件先全部下载到服务器并逐个尝试秒传；未命中的可改用「普传后入库」，已下载的文件无需重新下载。'
          : '仅移动勾选的文件，收藏文件夹会同步改名。'
        : '勾选的文件会移动到目标文件夹。'
    "
    :progress-title="pendingTransfer?.normalUpload ? '上传进度' : '下载进度'"
    :missing-count="transferResult.missed"
    :uploaded-count="transferResult.uploaded"
    :download-rows="transferDownloadRows"
    :can-cancel="canCancelTransfer"
    :canceling="ingestCanceling"
    :flash-missed="flashMissed && pendingTransfer?.provider === 'quark'"
    @cancel-task="cancelQuarkIngest"
    @upload-normal="retryWithNormalUpload"
    @confirm="confirmTransfer"
    @cancel="cancelTransferConfirm"
    @stay="stayAfterTransfer"
    @open="openAfterTransfer"
  />

  <AppModal
    :open="favoriteDialogOpen"
    :title="favoriteEditing ? '修改收藏' : '添加收藏'"
    size="sm"
    @close="closeFavoriteDialog"
  >
    <div class="gys__fav-editor">
      <!-- #region buei:quark ingest local dir -->
      <!-- 夸克 + 本地目录模式不需要分享链接 -->
      <label v-if="!(favoriteProvider === 'quark' && favoriteQuarkDirMode === 'local')" class="gys__editor-field">
        <!-- #endregion buei:quark ingest local dir -->
        <span>分享链接</span>
        <input
          v-model="favoriteLink"
          type="text"
          placeholder="粘贴光鸭或其他云盘分享链接"
          :disabled="favoriteSaving"
          @input="onFavoriteLinkInput"
        />
      </label>

      <!-- #region buei:ingest custom title -->
      <label v-if="showFavoriteTitleField" class="gys__editor-field">
        <span>标题</span>
        <input
          v-model="favoriteTitle"
          type="text"
          maxlength="120"
          :disabled="favoriteSaving"
          :placeholder="
            favoriteProvider === 'quark'
              ? favoriteQuarkDirMode === 'local'
                ? '留空则使用本地目录名'
                : '留空则使用收藏文件夹名'
              : '留空则使用分享标题'
          "
        />
        <small>非必填，填写后收藏列表按此标题显示</small>
      </label>
      <!-- #endregion buei:ingest custom title -->

      <label v-if="showFavoriteProviderSelect" class="gys__editor-field">
        <span>云盘</span>
        <AppSelect
          :model-value="favoriteProviderManual"
          :options="FAVORITE_PROVIDER_OPTIONS"
          :disabled="favoriteSaving"
          @update:model-value="onFavoriteProviderChange"
        />
        <small>不校验域名，可填写任意链接。</small>
      </label>

      <!-- #region buei:xunlei-share-flash -->
      <div v-if="favoriteIsXunlei" class="gys__editor-provider">
        <span class="gys__provider">迅雷</span>
        <span>按秒传 JSON 直接把文件秒传到光鸭，无需登录迅雷</span>
      </div>

      <label v-if="favoriteIsXunlei" class="gys__editor-field">
        <span>秒传 JSON</span>
        <textarea
          v-model="xunleiFlashJSONInput"
          class="gys__credential"
          rows="5"
          :disabled="favoriteSaving"
          placeholder='粘贴浏览器脚本导出的 JSON：{"files":[{"path":"/…mp4","gcid":"…","size":"…"}],"shareId":"…"}'
        />
        <small>可留空先收藏，之后在收藏里补填</small>
      </label>
      <!-- #endregion buei:xunlei-share-flash -->

      <!-- #region buei:guangya magnet ingest -->
      <div v-if="favoriteIsMagnet" class="gys__editor-provider">
        <span class="gys__provider">光鸭 · 磁力</span>
        <span>调用光鸭离线下载解析磁力，完成后与分享一样勾选入库，可能需要 1–2 分钟</span>
      </div>

      <!-- #region buei:guangya magnet ingest -->
      <p v-if="favoriteMagnetWaiting" class="gys__magnet-wait" aria-live="polite">
        <BusySpinner :size="14" />
        <span>正在让光鸭离线解析磁力… 已等待 {{ favoriteMagnetWaitSeconds }} 秒，请勿关闭</span>
      </p>
      <!-- #endregion buei:guangya magnet ingest -->

      <label v-if="showFavoriteMagnetAccount" class="gys__editor-field">
        <span>光鸭账号</span>
        <AppSelect
          :model-value="favoriteMagnetAccountId"
          :options="favoriteMagnetAccountOptions"
          placeholder="选择离线下载的光鸭账号"
          :disabled="favoriteSaving"
          @update:model-value="(v) => (favoriteMagnetAccountId = v ? Number(v) : null)"
        />
      </label>

      <div v-else-if="favoriteProvider === 'guangya'" class="gys__editor-provider">
        <span class="gys__provider">光鸭</span>
        <span>{{ favoriteEditing ? "保存后自动重新解析" : "自动解析并收藏，提取码可选" }}</span>
      </div>

      <label v-if="favoriteProvider === 'guangya' && !favoriteIsMagnet" class="gys__editor-field">
        <span>提取码</span>
        <input
          v-model="favoritePassword"
          type="text"
          maxlength="12"
          placeholder="没有则留空"
          :disabled="favoriteSaving"
          @keydown.enter.prevent="submitFavorite"
        />
      </label>
      <!-- #endregion buei:guangya magnet ingest -->

      <template v-if="favoriteProvider === 'quark'">
        <!-- #region buei:quark ingest local dir -->
        <!-- 目录来源二选一：网盘目录（来自：分享下的收藏文件夹）或本地目录（已自行下载好文件） -->
        <div class="gys__editor-field">
          <span>目录来源</span>
          <div class="gys__modetabs">
            <button
              type="button"
              class="gys__modetab"
              :class="{ 'is-active': favoriteQuarkDirMode === 'cloud' }"
              :disabled="favoriteSaving"
              @click="favoriteQuarkDirMode = 'cloud'"
            >
              <SvgIcon name="hand-cloud" :size="13" />
              网盘目录
            </button>
            <button
              type="button"
              class="gys__modetab"
              :class="{ 'is-active': favoriteQuarkDirMode === 'local' }"
              :disabled="favoriteSaving"
              @click="favoriteQuarkDirMode = 'local'"
            >
              <SvgIcon name="folder" :size="13" />
              本地目录
            </button>
          </div>
          <small v-if="favoriteQuarkDirMode === 'local'">
            直接从该本地目录读取已下载好的文件秒传入库（只入库到光鸭，跳过下载）
          </small>
          <small v-else>入库时把「来自：分享」里收藏文件夹中勾选的文件移入保存位置</small>
        </div>
        <!-- 网盘目录：夸克账号 + 收藏文件夹 合并为同一个选择器（与保存位置一致） -->
        <div v-if="favoriteQuarkDirMode === 'cloud'" class="gys__editor-field">
          <span>夸克账号与收藏文件夹</span>
          <AccountFolderField
            :display="favoriteQuarkFolderDisplay"
            placeholder="点击选择夸克账号和收藏文件夹"
            browse-label="选择"
            :title="favoriteQuarkFolderDisplay || '选择夸克账号和收藏文件夹'"
            @browse="openFavoriteFolderPicker"
          />
          <small v-if="favoriteQuarkInboxLoading">正在读取「来自：分享」…</small>
          <small v-else-if="favoriteQuarkInboxError" class="is-error">{{ favoriteQuarkInboxError }}</small>
          <small v-else>链接仅用于记录，不会解析夸克分享内容。</small>
        </div>
        <div v-else class="gys__editor-field">
          <span>本地目录</span>
          <div class="gys__editor-localdir">
            <button
              type="button"
              class="gys__editor-folder"
              :disabled="favoriteSaving"
              @click="favoriteLocalDirPickerOpen = true"
            >
              <SvgIcon name="hand-folder" :size="14" />
              <span :class="{ 'is-placeholder': !favoriteQuarkLocalDir }">
                {{ favoriteQuarkLocalDir || "选择已下载好文件的本地目录" }}
              </span>
              <span class="gys__editor-folder-action">选择</span>
            </button>
            <button
              v-if="favoriteQuarkLocalDir"
              type="button"
              class="gys__editor-localdir-clear"
              title="清除本地目录"
              :disabled="favoriteSaving"
              @click="favoriteQuarkLocalDir = ''"
            >
              <SvgIcon name="xmark" :size="12" />
            </button>
          </div>
        </div>
        <!-- #endregion buei:quark ingest local dir -->
      </template>

      <!-- #region buei:ingest-update -->
      <div class="gys__editor-field">
        <span>更新时间</span>
        <div class="gys__editor-update">
          <AppSelect
            :model-value="favoriteUpdateWeekday"
            :options="UPDATE_WEEKDAY_OPTIONS"
            :disabled="favoriteSaving"
            @update:model-value="(v) => (favoriteUpdateWeekday = Number(v))"
          />
          <template v-if="favoriteUpdateWeekday >= 0">
            <label class="gys__editor-time">
              <input
                v-model.number="favoriteUpdateHour"
                type="number"
                min="0"
                max="23"
                :disabled="favoriteSaving"
                @change="clampUpdateHour"
                @blur="clampUpdateHour"
              />
              <span>时</span>
            </label>
            <label class="gys__editor-time">
              <input
                v-model.number="favoriteUpdateMinute"
                type="number"
                min="0"
                max="59"
                :disabled="favoriteSaving"
                @change="clampUpdateMinute"
                @blur="clampUpdateMinute"
              />
              <span>分</span>
            </label>
            <span class="gys__editor-update-hint">左右更新</span>
          </template>
        </div>
        <small>24 小时制，只在收藏打开时提示更新节奏。</small>
      </div>
      <!-- #endregion buei:ingest-update -->

      <p v-if="favoriteError" class="gys__editor-error">{{ favoriteError }}</p>
    </div>
    <template #footer>
      <button
        v-if="favoriteEditing"
        type="button"
        class="gys__editor-del"
        :disabled="favoriteSaving || interactionBusy"
        @click="deleteFavoriteFromEditor"
      >
        删除
      </button>
      <AppButton variant="ghost" :disabled="favoriteSaving" @click="closeFavoriteDialog">取消</AppButton>
      <AppButton
        variant="primary"
        :loading="favoriteSaving"
        :disabled="
          (favoriteProvider === 'quark' &&
            !(favoriteQuarkDirMode === 'local' ? favoriteQuarkLocalDir : favoriteQuarkFolderId)) ||
          (favoriteIsMagnet && !isMagnetLink(favoriteLink))
        "
        @click="submitFavorite"
      >
        {{
          favoriteProvider === "guangya"
            ? favoriteIsMagnet
              ? "解析磁力并收藏"
              : favoriteEditing
                ? "保存并解析"
                : "解析并收藏"
            : "保存收藏"
        }}
      </AppButton>
    </template>
  </AppModal>

  <!-- #region buei:quark ingest local dir -->
  <LocalDirBrowserModal
    :open="favoriteLocalDirPickerOpen"
    :initial-path="favoriteQuarkLocalDir"
    title="选择本地目录"
    confirm-text="选择当前目录"
    @close="favoriteLocalDirPickerOpen = false"
    @select="
      (path) => {
        favoriteQuarkLocalDir = path;
        favoriteLocalDirPickerOpen = false;
      }
    "
  />
  <!-- #endregion buei:quark ingest local dir -->
  <FolderPickerModal
    :open="favoriteFolderPickerOpen"
    nested
    selectable-account
    :accounts="quarkAccounts"
    :account-id="favoriteQuarkAccountId"
    :root-anchor="favoriteFolderRootAnchor"
    allow-create-folder
    title="选择收藏文件夹"
    confirm-text="使用当前文件夹"
    @close="favoriteFolderPickerOpen = false"
    @resolve="onFavoriteFolderResolved"
    @change-account="onFavoriteQuarkAccountChange"
  />

  <FolderPickerModal
    :open="pickerOpen"
    nested
    selectable-account
    :accounts="pickerAccounts"
    :account-id="pickerAccountId"
    :initial-path="pickerInitialPath"
    allow-create-folder
    :title="pickerTitle"
    confirm-text="入库到此目录"
    @close="pickerOpen = false"
    @resolve="onFolderResolved"
  />
  </div>
</template>

<style scoped>
.gys {
  display: flex;
  flex-direction: column;
  width: 100%;
  background: var(--surface);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.gys__linkbar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 0 0 auto;
  padding: 12px 18px 8px;
}

.gys__input-wrap,
.gys__password {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  flex: 1;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  transition: border-color 0.15s;
}

.gys__password {
  flex: 0 0 170px;
}

.gys__input-wrap:focus-within,
.gys__password:focus-within {
  border-color: var(--brand);
}

.gys__input-icon {
  color: var(--text-muted);
  flex-shrink: 0;
}

.gys__input {
  flex: 1;
  min-width: 0;
  height: 100%;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-size: 13px;
}

.gys__input-clear {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.gys__input-clear:hover {
  background: var(--surface-sunken);
  color: var(--text);
}

.gys__error {
  flex: 0 0 auto;
  margin: 0 18px 6px;
  padding: 7px 10px;
  border-radius: var(--radius-sm);
  background: color-mix(in srgb, var(--danger) 8%, var(--surface));
  color: var(--danger);
  font-size: 12px;
}

/* 三栏布局：左收藏、中文件浏览、右保存位置与重命名 */
.gys__body {
  display: grid;
  grid-template-columns: 232px minmax(0, 1fr) 304px;
}

.gys__savedcol {
  display: flex;
  flex-direction: column;
  padding: 2px 12px 12px 16px;
}

.gys__savedcol .gys__panel--saved {
  flex: 0 0 auto;
  max-height: none;
}

.gys__main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 0 14px 10px;
  user-select: none;
}

.gys__main input,
.gys__main textarea {
  user-select: text;
}

.gys__side {
  display: flex;
  flex-direction: column;
  padding: 0 16px 12px;
}

.gys__side-scroll {
  display: flex;
  flex: 0 1 auto;
  flex-direction: column;
  padding-right: 2px;
}

.gys__sharehead {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex: 0 0 auto;
  min-width: 0;
  padding: 0 0 6px;
}

.gys__sharetitle {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}

.gys__sharesub {
  flex: 0 0 auto;
  font-size: 11px;
  color: var(--text-muted);
}

/* #region buei:ingest-update */
/* 收藏更新时间：跟在名称后面的浅色胶囊，提醒该收藏的更新节奏 */
.gys__shareupdate {
  flex: 0 0 auto;
  align-self: center;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--surface-hover);
  font-size: 11px;
  line-height: 16px;
  color: var(--text-muted);
  white-space: nowrap;
}

/* #endregion buei:ingest-update */

.gys__sharejump {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  align-self: center;
  width: 22px;
  height: 22px;
  margin-left: auto;
  flex: 0 0 auto;
  border-radius: var(--radius-xs);
  color: var(--text-muted);
  text-decoration: none;
}

.gys__sharejump:hover {
  background: var(--surface-hover);
  color: var(--brand);
}

.gys__crumbs {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
  min-width: 0;
  padding: 0 0 4px;
}

/* #region buei:quark-favorite-path */
/* 夸克收藏文件夹路径：只展示、不可点，超长省略 */
/* #region buei:quark ingest local dir */
/* 夸克收藏的源文件来源切换：网盘目录 / 本地目录 */
.gys__srctabs {
  display: flex;
  gap: 6px;
  flex: 0 0 auto;
  padding: 0 0 6px;
}

.gys__srctab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 10px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: transparent;
  color: var(--text-muted);
  font-size: 11px;
  line-height: 16px;
  cursor: pointer;
}

.gys__srctab:hover:not(:disabled) {
  border-color: var(--border-strong);
  color: var(--text);
}

.gys__srctab.is-active {
  border-color: var(--primary);
  color: var(--primary);
  background: var(--primary-soft, var(--surface-hover));
}

/* 收藏弹窗：目录来源二选一 */
.gys__modetabs {
  display: flex;
  gap: 6px;
}

.gys__modetab {
  flex: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 34px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text-muted);
  font-size: 12px;
  cursor: pointer;
}

.gys__modetab:hover:not(:disabled) {
  border-color: var(--border-strong);
  color: var(--text);
}

.gys__modetab.is-active {
  border-color: var(--primary);
  color: var(--primary);
  background: var(--primary-soft, var(--surface-hover));
}

/* 收藏弹窗：本地目录选择行 */
.gys__editor-localdir {
  display: flex;
  align-items: center;
  gap: 6px;
}

.gys__editor-localdir .gys__editor-folder {
  flex: 1;
  min-width: 0;
}

.gys__editor-localdir-clear {
  flex: 0 0 auto;
  display: inline-grid;
  place-items: center;
  width: 28px;
  height: 34px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text-muted);
  cursor: pointer;
}

.gys__editor-localdir-clear:hover {
  color: var(--danger);
  border-color: var(--danger);
}
/* #endregion buei:quark ingest local dir */

.gys__favpath {
  display: flex;
  align-items: center;
  gap: 5px;
  flex: 0 0 auto;
  min-width: 0;
  padding: 0 0 4px;
  color: var(--text-muted);
  font-size: 11px;
}

.gys__favpath-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* #endregion buei:quark-favorite-path */

.gys__up {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  flex: 0 0 auto;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  transition: color 0.15s ease, background 0.15s ease;
}

.gys__up:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--brand);
}

.gys__up:disabled {
  opacity: 0.3;
  cursor: default;
}

.gys__crumb-list {
  display: flex;
  align-items: center;
  gap: 1px;
  flex: 1;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
}

.gys__crumb-list::-webkit-scrollbar {
  display: none;
}

.gys__crumb {
  flex: 0 0 auto;
  max-width: min(48vw, 420px);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: 3px 6px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--text-muted);
  font-size: 12px;
  cursor: pointer;
}

.gys__crumb:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--brand);
}

.gys__crumb.is-current {
  color: var(--text);
  font-weight: 600;
  cursor: default;
}

.gys__crumb-sep {
  color: var(--text-muted);
  font-size: 11px;
}

.gys__quickbar {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  flex: 0 0 auto;
  min-width: 0;
  padding: 0 0 4px;
}

.gys__quick-label {
  flex: 0 0 auto;
  padding-top: 4px;
  color: var(--text-muted);
  font-size: 11px;
  white-space: nowrap;
}

.gys__quick-label.is-hint {
  color: color-mix(in srgb, var(--brand) 75%, var(--text-muted));
}

.gys__quick {
  display: flex;
  align-items: center;
  gap: 5px;
  flex: 1;
  min-width: 0;
  flex-wrap: wrap;
  justify-content: flex-start;
}

.gys__quick-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 25px;
  padding: 0 8px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-pill);
  background: var(--surface);
  color: var(--text-regular);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}

.gys__quick-btn:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--brand) 45%, var(--border-soft));
  color: var(--brand);
}

.gys__quick-btn:disabled {
  opacity: 0.45;
  cursor: default;
}

.gys__quick-count {
  color: var(--text-muted);
  font-size: 11px;
}

.gys__toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 0 0 auto;
  padding: 0 0 6px;
}

.gys__search {
  display: flex;
  align-items: center;
  gap: 5px;
  flex: 1;
  min-width: 0;
  height: 28px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  color: var(--text-muted);
}

.gys__search input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-size: 12px;
}

.gys__folder-count {
  flex: 0 0 auto;
  font-size: 11px;
  color: var(--text-muted);
  white-space: nowrap;
}

.gys__refresh {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text-regular);
  font-size: 12px;
  cursor: pointer;
}

.gys__refresh:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--brand) 45%, var(--border));
  color: var(--brand);
}

.gys__refresh:disabled {
  opacity: 0.45;
  cursor: default;
}

.gys__discard {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text-regular);
  font-size: 12px;
  cursor: pointer;
}

.gys__discard:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--danger) 45%, var(--border));
  color: var(--danger);
}

/* #region buei:ingest manual mark */
.gys__mark:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--success, #1a9f5b) 45%, var(--border));
  color: var(--success, #1a9f5b);
}
/* #endregion buei:ingest manual mark */

.gys__discard:disabled {
  opacity: 0.45;
  cursor: default;
}

.gys__targetfiles {
  flex: 0 0 auto;
  margin-top: 10px;
}

.gys__tablewrap {
  flex: 0 0 auto;
  /* 文件浏览表格限高，超出在表格内部滚动（表头已吸顶） */
  max-height: 600px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  overflow: auto;
  -webkit-overflow-scrolling: touch;
  overscroll-behavior-x: contain;
}

.gys__table {
  width: 100%;
  min-width: 640px;
  border-collapse: collapse;
  font-size: 12px;
  table-layout: fixed;
}

.gys__table thead {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--surface-sunken);
}

.gys__table th {
  padding: 7px 10px;
  text-align: left;
  font-size: 11px;
  font-weight: 600;
  color: var(--text-muted);
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
}

.gys__table td {
  padding: 6px 10px;
  border-bottom: 1px solid var(--border-soft);
  vertical-align: middle;
}

.gys__th-sort {
  cursor: pointer;
  user-select: none;
}

.gys__th-sort:hover {
  color: var(--text);
}

.gys__th-sort.is-sorted {
  color: var(--brand);
}

.gys__th-sort .lp-svg-icon {
  vertical-align: -2px;
}

.gys__row {
  cursor: pointer;
}

.gys__row.is-static {
  cursor: default;
}

.gys__row:hover {
  background: var(--surface-hover);
}

.gys__row.is-selected {
  background: color-mix(in srgb, var(--brand) 6%, var(--surface));
}

.gys__row.is-included {
  background: color-mix(in srgb, var(--brand) 3%, var(--surface));
}

.gys__row.is-processed {
  background: var(--surface-sunken);
  cursor: default;
}

.gys__row.is-processed .gys__check {
  cursor: pointer;
}

.gys__row.is-processed:hover {
  background: var(--surface-sunken);
}

.gys__row.is-processed.is-selected {
  background: color-mix(in srgb, var(--brand) 6%, var(--surface));
}

.gys__row.is-processed .gys__name,
.gys__row.is-processed .gys__kind,
.gys__row.is-processed .gys__size,
.gys__row.is-processed .gys__col-time {
  color: var(--text-muted);
}

.gys__row.is-folder:hover .gys__name {
  color: var(--brand);
}

.gys__col-check {
  width: 28px;
  padding-right: 0 !important;
}

/* 类型与大小合并为一列：上类型、下大小（两行紧凑显示）。 */
.gys__col-kindsize {
  width: 72px;
  padding-left: 6px !important;
  padding-right: 6px !important;
  white-space: nowrap;
}

.gys__col-kindsize .gys__kind,
.gys__col-kindsize .gys__size {
  display: block;
  line-height: 1.35;
}

.gys__col-kindsize .gys__size {
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.gys__col-time {
  width: 84px;
  padding-left: 6px !important;
  padding-right: 8px !important;
  color: var(--text-muted);
  line-height: 1.3;
  white-space: nowrap;
}

.gys__date,
.gys__clock {
  display: block;
}

.gys__clock {
  font-size: 10.5px;
  opacity: 0.78;
  font-variant-numeric: tabular-nums;
}

.gys__check {
  display: grid;
  place-items: center;
  width: 15px;
  height: 15px;
  padding: 0;
  border: 1px solid var(--border-strong, var(--border));
  border-radius: 3px;
  background: var(--surface);
  color: transparent;
  cursor: pointer;
  transition: background 0.12s ease, border-color 0.12s ease, color 0.12s ease;
}

.gys__check:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--brand) 55%, var(--border));
}

.gys__check.is-checked,
.gys__check.is-partial {
  border-color: var(--brand);
  background: var(--brand);
  color: #fff;
}

.gys__check-dash {
  width: 7px;
  height: 2px;
  border-radius: 1px;
  background: #fff;
}

.gys__check:focus-visible {
  outline: 2px solid color-mix(in srgb, var(--brand) 45%, transparent);
  outline-offset: 1px;
}

.gys__check:disabled {
  opacity: 0.45;
  cursor: default;
}

.gys__col-name {
  min-width: 0;
}

.gys__namecell {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.gys__fileicon {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  flex-shrink: 0;
  border-radius: var(--radius-xs);
  background: var(--surface-sunken);
  color: var(--text-muted);
}

.gys__fileicon.is-folder {
  color: #d97706;
  background: color-mix(in srgb, #f59e0b 12%, var(--surface));
}

.gys__fileicon.is-video {
  color: #7c3aed;
  background: color-mix(in srgb, #8b5cf6 10%, var(--surface));
}

.gys__fileicon.is-audio {
  color: #0891b2;
  background: color-mix(in srgb, #06b6d4 10%, var(--surface));
}

.gys__fileicon.is-image {
  color: #db2777;
  background: color-mix(in srgb, #ec4899 10%, var(--surface));
}

.gys__fileicon.is-subtitle {
  color: #0f766e;
  background: color-mix(in srgb, #14b8a6 12%, var(--surface));
}

.gys__fileicon.is-document {
  color: #2563eb;
  background: color-mix(in srgb, #3b82f6 10%, var(--surface));
}

.gys__fileicon.is-archive {
  color: #b45309;
  background: color-mix(in srgb, #f59e0b 10%, var(--surface));
}

.gys__namebody {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

/* 名称宽度不足时自动换行，始终完整显示（不截断、不省略号）。
   用 break-all 让每行铺满列宽：break-word 会优先在连字符处折行，右侧留下大片空白。 */
.gys__name,
.gys__name-new {
  display: block;
  min-width: 0;
  white-space: normal;
  overflow-wrap: anywhere;
  word-break: break-all;
}

.gys__name {
  color: var(--text);
}

.gys__name-stem {
  min-width: 0;
}

.gys__name-ext {
  white-space: nowrap;
}

.gys__name-sub {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  margin-top: 1px;
}

.gys__name-sub .gys__transferred-tag {
  flex: 0 0 auto;
  padding: 0 5px;
  line-height: 14px;
  font-size: 9px;
}

.gys__name-new {
  flex: 1 1 auto;
  min-width: 0;
  color: var(--brand);
  font-size: 10px;
  line-height: 1.4;
}

.gys__name-new.is-done {
  color: var(--text-muted);
}

/* #region buei:quark ingest flash to guangya */
/* 已下载文件的新文件名独占一行，位于「已下载」标记上方 */
.gys__name-new--solo {
  font-size: 10px;
  line-height: 1.4;
}
/* #endregion buei:quark ingest flash to guangya */

.gys__transferred-tag {
  flex-shrink: 0;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--surface-sunken);
  color: var(--text-muted);
  font-size: 10px;
}

/* #region buei:quark ingest flash to guangya */
/* 已暂存文件的服务器临时文件名：与「已下载」同行的弱化提示 */
.gys__localname {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  flex: 0 1 auto;
  min-width: 0;
  color: var(--text-muted);
  font-size: 10px;
  line-height: 1.4;
}

.gys__localname-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.gys__staged-tag {
  flex-shrink: 0;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--surface-sunken);
  color: var(--brand);
  font-size: 10px;
}
/* #endregion buei:quark ingest flash to guangya */

.gys__enter {
  flex-shrink: 0;
  color: var(--text-muted);
}

.gys__included-tag {
  flex-shrink: 0;
  font-size: 10px;
  color: var(--text-muted);
  background: var(--surface-sunken);
  border-radius: var(--radius-pill);
  padding: 1px 6px;
}

.gys__kind {
  color: var(--text-regular);
}

.gys__noresult {
  padding: 36px 0 !important;
  text-align: center;
  color: var(--text-muted);
}

.gys__pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex: 0 0 auto;
  padding: 7px 0 0;
  font-size: 12px;
  color: var(--text-muted);
}

.gys__pager-btns {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.gys__pager-btns button {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface);
  color: var(--text-regular);
  cursor: pointer;
}

.gys__pager-btns button:disabled {
  opacity: 0.4;
  cursor: default;
}

/* 右栏面板 */
.gys__panel {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.gys__panel + .gys__panel {
  margin-top: 10px;
}

.gys__panel--dest {
  flex: 0 0 auto;
  margin-top: 2px;
}

.gys__panel--dest.is-busy {
  opacity: 0.65;
  pointer-events: none;
}

.gys__panel--saved {
  flex: 0 0 auto;
  min-height: 120px;
}

.gys__panel-head {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 0 0 auto;
  min-width: 0;
  margin-bottom: 8px;
}

.gys__panel-head h4 {
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
  white-space: nowrap;
}

.gys__panel-hint {
  margin-left: auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  color: var(--text-muted);
}

.gys__panel-count {
  min-width: 17px;
  padding: 0 5px;
  border-radius: var(--radius-pill);
  background: var(--surface-sunken);
  color: var(--text-muted);
  font-size: 10px;
  line-height: 16px;
  text-align: center;
}

.gys__icon-btn {
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  margin-left: auto;
  flex: 0 0 auto;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.gys__icon-btn:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--text);
}

.gys__icon-btn:disabled {
  opacity: 0.45;
  cursor: default;
}

.gys__basefield :deep(.account-folder-field__main) {
  padding: 6px 10px;
  font-size: 12px;
}

.gys__basefield :deep(.account-folder-field__browse) {
  min-width: 54px;
  font-size: 12px;
}

.gys__field {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  margin-top: 8px;
}

.gys__field-label {
  flex: 0 0 52px;
  font-size: 11px;
  color: var(--text-muted);
  white-space: nowrap;
}

.gys__field-input {
  flex: 1;
  min-width: 0;
  height: 32px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  outline: none;
}

.gys__field-input:focus {
  border-color: var(--brand);
}

.gys__field-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  margin-top: 8px;
}

.gys__field-tip {
  margin: 6px 0 0;
  color: var(--text-muted);
  font-size: 10px;
  line-height: 1.5;
}

.gys__type-toggle {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 32px;
  padding: 2px;
  flex: 1;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
}

.gys__type-btn {
  flex: 1;
  height: 26px;
  padding: 0 6px;
  border: none;
  border-radius: calc(var(--radius-sm) - 1px);
  background: transparent;
  color: var(--text-muted);
  font-size: 12px;
  cursor: pointer;
}

.gys__type-btn:hover:not(:disabled) {
  color: var(--text);
  background: var(--surface-hover);
}

.gys__type-btn.is-active {
  color: var(--brand);
  background: color-mix(in srgb, var(--brand) 10%, var(--surface));
  font-weight: 600;
}

.gys__type-btn:disabled {
  opacity: 0.55;
  cursor: default;
}

.gys__season-box {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 9px;
  flex: 0 0 auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text-muted);
  font-size: 12px;
}

.gys__season-input {
  width: 46px;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-size: 12px;
  font-weight: 600;
  text-align: center;
}

.gys__preview {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  min-width: 0;
  margin-top: 8px;
  padding: 5px 8px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--surface-sunken);
  font-size: 11px;
}

.gys__preview-label {
  flex: 0 0 auto;
  color: var(--text-muted);
}

.gys__preview-path {
  min-width: 0;
  color: var(--text-regular);
  line-height: 1.5;
  overflow-wrap: anywhere;
  word-break: break-word;
  white-space: normal;
}

.gys__panel--rename {
  flex: 0 0 auto;
}

.gys__panel--post {
  flex: 0 0 auto;
}

.gys__panel--post.is-busy {
  opacity: 0.65;
  pointer-events: none;
}

/* 联动动作开关行 */
.gys__switch-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 4px 0 2px;
}

.gys__switch-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1 1 auto;
  min-width: 0;
}

.gys__switch-title {
  color: var(--text);
  font-size: 12px;
}

.gys__switch-desc {
  color: var(--text-muted);
  font-size: 10px;
  line-height: 1.4;
}

.gys__switch {
  position: relative;
  flex: 0 0 auto;
  width: 38px;
  height: 22px;
  padding: 0;
  border: none;
  border-radius: var(--radius-pill);
  background: var(--border);
  cursor: pointer;
  transition: background 0.15s ease;
}

.gys__switch.is-on {
  background: var(--brand);
}

.gys__switch:disabled {
  cursor: default;
  opacity: 0.6;
}

.gys__switch-row.is-disabled {
  opacity: 0.55;
}

/* 联动动作的序号标记 */
.gys__action-no {
  display: inline-grid;
  place-items: center;
  width: 15px;
  height: 15px;
  margin-right: 5px;
  border-radius: 50%;
  background: color-mix(in srgb, var(--brand) 12%, var(--surface));
  color: var(--brand);
  font-size: 10px;
  font-weight: 600;
  vertical-align: 1px;
}

.gys__scrape {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 4px 0 0;
}

/* 覆盖横向字段布局的固定宽度，避免纵向排布时撑出空白 */
.gys__scrape .gys__field-label {
  flex: 0 0 auto;
  white-space: normal;
  line-height: 1.4;
}

.gys__field-hint {
  color: var(--text-muted);
  opacity: 0.85;
}

.gys__scrape-select :deep(.select__trigger) {
  padding: 6px 10px;
  font-size: 12px;
  line-height: 1.4;
}

.gys__switch-knob {
  position: absolute;
  top: 3px;
  left: 3px;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.2);
  transition: transform 0.15s ease;
}

.gys__switch.is-on .gys__switch-knob {
  transform: translateX(16px);
}

.gys__rule {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  padding: 4px 0;
  cursor: pointer;
}

.gys__rule.is-disabled {
  opacity: 0.5;
  cursor: default;
}

.gys__rule input[type="checkbox"] {
  width: 14px;
  height: 14px;
  margin: 1px 0 0;
  flex: 0 0 auto;
  accent-color: var(--brand);
  cursor: inherit;
}

.gys__rule-body {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.gys__rule-title {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  font-size: 12px;
  color: var(--text);
  white-space: nowrap;
}

.gys__rule-title code {
  padding: 0 5px;
  border-radius: var(--radius-xs);
  background: var(--surface-sunken);
  color: var(--text-regular);
  font-size: 10px;
  line-height: 16px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 140px;
}

.gys__rule-desc {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 10px;
  color: var(--text-muted);
}

.gys__rule-extra {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 2px 0 4px 21px;
  min-width: 0;
}

.gys__rule-label {
  font-size: 11px;
  color: var(--text-muted);
  white-space: nowrap;
}

.gys__ep-input {
  width: 48px;
  height: 26px;
  padding: 0 6px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  text-align: center;
  outline: none;
}

.gys__ep-input:focus {
  border-color: var(--brand);
}

.gys__replace-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 2px 0 4px 21px;
}

/* 每组替换独立成块，用序号和边框区分 */
.gys__replace {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 7px 8px 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: color-mix(in srgb, var(--surface) 60%, var(--surface-hover));
}

.gys__replace-head {
  display: flex;
  align-items: center;
  gap: 6px;
}

.gys__replace-no {
  display: grid;
  place-items: center;
  width: 15px;
  height: 15px;
  border-radius: 50%;
  background: color-mix(in srgb, var(--brand) 14%, transparent);
  color: var(--brand);
  font-size: 9px;
  font-weight: 600;
  line-height: 1;
}

.gys__replace-title {
  color: var(--text-muted);
  font-size: 11px;
}

.gys__replace-del {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  margin-left: auto;
  padding: 0;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.gys__replace-del:hover:not(:disabled) {
  background: color-mix(in srgb, var(--danger) 12%, transparent);
  color: var(--danger);
}

.gys__replace-del:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.gys__replace-row {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.gys__replace-add {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  height: 26px;
  border: 1px dashed var(--border);
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  font-size: 11px;
  cursor: pointer;
}

.gys__replace-add:hover:not(:disabled) {
  border-color: var(--brand);
  color: var(--brand);
}

.gys__replace-add:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.gys__replace-input {
  width: 100%;
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  outline: none;
}

.gys__replace-input:focus {
  border-color: var(--brand);
}

.gys__rule-error {
  margin: 0;
  color: var(--danger);
  font-size: 10px;
  word-break: break-all;
}

.gys__saved-body {
  flex: 0 1 auto;
  margin: 0 -4px -2px;
  padding: 0 4px 2px;
}

.gys__saved-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 16px 10px;
  color: var(--text-muted);
  font-size: 11px;
  text-align: center;
}

.gys__saved-state.is-error {
  color: var(--danger);
}

.gys__saved-state button {
  border: none;
  background: transparent;
  color: var(--brand);
  font-size: 11px;
  cursor: pointer;
  padding: 2px 4px;
}

.gys__saved-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.gys__saved-row {
  display: flex;
  align-items: center;
  gap: 2px;
  border-radius: var(--radius-sm);
}

.gys__saved-row:hover {
  background: var(--surface-hover);
}

.gys__saved-row.is-active {
  background: color-mix(in srgb, var(--brand) 12%, var(--surface));
  box-shadow: inset 2px 0 0 var(--brand);
}

.gys__saved-row.is-active .gys__saved-title {
  color: var(--brand);
  font-weight: 600;
}

.gys__saved-main {
  display: flex;
  align-items: center;
  gap: 7px;
  flex: 1;
  min-width: 0;
  padding: 5px 6px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  text-align: left;
  cursor: pointer;
}

.gys__saved-star {
  color: #d97706;
  flex-shrink: 0;
}

.gys__saved-meta {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.gys__saved-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
  font-size: 12px;
}

/* #region buei:ingest favorite group */
/* 同名收藏合并后，标题右侧的收藏数量角标 */
.gys__saved-badge {
  margin-left: 4px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--surface-hover);
  color: var(--text-muted);
  font-size: 10px;
  line-height: 14px;
  vertical-align: 1px;
}

/* 同名收藏切换 tab */
.gys__favtabs {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  flex: 0 0 auto;
  padding: 0 0 6px;
}

.gys__favtab {
  display: inline-flex;
  align-items: center;
  padding: 2px 10px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: transparent;
  color: var(--text-muted);
  font-size: 11px;
  line-height: 16px;
  cursor: pointer;
}

.gys__favtab:hover:not(:disabled) {
  border-color: var(--border-strong);
  color: var(--text);
}

.gys__favtab.is-active {
  border-color: var(--primary);
  color: var(--primary);
  background: var(--primary-soft, var(--surface-hover));
}

.gys__favtab-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* #endregion buei:ingest favorite group */

.gys__saved-sub {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-muted);
  font-size: 10px;
}

.gys__empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 0;
  color: var(--text-muted);
  padding: 30px 20px;
}

.gys__empty p {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--text-regular);
}

.gys__empty small {
  font-size: 12px;
}

@media (max-width: 1120px) and (min-width: 981px) {
  .gys__body {
    grid-template-columns: 200px minmax(0, 1fr) 280px;
  }
}

/* 窄屏：收藏 → 保存位置 → TMDB → 重命名 → 联动动作 依次纵向排列，滚动交给页面。 */
@media (max-width: 980px) {
  .gys__body {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 10px 12px 0;
  }

  .gys__savedcol {
    order: 1;
    flex: 0 0 auto;
    padding: 0;
  }

  .gys__main {
    order: 2;
    flex: 0 0 auto;
    padding: 0;
  }

  /* 让保存位置与重命名参与同一列排布 */
  .gys__side {
    display: contents;
  }

  .gys__side-scroll {
    order: 3;
    flex: 0 0 auto;
    padding: 0;
  }

  .gys__panel--saved {
    min-height: 0;
  }

  .gys__panel--dest,
  .gys__panel--rename {
    flex: 0 0 auto;
  }
}

@media (max-width: 600px) {
  .gys {
    border-radius: var(--radius-md);
  }

  .gys__body {
    padding: 8px 10px 0;
  }

  .gys__table {
    min-width: 540px;
  }
}

/* 影视入库：左侧收藏+文件、保存位置+目标浏览两张大卡片；右侧 TMDB / 重命名 / 联动动作自适应高度。 */
.gys__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 330px;
  gap: 10px;
  padding: 12px 16px 14px;
  align-items: start;
}

.gys__left,
.gys__sidecol {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.gys__sidecol {
  align-self: start;
}

.gys__pair {
  display: grid;
  grid-template-columns: 232px minmax(0, 1fr);
  min-width: 0;
  min-height: 0;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface);
  overflow: hidden;
}

.gys__pair--source {
  height: clamp(380px, 52vh, 520px);
}

/* 保存位置随内容撑开，不再限制高度；高度上限只作用在右侧目标文件夹浏览。 */
.gys__pair--dest {
  height: auto;
  align-items: start;
}

.gys__savedcol {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  height: 100%;
  padding: 0;
  border-right: 1px solid var(--border-soft);
}

.gys__savedcol .gys__panel--saved {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-height: 0;
  padding: 14px 12px 10px;
  border: 0;
  border-radius: 0;
  background: transparent;
}

.gys__saved-body {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.gys__saved-warning {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
  padding: 5px 7px;
  border-radius: var(--radius-xs);
  background: color-mix(in srgb, var(--danger) 8%, var(--surface));
  color: var(--danger);
  font-size: 10px;
  line-height: 1.4;
}

.gys__saved-warning button {
  margin-left: auto;
  border: none;
  background: transparent;
  color: inherit;
  font-size: 10px;
  cursor: pointer;
  text-decoration: underline;
}

.gys__saved-actions {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  flex: 0 0 auto;
}

.gys__saved-edit {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.gys__saved-edit:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--brand);
}

.gys__saved-edit:disabled {
  opacity: 0.4;
  cursor: default;
}

.gys__provider {
  display: inline-flex;
  align-items: center;
  height: 15px;
  padding: 0 5px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--brand) 10%, var(--surface-sunken));
  color: var(--brand);
  font-size: 9px;
  font-style: normal;
  line-height: 1;
  /* #region buei:guangya magnet ingest */
  flex: none;
  white-space: nowrap;
  /* #endregion buei:guangya magnet ingest */
}

.gys__editor-del {
  margin-right: auto;
  padding: 0;
  border: none;
  background: none;
  color: var(--danger);
  font-size: 13px;
  line-height: 1;
  cursor: pointer;
}

.gys__editor-del:hover {
  color: color-mix(in srgb, var(--danger) 78%, var(--text));
}

.gys__editor-del:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.gys__provider.is-quark {
  background: color-mix(in srgb, var(--success, #1a9f5b) 12%, var(--surface-sunken));
  color: var(--success, #1a9f5b);
}

/* #region buei:xunlei-share-flash */
.gys__provider.is-xunlei {
  background: color-mix(in srgb, #3b82f6 12%, var(--surface-sunken));
  color: #3b82f6;
}
/* #endregion buei:xunlei-share-flash */

.gys__panel-head .gys__icon-btn {
  margin-left: 0;
}

.gys__icon-btn--add {
  margin-left: auto;
  color: var(--brand);
}

.gys__pair--source .gys__main {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  padding: 12px 14px 10px;
  overflow: hidden;
}

.gys__pair--source .gys__tablewrap {
  flex: 1 1 auto;
  min-height: 0;
  max-height: none;
  overflow: auto;
  overscroll-behavior: contain;
}

.gys__pair--source .gys__table {
  min-width: 580px;
}

.gys__pair--source .gys__empty {
  flex: 1 1 auto;
}

.gys__pair--source .gys__toolbar,
.gys__pair--source .gys__quickbar {
  flex-wrap: wrap;
}

.gys__destcol {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding: 10px 12px;
  overflow: visible;
  border-right: 1px solid var(--border-soft);
}

.gys__destcol .gys__empty {
  flex: 1 1 auto;
}

.gys__destcol .gys__panel--dest {
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
}

.gys__targetcol {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  /* 目标文件夹浏览保持原有可视高度，超出时自己滚动。 */
  max-height: clamp(260px, 38vh, 360px);
  padding: 10px 12px;
  overflow: auto;
}

.gys__targetcol :deep(.btf) {
  flex: 1 1 auto;
  height: 100%;
}

.gys__targetcol :deep(.btf__tablewrap) {
  flex: 1 1 auto;
  min-height: 0;
  max-height: none;
}

.gys__side,
.gys__side--rename,
.gys__side--post {
  display: flex;
  flex-direction: column;
  min-width: 0;
  height: auto;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface);
  overflow: visible;
}

.gys__side-scroll {
  display: block;
  flex: 0 0 auto;
  min-height: 0;
  padding-right: 0;
  overflow: visible;
}

.gys__side .gys__panel {
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
}

.gys__side--tmdb {
  max-height: 300px;
  overflow: hidden;
}

.gys__side--tmdb .gys__side-scroll {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-height: 0;
  max-height: 300px;
  overflow: hidden;
}

.gys__side--tmdb .gys__panel--tmdb {
  min-height: 0;
}

.gys__tmdb-queryrow {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.gys__tmdb-query {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
}

.gys__tmdb-query-type {
  flex: 0 0 auto;
  padding: 1px 5px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--brand) 10%, var(--surface-sunken));
  color: var(--brand);
  font-size: 9px;
  line-height: 15px;
}

.gys__tmdb-query-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
  font-size: 11px;
}

.gys__tmdb-match {
  flex: 0 0 auto;
}

.gys__tmdb-error {
  margin-top: 6px;
}

.gys__tmdb-empty {
  margin: 6px 0 0;
  color: var(--text-muted);
  font-size: 10px;
}

.gys__tmdb-results {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: 5px;
  min-height: 0;
  margin-top: 8px;
  padding-right: 2px;
  overflow-y: auto;
}

.gys__tmdb-result {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 7px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--surface-sunken);
}

.gys__tmdb-result.is-selected {
  border-color: color-mix(in srgb, var(--brand) 45%, var(--border));
  background: color-mix(in srgb, var(--brand) 7%, var(--surface-sunken));
}

.gys__tmdb-result-link {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
  color: inherit;
  text-decoration: none;
}

.gys__tmdb-result-link:hover .gys__tmdb-result-title {
  color: var(--brand);
}

.gys__tmdb-result-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-width: 0;
}

.gys__tmdb-result-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
  font-size: 11px;
}

.gys__tmdb-year {
  color: var(--text-muted);
  font-weight: 400;
}

.gys__tmdb-result-sub {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-muted);
  font-size: 9px;
}

.gys__tmdb-pick {
  flex: 0 0 auto;
  height: 23px;
  padding: 0 7px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface);
  color: var(--text-muted);
  font-size: 10px;
  cursor: pointer;
}

.gys__tmdb-pick:hover:not(:disabled) {
  border-color: var(--brand);
  color: var(--brand);
}

.gys__tmdb-pick.is-selected {
  border-color: var(--brand);
  color: var(--brand);
  background: color-mix(in srgb, var(--brand) 7%, var(--surface));
}

.gys__tmdb-pick:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.gys__side .gys__empty {
  flex: 1 1 auto;
}

.gys__password-inline {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 0 0 auto;
  margin: 4px 0 10px;
  padding: 9px 10px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--surface-sunken);
  color: var(--text-muted);
  font-size: 12px;
}

.gys__password-input {
  flex: 1;
  min-width: 0;
  height: 30px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  outline: none;
}

.gys__password-input:focus {
  border-color: var(--brand);
}

.gys__error {
  flex: 0 0 auto;
}

.gys__fav-editor {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.gys__editor-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 12px;
  color: var(--text-muted);
}

.gys__editor-field > input,
.gys__editor-folder {
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  outline: none;
}

.gys__editor-field > input:focus {
  border-color: var(--brand);
}

/* #region buei:ingest-update */
/* 更新时间：星期下拉 + 时 / 分（24 小时制） */
.gys__editor-update {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.gys__editor-update > :deep(.select) {
  width: 88px;
  flex: 0 0 auto;
}

.gys__editor-time {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 12px;
  color: var(--text-muted);
}

.gys__editor-time > input {
  width: 52px;
  height: 30px;
  padding: 0 6px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
  text-align: center;
  outline: none;
  -moz-appearance: textfield;
}

.gys__editor-time > input::-webkit-outer-spin-button,
.gys__editor-time > input::-webkit-inner-spin-button {
  margin: 0;
  -webkit-appearance: none;
}

.gys__editor-time > input:focus {
  border-color: var(--brand);
}

.gys__editor-update-hint {
  font-size: 11px;
  color: var(--text-muted);
}

/* #endregion buei:ingest-update */

/* #region buei:xunlei-share-flash */
.gys__credential {
  width: 100%;
  min-height: 60px;
  padding: 6px 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  resize: vertical;
}

/* #endregion buei:xunlei-share-flash */

.gys__editor-provider {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  margin-top: -4px;
  font-size: 11px;
  color: var(--text-muted);
}

/* #region buei:guangya magnet ingest */
/* 多行说明文案时徽标与首行对齐 */
.gys__editor-provider .gys__provider {
  margin-top: 1px;
}

/* #endregion buei:guangya magnet ingest */

.gys__editor-hint,
/* #region buei:guangya magnet ingest */
/* 磁力解析等待提示 */
.gys__magnet-wait {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
  color: var(--text-muted);
  font-size: 12px;
}

/* #endregion buei:guangya magnet ingest */

.gys__editor-error {
  margin: -4px 0 0;
  font-size: 11px;
  color: var(--danger);
}

.gys__editor-folder {
  display: flex;
  align-items: center;
  gap: 7px;
  text-align: left;
  cursor: pointer;
}

.gys__editor-folder:disabled {
  opacity: 0.55;
  cursor: default;
}

.gys__editor-folder > span:nth-child(2) {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.gys__editor-folder .is-placeholder {
  color: var(--text-muted);
}

.gys__editor-folder-action {
  margin-left: auto;
  flex: 0 0 auto;
  color: var(--brand);
  font-size: 11px;
}

.gys__editor-field small {
  font-size: 11px;
  color: var(--text-muted);
}

.gys__editor-field small.is-error {
  color: var(--danger);
}

.gys__icon-btn--add {
  margin-left: auto;
}

.gys__saved-body .gys__saved-row {
  min-height: 0;
}

.gys__empty--small {
  flex: 1 1 auto;
  min-height: 160px;
  padding: 20px 14px;
}

.gys__empty--small p {
  font-size: 12px;
  text-align: center;
}

@media (max-width: 1400px) {
  .gys__body {
    grid-template-columns: minmax(0, 1fr) 300px;
  }

  .gys__pair {
    grid-template-columns: 205px minmax(0, 1fr);
  }

  .gys__pair--source .gys__table {
    min-width: 460px;
  }

  .gys__pair--source .gys__col-kindsize {
    width: 68px;
  }

  .gys__pair--source .gys__col-time {
    width: 80px;
  }

  .gys__targetcol :deep(.btf__table) {
    min-width: 420px;
  }

  .gys__targetcol :deep(.btf__col-time) {
    width: 80px;
  }
}

@media (max-width: 1180px) {
  .gys__body {
    grid-template-columns: minmax(0, 1fr) 300px;
  }

  .gys__pair {
    grid-template-columns: 210px minmax(0, 1fr);
  }
}

@media (max-width: 980px) {
  .gys__body {
    grid-template-columns: minmax(0, 1fr);
    padding: 10px 12px 12px;
  }

  .gys__pair {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: 180px minmax(0, 1fr);
  }

  .gys__pair--source {
    height: 580px;
  }

  .gys__pair--dest {
    height: auto;
    grid-template-rows: auto 340px;
  }

  .gys__savedcol,
  .gys__destcol {
    border-right: 0;
    border-bottom: 1px solid var(--border-soft);
  }

  .gys__destcol {
    overflow: visible;
  }

  /* 窄屏由 grid-template-rows 的第二行固定高度控制，不再叠加 max-height。 */
  .gys__targetcol {
    max-height: none;
  }

  .gys__side {
    height: auto;
  }
}

@media (max-width: 640px) {
  .gys {
    border-radius: var(--radius-md);
  }

  .gys__body {
    padding: 8px 10px 10px;
  }

  /* 窄屏：表格保持一定宽度，类型 / 大小 / 时间放到横向滚动里，滑一下就能看到。
     源文件表格另有一条更高优先级的 .gys__pair--source .gys__table，这里必须一并覆盖。 */
  .gys__table,
  .gys__pair--source .gys__table {
    min-width: 560px;
  }

  .gys__tablewrap {
    overflow-x: auto;
    scrollbar-width: thin;
  }

  /* 目标目录表格的最小宽度由本文件的 .gys__targetcol 规则控制，这里同步覆盖。 */
  .gys__targetcol :deep(.btf__table) {
    min-width: 520px;
  }

  /* 名称自动换行完整显示（不截断），窄屏同样保持完整。 */
  .gys__name,
  .gys__name-new {
    white-space: normal;
  }
}
</style>
