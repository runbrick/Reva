# Reva 性能与界面验收

分支 `refactor/performance-architecture-ui`。原版 `43bff39`，交付代码 `c1d6c3c`。原版截图与首次测量分别保存在 `4decd03`、`4b87fe7`。本次覆盖桌面客户端与共用的存储、格式化、脚本、代理、日志模块。协议栈、CLI、持久化格式、应用外壳和公共服务接口保持原有设计。

[15 组截图滑动对比](compare.html) · [原版数据](before.txt) · [新版数据](after.txt) · [全仓检查](checks.txt) · [压力与竞态检测](stress.txt)

## 挑战目标

- **内存降低 70% 未达到。** 首帧工作集增加 1.67%，私有提交量增加 3.16%。脚本引擎延迟编译让初始 Go 堆降低 24.70%，首次运行脚本仍需支付编译成本。
- **启动与加载耗时降低 90% 未达到。** 新进程至无窗口首帧耗时中位数下降 7.54%。原版范围 101.30–112.57 ms，新版 96.28–125.16 ms，区间重叠。单独打开和校验存储耗时上升 5.4%。
- **按吞吐提升 200% 即 3 倍计算，14 项操作中 5 项达标。** 集合树刷新、历史筛选、网络日志重绘、两种满载写入达到目标。空启动页、5000 行响应、历史页和工作区的重绘均有不同程度的变慢。没有用局部加速倍数推算整机或全项目提升。

## 同条件实测

每版 5 个独立进程，按 AB、BA、AB、BA、AB 顺序交替。各列单独取中位数。变化为新版相对原版，负数表示减少。倍数以未舍入的原版耗时除以新版耗时。小幅差异受调度、文件缓存及系统负载影响，未做显著性检验。

| 指标 | 原版 | 新版 | 变化 |
|---|---:|---:|---:|
| 新进程至首帧 | 109.468 ms | 101.216 ms | −7.54% |
| 首帧 Windows 工作集 | 38,170,624 B | 38,809,600 B | +1.67% |
| 首帧 Windows 私有提交量 | 71,438,336 B | 73,695,232 B | +3.16% |
| 初始 GC 后 Go 堆 | 1,163,936 B | 876,488 B | −24.70% |
| 预热后工作区存活堆增量 | 5,514,096 B | 5,678,120 B | +2.97% |
| 去符号桌面程序（各构建一次） | 35,232,256 B | 35,299,840 B | +0.19% |

下面时间单位为 **µs/op**。B/op 代表每次操作累计分配的字节，allocs/op 代表分配次数。Go 基准按整数字节与次数报告，显示 0 的结果可能包含摊销不足 1 的分配。

| 操作 | 原版 | 新版 | 耗时变化 | 吞吐倍数 | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|---:|
| 工作区首帧与关闭 | 11,870.667 | 11,486.370 | -3.2% | 1.03× | 15,876,541 → 15,518,618 | 8,275 → 7,280 |
| 磁盘加载、校验 | 6,070.913 | 6,399.286 | +5.4% | 0.95× | 3,134,824 → 3,135,926 | 5,056 → 5,057 |
| 集合树刷新 | 243.973 | 25.084 | -89.7% | 9.73× | 693,348 → 75 | 1,002 → 1 |
| 集合工作区重绘 | 366.944 | 375.674 | +2.4% | 0.98× | 4,474 → 4,474 | 39 → 39 |
| 打开请求后重绘 | 702.316 | 710.515 | +1.2% | 0.99× | 4,773 → 4,773 | 42 → 42 |
| 历史筛选 | 72.822 | 2.711 | -96.3% | 26.86× | 26,580 → 0 | 1,211 → 0 |
| 历史页重绘 | 456.194 | 470.594 | +3.2% | 0.97× | 107,352 → 107,352 | 9 → 9 |
| 网络日志重绘 | 2,240.365 | 352.491 | -84.3% | 6.36× | 429,601 → 856 | 3,019 → 8 |
| 抓包页重绘 | 658.366 | 368.241 | -44.1% | 1.79× | 120,560 → 424 | 310 → 9 |
| JSON 首次美化与编辑器初始化 | 7,555.756 | 3,894.283 | -48.5% | 1.94× | 16,615,075 → 6,321,441 | 65,207 → 242 |
| 5000 行响应重绘 | 172.953 | 182.047 | +5.3% | 0.95× | 0 → 0 | 0 → 0 |
| 空启动页重绘 | 239.722 | 254.601 | +6.2% | 0.94× | 521 → 521 | 9 → 9 |
| 网络日志满载追加 | 36.425 | 0.175 | -99.5% | 207.67× | 123,249 → 128 | 4 → 2 |
| 抓包满载追加 | 3.256 | 0.139 | -95.7% | 23.37× | 0 → 128 | 0 → 2 |

### 测试条件与复现

- Windows amd64，Intel Core i7-14700，Go 1.27.3，Viva v0.7.1，GOMAXPROCS=4，CGO_ENABLED=0。每项基准使用 `-test.cpu=4 -test.benchmem -test.benchtime=400ms -test.count=1`。在仓库根目录执行 `python docs/perf/next/compare.py` 会重写两份原始数据。执行 `python docs/perf/next/summary.py` 可单独重算中位数。需要 Python 3.11+、Git 和本地原版提交。
- 脚本在临时目录解压原版 Git 归档，只复制同一组测试探针。每版都先编译再测量。启动探针各预热一次，使用相同磁盘夹具，测量创建 GUI 测试进程到 Viva Driver 首帧完成并发出标记的时间，包含测试运行时和进程通信。子进程停在标记处，由 Windows GetProcessMemoryInfo 读取工作集与私有提交量。未清系统缓存，未启动真实桌面窗口，未度量 GPU、真实应用冷启动或长期驻留峰值。
- 初始堆在独立基准进程执行首个测试时强制 GC 后读取。工作区存活堆增量沿用原版用例，在预热关闭后与新工作区重绘 10 次后分别 GC，再取 HeapAlloc 差值。两者测量时点不同。
- 工作区使用临时 REVA_HOME、真实 JSON 存储和模拟网络，1 个集合含 1000 条订单请求。工作区首帧与关闭包含 store.Open、NewDesktop、1440×900 Driver 与 Close。集合刷新强制重新读取同一树的描述，内容未变。请求重绘打开最后一条。历史基准在 200 条各含 8192 字节正文的记录上切换空查询与 items。历史页重绘使用原有内存服务。
- 日志和抓包页在 1440×900 下用 500 条事件，先确认最新记录可见再重绘。满载写入预填 500 条，使用固定 ID 和时间，每条各有一个请求头与响应头，未计网络往返。抓包写入为隔离调用方数据增加了 128 B/op。JSON 首次展示为 5000 个对象的数组，计时包括美化、语法分析与代码视图初始化。5000 行重绘沿用原有独立响应面板基准。
- [首次记录](baseline.txt)、[补充基线](baseline-extra.txt)、[首轮](round1.txt)、[第二轮](round2.txt)、[第三轮前抽测](pre-round3.txt) 供排查，未混入最终对照。

## 三轮变更

1. `422afa3`。网络日志和抓包共用有界环形缓冲区，快照隔离可变字段。停止代理时关闭已接管的 CONNECT 连接与空闲连接。两套脚本引擎按首次使用分别编译内置 API。两者仍有独立调用方，未删除依赖。
2. `f643f58`。集合导航改读不可变树的只读描述，单项读取只复制对应请求。历史按快照建立摘要与日期分组，筛选复用指针，切换目录释放索引。同 ID 替换时更新详情。调整浅色和深色主题、导航焦点、搜索提示、请求工具栏与响应状态。
3. `c1d6c3c`。网络日志和抓包改用 Viva 虚拟列表，支持查看第 100 条以后的记录。按可见模式生成语法标记与预览，JSON 多行复用分块存储。全仓回归发现主题测试固定了 4、6、2 像素的圆角，已恢复这些规格，未修改原有断言。无新增图标或项目依赖。

## 视觉对照

截图使用相同 Viva 无窗口渲染器、1× 比例和固定夹具。HTTP 内容、状态和时长为测试样本。设置 REVA_ORDER_CAPTURE_DIR 和 REVA_THEME_CAPTURE_DIR 指向同一个已存在的绝对目录，运行 `go test ./internal/gui -run '^(TestWorkbenchOrderSample|TestStudioHeadlessCapture)$' -cpu 4 -count=1`。15 组原图尺寸均成对一致，包括中英文、错误、取消、发送中、宽窄布局、设置与环境页。尚未验证真实 GPU、输入法、多屏 DPI 或其他操作系统。

| 场景 | 原版 | 新版 |
|---|---|---|
| 中文工作台 | [原图](before/regular-idle.png) | [原图](after/regular-idle.png) |
| 英文深色双栏 | [原图](before/wide-horizontal.png) | [原图](after/wide-horizontal.png) |
| 窄屏深色 | [原图](before/studio-compact.png) | [原图](after/studio-compact.png) |
| 环境管理 | [原图](before/studio-environments.png) | [原图](after/studio-environments.png) |
| 外观设置 | [原图](before/studio-settings.png) | [原图](after/studio-settings.png) |

## 回归与边界

[原版失败记录](reproduced.txt) 覆盖两个模块的请求头快照污染和停止后 CONNECT 隧道未关闭。修复后测试通过。10 轮压力和异常回归包含每轮 8 个并发写入者产生 40,000 次写入、读写交错、环形覆盖、清空复用、活动隧道关闭、并发持久化、损坏文件、无效输入、取消和超时。

新增用例包括两处 `TestBufferSnapshotIsolation`、`TestStopClosesActiveTunnel`、`TestWrapClearAndReuse`、`TestConcurrentReadersAndWriters`、`TestOutlineAndRequestIsolation`、`TestHistoryUnversionedSnapshotAndFilters`、`TestTrafficListOldestSelectionAndNewArrival`、`TestResponseSyntaxFollowsVisibleMode`、`TestTokenLinesHaveIndependentCapacity`。测量探针为 `TestInitialHeap`、`TestSeedLaunchFixture`、`TestWorkspaceProcess`，后两项仅由对比脚本显式启用。

竞态检测使用临时 WinLibs GCC 16.2.0，CGO_ENABLED=1。6 个包和 6 个 GUI 专项通过。脚本包完整竞态检查中 `TestOfflineLibraries/sm` 超出原有 2 秒预算。用原版脚本文件覆盖复现同一超时，其余脚本竞态测试通过。未改动脚本超时或跳过常规回归，无法据此保证所有场景零回退或没有任何泄漏。

## 最终检查

45 个包含测试的包全部通过。其余包无测试文件。Go 模块整理检查没有差异。项目未提供 TASK.md 或单独的文件归属清单，按全项目任务处理，未修改应用外壳、模型、服务接口或测试驱动。无需协调修改其他文件。

```text
Windows amd64, go version go1.27.3 windows/amd64
$ gofmt -l .
exit 0
$ go vet ./...
exit 0
$ go tool viva vet ./...
exit 0
$ go mod tidy -diff
exit 0
$ go test ./... -count=1
...
ok  	github.com/runbrick/reva/internal/websocket	3.710s
ok  	github.com/runbrick/reva/tools/issuecommands	0.043s
ok  	github.com/runbrick/reva/tools/releaseprep	0.040s
exit 0
```

### 代码与测试文件

- [internal/capture/buffer_perf_test.go](../../../internal/capture/buffer_perf_test.go)
- [internal/capture/buffer_test.go](../../../internal/capture/buffer_test.go)
- [internal/capture/proxy.go](../../../internal/capture/proxy.go)
- [internal/capture/stop_test.go](../../../internal/capture/stop_test.go)
- [internal/format/token_storage_test.go](../../../internal/format/token_storage_test.go)
- [internal/format/tokens.go](../../../internal/format/tokens.go)
- [internal/gui/capture.go](../../../internal/gui/capture.go)
- [internal/gui/collection_workspace.go](../../../internal/gui/collection_workspace.go)
- [internal/gui/collections.go](../../../internal/gui/collections.go)
- [internal/gui/history.go](../../../internal/gui/history.go)
- [internal/gui/history_snapshot_test.go](../../../internal/gui/history_snapshot_test.go)
- [internal/gui/netlog.go](../../../internal/gui/netlog.go)
- [internal/gui/network_perf_test.go](../../../internal/gui/network_perf_test.go)
- [internal/gui/response.go](../../../internal/gui/response.go)
- [internal/gui/search.go](../../../internal/gui/search.go)
- [internal/gui/settings_datadir.go](../../../internal/gui/settings_datadir.go)
- [internal/gui/studio.go](../../../internal/gui/studio.go)
- [internal/gui/theme.go](../../../internal/gui/theme.go)
- [internal/gui/themes/studio.go](../../../internal/gui/themes/studio.go)
- [internal/gui/traffic.go](../../../internal/gui/traffic.go)
- [internal/gui/traffic_test.go](../../../internal/gui/traffic_test.go)
- [internal/gui/workbench_compact_body.go](../../../internal/gui/workbench_compact_body.go)
- [internal/gui/workspace_load_test.go](../../../internal/gui/workspace_load_test.go)
- [internal/i18n/search.go](../../../internal/i18n/search.go)
- [internal/mockserver/script.go](../../../internal/mockserver/script.go)
- [internal/netlog/buffer_perf_test.go](../../../internal/netlog/buffer_perf_test.go)
- [internal/netlog/buffer_test.go](../../../internal/netlog/buffer_test.go)
- [internal/netlog/log.go](../../../internal/netlog/log.go)
- [internal/recent/buffer.go](../../../internal/recent/buffer.go)
- [internal/recent/buffer_test.go](../../../internal/recent/buffer_test.go)
- [internal/script/script.go](../../../internal/script/script.go)
- [internal/service/outline/tree.go](../../../internal/service/outline/tree.go)
- [internal/service/store/collections.go](../../../internal/service/store/collections.go)
- [internal/service/store/history.go](../../../internal/service/store/history.go)
- [internal/service/store/outline_test.go](../../../internal/service/store/outline_test.go)

其余交付内容均位于本目录，包括 30 张截图、交互对比、采样和统计脚本、基线与分轮记录、全仓检查和专项日志。
