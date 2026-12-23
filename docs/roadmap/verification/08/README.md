# 08 · 集合运行失败定位与 CLI 复现验证

GUI 和 CLI 测试各自创建临时 Reva 数据目录和回环 HTTP 服务。集合按顺序发送 `POST /orders` 和 `GET /orders/{{orderId}}`。创建请求断言捕获 `orderId` 成功，读取请求断言响应中的 `count` 等于 CSV 当前行的 `expectedCount`。

下表用「迭代 / 全局序号」标记每次执行。

| 数据与选项 | 1 / 1 | 1 / 2 | 2 / 3 | 2 / 4 | 实际发送 | 断言通过 / 失败 | 跳过 / 取消 | CLI 退出码 |
| --- | --- | --- | --- | --- | ---: | --- | --- | ---: |
| 3、2，继续执行 | 201 通过 | 200 失败 | 201 通过 | 200 通过 | 4 | 3 / 1 | 0 / 0 | 1 |
| 3、2，失败即停 | 201 通过 | 200 失败 | 跳过 | 跳过 | 2 | 1 / 1 | 2 / 0 | 1 |
| 2、2 | 201 通过 | 200 通过 | 201 通过 | 200 通过 | 4 | 4 / 0 | 0 / 0 | 0 |

- `TestCollectionRunnerOrderReplay` 通过 Viva `app.Driver` 验证浅色中文和深色英文界面。筛选中的失败行保留迭代 1、全局序号 2 和响应测试阶段。继续执行时，序号 4 更新了读取请求的标签，选择序号 2 会提示详情不可用并打开无响应的请求标签。失败即停时仍可查看序号 2 的响应。两种定位均保留同请求的脏草稿与草稿上的已有响应，且发送次数不变。
- `TestCollectionRunnerCommandBlocksStaleTargets` 在预览打开后删除所选文件夹与环境，验证复制前重新检查并保留原选项。`TestCollectionRunnerOrderReplay` 还检查了路径占位符、两个开关、环境切换后的命令一致性及剪贴板脱敏。
- `TestCLIOrderReplay` 验证相同的逐条状态、断言、发送次数与退出码。JSON 报告继续采用 v1 字段白名单，省略请求名称、ID、正文、令牌、Cookie、URL 与数据文件路径。GUI 与 CLI 的报告耗时独立测量。另将 `reva-run.exe` 编译到临时目录，通过独立构造的参数运行三组数据，实测退出码为 1、1、0。

CLI 命令读取执行时的已保存文件。为复现同样的输入，应使用与运行时一致的集合、环境和数据文件。预览使用 PowerShell（Windows）或 POSIX shell（其他平台），以 `<DATA_DIR>` 和 `<DATA_FILE>` 代替选中的非默认数据目录与数据文件。验证直接构造测试参数调用 CLI，复制操作只写入剪贴板。

## 检查与基准

`gofmt -l .`、`go vet ./...`、`go tool viva vet ./...` 均无输出，`go test ./... -count=1` 通过。

Windows amd64、Intel Core i7-14700，960×600 无窗口重绘。汇总基准包含 10,000 条结果，并启用失败筛选。

| 基准 | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `BenchmarkCollectionRunnerSummaryPaint` | 373151 | 10246 | 109 |
| `BenchmarkCollectionRunnerSetupPaint` | 538124 | 36183 | 30 |

GUI 验证使用无窗口驱动。真实窗口和系统剪贴板的跨应用粘贴仍待验证。
