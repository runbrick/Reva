# 04a–04c 无窗口验收

使用 Viva `app.Driver` 驱动真实界面，测试存储位于临时 `REVA_HOME`。粘贴用例使用回环地址，发送服务以计数替身运行。

| 用例 | 断言 |
| --- | --- |
| `TestImportDraftPasteCancelAndSaveRetryAcrossRestart` | 粘贴后取消回到原稿。再次粘贴并确认，页签增加 1 个，原稿完整保留，发送和保存调用均为 0。面包屑和主修饰键 + S 打开同一保存表单。切换集合、文件夹后表单显示路径。同名校验时保存调用仍为 0。第一次写入失败后保留草稿、名称和路径，第二次成功，重复确认后写入调用总数仍为 2。重开存储，目标文件夹由 1 条变为 2 条，原请求 ID 和内容保持，新请求 ID 与草稿保存后的 ID 一致。 |
| `TestImportDraftSaveRejectsRemovedDestination` | 分别移除打开表单时所选的集合和文件夹。确认时显示重选提示，保存调用为 0。显式选择其他集合后成功保存。 |
| `TestImportDraftCancelFirstCollection` | 空数据目录中取消创建集合。重开存储后集合数为 0，原页签仍保留草稿。 |
| `TestClipboardCurlOpensDraftInCurrentWorkspace` | 剪贴板导入审阅使用中英文和亮暗主题的无窗口布局检查，确认后显示当前工作区作为保存目的地，两处集合的请求数均为 0。 |
| `TestImportSwitchesWorkspaceToImportedCollection` | 整集合导入完成后定位侧边栏中的集合根节点。 |

草稿面包屑和导入审阅覆盖简体中文、英文及亮暗主题。验证环境为 Windows amd64，使用无窗口驱动，原生窗口与 macOS 物理快捷键未实测。

```powershell
go test ./internal/gui -run '^$' -bench '^Benchmark(ImportDialogPaint|CollectionsPanePaint|RequestPanePaint)$' -benchmem -count=1
```

| 基准 | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| CollectionsPanePaint | 272418 | 4121 | 26 |
| ImportDialogPaint/closed | 899531 | 1289 | 17 |
| ImportDialogPaint/open | 2990016 | 100936 | 32 |
| RequestPanePaint | 745851 | 1048 | 16 |
