<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import AppModal from "@/components/base/AppModal.vue";
import AppButton from "@/components/base/AppButton.vue";
import AppInput from "@/components/base/AppInput.vue";
import AppSelect from "@/components/base/AppSelect.vue";
import FolderPickerModal from "@/components/file/FolderPickerModal.vue";
import SvgIcon from "@/components/icons/SvgIcon.vue";
import { useAccountsStore } from "@/stores/accounts";
import { getApiErrorMessage } from "@/api/client";
import { fetchStrmTasks, type StrmTask } from "@/api/strm";
import { fetchEmbyConfigs, fetchEmbyLibraries, type EmbyConfig, type EmbyLibrary } from "@/api/emby";
import { bueiXunleiApi, type XunleiProgress, type XunleiShareFile } from "@/api/bueiXunlei";
import { formatSize } from "@/utils/format";
import { toast } from "@/composables/useToast";

// buei 定制：迅雷分享 / 秒传 JSON → 光鸭秒传入库。
// 迅雷分享接口需要浏览器生成的 x-captcha-token，因此每次解析都要手动粘贴一次。

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const accountsStore = useAccountsStore();
const guangyaAccounts = computed(() =>
  accountsStore.accounts.filter((a) => a.driver_type === "guangya" && a.is_active),
);

type Mode = "share" | "json";
const mode = ref<Mode>("share");

// 解析入参
const shareURL = ref("");
const passCode = ref("");
const captchaToken = ref("");
const deviceID = ref("");
const jsonText = ref("");

const parsing = ref(false);
const parseError = ref("");
const files = ref<XunleiShareFile[]>([]);
const parsed = ref(false);
const selected = ref<Set<string>>(new Set());
const newNames = ref<Record<string, string>>({});

// 保存位置
const accountId = ref<number | null>(null);
const parentId = ref("");
const basePath = ref("/");
const baseDirs = ref<string[]>([]);
const pickerOpen = ref(false);
const accountName = ref("");
const title = ref("");
const season = ref(1);
const isSeries = ref(true);

// 联动动作
const autoStrm = ref(true);
const autoScrape = ref(true);
const scrapeTasks = ref<StrmTask[]>([]);
const scrapeTaskId = ref<number | null>(null);
const embyRefresh = ref(false);
const embyConfigId = ref("");
const embyMode = ref<"global" | "library">("library");
const embyLibraryId = ref("");
const embyConfigs = ref<EmbyConfig[]>([]);
const embyLibraries = ref<EmbyLibrary[]>([]);

const transferring = ref(false);
const progressId = ref("");
const progress = ref<XunleiProgress | null>(null);
const result = ref<{
  flashed: number;
  missed: number;
  missedMessage: string;
  strmGenerated: number;
  scrapeStarted: boolean;
  embyRefreshed: boolean;
} | null>(null);
let pollTimer: number | undefined;

const guangyaOptions = computed(() =>
  guangyaAccounts.value.map((account) => ({ value: account.id, label: account.name })),
);
const scrapeOptions = computed(() =>
  scrapeTasks.value.map((task) => ({ value: Number(task.id), label: task.name || `任务 #${task.id}` })),
);
const embyConfigOptions = computed(() =>
  embyConfigs.value.map((config) => ({ value: config.id, label: config.name || config.emby_url || "未命名配置" })),
);
const embyLibraryOptions = computed(() =>
  embyLibraries.value.map((library) => ({ value: library.id, label: library.name || library.id })),
);
const embyModeOptions = [
  { value: "library", label: "指定媒体库扫描" },
  { value: "global", label: "全局扫描" },
];

const selectedFiles = computed(() => files.value.filter((file) => selected.value.has(file.path)));
const allSelected = computed(
  () => files.value.length > 0 && selected.value.size === files.value.length,
);
const targetSegments = computed(() => {
  const name = title.value.trim();
  if (!name) return [];
  return isSeries.value ? [name, `Season ${String(Math.max(0, Math.trunc(season.value))).padStart(2, "0")}`] : [name];
});
const destinationLabel = computed(() => {
  const account = accountName.value || guangyaAccounts.value.find((a) => a.id === accountId.value)?.name || "未选择账号";
  return `${account} ${basePath.value}`;
});
const canTransfer = computed(
  () =>
    !transferring.value &&
    !parsing.value &&
    selectedFiles.value.length > 0 &&
    !!accountId.value &&
    !!title.value.trim() &&
    (mode.value === "json" ? jsonText.value.trim().length > 0 : captchaToken.value.trim().length > 0),
);

function resetAll() {
  mode.value = "share";
  shareURL.value = "";
  passCode.value = "";
  captchaToken.value = "";
  deviceID.value = "";
  jsonText.value = "";
  files.value = [];
  parsed.value = false;
  parseError.value = "";
  selected.value = new Set();
  newNames.value = {};
  parentId.value = "";
  basePath.value = "/";
  baseDirs.value = [];
  accountId.value = null;
  accountName.value = "";
  title.value = "";
  season.value = 1;
  isSeries.value = true;
  progressId.value = "";
  progress.value = null;
  result.value = null;
  stopPolling();
}

function close() {
  if (transferring.value) return;
  emit("close");
}

function toggleAll() {
  if (allSelected.value) {
    selected.value = new Set();
    return;
  }
  selected.value = new Set(files.value.map((file) => file.path));
}

function toggleFile(path: string) {
  const next = new Set(selected.value);
  if (next.has(path)) next.delete(path);
  else next.add(path);
  selected.value = next;
}

async function ensureAccount() {
  if (accountId.value && guangyaAccounts.value.some((a) => a.id === accountId.value)) return;
  accountId.value = guangyaAccounts.value[0]?.id ?? null;
  accountName.value = guangyaAccounts.value[0]?.name ?? "";
}

async function parseSource() {
  if (parsing.value) return;
  parsing.value = true;
  parseError.value = "";
  files.value = [];
  parsed.value = false;
  selected.value = new Set();
  newNames.value = {};
  try {
    const res = await bueiXunleiApi.parse(
      mode.value === "json"
        ? { json: jsonText.value }
        : {
            url: shareURL.value.trim(),
            pass_code: passCode.value.trim(),
            captcha_token: captchaToken.value.trim(),
            device_id: deviceID.value.trim(),
          },
    );
    files.value = res.files || [];
    parsed.value = true;
    selected.value = new Set(files.value.map((file) => file.path));
    const names: Record<string, string> = {};
    for (const file of files.value) names[file.path] = file.name;
    newNames.value = names;
    if (!title.value.trim() && files.value.length) {
      const first = files.value[0].path.split("/").filter(Boolean);
      title.value = first.length > 1 ? first[0] : stripExt(files.value[0].name);
    }
    await ensureAccount();
    if (!scrapeTasks.value.length) void loadScrapeTasks();
    if (!embyConfigs.value.length) void loadEmby();
  } catch (error) {
    parseError.value = getApiErrorMessage(error, "解析失败");
  } finally {
    parsing.value = false;
  }
}

function stripExt(name: string) {
  const index = name.lastIndexOf(".");
  return index > 0 ? name.slice(0, index) : name;
}

function onJsonFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    jsonText.value = String(reader.result ?? "");
    void parseSource();
  };
  reader.readAsText(file);
  input.value = "";
}

async function loadScrapeTasks() {
  try {
    const list = await fetchStrmTasks();
    scrapeTasks.value = Array.isArray(list) ? list : [];
    if (!scrapeTaskId.value && scrapeTasks.value.length) {
      scrapeTaskId.value = Number(scrapeTasks.value[0].id) || null;
    }
  } catch {
    // 联动动作可选，失败不影响入库。
  }
}

async function loadEmby() {
  try {
    const state = await fetchEmbyConfigs();
    embyConfigs.value = Array.isArray(state?.items) ? state.items : [];
    if (!embyConfigId.value && embyConfigs.value.length) {
      embyConfigId.value = embyConfigs.value[0].id;
      await loadEmbyLibraries();
    }
  } catch {
    // 同上。
  }
}

async function loadEmbyLibraries() {
  if (!embyConfigId.value) return;
  try {
    const list = await fetchEmbyLibraries(embyConfigId.value);
    embyLibraries.value = Array.isArray(list) ? list : [];
    if (!embyLibraries.value.some((lib) => lib.id === embyLibraryId.value)) {
      embyLibraryId.value = embyLibraries.value[0]?.id || "";
    }
  } catch {
    embyLibraries.value = [];
  }
}

watch(embyConfigId, () => {
  embyLibraries.value = [];
  embyLibraryId.value = "";
  if (embyRefresh.value) void loadEmbyLibraries();
});

watch(embyRefresh, (on) => {
  if (on && !embyLibraries.value.length) void loadEmbyLibraries();
});

function onPickerResolve(payload: {
  accountId: number;
  accountName: string;
  parentId: string;
  path: string;
  dirs?: string[];
}) {
  accountId.value = payload.accountId;
  accountName.value = payload.accountName;
  parentId.value = payload.parentId;
  basePath.value = payload.path || "/";
  baseDirs.value = Array.isArray(payload.dirs) ? [...payload.dirs] : [];
  pickerOpen.value = false;
}

function newProgressId() {
  return `xunlei-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

function stopPolling() {
  if (pollTimer !== undefined) {
    window.clearTimeout(pollTimer);
    pollTimer = undefined;
  }
}

async function pollProgress(id: string) {
  stopPolling();
  try {
    const snapshot = await bueiXunleiApi.progress(id);
    if (progressId.value !== id) return;
    progress.value = snapshot;
  } catch {
    // 单次失败继续轮询。
  } finally {
    if (progressId.value === id && !result.value) {
      pollTimer = window.setTimeout(() => void pollProgress(id), 1000);
    }
  }
}

async function startTransfer() {
  if (!canTransfer.value) return;
  await ensureAccount();
  transferring.value = true;
  result.value = null;
  progress.value = null;
  const id = newProgressId();
  progressId.value = id;
  void pollProgress(id);
  try {
    const res = await bueiXunleiApi.transfer({
      url: mode.value === "share" ? shareURL.value.trim() : undefined,
      pass_code: mode.value === "share" ? passCode.value.trim() : undefined,
      captcha_token: mode.value === "share" ? captchaToken.value.trim() : undefined,
      device_id: mode.value === "share" ? deviceID.value.trim() : undefined,
      json: mode.value === "json" ? jsonText.value : undefined,
      account_id: Number(accountId.value || 0),
      parent_id: parentId.value,
      base_path: basePath.value || "/",
      base_dirs: baseDirs.value,
      target_path: targetSegments.value,
      title: title.value.trim(),
      season: Math.trunc(season.value) || 1,
      is_series: isSeries.value,
      auto_strm: autoStrm.value,
      auto_scrape: autoScrape.value && autoStrm.value,
      auto_scrape_task_id: autoScrape.value ? Number(scrapeTaskId.value || 0) : 0,
      refresh_emby: embyRefresh.value,
      emby_config_id: embyRefresh.value ? embyConfigId.value : "",
      emby_mode: embyMode.value,
      emby_library_id: embyRefresh.value && embyMode.value === "library" ? embyLibraryId.value : "",
      progress_id: id,
      files: selectedFiles.value.map((file) => ({
        path: file.path,
        new_name: (newNames.value[file.path] || file.name).trim() || file.name,
      })),
    });
    result.value = {
      flashed: res.flashed || 0,
      missed: res.missed || 0,
      missedMessage: res.miss_message || "",
      strmGenerated: res.strm_generated || 0,
      scrapeStarted: !!res.scrape_started,
      embyRefreshed: !!res.emby_refreshed,
    };
    progressId.value = "";
    stopPolling();
    toast.success(`已入库 ${res.flashed || 0} 项`);
  } catch (error) {
    const message = getApiErrorMessage(error, "入库失败");
    if (!message.includes("未命中")) toast.error(message);
    parseError.value = message;
    progressId.value = "";
    stopPolling();
  } finally {
    transferring.value = false;
  }
}

function stageText(file: XunleiShareFile) {
  const item = progress.value?.files?.[file.path];
  if (!item) return selected.value.has(file.path) ? "等待入库" : "";
  if (item.stage === "flashed") return "已秒传";
  if (item.stage === "failed") return item.message || "未命中秒传";
  return "入库中…";
}

function stageTone(file: XunleiShareFile) {
  const item = progress.value?.files?.[file.path];
  if (!item) return "";
  if (item.stage === "flashed") return "is-done";
  if (item.stage === "failed") return "is-failed";
  return "is-active";
}

watch(
  () => props.open,
  (open) => {
    if (open) {
      resetAll();
      void ensureAccount();
    } else {
      stopPolling();
    }
  },
);

onBeforeUnmount(() => stopPolling());
</script>

<template>
  <AppModal :open="open" title="迅雷入库（秒传到光鸭）" size="lg" @close="close">
    <div class="xl">
      <div class="xl__modes">
        <button
          type="button"
          class="xl__mode"
          :class="{ 'is-active': mode === 'share' }"
          @click="mode = 'share'"
        >
          分享链接
        </button>
        <button
          type="button"
          class="xl__mode"
          :class="{ 'is-active': mode === 'json' }"
          @click="mode = 'json'"
        >
          秒传 JSON
        </button>
      </div>

      <template v-if="mode === 'share'">
        <label class="xl__field">
          <span>分享链接</span>
          <AppInput v-model="shareURL" placeholder="https://pan.xunlei.com/s/xxxx?pwd=abcd" />
        </label>
        <label class="xl__field">
          <span>验证码令牌 <code>x-captcha-token</code></span>
          <AppInput v-model="captchaToken" placeholder="浏览器 F12 → Network → 任意 api-pan.xunlei.com 请求 → 复制 x-captcha-token" />
        </label>
        <details class="xl__more">
          <summary>提取码 / 设备号（可选）</summary>
          <label class="xl__field">
            <span>提取码</span>
            <AppInput v-model="passCode" placeholder="链接里带 pwd 时可留空" />
          </label>
          <label class="xl__field">
            <span>设备号 <code>x-device-id</code></span>
            <AppInput v-model="deviceID" placeholder="留空使用内置设备号" />
          </label>
        </details>
      </template>

      <template v-else>
        <label class="xl__field">
          <span>秒传 JSON</span>
          <textarea v-model="jsonText" class="xl__json" rows="6" placeholder="粘贴浏览器脚本导出的秒传 JSON" />
        </label>
        <label class="xl__file">
          <input type="file" accept=".json,application/json" @change="onJsonFileChange" />
          <span>选择 JSON 文件</span>
        </label>
      </template>

      <div class="xl__actions">
        <AppButton variant="primary" :disabled="parsing" @click="parseSource">
          {{ parsing ? "解析中…" : "解析" }}
        </AppButton>
        <span v-if="parsed" class="xl__hint">
          共 {{ files.length }} 个文件 · {{ formatSize(files.reduce((sum, f) => sum + f.size, 0)) }}
        </span>
      </div>
      <p v-if="parseError" class="xl__error">{{ parseError }}</p>

      <section v-if="files.length" class="xl__list">
        <header class="xl__list-head">
          <button type="button" class="xl__check" :class="{ 'is-on': allSelected }" @click="toggleAll">
            <SvgIcon v-if="allSelected" name="check" :size="10" />
          </button>
          <span>文件（已选 {{ selected.size }} 项）</span>
        </header>
        <div class="xl__rows">
          <div
            v-for="file in files"
            :key="file.path"
            class="xl__row"
            :class="[stageTone(file), { 'is-off': !selected.has(file.path) }]"
          >
            <button
              type="button"
              class="xl__check"
              :class="{ 'is-on': selected.has(file.path) }"
              @click="toggleFile(file.path)"
            >
              <SvgIcon v-if="selected.has(file.path)" name="check" :size="10" />
            </button>
            <div class="xl__info">
              <span class="xl__path" :title="file.path">{{ file.path }}</span>
              <span class="xl__meta">
                {{ formatSize(file.size) }}
                <template v-if="!file.has_cid">
                  · {{ file.has_download_url ? "缺 cid（将自动采样）" : "缺 cid（无法秒传）" }}
                </template>
              </span>
            </div>
            <input
              v-model="newNames[file.path]"
              class="xl__rename"
              :placeholder="file.name"
              :disabled="!selected.has(file.path)"
            />
            <span class="xl__stage">{{ stageText(file) }}</span>
          </div>
        </div>
      </section>

      <section class="xl__dest">
        <div class="xl__dest-head">
          <span class="xl__dest-title">保存位置</span>
          <span class="xl__dest-path" :title="destinationLabel">{{ destinationLabel }}</span>
          <AppButton size="sm" variant="cancel" :disabled="transferring" @click="pickerOpen = true">
            选择
          </AppButton>
        </div>
        <div class="xl__grid">
          <label class="xl__field">
            <span>目标文件夹名</span>
            <AppInput v-model="title" placeholder="剧集 / 电影名" />
          </label>
          <label class="xl__field">
            <span>类型</span>
            <AppSelect
              :model-value="isSeries ? 'series' : 'movie'"
              :options="[
                { value: 'series', label: '剧集' },
                { value: 'movie', label: '电影' },
              ]"
              @update:model-value="isSeries = String($event) === 'series'"
            />
          </label>
          <label v-if="isSeries" class="xl__field">
            <span>Season</span>
            <AppInput v-model.number="season" type="number" />
          </label>
          <label class="xl__field">
            <span>光鸭账号</span>
            <AppSelect
              :model-value="accountId ?? ''"
              :options="guangyaOptions"
              placeholder="选择光鸭账号"
              @update:model-value="accountId = Number($event) || null"
            />
          </label>
        </div>
      </section>

      <section class="xl__auto">
        <label class="xl__switch">
          <input v-model="autoStrm" type="checkbox" :disabled="transferring" />
          <span>生成 STRM</span>
        </label>
        <label class="xl__switch">
          <input v-model="autoScrape" type="checkbox" :disabled="transferring || !autoStrm" />
          <span>刮削元数据</span>
        </label>
        <label class="xl__switch">
          <input v-model="embyRefresh" type="checkbox" :disabled="transferring" />
          <span>Emby 刷库</span>
        </label>
      </section>
      <div v-if="autoStrm && autoScrape" class="xl__grid">
        <label class="xl__field">
          <span>刮削任务</span>
          <AppSelect
            :model-value="scrapeTaskId ?? ''"
            :options="scrapeOptions"
            placeholder="选择刮削任务"
            @update:model-value="scrapeTaskId = Number($event) || null"
          />
        </label>
      </div>
      <div v-if="embyRefresh" class="xl__grid">
        <label class="xl__field">
          <span>Emby 配置</span>
          <AppSelect :model-value="embyConfigId" :options="embyConfigOptions" placeholder="选择配置" @update:model-value="embyConfigId = String($event)" />
        </label>
        <label class="xl__field">
          <span>执行范围</span>
          <AppSelect :model-value="embyMode" :options="embyModeOptions" @update:model-value="embyMode = String($event) === 'global' ? 'global' : 'library'" />
        </label>
        <label v-if="embyMode === 'library'" class="xl__field">
          <span>媒体库</span>
          <AppSelect :model-value="embyLibraryId" :options="embyLibraryOptions" placeholder="选择媒体库" @update:model-value="embyLibraryId = String($event)" />
        </label>
      </div>

      <p v-if="result" class="xl__result">
        已入库 {{ result.flashed }} 项
        <template v-if="result.missed">，{{ result.missed }} 项未命中秒传</template>
        <template v-if="result.strmGenerated">；生成 {{ result.strmGenerated }} 个 STRM</template>
        <template v-if="result.scrapeStarted">；刮削已启动</template>
        <template v-if="result.embyRefreshed">；已触发刷库</template>
      </p>
      <p v-else-if="progress?.error" class="xl__error">{{ progress.error }}</p>
    </div>

    <template #footer>
      <AppButton variant="cancel" :disabled="transferring" @click="close">关闭</AppButton>
      <AppButton variant="primary" :disabled="!canTransfer" @click="startTransfer">
        {{ transferring ? "入库中…" : `入库 ${selectedFiles.length} 项` }}
      </AppButton>
    </template>
  </AppModal>

  <FolderPickerModal
    :open="pickerOpen"
    title="选择保存位置"
    selectable-account
    :accounts="guangyaAccounts"
    :account-id="accountId"
    :initial-path="basePath"
    @close="pickerOpen = false"
    @resolve="onPickerResolve"
  />
</template>

<style scoped>
.xl {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 18px 16px;
  max-height: none;
}

.xl__modes {
  display: flex;
  gap: 6px;
}

.xl__mode {
  padding: 5px 12px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--surface);
  color: var(--text-muted);
  font-size: 12px;
  cursor: pointer;
}

.xl__mode.is-active {
  border-color: transparent;
  background: color-mix(in srgb, var(--brand) 12%, var(--surface));
  color: var(--brand);
}

.xl__field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  font-size: 12px;
  color: var(--text-muted);
}

.xl__field code {
  font-size: 11px;
  color: var(--text-muted);
}

.xl__json {
  width: 100%;
  min-height: 90px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--text);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  resize: vertical;
}

.xl__file {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--brand);
  cursor: pointer;
}

.xl__file input {
  display: none;
}

.xl__more summary {
  font-size: 12px;
  color: var(--text-muted);
  cursor: pointer;
}

.xl__actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.xl__hint {
  font-size: 12px;
  color: var(--text-muted);
}

.xl__error {
  margin: 0;
  padding: 6px 9px;
  border-radius: var(--radius-sm);
  background: color-mix(in srgb, #ef4444 10%, var(--surface));
  color: #b91c1c;
  font-size: 12px;
}

.xl__list {
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  overflow: hidden;
}

.xl__list-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  background: var(--surface-sunken);
  font-size: 12px;
  color: var(--text-muted);
}

.xl__rows {
  max-height: 260px;
  overflow: auto;
}

.xl__row {
  display: grid;
  grid-template-columns: 16px minmax(0, 1.4fr) minmax(0, 1fr) 84px;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-top: 1px solid var(--border-soft);
  font-size: 12px;
}

.xl__row.is-off {
  opacity: 0.55;
}

.xl__row.is-done {
  background: color-mix(in srgb, #22c55e 8%, var(--surface));
}

.xl__row.is-failed {
  background: color-mix(in srgb, #ef4444 8%, var(--surface));
}

.xl__check {
  display: grid;
  place-items: center;
  width: 15px;
  height: 15px;
  padding: 0;
  border: 1px solid var(--border);
  border-radius: 3px;
  background: var(--surface);
  color: #fff;
  cursor: pointer;
}

.xl__check.is-on {
  border-color: var(--brand);
  background: var(--brand);
}

.xl__info {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.xl__path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
}

.xl__meta {
  font-size: 11px;
  color: var(--text-muted);
}

.xl__rename {
  width: 100%;
  min-width: 0;
  padding: 3px 6px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-xs);
  background: var(--surface);
  color: var(--text);
  font-size: 12px;
}

.xl__stage {
  font-size: 11px;
  color: var(--text-muted);
  text-align: right;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.xl__row.is-done .xl__stage {
  color: #15803d;
}

.xl__row.is-failed .xl__stage {
  color: #b91c1c;
}

.xl__dest,
.xl__auto {
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  padding: 10px 12px;
}

.xl__dest-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.xl__dest-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
}

.xl__dest-path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  color: var(--text-muted);
}

.xl__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px;
}

.xl__auto {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
}

.xl__switch {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text);
  cursor: pointer;
}

.xl__result {
  margin: 0;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: color-mix(in srgb, #22c55e 10%, var(--surface));
  color: #15803d;
  font-size: 12px;
}
</style>
