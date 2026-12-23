# 07a–07c 响应对比验证

在响应状态码、耗时和大小所在的元信息栏点击「固定为基准」。发送下一次请求后点击「对比基准」。在对话框中可替换或清除基准，或点击新增和修改项的「定位」。基准只存于当前标签，关闭标签即释放。历史记录仍可按原方式打开，恢复的响应可作基准，环境显示「未知」。

## 回环订单样例

`TestResponseCompareOrderExample` 在临时存储目录及随机回环端口上运行，使用路线图 09 的创建和读取订单路由。

| 步骤 | 本地响应 | 核对结果 |
| --- | --- | --- |
| 创建订单 | 201 · `{"id":"42"}` | 读取路径使用该订单号 |
| 读取并固定 | 200 · `{"id":"42","count":2}` | 固定时保存响应及发送环境 |
| 第一次重发 | 201 · `{"count":2.0,"id":"42"}` | 状态码变化 1，正文无变化 |
| 第二次重发 | 200 · `{"id":"42","count":3,"note":null}` | 仍和最初读取的响应对比，新增 1、删除 0、修改 1。定位 `/count` 展开并选中 `3` |
| 替换、清除、历史重开 | 最初响应仍可从历史读取 | 替换后正文无变化，清除后可重新固定，另一标签保持独立。四次发送共留四条历史记录 |

样例走过 960 × 600 无窗口驱动的英文亮色与中文暗色界面。边界测试使用完整有效 JSON，覆盖 512 KiB、512 KiB + 1 字节、1 MiB、1 MiB + 1 字节。正文差异最多展示 200 条，汇总计数覆盖全部差异。前缀截断、无效 JSON 和缺失正文保留状态与环境信息，超出 1 MiB 的替换保留原基准。

`TestStudioWorkbenchKeepsControlsAtMinimumWidth` 同时核对窄窗下的状态码、原生正文和历史入口。元信息和操作按钮在空间不足时分行，避免固定按钮挤压状态码。

```powershell
go test ./internal/responsejson ./internal/gui -run 'Test(CompareBodies|LocateDiffValue|ResponseCompare)' -count=1 -v
go test ./internal/gui -run '^$' -bench 'BenchmarkResponse(ComparePaint|Repaint$|FilterPaint)' -benchmem -benchtime=500ms -count=1
```

验证在 Viva 的无窗口驱动中完成。原生窗口的高 DPI、系统输入和窗口管理行为待验证。
