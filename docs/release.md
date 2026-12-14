# 发布 Reva

一次发布以版本 tag 为准。tag 指向的提交同时包含版本号更新和 `docs/releases/<version>.md` 发布说明，tag 正文也携带同一份说明。推送 `v<version>` 后，`.github/workflows/release.yml` 会校验版本号与 `docs/releases/<version>.md`，构建并验证各平台安装包，随后以该文件作为 GitHub Release 正文发布；应用内升级弹窗会直接展示这份更新说明。

## 发布步骤

```sh
# 1. 编写 docs/releases/<version>.md，然后执行预检并更新 viva.toml 与 internal/update/update.go：
go run ./tools/releaseprep -version 0.22.0

# 2. 提交版本变更与发布说明，并用同一份说明创建带注释的 tag（--cleanup=verbatim 保留 "## " 标题）：
git add viva.toml internal/update/update.go docs/releases/0.22.0.md
git commit -m "chore(release): 0.22.0"
git push origin main
git tag -a --cleanup=verbatim v0.22.0 -F docs/releases/0.22.0.md
git push origin refs/tags/v0.22.0
```

`tools/releaseprep` 会检查：

- 当前在干净的 `main` 分支（仅允许本次新建/修改的 `docs/releases/<version>.md` 和可选 `docs/releases/<version>.en.md`），且 `HEAD` 与 `origin/main` 一致；
- `viva.toml` 与 `internal/update/update.go` 当前版本号一致，目标版本大于最近一次正式发布版本；
- 目标 tag 在本地与远端均不存在；
- `docs/releases/<version>.md` 已编写且非空；
- 当前 `HEAD` 对应的 `ci.yml` 工作流已通过（可通过 `-allow-ci-pending` 放行排队或运行中的任务，但失败始终拦截）。

`tools/releaseprep` 不会自动 commit、tag 或 push，可通过 `-dry-run` 仅运行检查而不修改文件。

## 发布说明格式（`docs/releases/<version>.md`）

`docs/releases/<version>.md` 同时用于 GitHub Release 正文与应用内更新弹窗的新功能描述。编写时面向升级用户，使用中文，按以下结构组织：

- 使用 `## 新功能`、`## 改进`、`## 修复` 分节（没有变更的节可以省略）；
- 每条以 `- ` 开头，用一句简洁的话说明用户能做什么或修复了什么，不加粗前缀；
- 末尾附 `## 安装` 平台与安装包对照表；
- 可选编写 `docs/releases/<version>.en.md` 保存英文版本说明。

示例：

```markdown
## 新功能

- 支持导入 Reqable 原生集合与 Postman 导出的集合文件。
- 响应面板新增「请求链路」标签页，可查看变量展开后的实际 URL、每跳重定向与发送的请求头。

## 改进

- 代码编辑器支持双击选中单词与三击选中整行。

## 修复

- 删除集合时自动关闭该集合下已打开的所有标签页。

## 安装

| 平台 | 包 |
|---|---|
| macOS (Apple Silicon) | `reva-0.22.0-darwin-arm64.dmg` |
| macOS (Intel) | `reva-0.22.0-darwin-amd64.dmg` |
| Windows (x64) | `reva-0.22.0-windows-amd64-setup.exe` |
| Linux (x64) | `reva-0.22.0-linux-amd64.deb` |
```
