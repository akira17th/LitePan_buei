# AGENTS.md

> 本文件面向在本仓库工作的 AI 编码代理与开发者。
> 项目：**LitePan（Go 版）**——多网盘聚合、文件浏览、跨盘传输、STRM、媒体整理、WebDAV/FUSE、Emby/飞牛反代等。
> 上游：<https://github.com/Ponphil/LitePan>；本仓库是 `akira17th/LitePan_buei` fork。

> **TL;DR**：日常在 `buei` 分支开发；做扩展时优先新建文件，必须改上游文件时只加最小接入点，并用 `buei:` / `#region buei:` 标记。详见 1.2。

---

## 1. 仓库、分支与最高优先级规则

### 1.1 分支约定

| 分支 | 用途 |
| --- | --- |
| `main` | 跟随上游 `Ponphil/LitePan`，尽量保持干净，方便同步与对比 |
| `buei` | 个人定制分支，当前默认工作分支；所有个人扩展优先落在这里 |

当前 `origin` 指向 fork：`git@github.com:akira17th/LitePan_buei.git`。
上游更新通常先合到 `main`，再合并进 `buei`；也可以直接添加 `upstream` 远程后合并。

### 1.2 buei 扩展开发规则（必须遵守）

> **在 `buei` 分支做扩展时，尽可能新建文件来实现；不要随意修改原项目文件。**
> 目的：后续上游更新时，合并冲突最小、可维护性最好。

具体做法：

1. **默认新建文件**
   - 后端新功能优先新建独立包：`internal/buei/<feature>/`，或既有包内新文件 `xxx_buei.go`。
   - API 处理函数放新文件：`internal/api/buei_<feature>.go`。
   - 路由注册放新文件：`internal/api/buei_routes.go`，提供 `registerBueiRoutes`。
   - 装配代码放新文件：`internal/app/wire_buei.go`。
   - 新驱动放新目录：`drivers/BueiXxx/`，并通过 `drivers/buei_all.go` 空导入聚合。
   - 新仓储放新文件：`internal/store/buei_<feature>_repo.go`，用 `NewXxxRepo(db)` 构造，避免改 `Store` 结构体。
   - 新迁移只新增 `internal/store/migrations/00NN_buei_*.sql`，不改已执行迁移。
   - 新事件放 `internal/eventbus/buei_events.go`。
   - 前端新功能优先新增组件 / composable / API 文件；例如 `web/src/components/buei/`、`web/src/composables/useBueiXxx.ts`、`web/src/api/bueiXxx.ts`。

2. **确实必须改上游文件时，只做最小改动**
   - 只增加必要的调用点 / 字段 / 一行模板挂载，不重排 import、不整文件格式化、不重命名、不删除上游注释。
   - 用显著标记包住定制代码：
     - Go / TS：`// #region buei:<feature>` … `// #endregion buei:<feature>`
     - Vue 模板：`<!-- #region buei:<feature> -->` … `<!-- #endregion buei:<feature> -->`
   - 逻辑尽量放进新文件，原文件只保留一行调用或一个 prop 传递。
   - 不修改上游测试来“适配”定制；新增 `*_buei_test.go` 或新测试文件。

3. **命名隔离**
   - 自定义数据库表、设置键、API 前缀尽量带 `buei` 前缀，例如 `buei_xxx`、`/api/buei/...`。
   - 自定义 Go 文件/包、Vue 组件也带 `buei` 标识，便于识别哪些是 fork 定制。

4. **不要扩大 diff**
   - 不升级 `go.mod` / `go.sum` / `package-lock.json`，除非任务明确要求。
   - 不引入新依赖，除非确有必要；引入时单独提交并说明原因。
   - 不把“同步上游”“格式化”“重构”混进功能提交。

5. **生成物不手工编辑**
   - `internal/api/web/` 是前端构建产物，由 `cd web && npm run build` 生成。
   - 合并冲突时不要手工合并该目录：先合并 `web/src`，再重新构建生成。

6. **提交粒度**
   - 一个定制功能一个 commit，提交信息用中文并标明 `buei:` 或功能名。
   - 合并上游使用 `git merge`，不要 rebase 已推送的 `buei` 历史，避免 force push。

### 1.3 当前 buei 定制（生成本文件时）

可用 `git diff origin/main buei --stat` 查看最新差异。当前主要定制：

| 定制 | 主要文件 |
| --- | --- |
| iOS 长按表格行弹出右键菜单 | `web/src/components/file/FileTable.vue` |
| 后台菜单注册（辅助工具新增「影视入库」「豆瓣评分」tab 并默认进入影视入库；新增「Emby 媒体库」页面） | `web/src/config/adminMenu.ts`（上游 v1.0.0 起后台菜单的唯一数据源，`ADMIN_PAGES` / `getAdminPageTabs`） |
| 文件菜单“用 IINA / Infuse 打开” | `web/src/components/file/FileBrowser.vue`、`FileTable.vue`、`web/src/composables/useFileActions.ts`、`useFileTableInline.ts` |
| 下拉菜单禁止文本选中 | `web/src/styles/dropdown-menu.css` |
| GHCR 自动构建（仅 amd64，推 `buei` 触发并更新 `latest`） | `.github/workflows/docker-build.yml` |
| 本地一键启动脚本 | `run.sh` |
| 本地运行 / 镜像构建说明 | `readme_run.md` |
| README 定制说明 | `README.md` |
| Emby 媒体库（后台辅助工具 tab；复用 Emby/Jellyfin 反代配置，左侧读取全部 Emby 媒体库；按媒体库名称匹配 STRM 任务并从 `/api/admin/strm-scrape/items` 展示项目；普通媒体库排除含“归档”的任务，归档媒体库只匹配名称同样含“归档”且同类的任务（不回退普通任务）；卡片显示所属任务、年份、完结状态、完整用户名及观看状态，剧集显示所有用户剩余集数最小值 / 总集数；“Emby 同步”查询完整项目和各用户 UserData，项目目录保存 `emby.json`，用户信息按用户名保存为同目录的 `emby_users_<用户名>.json`（平铺 STRM 为 `<项目>.emby_users_<用户名>.json`）；“...”菜单普通媒体库提供“归档”，归档媒体库提供“移回原处”；归档保存 `buei_archive.json` 原始网盘/STRM/Emby 媒体库位置，移动网盘文件夹和 STRM 文件夹，刷新源/目标 STRM 索引及源/归档 Emby 媒体库；移回按记录还原并刷新两边索引和媒体库；“...”菜单另有红色“删除”，删除网盘源文件夹与 STRM 文件夹并刷新索引和媒体库；卡片点击详情暂不启用） | `internal/api/buei_emby_library.go`、`internal/api/buei_emby_library_sync.go`、`internal/api/buei_emby_library_users.go`、`internal/api/buei_emby_library_archive.go`、`internal/api/buei_emby_library_restore.go`、`internal/api/buei_emby_library_delete.go`、`internal/api/buei_emby_library_project.go`、`internal/api/buei_emby_library_tmdb.go`、`internal/api/buei_emby_library_strm.go`、`internal/strmscrape/buei_tmdb.go`、`internal/strmscrape/buei_scrape_dirs.go`、`internal/buei/embyarchive/delete.go`、`internal/buei/embyarchive/browse.go`、`internal/api/buei_routes.go`、`internal/embyproxy/buei_library.go`、`internal/embyproxy/buei_library_raw.go`、`internal/embyproxy/buei_library_users.go`、`web/src/components/admin/BueiEmbyLibraryPage.vue`、`web/src/components/buei/BueiEmbyLibraryProjectModal.vue`、`web/src/components/buei/BueiProjectFileTable.vue`、`web/src/components/buei/bueiProjectSort.ts`、`web/src/api/bueiEmbyLibrary.ts`、`web/src/utils/bueiEmbyLibraryTasks.ts` |
| Emby 自动归档（归档媒体库工具栏「自动归档」下拉：立即执行 / 配置 / 日志；配置弹窗多选非归档来源媒体库，不同归档媒体库之间来源互斥；规则固定为「剧集已完结」+「任一用户已看完」，同时满足才归档；频率 1 / 6 / 24 小时，默认每小时；保存即写入 `next_run_at` 由后台循环按频率执行；每次执行写入日志并在弹窗展示时间、统计与项目明细，执行中自动轮询；批量归档沿用媒体卡片「… → 归档」步骤，只在最后统一刷新索引与 Emby 媒体库） | `internal/buei/embyarchive/`、`internal/api/buei_emby_archive.go`、`internal/store/buei_emby_archive_repo.go`、`internal/store/migrations/0037_buei_emby_archive_rules.sql`、`internal/domain/buei_emby_archive.go`、`internal/app/buei_emby_archive_wire.go`、`web/src/components/buei/BueiEmbyArchiveRuleModal.vue`、`web/src/components/buei/BueiEmbyArchiveLogModal.vue`、`web/src/api/bueiEmbyArchive.ts` |
| STRM 刮削「发行日期 / 完结日期」（刮削时从 TMDB 详情取：电影用 `release_date`、剧集首播用 `first_air_date`、剧集完结用 `last_air_date` 且要求 TMDB `status` 为 Ended / Canceled；写进作品 NFO 的 `<premiered>` / `<enddate>`，索引重建时从 NFO 恢复；已刮削但 NFO 缺 `premiered` 的作品在下次「开始刮削」时只补日期、不重写其它元数据；日期不在界面上展示，只供豆瓣评分调度使用） | `internal/strmscrape/buei_dates.go`、`internal/strmscrape/nfo.go`、`internal/strmscrape/index.go`、`internal/strmscrape/item.go`、`internal/strmscrape/match.go`、`internal/strmscrape/service.go`、`web/src/api/strmScrape.ts` |
| 豆瓣评分（辅助工具 tab，排在「STRM 刮削」之后：左侧是 STRM 任务列表、右侧是海报墙，点任务即切换，不再用下拉；卡片显示豆瓣评分、类型 · 年份 · 完结状态胶囊，悬停可单独「查询 / 重查」；手动执行只有当前任务的「立即查询」（先弹窗展示按规则筛出的「将查询 / 无需查询」清单，确认后执行，弹窗内逐项显示查询状态与真实结果——风控拦截 / 接口限流 / 请求超时 / 网络失败 / 豆瓣无匹配分开说明，不再把风控误报成「豆瓣无此项目」）；没有类型筛选（一个 STRM 任务只会是一种类型）；评分存主库 `buei_douban_scores`（迁移 `0040`），按 `(strm_task_id, item_id)` 关联 STRM 索引项目——索引是可重建缓存，评分不能放在里面；没有 TMDB ID（未刮削）的作品不查评分；查到评分后一并写进作品 NFO（`internal/strmscrape.UpdateItemRatings`：根级 `<rating>` / `<votes>` 社区评分 + `<doubanid>` / `<uniqueid type="douban">` 豆瓣 ID），整轮结束按任务扫一次目录批量写，`<ratings>` 集合保持不动，重写 NFO 时会把旧值回写；查询走豆瓣 `search`（带评分）并用 `suggest` 兜底，按「片名清洗 + 年份 + 电影/剧集」打分匹配；rexxar 移动端搜索的候选用 URI 里的 `/tv/` 判定剧集，标题互相包含且差集只是季数（第X季 / Season N / 裸数字）按 85 分视为同一部作品（豆瓣分季、STRM 索引整部）；豆瓣把多季拆成独立条目，**剧集取最新有评分的一季作为整部的评分代表**——季数条目不参与年份加减分（索引年份是首播年，会压住最新季），同分并列时按候选年份取最新，最新季没评分时落到有评分的最新一季（`pickSearch` + `scoreCandidate` 的 `isSeasonEntry`）；工具栏可给当前 STRM 任务关联 Emby 媒体库（单选，存 `buei_douban_task_libraries` 迁移 `0042`），手动或每日自动查询**查到评分并写入 NFO 后自动触发对应媒体库刷库**（`RefreshLibraryDirect`，每轮每库最多一次）；头部「自动日志」按钮弹窗查看最近一次每日自动查询日志（各任务待查/成功/失败统计与失败原因，存 config key，只保留最近一次，手动查询不记录）；每天 08:00 自动查询全部任务，参照 STRM 刮削写入的日期判断：没有 TMDB ID 跳过、没有评分且上映/完结在 3 个月内 / 日期未知（电影无上映日期、剧集未完结或没有完结日期）/ 已有评分且日期在 1 个月内都要查；上映/完结超过 3 个月的不再查（有评分超过 1 个月不刷、成功查过仍无评分超过 3 个月不再追查，但从未成功查过或上次查询失败的仍要查）；「立即查询」弹窗与面板顶部进度的「n/m」总数只统计真正要查的条目，跳过项从清单另列；卡片右下角小齿轮（悬停显示）可手动编辑豆瓣 ID / 豆瓣评分 / 不再自动查询，右上角豆瓣下方增加同款 TMDB 跳转；「自动日志」左侧列出有执行项目的任务，点任务后逐条显示项目名称与成功/失败原因） | `internal/buei/doubanscore/`、`internal/api/buei_douban_score.go`、`internal/api/buei_douban_library.go`、`internal/store/buei_douban_score_repo.go`、`internal/store/buei_douban_task_library_repo.go`、`internal/store/migrations/0040_buei_douban_scores.sql`、`internal/store/migrations/0042_buei_douban_task_library.sql`、`internal/store/migrations/0043_buei_douban_score_manual.sql`、`internal/domain/buei_douban_score.go`、`internal/domain/buei_douban_task_library.go`、`internal/app/buei_douban_score_wire.go`、`web/src/components/buei/BueiDoubanScorePanel.vue`、`web/src/components/buei/BueiDoubanOverrideModal.vue`、`web/src/components/buei/BueiDoubanRunLogModal.vue`、`web/src/api/bueiDoubanScore.ts` |
| 影视入库（辅助工具单 tab，统一管理光鸭与夸克；收藏栏 + 按钮先识别光鸭链接并解析收藏，磁力链接（magnet:?xt=urn:btih:...）走光鸭原生离线下载解析（提交到光鸭账号内「来自：云添加/<btih哈希>」目录，多个启用光鸭账号时收藏弹窗下拉选择、默认选带 VIP 标记的账号，轮询任务最长 90 秒，完成后列出落盘文件，哈希子目录已有文件时直读不再重复提交；磁力收藏复用光鸭收藏存储，share_id 为 `magnet:<btih hash>`，标题取磁力 dn（缺失时解析完成后用落盘内容名补充）；入库 = 移动文件到目标目录，之后重命名 / STRM / 刮削 / Emby 与分享一致；浏览子目录 = 列光鸭账号内真实目录（目录 ID 分账号，遍历启用光鸭账号取首个成功者）；删除收藏时连同哈希子目录一并删除（目录不存在时忽略）；失败时返回光鸭原始错误如「BT文件不存在」= 资源未被光鸭索引），非光鸭链接显示云盘下拉（当前仅夸克，不校验域名）并选择「来自：分享」收藏文件夹；打开收藏后标题行右侧箭头可新窗口打开收藏链接；左侧收藏与文件列表同卡片、保存位置与目标文件夹浏览同卡片，右侧 TMDB / 重命名 / 联动动作；收藏链接允许重复，保存位置、浏览目录、重命名规则与转存历史均按收藏 ID 隔离，不再按链接去重或匹配；光鸭收藏与夸克收藏均可编辑，光鸭改链接后自动重新解析并保留保存位置 / 重命名规则 / 联动动作，仅清理该收藏旧分享的文件对应关系；光鸭保留文件级入库 / 丢弃 / 入库历史（分享内容浏览表格中文件夹不可选中，点击文件夹进入内部），夸克保留平铺目录 / 删除文件 / 来源文件夹改名；目标路径存在时只读展示目标文件夹内容（名称/类型/大小/时间，类型图标与源列表一致，默认名称倒序，可点表头排序）；收藏文件列表默认按名称升序，分组固定为「普通文件 → 已入库 → 文件夹 → 已丢弃」自上而下，组内再按选定字段排序；重命名上方支持 TMDB 匹配（按目标文件夹的剧集/电影与名称搜索，结果按年份倒序展示、可打开 TMDB，选择后用 TMDB 剧名 + “ (年份)” + “ {tmdb-ID}” 完全替换目标文件夹名，系统未配置 API Key 时提示），添加前缀会去掉 {tmdb-ID}；支持目标路径预设、浏览目录记忆、Shift 连选、前缀 / SxxEnn / 多组替换文本、入库后 STRM / 刮削 / Emby 联动；季数与起始集数不设上限；收藏新增/编辑可设置「更新时间」（不设置 / 每天 / 周一–周日 + 24 小时制时:分），收藏打开时以胶囊形式显示在名称后面，仅用于提示更新节奏，不触发任何任务） | `internal/buei/guangyashare/`、`internal/buei/quarkingest/`、`internal/store/buei_guangya_share_repo.go`、`internal/store/buei_quark_ingest_repo.go`、`drivers/Guangya/buei_share.go`、`internal/api/buei_guangya_share.go`、`internal/api/buei_quark_ingest.go`、`web/src/components/buei/BueiShareIngestPanel.vue`、`web/src/components/buei/BueiIngestTargetFiles.vue`、`web/src/components/buei/BueiGuangyaShareConfirm.vue`、`web/src/api/bueiGuangyaShare.ts`、`web/src/api/bueiQuarkIngest.ts`、`web/src/utils/bueiShareLink.ts`、`internal/buei/guangyashare/magnet.go`、`web/src/utils/bueiIngestKinds.ts`、`web/src/utils/bueiQuarkShare.ts` |
| 影视入库收藏文件夹直接父目录 | `web/src/components/file/FolderSelector.vue`、`FolderPickerModal.vue`（`buei:quark-ingest` 标记，返回 `parentDirId`） |
| `.tools/` 忽略 | `.gitignore` |
| 删除一条上游注释（无功能影响） | `drivers/all.go` |

> 注意：`docker-compose.yml` 默认仍使用上游镜像 `ponphil/litepan:beta`；要运行自己的镜像需改为 GHCR 地址。
> 当前 GitHub Actions 在推送 `buei` 分支或 `v*` tag 时自动构建；推 `buei` 会同时更新 `latest` 标签。

### 1.4 合并上游建议流程

```bash
# 方式一：先同步 fork 的 main，再合进 buei
git fetch origin
git switch main
git merge origin/main          # 如果本地 main 落后
git switch buei
git merge main

# 方式二：直接加 upstream
git remote add upstream https://github.com/Ponphil/LitePan.git
git fetch upstream
git switch buei
git merge upstream/main
```

冲突处理原则：

1. **上游原文件优先接受上游版本**，不要把 buei 的大段逻辑硬塞回去。
2. 把 buei 逻辑迁移到新文件、新 composable、新 hook；原文件只保留最小调用点。
3. 迁移编号冲突按 7.5 处理；已执行迁移不能改编号。
4. `internal/api/web/` 不手工合并：合并 `web/src` 后重新 `npm run build`。
5. 合并完成后至少跑：`go test ./...`（或 `make test`）、`npm run type-check`；前端有改动再 `npm run build`。
6. 用 `git diff origin/main buei --stat` 检查定制范围是否意外扩大。

### 1.5 Git 操作规则（必须遵守）

- **不要自动执行 `git add`、`git commit`、`git push`**。修改完成后停在“工作区已修改/未暂存”状态，由用户自行 review、stage、commit、push。
- 不要自动执行 `git stash`、`git reset`、`git checkout`、`git restore`、`git clean`、`git tag`、`git branch -D` 等会改变工作区、暂存区、分支或历史的操作。
- 不要撤销、覆盖或提交用户手动做的修改；如果工作区已有用户改动，先 `git status` 确认，只编辑任务涉及的文件。
- 不要 force push，不要自动创建/删除分支或 tag。

---

## 2. 快速命令

### 2.1 Go 工具链

本机可能没有全局 `go`。仓库根目录的 `.tools/go` 是本地工具链（已被 `.gitignore` 忽略，`run.sh` 也依赖它）：

```bash
cd /path/to/LitePan_buei
export GOROOT="$PWD/.tools/go"
export PATH="$GOROOT/bin:$PATH"
export GOPATH="$PWD/.tools/gopath"
export GOMODCACHE="$GOPATH/pkg/mod"
export GOCACHE="$PWD/.tools/gocache"
export GOTOOLCHAIN=auto   # go.mod 已升到 1.27.4，本地 .tools/go 版本不够时自动下载工具链
```

如果 `.tools/` 不存在，可安装 Go 1.27.x（`go.mod` 为 `go 1.27.4`）；若要用 `./run.sh`，需要让 `.tools/go` 指向可用的 Go 发行版，或按脚本内容调整路径（脚本用 `GOTOOLCHAIN=auto`，本地版本偏旧时会自动下载）。

### 2.2 后端

```bash
# 开发运行（需要 internal/api/web 已有内嵌产物）
go run ./cmd/litepan

# 显式指定参数
go run ./cmd/litepan -listen :5211 -data-dir ./data -strm-dir ./strm

# 编译（带 FUSE；生产形态）
make build          # go build -tags fuse ./...
make build-nofuse   # 不带 FUSE

# 单元测试
make test                        # go test -race ./...
go test ./internal/file/... -count=1
go test ./internal/api -run TestSPA -count=1

# lint（需要 golangci-lint v2.12.2）
make lint
make lint-install   # 首次安装 golangci-lint
```

`make` 内部使用 `GOWORK=off`，与 CI/Docker 保持一致。
`make build` 只做全包编译检查；要产出单二进制请用：

```bash
go build -tags fuse -trimpath -ldflags="-s -w" -o litepan ./cmd/litepan
```

二进制 `litepan` 已被 git 忽略。

### 2.3 前端

```bash
cd web
npm ci                 # 首次或 package-lock 变更后
npm run dev            # http://127.0.0.1:5173，/api 代理到 5211
npm run type-check     # vue-tsc，严格 TS 检查
npm run build          # 构建到 internal/api/web，并执行 gzip 压缩
npm run test:upload    # 上传调度相关的 Node 脚本测试
```

开发态可用 `LITEPAN_API_PROXY` 覆盖后端地址：

```bash
LITEPAN_API_PROXY=http://192.168.1.10:5211 npm run dev
```

### 2.4 一键开发（前后端同时启动）

```bash
./run.sh
```

脚本会设置 `.tools/go` 环境、执行 `go mod download`、必要时 `npm ci`，然后同时启动：
- 后端 `http://服务器IP:5211`
- 前端 `http://服务器IP:5173`

### 2.5 Docker / 镜像

```bash
make docker-build     # docker build --platform linux/amd64 -t litepan-go:dev .
make docker-save      # 构建并导出 dist/litepan-go:dev.tar.gz
make docker-up        # docker compose up -d --build
make docker-down

# 多架构 buildx（手动）
docker buildx build --platform linux/amd64,linux/arm64 \
  -t ghcr.io/akira17th/litepan_buei:beta --push .
```

Dockerfile 会在构建阶段执行 `npm run type-check && npm run build`，然后编译 Go。
`BUILD_TAGS` 默认 `fuse`。

---

## 3. 运行时与部署

### 3.1 默认值

| 项 | 默认值 |
| --- | --- |
| HTTP 端口 | `5211` |
| 内置 Magnet/BT 端口 | `42069/tcp`、`42069/udp` |
| 数据目录 | `./data`（SQLite、日志、缓存、备份等） |
| STRM 输出 | `./strm` |
| FUSE 挂载根 | 容器内默认 `/app/mounts`（compose 将宿主机 `./mounts` 映射到此）；可用 `LITEPAN_MOUNT_ROOT` 覆盖 |
| 管理员账号 | `admin` / `admin`（首次登录后必须修改） |

### 3.2 环境变量

| 变量 | 作用 |
| --- | --- |
| `LITEPAN_DATA_DIR` | 数据目录；未显式设置 STRM 时，默认 STRM 为数据目录同级 |
| `LITEPAN_STRM_DIR` | STRM 输出目录 |
| `LITEPAN_DB_PATH` | SQLite 文件路径 |
| `LITEPAN_LISTEN` | HTTP 监听地址，如 `:5211` |
| `LITEPAN_LOG_LEVEL` | `debug` / `info` / `warn` / `error`；设为 `debug` 会额外打开豆瓣评分的查询调试日志（见 §7.10） |
| `LITEPAN_MOUNT_ROOT` | FUSE 挂载根目录 |
| `LITEPAN_CORS_ORIGINS` | 额外允许的跨域来源（逗号/分号分隔） |
| `LITEPAN_SECRET_KEY` | 覆盖 `data/secret.key` 的密钥（备份加密等） |
| `LITEPAN_API_PROXY` | 仅前端 dev server 使用，代理 `/api` 到后端 |
| `LITEPAN_DEV` | `1/true/yes/on` 表示本地开发：跳过 buei 定时后台任务（当前为「豆瓣评分」每天 08:00 的自动查询），手动查询仍可用；同时打开豆瓣评分的查询调试日志（控制台 `[豆瓣评分]` 前缀，见 §7.10）。`run.sh` 默认设成 `1` |

### 3.3 FUSE

- 必须使用 `-tags fuse` 构建，否则接口返回 `NOT_IMPLEMENT`。
- Docker 需要 `/dev/fuse`、`privileged: true`、`pid: "host"`，并按 README 挂载 `mounts`。
- FUSE 读缓存目录默认在 `data/fuse_read_cache`，也可以单独映射到更快的磁盘。

---

## 4. 架构总览

### 4.1 技术栈

- 后端：Go 1.27、`chi` v5、`modernc.org/sqlite`（纯 Go SQLite）、`go-fuse` v2、`anacrolix/torrent`（内置 Magnet）。
- 前端：Vue 3 + TypeScript（strict）+ Vite 8 + Pinia 4 + vue-router 5。
- 内嵌：前端构建产物写入 `internal/api/web/`，由 `//go:embed web` 打进单二进制。
- 存储：SQLite WAL，单写连接 + 多读连接；迁移 SQL 内嵌。
- 部署：单二进制 / Docker；FUSE 需要宿主权限。

### 4.2 启动装配链

```text
cmd/litepan/main.go
  ├─ config.Load()                  // 环境变量 + 默认值
  ├─ logx.New(...)                  // data/log，按天落盘
  ├─ signal.NotifyContext(...)      // SIGINT/SIGTERM
  ├─ app.New(ctx, Options)
  │   ├─ prepareDataDirs()          // data / db / strm
  │   ├─ backuprestore.ApplyPending()
  │   ├─ openStore()                // SQLite + Migrate + settings
  │   ├─ wireCore()                 // eventbus/cache/driver manager/auth/scheduler/driverexec/secret
  │   ├─ wireServices()             // file/playback/strm/upload/mediaorganize/... 
  │   └─ wireHTTPServer()           // notification/apikey/backup/cover/cleanup/router
  ├─ a.Run(ctx)                     // 启动后台任务 + HTTP ListenAndServe
  └─ a.Shutdown(ctx)                // 反向优雅关闭
```

`app/app.go` 是唯一组装根（composition root）。新增常驻服务时，启动放在 `Run`，停止放在 `Shutdown`，并保持“后启动的先关闭”。

### 4.3 目录职责

| 路径 | 职责 |
| --- | --- |
| `cmd/litepan/` | 进程入口、flag、信号、优雅退出 |
| `internal/app/` | 装配根；`wire_*.go` 按 store/core/services/http 分阶段注入 |
| `internal/api/` | HTTP 传输层：路由、DTO、鉴权中间件、SSE、内嵌 SPA；**禁止 import store** |
| `internal/domain/` | 纯领域类型、错误码、仓储接口；**禁止 import 其它 internal 包** |
| `internal/store/` | SQLite 仓储实现、迁移、备份/清理；主要实现 domain 接口 |
| `internal/driver/` | 驱动契约、注册表、实例管理、可选能力接口 |
| `drivers/<name>/` | 具体网盘驱动；只依赖 domain/driver/httpx 等公共层 |
| `internal/core/driverexec/` | 文件域调用驱动的统一中轴：认证闸门 → 网络退避 → 被动刷新 → 驱动实例 |
| `internal/<feature>/` | 业务服务包（file/playback/upload/strm/mediaorganize/...） |
| `internal/share/dav/` | WebDAV 服务实现（`/dav` 外层旁路） |
| `internal/share/fuse/` | FUSE 文件系统实现（`-tags fuse`） |
| `pkg/` | 纯工具包，**禁止 import litepan/internal** |
| `web/` | Vue 前端源码；构建产物输出到 `internal/api/web/` |
| `data/`、`strm/`、`mounts/` | 运行时数据，均被 git 忽略，不要提交 |

### 4.4 依赖方向（golangci-lint depguard 强制）

- `internal/api` 不得 import `internal/store`。
- `internal/file`、`internal/playback`、`internal/upload` 不得 import `internal/api`。
- `drivers/**` 不得 import `internal/file`、`internal/auth`、`internal/upload`。
- `internal/domain` 不得 import 任何 `litepan/internal/*`。
- `internal/**` 不得 import 具体驱动 `litepan/drivers`（公共层只认 `internal/driver` 接口）。
- `pkg/**` 不得 import `litepan/internal`。

违反这些规则会被 `make lint` 拦截。

### 4.5 一次 API 请求怎么走

```text
HTTP
 → chi 全局中间件：trackResponseCommit / RequestID / attachRequestLogger / slowDashboard / Recoverer
 → 路由鉴权：requireAdmin 或 requirePublicOrAdmin
 → handler（internal/api/*.go）
 → 业务服务（internal/<feature>）
 → driverexec.Executor（认证闸门 + 网络退避 + 被动刷新）
 → driver.Manager 获取驱动实例
 → 具体驱动 → 上游网盘 HTTP
 → writeOK / writeErr 统一 JSON 响应
```

- 文件读（列目录/下载）使用 `requirePublicOrAdmin`；写操作基本都是 `requireAdmin`。
- `/dav` 不走 chi：`davBypass` 在 chi 外层直接交给 WebDAV handler，因为 chi 不识别 WebDAV 方法。
- 管理员写请求会校验 `Origin`/`Referer`；前端在非 GET/HEAD 请求上显式设置 `Origin`。跨域场景需配置 `LITEPAN_CORS_ORIGINS`。
- 公开接口：`/api/health`、`/api/auth/*`、`/api/public/*`、STRM 播放路径等。
- 自动化 webhook：`POST /api/open/automation/events`，由 API Key 校验。

### 4.6 响应与错误

统一响应结构（`internal/api/resp.go`）：

```json
{
  "success": true,
  "data": {},
  "message": "",
  "error_type": "VALIDATION",
  "details": {},
  "timestamp": "RFC3339 UTC"
}
```

- 成功用 `writeOK(w, data)`。
- 失败用 `writeErr(w, err)`；错误应为 `domain.AppError`。
- 常用错误码：`AUTH_EXPIRED`(401)、`ADMIN_AUTH_REQUIRED`(401)、`RATE_LIMITED`(429)、`NOT_FOUND`(404)、`DRIVER_ERROR`(502)、`VALIDATION`(400)、`NOT_IMPLEMENT`(501)、`PERMISSION_DENIED`(403)、`INTERNAL`(500)。
- 构造错误：`domain.Errorf(domain.CodeValidation, "...")` / `domain.Wrap(code, err)`。
- `decodeJSON` 使用 `DisallowUnknownFields()`；新增字段时注意前端是否发送了未声明字段。
- DTO 放在 `internal/api`，JSON 字段统一 `snake_case`；不要把 domain 结构直接序列化出去。

### 4.7 持久化与迁移

- SQLite 文件默认 `data/litepan.db`；WAL 模式，`busy_timeout=5000`，`foreign_keys=on`。
- `store.DB` 有写池（1 连接）和读池（4 连接）；写操作必须走 `db.write`，读走 `db.read`。
- **不要在持有写事务时做网络 I/O**，否则会阻塞所有写请求。
- 迁移文件在 `internal/store/migrations/NNNN_name.sql`，按版本号顺序执行，记录在 `schema_migrations`。
- 迁移 SQL 按分号拆分执行，**字符串字面量里不要出现分号**。
- 已执行的迁移绝不能修改或改编号；只能新增后续迁移。
- 当前最新迁移为 `0050_strm_initial_scan_done.sql`（上游 v1.0.0 的 `strm_tasks.initial_scan_done`）；buei 新迁移从 `0051` 起。
- 注意：上游并入的新迁移若与 buei 已发布迁移撞号，一律把上游的文件改到 buei 末尾编号，不能改 buei 已执行过的文件：
  - v0.5.8：`0023_auth_denied_attempts.sql` → `0046_`，`0024_strm_directory_ancestors.sql` → `0047_`；
  - v1.0.0：`0025_strm_runs.sql` → `0049_`，`0026_strm_initial_scan_done.sql` → `0050_`。
  迁移只按版本号记录，撞号会导致老库跳过执行、新库主键冲突；`internal/store/store_test.go` 里写死的迁移版本号（当前为 50）也要同步改。
- 说明：`0033_buei_guangya_share_provider.sql`（夸克分享 provider）已随功能回撤删除，但部分已有数据库仍记录该版本；恢复夸克功能时沿用原文件即可，新迁移不要复用 0033。

### 4.8 全局设置

- 设置键、类型、默认值、分类都在 `internal/settings/registry.go` 的 `defaultSpecs()` 中声明。
- DB 只保存被用户改过的值；读取走内存快照，缺失回落默认值。
- `settings.Update` 只接受已注册键，未知键返回 `VALIDATION`。
- 敏感项 `Sensitive` 在接口输出时打码；`Hidden` 不在普通设置页展示；`SilentLog` 不写“系统设置已更新”日志。
- 新增设置时同步考虑：前端 `SystemSettings` 表单、默认值、校验范围、是否需要热更新。
- buei 定制设置建议使用 `buei_` 前缀，避免与上游键冲突。

### 4.9 事件总线

- `internal/eventbus` 是按类型订阅的异步总线，队列 256。
- 关键事件：`AccountAuthFailed`、`AccountAuthRecovered`、`FileMutated`、`OfflineDownloadCompleted`、`NotificationCreated`。
- 发布者不感知订阅者；订阅应在装配期完成。
- **总线是单协程串行分发**：订阅者不能长时间阻塞，否则会拖慢所有事件；耗时逻辑请自行 `safego` 启协程或转任务队列。
- `Bus.Close` 会排空队列；关闭顺序在 `app.Shutdown` 中保证。

### 4.10 日志

- `logx.Manager` 负责控制台 + 按天落盘（`data/log`），支持级别、模块、保留天数。
- 模块常量在 `internal/logx/module.go`：`system`、`driver`、`api`、`file_op`、`cache`、`auth`、`webdav` 等。
- 装配时通过 `logs.For(logx.ModuleX)` 注入；服务内不要直接 `fmt.Println`。
- 不要记录 token、cookie、直链签名等敏感信息；播放日志只记录目标 host。
- 后台任务异常用 `pkg/safego.Guard` 兜住单轮 panic，避免整个进程退出。

### 4.11 驱动模型

- 最小契约：`driver.Driver` = `Meta` + `Lister`。
- `Meta`：`Config()`、`GetAddition()`、`Init()`、`Drop()`、`Ping()`。
- 可选能力通过接口断言：`Downloader`、`InfoGetter`、`Deleter`、`Mover`、`Copier`、`Renamer`、`FolderCreator`、`LocalUploader`、`FullListLister`、`AccountProfileProvider`、`AuthRefresher`、离线下载相关接口、分享能力、扫码登录等。
- 驱动在 `init()` 中调用 `driver.Register(New)`；`drivers/all.go` 通过空导入触发注册。
- `Addition` 结构体的 struct tag 会反射生成前端表单：
  - `json:"name"`、`label:"..."`、`type:"string|select|number|bool|password|local_dir"`
  - `form:"required"`、`form:"full"`、`form:"pair=xxx"`、`form:"-"`
  - `default:"..."`、`options:"value:Label,..."`、`default_by`、`defaults`
- `driver.Manager` 按账号缓存实例；账号配置 hash 变化才重建；注入认证凭证、OAuth 地址、请求间隔闸门。
- 驱动不得 import `internal/file` / `internal/auth` / `internal/upload`，否则 lint 失败。
- 公共层只能通过 `internal/driver` 接口访问驱动，禁止 import 具体驱动包。

### 4.12 认证与任务调度

- `internal/auth` 维护账号认证状态机：active / cooldown / token_expired / failed。
- `driverexec.Executor` 在每次驱动调用前检查认证闸门；网络错误会触发短退避（3 次后 30s）。
- `auth.Scheduler` 负责主动刷新；`taskauth.Coordinator` 在认证失败时暂停/恢复关联任务。
- 后台任务在启动时可能受 `startupwait` / `startupGate` 约束，等首次认证巡检完成后再跑。

---

## 5. 功能地图

| 功能 | 主要包 / 文件 | 说明 |
| --- | --- | --- |
| 账号与认证 | `internal/account`、`internal/auth`、`internal/adminauth`、`internal/apikey`、`internal/accountprofile` | 账号 CRUD、OAuth/扫码、认证状态机、管理员登录/2FA、API Key |
| 文件浏览 | `internal/file`、`internal/cache`、`internal/favorites`、`internal/api/files*.go` | 目录列表、缓存、收藏、重命名/移动/复制/删除、命名对齐 |
| 播放/下载 | `internal/playback` | 302 直链或 Range 代理、断点/多段、直链缓存、本地文件播放 |
| 上传 | `internal/upload`、`internal/api/upload*.go`、`internal/api/local_upload.go` | 上传任务队列、断点续传、并发、暂停/恢复、SSE 进度 |
| 跨盘传输 | `internal/crosstransfer`、`internal/api/cross_transfer_admin.go` | 跨盘秒传/普传、扫描、探测、执行 |
| 离线下载 | `internal/offlinedownload`、`internal/api/offline_download.go` | 网盘离线任务 + 内置 HTTP/Magnet 下载器 |
| STRM | `internal/strm`、`internal/strmdelete` | 扫描、生成 `.strm`、元数据同步、签名 URL、删除工具 |
| STRM 刮削 | `internal/strmscrape` | TMDB 匹配、nfo/海报/fanart/分集图写入、失败重试；同一部影片有多个版本（同目录多个 `.strm`）时每个 `.strm` 各写一份同名 NFO（内容相同，分集同理），缺任意一份都算根元数据未齐、下次刮削补齐 |
| 目录整理 | `internal/mediaorganize`（`planner`/`recognition`/`executor`/`tmdb`/`rules`） | TMDB 识别、分组、计划预览、冲突处理、执行归档 |
| AI / 分类整理 | `internal/aiorganize`、`internal/classifyorganize` | AI 识别、分类规则 |
| 海报提取 | `internal/coverextract` | 视频抽帧、拼图、封面样式 |
| 自动联动 | `internal/automation` | 定时/间隔/webhook/离线完成触发；整理→STRM→刮削→刷库等动作链 |
| WebDAV | `internal/share/dav` | `/dav`，路径缓存、PROPFIND 缓存、读写、挂载 |
| FUSE | `internal/fusemount`、`internal/share/fuse`、`internal/fusereadcache` | 本地挂载、读缓存、写支持 |
| 网盘分享 | `internal/cloudshare`、`internal/driver/share.go` | 通过驱动接口实现网盘分享创建/管理（当前 123、夸克已实现） |
| Emby 反代 | `internal/embyproxy` | Emby 播放信息、WebSocket、媒体库刷新 |
| Emby 媒体库（buei） | `internal/api/buei_emby_library*.go`、`internal/embyproxy/buei_library*.go`、`web/src/components/admin/BueiEmbyLibraryPage.vue` | 复用反代配置浏览 Emby 媒体库；名称匹配 STRM 刮削任务；同步完整项目与按用户名保存的用户观看状态；归档/移回网盘文件及 STRM 目录，并刷新两边索引和 Emby 媒体库 |
| 飞牛影视反代 | `internal/fnosproxy` | 飞牛播放/管理接口反代、路径映射 |
| 夸克 TV | `internal/quarktv` | 夸克 TV 绑定、播放链接接管 |
| 缓存治理 | `internal/cache`、`internal/cacheretention` | 元数据 LRU、目录缓存、缓存保持任务 |
| 空间清理 | `internal/spacecleanup` | 垃圾扫描、清理报告、FUSE/封面/备份临时文件 |
| 备份恢复 | `internal/backuprestore` | 加密备份、导入导出、pending restore、重启应用 |
| 通知/公告 | `internal/notification`、`internal/announcement` | 站内通知、未读 SSE、公告 |
| 日志 | `internal/logx`、`internal/api/logs.go` | 分级日志、按天落盘、日志页、清理 |
| 设置 | `internal/settings` | 全局设置注册、校验、快照 |

---

## 6. 前端（web/）

### 6.1 入口与路由

- `web/src/main.ts`：创建 Vue app、Pinia、router，加载全局 CSS。
- `web/src/App.vue`：`RouterView` + `ToastHost` + `ConfirmHost`。
- `web/src/router/index.ts` 只有三个顶层页面：
  - `/` → `IndexView.vue`（文件浏览）
  - `/login` → `LoginView.vue`
  - `/admin` → `AdminView.vue`（后台）
- 后台的页面与 tab 通过 query 参数切换（`page`、`tab`），页面组件在 `AdminView.vue` 中用 `defineAsyncComponent` 懒加载。

### 6.2 状态

- Pinia setup store：
  - `stores/auth.ts`：管理员会话、是否必须改密、公开首页开关。
  - `stores/accounts.ts`：账号列表与当前账号。
  - `stores/browser.ts`：当前目录、面包屑、文件列表、收藏夹、加载/刷新状态。
- 组件内部状态优先用 `ref` / `computed`；跨组件共享再进 store。
- 文件浏览的主状态在 `browser` store，避免在多个组件里重复维护列表。

### 6.3 API 层

- `web/src/api/client.ts` 是唯一通用 HTTP 封装：
  - 自动加 `/api` 前缀、`credentials: "include"`、默认 90s 超时。
  - 非 GET/HEAD 自动设置 `Origin`。
  - 统一解包 `{success,data,message}`；失败抛 `ApiError`。
  - 401 + `ADMIN_AUTH_REQUIRED` 自动跳登录。
- 每个业务域一个 `web/src/api/<domain>.ts`，导出 `xxxApi` 对象。
- 流式/预览等特殊请求可以直接 `fetch`，但应复用 `downloadURL` / `proxyPreviewURL` 等已有工具。
- 长耗时请求用 `http.postWithTimeout` 或 `AbortController`。
- 类型定义优先放在 `web/src/api/types.ts` 或对应 API 文件；领域专用类型放 `web/src/types/`。

### 6.4 组件与样式

- 基础组件在 `web/src/components/base/`：`AppButton`、`AppInput`、`AppSelect`、`AppModal`、`AppMenuPanel`、`AppStateBlock`、`BusySpinner` 等，优先复用。
- 文件相关：`web/src/components/file/`（`FileBrowser`、`FileTable`、`FileContextMenu`、预览组件等）。
- 后台相关：`web/src/components/admin/`（面板、卡片、表格、设置行等）。
- 逻辑复用放 `web/src/composables/`；确认框用 `showConfirm` / `confirm`，提示用 `toast`，不要用原生 `alert` / `confirm`。
- 样式：
  - 全局入口在 `main.ts` 加载 `tokens.css`、`base.css`、`buttons.css`、`dropdown-menu.css` 等。
  - 颜色/间距/圆角优先用 CSS 变量（`tokens.css`）。
  - SFC 内使用 `<style scoped>`；跨页面共享才放 `web/src/styles/`。
- 文案统一简体中文；日期/大小格式化复用 `web/src/utils/format.ts`。

### 6.5 构建与内嵌

```text
web/src  --npm run build-->  internal/api/web  --go:embed-->  litepan 二进制
```

- `web/vite.config.ts` 的 `build.outDir` 指向 `../internal/api/web`，并 `emptyOutDir`。
- `web/scripts/compress-build.mjs` 会把可压缩资源替换为 `.gz` 并删除原文件；`internal/api/router.go` 的 `spaHandler` 负责按 `Accept-Encoding` 返回 gzip 或解压。
- `internal/api/web/` 是 Git 跟踪的生成物；改了前端并希望 `go build` 直接可用时，需要重新构建并提交。
- 合并上游时不要手工合并 `internal/api/web/`：以合并后的 `web/src` 重新 `npm run build` 为准。

---

## 7. 扩展开发菜谱

### 7.1 新增一个后端功能服务

推荐结构：

```text
internal/buei/myfeature/
  service.go        # Options + New + 业务方法
  service_test.go   # 单元测试
internal/app/wire_buei.go   # 构造并注入
```

- 依赖通过 `Options` 注入接口或已有服务，不要用包级全局变量。
- 错误统一用 `domain.Errorf` / `domain.Wrap`。
- 长任务接收 `context.Context`，循环内检查 `ctx.Err()`。
- 后台循环用 `safego.Guard(log, "buei.myfeature", func(){...})` 包住单轮逻辑。
- 启动/停止如果必须挂到 `app.Run` / `app.Shutdown`，只加最小调用，逻辑放 `internal/app/buei_runtime.go`。

### 7.2 新增 API

1. 新建 `internal/api/buei_<feature>.go`，在 `package api` 中给 `*Handler` 加方法。
2. 新建 `internal/api/buei_routes.go`：

```go
func (h *Handler) registerBueiRoutes(r chi.Router) {
    r.Route("/buei/myfeature", func(r chi.Router) {
        r.Use(h.requireAdmin) // 或 requirePublicOrAdmin
        r.Get("/", h.bueiList)
        r.Post("/", h.bueiCreate)
    })
}
```

3. 在 `internal/api/router.go` 的 `/api` 路由组内加**一行**调用：

```go
h.registerBueiRoutes(r) // buei: extension routes
```

4. 如果新 handler 需要新服务：
   - 优先在 `internal/api/buei_deps.go` 里放一个包级注册函数（由 `wire_buei.go` 初始化），避免改 `Deps` / `Handler` 结构体；或
   - 只在 `Deps` / `Handler` 各加一个 `buei` 字段，并把逻辑全部留在新文件。

约定：

- JSON 字段用 `snake_case`。
- 请求体用 `decodeJSON`，路径参数用 `pathID` / `parsePathInt64`，查询参数用 `parseQueryInt64`。
- 成功 `writeOK`，失败 `writeErr`；不要直接写裸 JSON。
- 返回 DTO，不直接返回 domain 结构。
- 需要管理员权限就加 `requireAdmin`；公开读接口再考虑 `requirePublicOrAdmin`。

### 7.3 新增一个网盘驱动

```text
drivers/BueiXxx/
  driver.go   # 实现 driver.Driver；init() 中 driver.Register(New)
  config.go   # Addition 配置（如果需要）
  ops.go      # 其它可选能力
drivers/buei_all.go
```

`drivers/buei_all.go`：

```go
package drivers

import _ "litepan/drivers/BueiXxx"
```

因为 `cmd/litepan/main.go` 已经空导入 `litepan/drivers`，新增这个文件即可注册，不必改 `drivers/all.go`。

驱动实现要点：

- `Config()` 返回 `driver.Config`：`Name` 唯一、`DisplayName`、`AuthType`、`CardLogo` 等。
- `GetAddition()` 返回配置结构指针；字段 tag 决定前端表单。
- `Init` 中校验配置；`Ping` 做轻量连通性检查；`Drop` 释放资源。
- 可选能力通过接口实现，不要塞进 `Driver` 最小接口。
- 不要 import `internal/file` / `internal/auth` / `internal/upload`。
- 大文件上传默认 HTTP/1.1；确需 HTTP/2 时在 `Config` 设置 `UploadUseHTTP2`。
- 新驱动 logo 放 `web/public/logos/`，并在 `Config.CardLogo` 指向 `/logos/xxx.png`。

### 7.4 新增数据库表 / 仓储

推荐不修改 `internal/store/store.go`：

```text
internal/domain/buei_myfeature.go       # 实体 + Repository 接口
internal/store/buei_myfeature_repo.go   # type myFeatureRepo struct{ db *DB }
                                        # func NewMyFeatureRepo(db *DB) *myFeatureRepo
internal/store/migrations/0032_buei_myfeature.sql
```

- 在 `internal/app/wire_buei.go` 里用 `store.NewMyFeatureRepo(st.db)` 构造，传给服务。
- 仓储方法接收 `context.Context`，读用 `db.read`，写用 `db.write`。
- 用 `wrapDB(err)` 归一化数据库错误；`sql.ErrNoRows` 会变成 `NOT_FOUND`。
- 时间字段用现有 `tsValue` / `parseTS` 约定（UTC 文本）。
- 表名、索引名带 `buei_` 前缀，降低与上游迁移冲突概率。

### 7.5 新增迁移

1. 从当前最大编号 +1 开始，例如 `0032_buei_myfeature.sql`。
2. 文件名格式必须是 `NNNN_name.sql`（迁移加载器按第一个 `_` 解析版本号）。
3. 迁移内容会被按 `;` 拆分逐条执行；不要在字符串字面量里写分号。
4. 已发布/已执行的迁移不能改内容或改编号；需要变更就新增下一号迁移。
5. 如果上游后来也占用了同一编号：
   - 本地还没发布：把 buei 迁移改成下一个未占用编号；
   - 已经发布/用户库执行过：不要改旧编号，新增一个更高编号的迁移做增量变更。

### 7.6 新增全局设置

如果必须出现在系统设置页：

1. 在 `internal/settings/registry.go` 增加 `Key...` 常量和 `Spec`（只加必要行，并用 `// buei:` 标记）。
2. 也可以把 Spec 放 `internal/settings/buei_specs.go`，并把 `defaultSpecs()` 的 `return []Spec{...}` 改成 `return append([]Spec{...}, bueiSpecs()...)`（只改开头和结尾两处，逻辑仍在新增文件里）。
3. 前端在 `SystemSettings` 对应分类里渲染；值类型、范围、默认值与后端保持一致。
4. 需要热更新的设置，在 `internal/app` 的 settings hook 或对应服务里处理。

如果只是 buei 内部配置、不需要出现在设置页：
- 直接用 `domain.ConfigRepository` 存 `buei_...` 键，新增自己的读写 API；不要强行塞进 `settings.Service`。

### 7.7 新增前端功能

推荐：

```text
web/src/api/bueiXxx.ts
web/src/components/buei/BueiXxxPanel.vue
web/src/composables/useBueiXxx.ts
```

- 新页面/新后台 tab 如果必须挂到 `AdminView.vue`：
  - 在 `adminPageLoaders`、`nav`、`PAGE_TABS` 增加最小条目，并用 `// #region buei:` 标记。
- 文件浏览器扩展如果必须挂到 `FileBrowser.vue` / `FileTable.vue`：
  - 新组件 + 一个 prop / 一个事件 / 一行模板挂载。
  - 逻辑放新 composable，避免把大段逻辑写进上游组件。
- 样式优先复用 `web/src/styles/tokens.css` 的变量；新增全局样式才放 `web/src/styles/`。
- 不要直接改 `internal/api/web/`；改完 `web/src` 后重新 `npm run build`。

### 7.8 新增事件 / 通知 / 后台任务

- 事件：在 `internal/eventbus/buei_events.go` 定义事件结构；状态变更后 `bus.Publish(ctx, evt)`；装配期 `eventbus.Subscribe(bus, handler)`。
- 通知：调用 `notification.Service.Notify(ctx, level, category, title, message, accountID, refID)`；自定义 category 用常量放新文件即可。
- 后台任务：
  - 接收 `context.Context`，循环内 `select ctx.Done()`。
  - 每轮用 `safego.Guard`。
  - 需要认证就等 `startupGate` 或使用 `driverexec.Executor`。
  - 在 `app.Run` 启动、`app.Shutdown` 停止（最小接入点）。

### 7.9 buei Emby 媒体库

后台入口位于「辅助工具 → Emby 媒体库」，必须复用 `internal/embyproxy.Service` 中「Emby/Jellyfin 反代」的地址、API Key 和配置 ID，不新增独立配置。

- **数据来源**：左侧媒体库来自 Emby 的全部可选媒体库；选中媒体库后读取 STRM 任务列表，再访问 `/api/admin/strm-scrape/items` 展示 STRM 刮削项目。刷新按钮对所有匹配任务调用 `/api/admin/strm-scrape/refresh-index` 后重新读取。
- **任务匹配**：已禁用（`status=paused`）的 STRM 任务不参与匹配；普通媒体库名称匹配任务名称时排除含「归档」的任务。含「归档」的媒体库先去掉「归档」及其两侧常见分隔符，用剩余名称匹配同类归档任务；例如「归档 · 剧集」只匹配名称同时含「剧集」和「归档」的任务，找不到时不回退到普通任务，避免把普通任务的项目当成归档内容。前后端规则分别位于 `web/src/utils/bueiEmbyLibraryTasks.ts` 和 `internal/api/buei_emby_library_sync.go`，修改时必须同步。
- **同步时间与自动同步**：同步成功后在 `buei_emby_library_syncs`（迁移 `0038`）按媒体库记录 `last_synced_at`；进入媒体库或在后台 tab 激活时检查该时间，超过 12 小时自动执行一次「Emby 同步」（同一媒体库单次会话只尝试一次，自动同步不加 toast）；`/state` 返回 `syncs`（library_id → RFC3339），标题下方一行显示「上次 Emby 同步 <时间> │ 超过 12 小时自动同步」（未同步时提示尚无记录），归档媒体库在同一行用竖线分隔追加执行计划，宽度不足时自动换行（字号 11px）。
- **加载性能**：`GET /sync-state` 支持传 `library_name`，前端已知媒体库名称时直接使用，避免每次加载都调用一次 Emby `ListLibraries`；`GET /archive-rule?summary=1` 同样不访问 Emby。前端按 STRM 任务并行读取项目，单个任务失败（如归档目录尚未创建）不影响其它任务；`输出目录不存在` 按“暂无项目”处理。
- **输出目录缺失**：「Emby 同步」会跳过输出目录不存在（或刷新索引时目录被移走）的 STRM 任务，计入 `skipped_tasks` 并记一条 warning 日志，不再让整次同步失败。
- **Emby 同步**：`POST /api/admin/buei/emby-library/sync` 查询媒体库完整项目及所有用户的 `UserData`。普通项目目录保存 `emby.json`；用户信息按用户名保存为同目录的 `emby_users_<用户名>.json`（不再建 `emby_users/` 目录；平铺 STRM 项目为 `<项目>.emby_users_<用户名>.json`，避免同目录项目互相覆盖）。卡片显示完整用户名、观看状态；剧集的「未看集数 / 总集数」取所有用户剩余集数的最小值 / 精确总集数。
- **观看状态快捷切换**：点击卡片上的用户名，会在 Emby 中标记 / 取消该用户的「已看完」（`POST` / `DELETE /Users/{userId}/PlayedItems/{itemId}`），并同步更新本地 `emby_users_<用户名>.json`（剧集按总集数换算已看 / 剩余，电影用 1/0），卡片状态与「未看集数」立即刷新；接口为 `POST /api/admin/buei/emby-library/played`。
- **完结状态快捷切换**：点击卡片徽标上的「已完结 / 未完结」直接切换，不弹确认框；接口 `POST /api/admin/buei/emby-library/tv-state` 调用 `strmscrape.SetTVState`——设为完结按「刮削页 → 设为完结」写 `pending=ended`（根元数据不全时写手动完成标记），取消完结清除手动完成并置 `pending=updating`（下一轮刮削继续追更），切换后立即更新索引，自动归档的「剧集已完结」规则随之生效。
- **TMDB 快捷入口**：卡片左上角显示「TMDB ↗」，仅当 STRM 项目有 `tmdb_id` 时出现，按剧集 / 电影打开 `https://www.themoviedb.org/tv|movie/{id}`，新窗口打开。
- **归档**：普通媒体库项目的操作菜单显示「归档」。后端根据 `media_type` 选择「归档 · 电影」或「归档 · 剧集」，要求目标任务与源任务使用同一网盘账号；网盘目标路径按源任务路径去除顶级目录并避免重复的「电影」目录。网盘项目夹与本地 STRM 项目夹都移动后，在 STRM 项目目录写入 `buei_archive.json` 保存原任务、账号、父目录、相对路径、源/归档媒体库 ID 等信息，再刷新源/目标 STRM 索引及源/归档 Emby 媒体库（媒体库刷新统一走 `embyarchive.RefreshLibraries` → `embyproxy.RefreshLibraryDirect`：直接 `POST /Items/{库ID}/Refresh` 扫描该媒体库目录，不校验媒体库是否存在，因为库 ID 都来自 Emby 同步）。
- **移回**：含「归档」的媒体库项目菜单只显示「移回原处」。后端读取 `buei_archive.json`，按记录把网盘文件夹和 STRM 文件夹移回原位置，删除归档记录，刷新两边 STRM 索引和 Emby 媒体库。找不到记录、目标已有同名目录、任务/账号不匹配时必须拒绝执行，不能覆盖。
- **删除项目**：媒体卡片「…」菜单在「归档 / 移回原处」下方用分隔线隔开一项红色「删除」。确认后由 `embyarchive.DeleteItem` 先定位网盘项目文件夹（不是文件夹或找不到时直接拒绝，避免只删 STRM），删除网盘文件夹与本地 STRM 文件夹，再刷新该 STRM 任务索引并触发所属 Emby 媒体库刷库；接口为 `POST /api/admin/buei/emby-library/delete`。
- **项目目录对照浏览**：点击媒体卡片打开弹窗，左侧浏览该项目的 STRM 目录、右侧浏览对应网盘目录（`GET /api/admin/buei/emby-library/project-files`，参数 `item_id`、`path`、`force`；`force=1` 绕过网盘目录缓存，供「刷新」和删除/生成后使用，确保网盘侧变动能刷出来）。项目目录即根目录，不能越过根目录；面包屑与「返回上一级」按钮可在项目内自由前进 / 后退，任一侧进入子文件夹会同步切换另一侧到同一相对路径（某一侧目录不存在时仅该栏显示错误，另一侧仍可浏览）。两侧表格标题（紧跟标题文字）实时显示完整路径（`BueiTailText` 按容器宽度从头省略，保留尾部当前目录）：STRM 侧从 STRM 输出根目录开始（如 `剧集/某剧/Season 01`；STRM 类型图标与视频一致），网盘侧从网盘根目录开始并带上所属网盘账号名（如 `光鸭 · /媒体/剧集/某剧/Season 01`）：两侧表格字段为名称 / 类型 / 大小 / 添加时间（日期与时间分行显示）：表头点击排序按「正序 → 倒序 → 恢复」循环且两侧共享；类型按扩展名归类为「文件夹 / STRM / 视频 / 音频 / 字幕 / 图片 / NFO / JSON / 其他」（视频 mkv/mp4/ts 等，音频 flac/mp3 等，字幕 srt/ass/ssa/vtt 等，图片 jpg/png 等，其余归「其他」），排序权重按这一顺序；类型列头另有漏斗按钮，下拉只列出当前目录实际存在的类型并显示各自数量（切换目录后筛选项不存在时自动回落到「全部类型」；弹窗内用页面内嵌浮层，避免 teleport 到 body 的浮动菜单被弹窗遮住）；列头复选框全选 / 取消全选（部分选中为半选）；表格底部固定栏显示总数与已选数量；窗格顶部常驻「删除」按钮，未勾选时禁用；确认后由 `embyarchive.DeleteProjectEntries` 删除勾选项（请求带 `side` 标记勾选来自哪一侧）：只有勾选视频正片（网盘侧）或 `.strm`（STRM 侧）时才按 `MediaBaseKey` 连带删除同组文件，并连带删除另一侧的对应文件；勾选其它文件（nfo、图片、字幕、json…）时只删除当前这一侧勾选的文件，另一侧完全不动（按「以主文件名开头」匹配：去掉扩展名后前缀相同或紧跟 `. - _ 空格 (` 的文件都算同组，如 `aaaa.strm` 会带出 `aaaa.json` / `aaaa.nfo` / `aaaa-thumb.jpg` / `aaaa.zh.srt`，但不会误删 `aaaa2.json`；连带命中的目录不删），网盘与本地 STRM 两侧同步删除（先删网盘，失败不动本地），最后刷新任务索引与 Emby 媒体库；如果删除后项目里已没有任何 `.strm`，会连同网盘项目文件夹与本地 STRM 项目文件夹整体删除（返回 `project_removed`，前端关闭弹窗并刷新列表），不留空目录残留；接口为 `POST /api/admin/buei/emby-library/project-delete`；点击整行（或点击行内复选框）即可选中该行；勾选视频正片或 `.strm` 后，两侧目录里与它同主文件名前缀的文件（nfo、图片、字幕、json…，规则同删除）会整行高亮并带同色左边条，多个互不关联的勾选各用一种颜色区分（`web/src/components/buei/bueiProjectAssoc.ts`），目录不参与高亮；点击文件夹名称、或双击文件夹行进入子文件夹。每次进入目录（含项目根目录）会自动检测该目录是否有待生成的 STRM（`GET /api/admin/buei/emby-library/project-strm-status`，复用 `strm.CheckCurrentDirectoryStatus`）；有则在弹窗内以黄色横幅提示（含「生成并刮削」/「忽略」，不弹窗打断浏览），确认后调用 `strm.GenerateCurrentDirectory` 生成 `.strm` 并同步元数据；只有确实生成了新 `.strm` 时才用 `strmscrape.ScrapeDirs` 只刮该项目目录，仅有待同步元数据时不刮削（按钮文案也显示为「同步元数据」），最后刷新该任务索引并触发 Emby 刷库（`POST /api/admin/buei/emby-library/project-strm-generate`）。状态接口始终返回 `pending_strm` / `pending_metadata` / `orphan_strm` 三个计数（待生成横幅在任一待处理计数 > 0 时出现，同时展示媒体文件与元数据数量；点「刷新」也会重新检测）；同一接口还会检测「多余 STRM」：本地 `.strm` 在网盘当前目录找不到同名视频（按 `MediaBaseKey` 比对视频扩展名）时返回 `orphan_strm` / `orphan_names`，以红色横幅提示并可一键清理（`POST /api/admin/buei/emby-library/project-strm-cleanup`，只删本地 `.strm` 及以它开头的同组文件，不动网盘文件与项目目录，随后刷新索引与 Emby 媒体库）；待生成横幅的「忽略」只隐藏当前这一次提示，离开目录后再次进入会重新检测并提示，且不影响多余 STRM 的提示；弹窗顶部另有「重刮」按钮：按 NFO 里已有的 TMDB ID 同步重新刮削（`strmscrape.RescrapeItem`），完成后刷新索引与 Emby 媒体库；缺少 TMDB ID 时提示先做匹配。弹窗顶部另有「TMDB 匹配」按钮：用刮削配置的 TMDB Key 搜索（`GET /api/admin/buei/emby-library/tmdb-search`），结果按年份倒序（标题后带箭头可跳转 TMDB 网页），选择后同步重新刮削该项目（`strmscrape.MatchTMDBItem`，复用 `Rematch` 的写入逻辑），完成后刷新该任务索引并触发 Emby 刷库（`POST /api/admin/buei/emby-library/tmdb-match`）。
- **当前交互限制**：点击媒体卡片打开项目目录弹窗；「归档」「移回原处」「删除」操作需确认，并在按钮上显示执行中 loading，防止重复提交。
- **索引空结果**：归档可能导致源任务索引为空，`internal/strmscrape/index.go` 的统计查询必须用 `COALESCE(SUM(...), 0)`，否则 SQLite 空表会将 `NULL` 扫描到 `int` 时报错。
- **自动归档**：名称含「归档」的媒体库在「Emby 同步」右侧多一个「自动归档」下拉，依次为「立即执行」「配置」「日志」。
  - 配置存 `buei_emby_archive_rules`（迁移 `0037`），同一来源媒体库只能被一个归档媒体库占用；保存接口与配置弹窗都会校验并禁用已占用来源。
  - 配置含「启用」开关（`enabled`，迁移 `0039`，默认开启）：关闭后 `runDue` 不再自动执行，只能手动「立即执行」；页面执行计划行显示「已停用（可在「配置」中开启）」。
  - 执行日志按触发方式各保留最新一条：创建新记录后用 `PruneByTrigger` 删除同库同触发方式（`manual` / `auto`）的旧记录，日志弹窗标签显示「手动 / 自动 · 时间」。
  - 规则固定、不做配置：剧集必须 `tv_state=ended`（电影不需要这一条），且任一 Emby 用户 `played=true`；两个条件同时满足才会归档。观看状态在每轮执行时直接查询 Emby（`ListLibraryItemsRaw` + `ListLibraryItemUserStatuses`），不依赖是否点过「Emby 同步」。
  - 保存后写入 `next_run_at`（当前时间 + 频率），`internal/buei/embyarchive` 的循环每分钟检查一次；「立即执行」异步启动并立即返回日志记录。
  - 页面标题下方与同步信息同一行展示执行计划：`自动归档 每 N 小时 检查一次 · 下次执行 <时间> · 来源 N 个媒体库`（数据来自 `GET /archive-rule?summary=1`，只读配置、不访问 Emby；保存配置与执行结束后自动刷新）；未配置时提示去「配置」选择来源。
  - 归档执行复用媒体卡片「… → 归档」的步骤（网盘移动 + STRM 移动 + 写 `buei_archive.json` + 刷新索引/媒体库），批量执行时 `SkipRefresh` 只在整轮结束后统一刷新一次。
  - **执行后刷新**：整轮只要有项目归档成功（`archived > 0`），结束前立即依次刷新源任务索引 → 归档任务索引 → 源媒体库 → 归档媒体库（单个任务索引刷新失败只记警告，不影响其余刷新）；日志弹窗观察到最新一次执行结束且有归档时，会通知页面重新读取当前媒体库项目。
  - 每次执行写 `buei_emby_archive_runs`，日志弹窗展示最新记录的扫描/归档/跳过/失败统计与项目明细，状态为 `running` 时每 2 秒轮询。
  - 分层：归档、移回、任务匹配、Emby 匹配、规则执行都在 `internal/buei/embyarchive`；`internal/api/buei_emby_library_*.go` 只做 HTTP 解析与 DTO，`buei_emby_library_sync.go` 仍需的匹配辅助函数通过 `embyarchive.*` 调用。
  - 停止顺序：`app.Shutdown` 先停自动归档（`Scheduler.Stop`）再关 Emby 反代与数据库；后台执行使用 app 上下文，退出时可被取消。


### 7.10 buei 豆瓣评分

后台入口位于「辅助工具 → 豆瓣评分」，排在「STRM 刮削」之后。

- **数据来源**：作品列表直接复用 `strmscrape.Service.ListItems`（STRM 索引项目），左侧任务列表来自 `strm.Service.ListTasks`；不新增独立的媒体扫描。
- **存储位置**：评分写主库 `buei_douban_scores`，主键 `(strm_task_id, item_id)`。不要写进 `data/strmscrape/{task_id}.sqlite`：索引是「可重建缓存」，`rebuildIndexLocked` 会 `DELETE FROM items`，上游 bump `indexSchemaVersion` 时整库重建，评分会丢光。
- **查询**：三条来源按可靠性回退（`douban.go`）——① `search.douban.com/movie/subject_search`（rating + 「剧集」label，最准，但匿名访问容易被 302 到 `sec.douban.com` 风控页，命中后冷却 30 分钟不再尝试）→ ② `m.douban.com/rexxar/api/v2/search/subjects`（移动端 API，自带评分，缺类型标记，需带手机 UA + `Referer: https://m.douban.com/`）→ ③ `j/subject_suggest`（ID / 年份 / `episode`）+ `rexxar/api/v2/movie/{id}` 详情补评分（剧集会被 301 到 `/tv/{id}`，Go 自动跟随）。片名先清洗（去年份、季集标记、`{tmdb-xxx}`），再按「标题全等 / 包含 + 年份（差 ≥2 年直接放弃）+ 电影↔剧集」打分，阈值 60；同时过滤 `type=celebrity` 的影人。请求间隔 900ms，429/5xx 退避重试，别调快。
- **调度**：`internal/buei/doubanscore/schedule.go` 决定「是否需要查询」——没有评分要查；日期未知（电影没有 `release_date`、剧集没有 `end_date`，即未完结或还没刮削出日期）要查；日期距今不满 1 个月要查；只有「有评分 + 电影上映 / 剧集完结超过 1 个月」才跳过。参照日期来自 STRM 刮削写入 NFO 的 `release_date` / `end_date`（见 §7.11），不再自己记录「首次观察到的完结时间」（`buei_douban_scores.ended_at` 已随迁移 `0041` 删除，那种观察值不准确）。每天 08:00（服务器本地时区）跑全部任务，启动时若已过点且当天没跑过会补跑；状态存 config key `buei_douban_score_state`。
- **手动查询不受规则影响**：卡片「查询 / 重查」发 `POST /query` 时带 `force=true`，`execute` 装载阶段完全跳过 `decideQuery` 过滤（不再按「未刮削 TMDB / 已有评分 / 1 个月刷新窗 / 3 个月冷静期 / 手动评分 / 不再查询」筛项目），`runTask` 里的 `needsQuery` 判断也被 `force` 短路，所以点按钮就是直接去查这一项。规则只作用于每日自动任务与「立即查询」弹窗的计划清单。
- **任务列表徽标**：左侧 STRM 任务名称右边的数字是「未评分 + 待更新」之和（`TaskWall.needs_query`，与海报墙两个筛选项同口径，`needsQueryCount` 逐任务按索引统计），为 0 时不显示；原来的已评分数量不再展示。
- **接口**：`GET /api/admin/buei/douban-score/tasks`、`GET /items`（服务端过滤/排序/分页，一次读全任务索引再按评分合并）、`GET /plan`（「立即查询」弹窗的将查/跳过清单，`decideQuery` 规则与执行一致）、`GET /state`、`POST /query`（`strm_task_id` / `item_ids` + `force` / `all_tasks`）、`POST /stop`。`Progress.items[item_id]`（`title` / `state` = queried|skipped|failed / `detail`）与 `current_item_id` 供弹窗逐项展示；`DescribeLookupError` 把底层错误归类成「风控拦截 / 限流 / 超时 / 网络失败 / 其它」。
- **无 TMDB 不查**：`decideQuery` 对 `TMDBID` 为空（未刮削）且没有豆瓣 ID（`douban_id`）的作品直接跳过（「未刮削 TMDB，跳过」），强制重查（卡片「重查」）不受此限制；卡片入口不受影响，弹窗清单会把它列在「无需查询」。
- **手动执行只查当前任务**：没有「全部任务」按钮（每日 08:00 自动任务仍查全部任务）；「立即查询」打开 `BueiDoubanRunModal.vue`——`GET /plan` 展示将查询/无需查询两组清单，确认后 `POST /query`，弹窗内 2 秒轮询 `/state` 逐项显示状态与结果，查询中可关闭（面板接管轮询）。
- **刷新**：整任务查询结束后写 `last_run_at` 与统计；单条「查询 / 重查」不走调度、不重置每日计划；单条查询结束（3 秒轮询到 `running=false`）时从 `progress.items[item_id]` 取该项目结果，`state=failed` 就把 `detail`（`DescribeLookupError` 归类后的风控 / 限流 / 超时 / 网络原因）直接以 toast 错误提示，而不是笼统报「查询完成」。
- **输出目录缺失**：读取 STRM 索引时若报「STRM 输出目录不存在 / 无效」，按空数据处理（`isStrmDirMissing`），海报墙显示「没有索引项目」，后台查询把该任务计 0 条，不记错误、不打断整轮。
- **开发环境**：`run.sh` 会设置 `LITEPAN_DEV=1`，`wireBueiDoubanScore` 据此传 `SchedulerDisabled`（`Service.Start` 只打一行日志、不启动 08:00 的循环）与 `DevVerbose`；接口与手动「查询本任务 / 全部任务」保持可用。
- **调试日志（仅开发环境）**：`DevVerbose=true`（`LITEPAN_DEV=1` 或 `LITEPAN_LOG_LEVEL=debug`）时 `devlog.go` 以 `[豆瓣评分]` 前缀把查询过程打到控制台——本轮汇总（scope / 指定项目数 / force）、每个任务的「索引 N 项 / 待查 N 项 / 跳过 N 项」及跳过原因计数、每个项目的查询入参（索引项目 ID、片名、年份、电影/剧集、清洗后的搜索片名或手动豆瓣 ID）、各来源（search / rexxar / suggest）候选与打分、命中条目（ID / 年份 / 评分 / 人数 / 来源）、失败原因（归类文案 + 原始错误）、NFO 写入条数、本轮结束统计；底层 HTTP 请求（URL / 状态码 / 跳转后 host / 耗时）也一并打印（`doubanClient.debugf`）。生产环境 `DevVerbose=false`，全部 no-op。
- **写入 NFO**：每轮查询结束后（含单条「查询 / 重查」）把评分与豆瓣 ID 写进作品 NFO——根级 `<rating>`（保留一位小数）与 `<votes>`（Emby / Jellyfin 读作 CommunityRating），以及 `<doubanid>` 与 `<uniqueid type="douban" default="false">`（外部 ID，Kodi / Emby 识别）；未匹配到条目时只保留已有值，不清空。只改 NFO，不动索引与网盘；NFO 不存在或不是标准 movie/tvshow 的作品跳过。已有 `<ratings>` 集合（Kodi 新格式）不改内部结构，只同步根级节点；`writeMatchedOpts` 完整重写 NFO 时会先把旧 `<rating>` / `<votes>` 取出来、写完再补回去，避免「重刮 / 匹配」把评分冲掉。
- **注意**：查询失败或没匹配时保留上一次成功的评分，只更新 `status` / `checked_at`，避免一次风控把已有数据抹掉；任务删除后的残留评分在下一次「全部任务」查询时按现存任务清单清理（`pruneMissingTasks`）。
- **查询进度总数**：`Progress.total` 只统计真正要查询的条目（跳过项在装载阶段就被过滤掉，进 `Plan.Skip` 清单）；弹窗顶部「n/m」与面板顶部进度同源，跳过数不再计入 m。
- **媒体库联动刷库**：工具栏在评分筛选右侧有媒体库选择器（`GET /libraries` 返回 Emby 全部媒体库 + 各任务绑定；`POST /library` 保存/解除，`library_id` 传空即解除）。查到评分并写入 NFO 的任务在整轮结束（或被停止）时触发其关联媒体库刷库——`embyproxy.RefreshLibraryDirect`（直接 `POST /Items/{LibraryId}/Refresh`，configID 留空用首个反代配置），每轮每库去重只刷一次；Emby 未配置或任务未关联时静默跳过。手动与每日自动查询都联动。
- **自动查询日志**：每日自动任务（scope=all）整轮结束（含被停止、失败中断）落盘 config key `buei_douban_score_run_log`（`run_log.go`），按 STRM 任务记录**本轮真正查过的每个媒体项目**（`items`：名称 + `state` = success|failed + `detail`，失败时 `detail` 是 `DescribeLookupError` 归类后的具体原因），并保留「待查 / 成功 / 失败」统计与失败原因汇总；一个项目都没查的任务不出现；每次执行整体覆盖，只保留最近一次；面板头部「自动日志」按钮打开 `BueiDoubanRunLogModal.vue`：左侧是有执行项目的 STRM 任务列表（带成功/失败数），点任务后右侧逐条显示项目名称与结果，失败项用红色并显示原因；手动查询不记录（弹窗内已逐项可见）。
- **豆瓣 ID 是唯一可信 ID**：作品只有一个豆瓣 ID 字段（`buei_douban_scores.douban_id`），名称匹配得到的和用户在编辑弹窗填写的都是它，不再分开存。`lookupItem` 只要看到 ID 就 `subjectDetail` 直接读该条目的评分/年份/类型，不再重复按片名搜索（避免同名作品被换掉、省请求）；ID 为空才按片名 + 年份搜索。**按 ID 查不到时不做名称兜底**——如实记录失败（`status=error` + 具体原因，卡片/弹窗/toast/自动日志都能看到），由用户决定是否清空 ID 让它回退到名称匹配。开发日志会打印「豆瓣 ID …（直接查评分，不再按片名搜索）」。
- **手动编辑（卡片右下角齿轮）**：鼠标移到卡片上才出现的小齿轮按钮打开 `BueiDoubanOverrideModal.vue`，字段为 `buei_douban_scores` 的 `douban_id` / `manual_rating` / `no_auto`（`manual_rating` / `no_auto` 来自迁移 `0043`，普通查询 Upsert 不覆盖这两列）：① 豆瓣 ID——输入框回填当前 `douban_id`（名称匹配得到的与手动填写的是同一个字段），保存后查询评分直接读该条目详情（`lookupItem` → `subjectDetail`），不再按片名搜索，未刮削 TMDB 的作品也会因为它而允许查询；清空后下次查询回到名称匹配；② 豆瓣评分——0–10、最多一位小数（后端 `SaveOverride` 四舍五入到一位并校验范围），展示与 NFO 都以手动评分为准，保存时直接写 NFO 并刷新该任务关联的 Emby 媒体库；③ 不再查询——`decideQuery` 直接跳过（「已设为不再自动查询」），手动卡片「查询 / 重查」（`force`）不受影响。手动设置了评分的作品同样不再自动查询（「已手动设置评分」）。这些覆盖项只影响自动查询与「立即查询」计划，卡片「查询 / 重查」（force）依旧直接查。接口 `POST /api/admin/buei/douban-score/override`。
- **跳转入口**：卡片右上角依次是「豆瓣 ↗」与「TMDB ↗」两个同款按钮，分别按 `douban_id` / `tmdb_id` 打开豆瓣条目与 `themoviedb.org/tv|movie/{id}`，缺 ID 时不显示。
- **3 个月冷静期**：上映/完结超过 3 个月（`settleMonths`）并且**成功查过一次**仍无评分的作品不再追查（`decideQuery` + `queriedWithoutRating`，`status` 为 `matched` / `not_found` 才算成功查过），避免每日 08:00 反复空查；**从没查过**（旧影片刚入库、评分行只有手动覆盖项）或**上次查询失败**（`status=error`，风控 / 限流 / 超时 / 网络）的仍继续查；日期未知的作品不受此限制（继续查）。

### 7.11 buei STRM 刮削日期

「辅助工具 → STRM 刮削」的作品卡片除了类型 / 年份 / 集数，还显示发行日期与完结日期；日期同时供豆瓣评分调度使用。

- **来源只有 TMDB**：豆瓣没有剧集完结日期，电影 `pubdate` 也常是中国大陆重映日期，因此不接受豆瓣日期。`decodeTMDBInfo` 里电影取 `release_date`，剧集取 `first_air_date` 作为发行日期；剧集完结日期取 `last_air_date`，但**只在该剧 `status` 为 `Ended` / `Canceled` 时**才采用——连载剧的 `last_air_date` 是「最新已播集日期」，当真完结日期会误导。
- **存储**：写进作品 NFO 的 `<premiered>`（电影上映 / 剧集首播）与 `<enddate>`（仅剧集）。索引 `items` 表有 `release_date` / `end_date` 两列，但索引仍是可重建缓存：`buildItem` 从 NFO 读回日期，`indexSchemaVersion` 升到 `3`，旧索引删除重建后日期不丢。
- **补写**：完整刮削时 `writeWorkNFOWithDates` 直接写入；仅补缺模式（NFO 已存在）走 `patchNFODates`，只填空的 `<premiered>` / `<enddate>` 节点，已有值（可能用户手写）不覆盖。已刮削但缺 `premiered` 的作品在「开始刮削」时由 `backfillWorkDates` 单独查一次 TMDB 详情补日期，**不重写**海报、演员、分集等其它元数据。
- **不展示**：日期只用于豆瓣评分调度，刮削卡片与豆瓣海报墙都不显示（`Item.release_date` / `end_date` 仍在接口里）。
- **未覆盖**：只有「开始刮削 / 重刮 / 匹配」会刷新日期；连载剧的完结日期要等 TMDB 标记 `Ended` 后的下一次刮削才会补上。

---

### 7.12 buei 影视入库更新时间

「辅助工具 → 影视入库」收藏的新增/编辑弹窗有一项「更新时间」：下拉选「不设置 / 每天 / 周一–周日」，选中后填 24 小时制的「时」与「分」，表示这个收藏大约在什么时间更新。

- **存储**：`update_weekday`（`-1` 不设置、`0` 每天、`1–7` 周一–周日）、`update_hour`、`update_minute`，迁移 `0045` 给光鸭 `buei_guangya_share_links` 与夸克 `buei_quark_ingest_favorites` 各加一份；领域类型 `domain.IngestUpdateSchedule`（`Normalize` 校验范围，`IsSet` 判断是否设置）。
- **接口**：光鸭用 `PUT /api/admin/tools/guangya-share/saved/{id}/schedule`（`{update_weekday, update_hour, update_minute}`，`update_weekday` 缺省或 `-1` 表示清空）——收藏保存（解析 / 修改链接）后单独提交，不重新解析分享，磁力收藏同样适用；夸克随 `POST/PUT /api/admin/tools/quark-ingest/favorites` 的 `update_weekday`（不传 = 不设置）一起提交。
- **展示**：收藏打开后，标题行名称后面显示浅色胶囊「每天 20:30 左右更新」/「每周一 20:30 左右更新」，数据来自收藏列表接口里的三个字段；只做提醒，不触发后台任务，也不影响转存 / STRM / 刮削 / 刷库流程。

## 8. 编码约定

### 8.1 Go

- 使用 `gofmt`；提交前跑 `make lint`。
- 注释、错误信息、日志文案使用简体中文，与现有代码一致。
- `context.Context` 作为第一个参数；不要存进结构体长期持有（后台任务可保存 `appCtx`，但要明确生命周期）。
- 错误处理：
  - 业务错误用 `domain.Errorf` / `domain.Wrap`。
  - 不要 `panic` 处理可预期错误；后台任务用 `safego.Guard`。
  - 网络错误判断用 `domain.IsNetworkError`；认证失效用 `domain.IsAuthExpiredError`。
- 并发：
  - 共享 map 必须加锁；注意 `sync.Mutex` 不要跨网络调用持有。
  - 同一资源的重复加载优先用 `pkg/singleflight` 或缓存层的 `Coalesce`。
  - 后台 goroutine 必须可退出，避免泄漏。
- 依赖：
  - 公共层只依赖接口；具体实现通过 `Options` 注入。
  - 不要新增循环依赖；遵守 4.4 的 depguard 规则。
- 文件命名：
  - 测试 `*_test.go`。
  - buei 定制文件尽量带 `buei` 标识，便于合并时识别。

### 8.2 SQL

- 全部使用参数化查询，禁止字符串拼 SQL 值。
- 写操作走 `db.write`，读操作走 `db.read`；不要混用。
- 时间统一用 `tsValue` / `parseTS`（UTC 文本）。
- 查询列表时始终 `defer rows.Close()` 并检查 `rows.Err()`。
- 新表/索引带 `buei_` 前缀；迁移只新增，不改旧。

### 8.3 TypeScript / Vue

- `<script setup lang="ts">`；类型尽量显式，避免 `any`。
- 组件 props / emits 用类型声明；复杂对象定义 interface。
- 逻辑复用抽 composable；不要在上游组件里堆大段定制逻辑。
- 使用 `@/` 别名引用 `web/src`。
- 网络请求统一走 `web/src/api/*` 和 `http` 封装；错误用 `getApiErrorMessage` 转文案。
- 确认/提示使用 `showConfirm` / `toast`；不要用浏览器原生弹窗。
- **成功提示要克制**：开关、勾选、切换、收藏这类“极其简单且单一”的操作，界面状态本身就是反馈，不要额外 `toast.success`；只有耗时、破坏性、批量或表单提交类操作才提示成功。失败提示仍应保留，避免操作静默失败。
- **文案克制**：提示只说明状态或结果，不要写“可在 xx 中开启 / 去哪里配置”这类操作指引——用过的人自然知道入口；确需引导时只在空态或首次使用处说明。
- 样式优先 CSS 变量与 scoped style；不要硬编码主题色。
- 文案中文；变量名英文。

### 8.4 提交前自检

- [ ] 改动是否可以用新文件完成？是否已经尽量少改上游文件？
- [ ] 必须改的上游文件是否只有最小调用点，并有 `buei:` 标记？
- [ ] 新迁移是否只新增、编号未冲突、未修改已执行迁移？
- [ ] 新设置键 / 表名 / API 是否带 `buei` 前缀？
- [ ] 是否误改了 `internal/api/web/` 生成物或运行时 `data/`、`strm/`、`mounts/`？
- [ ] 是否新增了不必要的依赖或升级了 lock 文件？

---

## 9. 测试与质量门禁

### 9.1 后端

```bash
# 单包 / 单测试
go test ./internal/file/... -count=1
go test ./internal/api -run TestSPAHandlerCompressedAsset -count=1

# 全量（含 race）
make test
```

测试约定：

- 表驱动测试优先，失败信息写清楚输入/期望。
- 需要数据库的用 `store.Open(ctx, store.Options{Memory: true})` + `db.Migrate(ctx)`，参考 `internal/store/store_test.go`。
- 需要 HTTP 的用 `httptest.NewServer` / `httptest.NewRecorder`。
- 服务测试用 `t.TempDir()` 隔离文件。
- 并发测试可加 `t.Parallel()`，但注意共享全局状态（驱动注册表等）不要互相污染。
- 不依赖真实外网；用 `httptest` 模拟上游。
- FUSE 相关测试可能带 `//go:build fuse`，普通 `make test` 不会编译；需要时 `go test -tags fuse ./internal/share/fuse/...`。

### 9.2 前端

```bash
cd web
npm run type-check
npm run test:upload
npm run build
```

- 没有 ESLint/Prettier 配置；`vue-tsc` 的类型检查是主要门禁。
- `npm run build` 会执行 Vite 构建 + gzip 压缩；Dockerfile 也会跑 `type-check`。
- 没有浏览器端单测框架；交互改动需要手动验证关键路径。
- **AI/代理默认不渲染页面截图**：除非用户在当次任务明确要求「渲染 / 截图 / 看效果」，不要启动 Vite dev server、chromium/playwright，也不要做 DOM 截图测量。前端改动默认只跑 `npm run type-check` 与 `npm run build`，视觉效果由用户自行确认。
  - 背景：截图很费 token，且本机**没有中文字体**，截图里的中文会渲染成方框，中文排版、断行、字重无法据此判断。
  - 用户明确要求渲染时：可临时新增预览入口（如 `web/buei-preview.html` + `web/src/bueiPreviewMain.ts`，用 mock `window.fetch` 喂假数据），验证完必须删除这些临时文件，不要提交；若只是确认间距/重叠，优先用 `page.evaluate` 取几何数值（便宜且比看图准）。
  - 渲染环境（仅本机、可能变化）：chromium 在 `~/.cache/ms-playwright/`，需 `LD_LIBRARY_PATH=/tmp/libs/root/usr/lib/x86_64-linux-gnu:/tmp/libs/root/lib/x86_64-linux-gnu` 与 `FONTCONFIG_FILE=/tmp/fonts.conf`。

### 9.3 lint

```bash
make lint
```

- `golangci-lint` v2.12.2；配置在 `.golangci.yml`。
- 重点：depguard 的分层依赖规则、errcheck、govet、staticcheck。
- `web/`、`.bak/`、`node_modules/` 等已被排除。

---

## 10. 常见坑

1. **`go: command not found`**
   使用 `.tools/go/bin/go`，或先按 2.1 导出环境。`run.sh` 已处理。

2. **`//go:embed web` 失败 / 前端 404**
   `internal/api/web` 缺失或为空。先 `cd web && npm run build`。
   仓库虽然跟踪了生成物，但合并/清理后可能为空。

3. **`npm run build` 后 `internal/api/web/` 里的 JS/CSS 消失**
   `compress-build.mjs` 会把构建输出中的 `.js/.css/.svg/.wasm` 等替换为 `.gz` 并删除原文件，这是预期行为；`spaHandler` 会处理。`web/src` 源码不受影响。

4. **FUSE 不可用**
   构建没加 `-tags fuse`，或容器缺少 `/dev/fuse` / `privileged` / `pid: host`。未编译时接口返回 `NOT_IMPLEMENT`。

5. **Docker Compose 跑的仍是上游镜像**
   `docker-compose.yml` 默认 `ponphil/litepan:beta`；要跑自己的定制镜像，改 `image:` 为 `ghcr.io/akira17th/litepan_buei:...` 或本地 tag。

6. **推 buei 没有自动构建镜像**
   检查 `.github/workflows/docker-build.yml` 是否在 `buei` 分支、`on.push.branches` 是否包含 `buei`；也可在 Actions 手动 `Run workflow` 选 `buei`。

7. **管理员写接口 403 “请求来源不受信任”**
   浏览器跨域/反代场景需要正确的 `Origin`/`Referer`，或把来源加入 `LITEPAN_CORS_ORIGINS`。前端 `http` 封装会自动加 `Origin`。

8. **默认密码**
   `admin/admin` 首次登录后必须修改；忘记密码可用登录页重置，临时密码打印在容器控制台日志中。

9. **数据目录与 STRM 目录**
   设置 `LITEPAN_DATA_DIR` 时，STRM 默认变成数据目录同级；要固定位置请显式设置 `LITEPAN_STRM_DIR`。

10. **SQLite 写阻塞**
    写池只有 1 个连接；不要在写事务/写锁内做网络请求或长时间计算。

11. **事件总线被拖慢**
    订阅者在总线单协程里串行执行；耗时操作请异步化。

12. **迁移编号冲突**
    上游新增迁移后，buei 的迁移编号可能撞车。未发布的本地迁移改编号；已发布的只能新增后续迁移。

13. **`internal/api/web` 冲突**
    不要手工合并 hashed 资源文件；合并 `web/src` 后重新构建。

14. **驱动注册**
    新增驱动若忘了空导入，`driver.List()` 不会出现。检查 `drivers/buei_all.go`。

15. **`drivers/all.go` 与本地驱动**
    该文件是上游聚合入口；buei 新驱动请用 `drivers/buei_all.go`，不要直接改它。

16. **版本号**
    发布时需要同步修改 `internal/buildinfo/version.go` 和 `web/src/version.ts`。

---

## 11. 关键文件索引

| 文件 | 用途 |
| --- | --- |
| `cmd/litepan/main.go` | 进程入口、flag、信号、优雅退出 |
| `internal/app/app.go` | 应用生命周期、后台任务启动/关闭 |
| `internal/app/wire_store.go` | SQLite、迁移、settings 初始化 |
| `internal/app/wire_core.go` | eventbus/cache/driver/auth/scheduler/driverexec |
| `internal/app/wire_services.go` | 业务服务装配 |
| `internal/app/wire_http.go` | HTTP server、API Deps 装配 |
| `internal/api/router.go` | 全部路由、内嵌 SPA、`/dav` 旁路 |
| `internal/api/resp.go` | 统一响应与错误输出 |
| `internal/api/request.go` | JSON 解码、路径/查询参数解析 |
| `internal/config/config.go` | 环境变量与默认配置 |
| `internal/settings/registry.go` | 全局设置键、类型、默认值、分类 |
| `internal/store/db.go` | SQLite 读写双池 |
| `internal/store/migrate.go` | 迁移加载与执行 |
| `internal/store/store.go` | 仓储聚合 |
| `internal/domain/errors.go` | 错误码与 `AppError` |
| `internal/driver/driver.go` | 驱动最小接口与可选能力 |
| `internal/driver/registry.go` | 驱动注册、表单 schema 反射 |
| `internal/driver/manager.go` | 驱动实例缓存、认证注入 |
| `internal/core/driverexec/exec.go` | 驱动调用中轴、网络退避 |
| `internal/file/service.go` | 文件域核心服务、缓存失效、事件发布 |
| `internal/playback/service.go` | 播放/下载直链解析与流式代理 |
| `internal/upload/manager.go` | 上传任务队列与断点续传 |
| `internal/strm/service.go` | STRM 任务调度与服务入口 |
| `internal/api/buei_emby_library.go` | buei Emby 媒体库状态、项目、图片及兼容详情接口 |
| `internal/api/buei_emby_library_sync.go` | Emby 完整项目同步、媒体库/STRM 任务匹配、归档状态接口 |
| `internal/api/buei_emby_library_archive.go` | 归档网盘目录和 STRM 目录、刷新源/归档媒体库 |
| `internal/api/buei_emby_library_restore.go` | 按 `buei_archive.json` 将归档项目移回原处 |
| `internal/api/buei_emby_library_delete.go` | 删除媒体项目：网盘文件夹 + STRM 文件夹 + 刷新索引与媒体库 |
| `internal/api/buei_emby_library_project.go` | 项目 STRM 目录 / 网盘目录对照浏览与目录内删除接口 |
| `internal/api/buei_emby_library_tmdb.go` | 项目目录的 TMDB 搜索与手动匹配接口 |
| `internal/strmscrape/buei_tmdb.go` | TMDB 搜索（按年份倒序）与按 TMDB ID 同步重新匹配 |
| `internal/strmscrape/buei_rescrape.go` | 「重刮」：按已有 TMDB ID 同步重新刮削 |
| `internal/strmscrape/buei_dates.go` | 发行日期 / 完结日期：TMDB 字段归一化、写入 NFO、缺日期时补写 |
| `internal/strmscrape/buei_rating.go` | 豆瓣评分写入作品 NFO 的社区评分（`<rating>` / `<votes>`），重写 NFO 前回读保留 |
| `internal/api/buei_emby_library_strm.go` | 项目目录缺失 / 多余 STRM 检测、生成刮削与多余清理接口 |
| `internal/strmscrape/buei_scrape_dirs.go` | 按目录同步刮削（生成 STRM 后自动刮削用） |
| `internal/buei/embyarchive/browse.go` | 网盘目录按相对路径解析（项目对照浏览用） |
| `internal/embyproxy/buei_library_users.go` | 查询 Emby 各用户观看状态及分集进度 |
| `internal/buei/doubanscore/` | 豆瓣评分：抓取/匹配（`douban.go`、`match.go`）、海报墙合并（`service.go`）、每日 08:00 规则（`schedule.go`）、Emby 刷库联动（`emby_refresh.go`）、自动查询日志（`run_log.go`）、手动编辑覆盖项（`override.go`） |
| `web/src/components/buei/BueiDoubanScorePanel.vue` | 豆瓣评分海报墙：任务列表 + 筛选 + 逐条查询 + 豆瓣/TMDB 跳转 + 齿轮手动编辑 |
| `web/src/components/buei/BueiDoubanOverrideModal.vue` | 豆瓣 ID / 豆瓣评分 / 不再自动查询的手动编辑弹窗 |
| `web/src/components/buei/BueiDoubanRunLogModal.vue` | 自动查询日志：左任务、右项目明细（名称 + 成功/失败原因） |
| `web/src/components/admin/BueiEmbyLibraryPage.vue` | Emby 媒体库卡片、任务筛选、同步、归档/移回交互 |
| `web/src/api/bueiEmbyLibrary.ts` | buei Emby 媒体库前端 API 类型和请求 |
| `web/src/components/buei/bueiProjectAssoc.ts` | 项目目录浏览的关联文件前缀分组与高亮配色 |
| `web/src/utils/bueiEmbyLibraryTasks.ts` | 前端媒体库与 STRM 任务匹配规则 |
| `internal/mediaorganize/service.go` | 目录整理服务入口 |
| `internal/eventbus/bus.go` | 异步事件总线 |
| `internal/logx/module.go` | 日志模块定义 |
| `pkg/safego/safego.go` | 后台任务 panic 兜底 |
| `web/src/main.ts` | 前端入口 |
| `web/src/router/index.ts` | 前端顶层路由 |
| `web/src/api/client.ts` | 前端 HTTP 封装 |
| `web/src/stores/browser.ts` | 文件浏览状态 |
| `web/vite.config.ts` | 前端构建/代理/输出目录 |
| `.github/workflows/docker-build.yml` | GHCR 自动构建 |
| `Dockerfile` | 前端构建 + Go 构建 + 运行时 |
| `Makefile` | 构建/测试/lint/Docker 快捷命令 |
| `readme_run.md` | 本地运行、GHCR、手动镜像详细说明 |
| `run.sh` | 前后端一键开发启动 |

---

> 如果架构、构建方式或 buei 定制规则发生变化，请同步更新本文件。
> 新增 buei 定制时，优先把实现放进新文件，并在提交信息中说明定制点，方便未来合并上游。
