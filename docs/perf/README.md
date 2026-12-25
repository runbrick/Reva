# Reva 工作台性能与回归记录

在 Windows amd64、AMD Ryzen 7 7735H、Go 1.26.3 上对比原版 `0edcf8f` 与 `e193b9f`。分支为 `refactor/performance-ui`。首轮和两轮追加优化的代码分别在 `e9e2be9`、`8dbfa51` 和 `e193b9f`。原始取样和截图在 `f0e3f54`。

## 实测

每个数值取 5 次独立进程的中位数。耗时单位为 ms/op，倍数用原始纳秒值相除。B/op 是单次操作累计分配的字节，allocs/op 是分配次数。

| 场景 | 原版 | 新版 | 耗时下降 | 吞吐倍数 | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|---:|
| 工作区启动与关闭 | 14.177 | 12.954 | 8.6% | 1.09× | 19031691 → 16047922 | 19293 → 16249 |
| 集合工作区重绘 | 1.447 | 0.315 | 78.2% | 4.59× | 2777312 → 4474 | 4046 → 39 |
| 打开请求后重绘 | 3.999 | 1.061 | 73.5% | 3.77× | 5064273 → 4781 | 8051 → 42 |
| 历史筛选 | 3.018 | 0.071 | 97.6% | 42.23× | 6709211 → 26579 | 2215 → 1211 |
| 空启动页重绘 | 0.180 | 0.176 | 2.4% | 1.02× | 518 → 517 | 9 → 9 |
| 5000 行响应重绘 | 0.569 | 0.541 | 4.9% | 1.05× | 1208 → 1208 | 16 → 16 |
| 历史页重绘 | 0.427 | 0.406 | 5.0% | 1.05× | 114840 → 107352 | 22 → 9 |

**存活堆增量**从 5,997,536 B 降到 5,686,256 B，下降 5.19%。先创建并关闭预热窗口，强制 GC 并读取 HeapAlloc，再创建同规格无窗口驱动，重绘 10 次并强制 GC，取差值。该值不含完整进程工作集、GPU、系统字库和所有常驻服务。即使重绘分配量大幅降低，也不能据此声称整机或进程内存下降 70%。

**目标判断**　按吞吐提升 200% 即达到原来 3 倍计算，集合重绘、打开请求后重绘、历史筛选超过目标。其他操作未达到该增幅。工作区启动与关闭未达到耗时下降 90% 的目标。原版启动样本范围 13.82–19.01 ms，新版 12.70–23.94 ms，存在重叠，个别新版数据更慢。未做显著性检验，小幅差异需谨慎解读。

## 测试条件与复现

1. 在该分支仓库根目录执行 `python docs/perf/compare.py`。需要本地保留基线提交。脚本用 Go overlay 从 Git 读取原版生产文件并复用同一份基准，两个版本都先编译，再按 AB、BA、AB、BA、AB 顺序运行。每项参数为 `-test.benchtime=400ms -test.cpu=4 -test.count=1 -test.benchmem`。重跑会覆盖 [原版样本](original.txt) 和 [新版样本](final.txt)。
2. [工作区基准](../../internal/gui/workspace_perf_test.go) 在临时 REVA_HOME 写入 1 个集合、1000 条订单请求。启动包括 store.Open、校验、NewDesktop、创建 1440×900 Viva Driver、首帧与 Close。未清操作系统缓存，不含启动可执行文件、真实 GPU 和窗口管理器。重绘由同尺寸 Resize 触发。打开请求场景选最后一条请求。网络使用 fake，数据服务使用真实磁盘存储。
3. 历史筛选在 200 条各含 8192 字节正文的记录间切换空查询与 items，计时范围为重建列表。历史页重绘沿用仓库的内存服务基准，5000 行响应和空启动页同样使用仓库原有基准。各项工作负载不同，不汇总为全项目加速百分比。
4. 开工时的 [首批基线](before.txt)、[补充的原版请求重绘](before-request.txt)、[首轮抽测](round1.txt) 和 [追加一轮抽测](round2.txt) 单独保留。上表只使用最后交替测试的数据。
5. 设置环境变量 `REVA_ORDER_CAPTURE_DIR` 为已存在目录的绝对路径，执行 `go test ./internal/gui -run '^TestWorkbenchOrderSample$' -count=1`。使用相同订单样本和 1× 比例。截图中的 HTTP 状态、时长与内容是测试样本。

## UI 与交互

后续按用户反馈恢复了请求标签栏的直角背景、顶部色条和全高分隔线，同时恢复原版选中态测试。下方新版截图已更新，性能表仍记录上述提交的测试结果。

[交互对比](compare.html) 支持切换 11 组原版与新版截图。浅色与深色共用原生控件状态。标题栏弱化版本标签，导航突出当前页面，工作台统一请求和响应模式控件，空响应区保留快捷键并精简中英文提示。未增加图标、动画或依赖。

| 场景 | 原版 | 新版 |
|---|---|---|
| 中文待发送 | [查看](before/regular-idle.png) | [查看](after/regular-idle.png) |
| 发送中 | [查看](before/regular-waiting.png) | [查看](after/regular-waiting.png) |
| 取消 | [查看](before/regular-canceled.png) | [查看](after/regular-canceled.png) |
| 失败 | [查看](before/regular-failure.png) | [查看](after/regular-failure.png) |
| 英文窄屏成功 | [查看](before/narrow-created.png) | [查看](after/narrow-created.png) |
| 窄屏失败 | [查看](before/narrow-failure.png) | [查看](after/narrow-failure.png) |
| 窄屏超时 | [查看](before/narrow-timeout.png) | [查看](after/narrow-timeout.png) |
| 中文深色断言失败 | [查看](before/errors-assertion.png) | [查看](after/errors-assertion.png) |
| 深色超时 | [查看](before/errors-timeout.png) | [查看](after/errors-timeout.png) |
| 英文深色双栏 | [查看](before/wide-horizontal.png) | [查看](after/wide-horizontal.png) |
| 英文深色上下布局 | [查看](before/wide-vertical.png) | [查看](after/wide-vertical.png) |

## 实现与边界

- 磁盘服务成功写入后在锁内更新版本，跨数据目录不重复。集合树、标题栏和历史页复用当前版本，缺少版本能力的服务继续读取列表。环境只读取脱离存储的作用域，面包屑只保留路径元数据。
- 删除节点时回收键，扁平集合复用连续行，嵌套请求计数改为一次遍历。历史详情按选择生成，预览截取前 512 个 Unicode 码点，原文保持完整。历史结果回查避免为每条候选记录创建副本。
- 原版按总数和首条 ID 判断历史是否变化。使用相同 ID 替换 URL，原版回归用例报 `stale entry after same-ID replacement`，新版磁盘服务能正确刷新。没有版本信号的第三方服务仍依赖原有签名。
- 主要覆盖工作台和存储，未重写协议栈、CLI、脚本引擎及所有页面。无窗口测试不能验证实际 GPU、系统输入法、真实多屏 DPI、其他操作系统，也不能证明不存在任何泄漏或回退。

## 回归范围

新增测试如下。

- `TestHistoryReplacementRefreshesSameID` 验证同 ID 历史替换后显示新的 URL。
- `TestHistoryPreviewKeepsCompleteUnicodeCharacters` 验证多字节预览和原文保留。
- `TestWorkspaceFilterAndDeletionReleaseKeys` 验证筛选恢复、连续 30 次替换及删除后的键回收。
- `TestScopeIsolationAndFailedSaveRevision` 验证作用域拷贝、存储隔离及写入失败后的版本。
- `TestWorkspaceHeap` 记录 GC 后存活堆差值，不设机器相关阈值。

首次全仓测试发现 `TestTabsSelectedSurfaceFollowsSelection` 仍要求旧版直角背景和顶部色条。`6ea62c8` 将几何断言更新为圆角背景和底部色条，继续检查切换后的角色、选中态、高度和非活动标签。侧栏方法名偏移 4 px 的改动已撤回，原有两种主题和三档字号的对齐断言未变。

[检查记录](checks.txt) 包含全仓检查、4 个包的竞态检测、GUI 专项竞态检测、重复 10 次的并发与异常测试，以及依赖检查。测试通过仅代表所覆盖场景。未添加任何第三方依赖。

## 变更文件

- `internal/gui/` 下的 `breadcrumb.go`、`collection_workspace.go`、`collections.go`、`env.go`、`history.go`、`request.go`、`response.go`、`settings_datadir.go`、`studio.go`、`tabs.go`、`tabs_test.go`、`theme.go`、`titlebar.go`、`workbench_compact_body.go`、`workspace_cache_test.go`、`workspace_perf_test.go`。
- `internal/i18n/response.go` 与 `internal/service/store/` 下的 `collections.go`、`history.go`、`revision_test.go`、`store.go`。
- `docs/perf/` 下的本报告、截图、复现脚本、交互对比与原始测试记录。无需其他文件配合修改。


## Check output

```text
$ gofmt -l .
exit 0
$ go vet ./...
exit 0
$ go tool viva vet ./...
exit 0
$ go test ./... -count=1
...
ok  	github.com/runbrick/reva/internal/websocket	2.865s
ok  	github.com/runbrick/reva/tools/issuecommands	1.373s
ok  	github.com/runbrick/reva/tools/releaseprep	2.366s
exit 0
```
