# 标签 / 发布 / 软件包 功能说明

本次更新补齐了 GitLab 仓库的三个「版本与制品」入口：**标签（Tags）**、**发布（Releases）**、**软件包（Package Registry）**，并同步开放了对应的 MCP 工具。

在此之前，插件只能浏览代码、提交、分支、MR、流水线与 Issue；标签数量虽然显示在项目信息栏，但点不进去，也没有发布与包仓库的任何入口。

---

## 1. 标签（Tags）

侧栏新增「标签」入口，对齐 GitLab 网页的标签页。

### 列表

- 标签名（等宽字体）+ 复制按钮
- 提交短 SHA（可点进提交详情）+ 提交标题 + 相对时间
- 附注标签的说明以独立区块展示（轻量标签不显示）
- 受保护标签显示徽章

### 筛选与排序

| 能力 | 说明 |
|---|---|
| 名称筛选 | 服务端 `search`，输入防抖 250ms |
| 排序字段 | 更新日期 / 名称 / 版本 |
| 排序方向 | 升序 / 降序 |

筛选与排序都写进路由，返回列表时条件不丢。

### 新建标签

弹窗形式，字段与 GitLab 网页一致：

- **标签名称**
- **创建自**：复用已有的 `GitRefSelect` 分支下拉（可搜索），也接受标签名或提交 SHA
- **消息**：留空创建轻量标签，填写则创建附注标签

### 删除标签

二次确认弹窗，提示不可撤销。

### 下载源码

`GET /projects/:id/repository/archive.zip?sha=<tag>`，单次上限 **5 MiB**（base64 后不超 SDK 的 8 MiB JSON 限制）。超限时提示改用 GitLab 网页。

---

## 2. 发布（Releases）

侧栏新增「发布」入口，位于「标签」下方。

### 列表

- 发布标题 + 标签徽章 + 「即将发布」徽章
- 作者、发布时间、提交短 SHA（可点进提交详情）
- 发布说明以 Markdown 渲染

### 筛选与排序

| 能力 | 说明 |
|---|---|
| 关键字筛选 | 标签名或发布标题 |
| 排序字段 | 发布日期 / 创建日期 |
| 排序方向 | 升序 / 降序 |

### 创建 / 编辑 / 删除

- **创建**：从标签页的「创建发布」按钮进入，预填标签名与标签说明
- **编辑**：改发布标题与说明
- **删除**：二次确认，**标签本身保留**

---

## 3. 软件包（Package Registry）

侧栏新增「软件包」入口，覆盖 GitLab 的包仓库。

### 列表

- scope（`@jinyi/`）+ 包名 + 版本 + 类型徽章 + dist-tag 徽章
- 完整包名、创建时间、最近下载时间

### 筛选

| 能力 | 说明 |
|---|---|
| 包类型 | 全部 / npm / Maven / NuGet / PyPI / Composer / Conan / Generic / Go / Helm / RPM / Debian |
| 关键字 | 包名或版本 |

### 包内文件

点「文件」打开弹窗，列出文件名、大小、SHA1 前 12 位，并支持逐个下载（上限 5 MiB）。

### npm 辅助

- **复制安装命令**：`npm install @scope/pkg@1.0.0 --registry=<项目级 registry>`
- **复制 .npmrc**：生成 `registry=...` 与 `@scope:registry=...` 片段

### 删除包

二次确认，删除单个包版本。

---

## 4. MCP 工具

按 DBX 外部 MCP 的严格契约，工具在 `manifest.json` 中显式登记后才会对外暴露。本次新增 **10 个工具**，工具总数 35 → **45**，工具集 4 → **6**。

### 新增工具集

| 工具集 | 工具数 | 级别 |
|---|---|---|
| Tags and releases | 7 | read / write |
| Package registry | 3 | read / write |

### 只读工具（只读连接下同样可见）

| 工具 | 说明 |
|---|---|
| `gitlab_list_tags` | 标签列表，支持 `search` / `orderBy`（updated、name、version）/ `sort` |
| `gitlab_list_releases` | 发布列表，支持 `search` / `orderBy`（released_at、created_at）/ `sort` |
| `gitlab_list_packages` | 包列表，支持 `packageType` / `packageName` / `search` |
| `gitlab_get_package_files` | 包内文件清单 |

### 写工具（只读连接下隐藏且拒绝执行）

| 工具 | 说明 |
|---|---|
| `gitlab_create_tag` | 从分支 / 标签 / SHA 建标签，`message` 非空即附注标签 |
| `gitlab_delete_tag` | 删除标签 |
| `gitlab_create_release` | 为已有标签建发布 |
| `gitlab_update_release` | 改发布标题 / 说明（两者都没传会报错） |
| `gitlab_delete_release` | 删除发布（标签保留） |
| `gitlab_delete_package` | 删除包版本 |

写工具沿用与 MR / CI 写操作相同的 `writeTools` 闸门：只读连接下既不暴露也不执行。

---

## 5. 顺带修复

### 外链在沙箱里全部失效

插件 UI 跑在 `sandbox="allow-scripts"` 的 iframe 里，**没有 `allow-popups` 也没有 `allow-downloads`**，所以 `<a target="_blank">` 与 `<a download>` 都会被浏览器拦截（控制台可见 `Blocked opening ... allow-popups permission is not set`）。

处理方式：

- **下载** → 走宿主 `fileTransfer.beginSave`（桌面端原生保存对话框，网页端回退为浏览器下载）；宿主无此能力时自动复制下载链接并提示
- **打开标签 / 发布** → 改为「复制链接」（沙箱内无法新开窗口，`openUrl` 又需要在 manifest 里写死 origin，不适用于任意 GitLab 实例）

### 包文件名百分号编码

GitLab 包文件的 `Content-Disposition` 里文件名是百分号编码的（`%40jinyi%2Fxxx.tgz`），直接落盘会得到乱码文件名。已在 `parseContentDispositionFilename` 里加 `url.PathUnescape`。

---

## 6. 验证

| 检查 | 结果 |
|---|---|
| `go build ./...` / `go vet ./...` | 通过 |
| `go test ./...` | 通过 |
| `pnpm typecheck` | 通过 |
| `pnpm test` | 29 文件 / 331 用例通过 |
| `pnpm build` | 通过 |
| `node scripts/check-mcp-tools.mjs` | `ok: 45 tools (read 21 / write 23 / full 1) across 6 toolsets` |
| DBX Dev Host 手工验证 | 标签列表 / 新建 / 删除、发布列表 / 创建 / 编辑 / 删除、包列表 / 文件弹窗 / 下载 / 安装命令、MCP 工具发现与调用均正常 |

> `go test -race` 需要 cgo 与 gcc，本地 Windows 环境未安装，由 CI 的 ubuntu runner 覆盖。

---

## 7. 未实现

- **包上传**：npm publish / Maven deploy 等需要各生态专用协议，不是简单 REST，建议单独排期
- **分支保护**、**制品目录树浏览**：仍待排期
