# 工作台订单样例与发送控件验收

基线图的控件来自 `9a3c308`，采集测试随 `b32135d` 提交。改后图采自 `349254d`。两次使用同一份订单样例、Windows 上的 Viva 0.7.1 无窗口驱动和 1× 渲染。完整帧见 [基线图](baseline/) 和 [改后图](after/)，坐标、状态顺序和调用次数见 [基线日志](baseline.txt) 和 [改后双跑日志](after.txt)。

## 重跑

```powershell
$captureDir = Join-Path ([System.IO.Path]::GetTempPath()) 'reva-order-verification'
New-Item -ItemType Directory -Force $captureDir | Out-Null
$env:REVA_ORDER_CAPTURE_DIR = $captureDir
go test ./internal/gui -run '^TestWorkbenchOrderSample$' -v -count=2
Remove-Item Env:REVA_ORDER_CAPTURE_DIR
```

每例从新建的内存服务和临时数据目录开始。打开商城 API 的「创建订单」，正文从首行开始，共 30 行，初始无选区、未折叠。侧栏设为 264 px，960 px 宽时当前分栏约束将它限制为 263 px。左右分栏比例为 1:1。响应完全由内存服务返回，82 ms 是样例值。

## 尺寸和状态

| 配置 | 输入区高度 | 完整行号 | URL 输入宽度，基线 → 改后 | 主按钮宽度，基线 → 改后 |
| --- | ---: | --- | ---: | ---: |
| 960×600，英文亮色，大字号，正文 16 px | 187 px | 1–7 | 352 → 352 px | 88 → 88 px |
| 960×600，中文暗色，默认字号，正文 14 px | 225 px | 1–10 | 315 → 352 px | 125 → 88 px |
| 1280×800，中文亮色，默认字号，正文 14 px | 457 px | 1–21 | 634 → 671 px | 125 → 88 px |
| 1440×900，英文暗色，默认字号，正文 14 px，左右 | 557 px | 1–25 | 835 → 831 px | 84 → 88 px |
| 1440×900，同上，上下 | 200 px | 1–8 | 835 → 831 px | 84 → 88 px |

表中输入区按可访问编辑控件边界测量，行数只统计完整出现在编辑区的行。两版编辑区高度和完整行数相同。路线图旧图的大字号窄窗高度为约 187 px，本次基线复测同为 187 px。旧版截图保留在 [原路线图素材目录](../../)。

在 1280×800 中文亮色中，基线的发送与取消分别为 125 px 和 80 px。改后三态的主按钮均从 (1147, 126) 开始，尺寸为 88×38 px。箭头位于 (1236, 126)，尺寸为 28×38 px。[改前发送](baseline/regular-idle.png)、[改后发送](after/regular-idle.png)、[改后等待](after/regular-waiting.png)、[改后取消恢复](after/regular-canceled.png)。

每组固定顺序为等待后取消、201 成功、200 但断言失败、超时，累计调用次数依次为 1、2、3、4。中文版可同时看到 HTTP 200 和「0/1 通过」。超时显示错误面板，仍能用 Tab 聚焦发送选项。[断言失败](after/errors-assertion.png)、[超时](after/errors-timeout.png)。

1440×900 下从设置切到上下分栏再切回，核对草稿、响应和保存的分栏设置。两个方向都能定位格式化、折叠块、查找、发送选项。[左右分栏](after/wide-horizontal.png)、[上下分栏](after/wide-vertical.png)。

键盘和菜单另外验证 Tab、Shift+Tab、Enter、Esc、保存、剪贴板导入、发送并下载、无效 GraphQL 变量、等待期间的发送快捷键及取消重试。取消后晚到的响应保留在旧任务，界面只采用重试结果。真实窗口的系统字体、高分屏、输入法和原生文件对话框未验证。

## 既有测试的兼容调整

`studio_test.go` 的 `TestLegacyAppearanceLoadsInStudio` 与 `titlebar_test.go` 的 `TestRailNavigationShowsPages` 按绘制文本匹配旧双语名称。合入时将它们的绘制文本预期改用 `Request.SendCaption`。如需检查辅助技术读取的主按钮名称，可在命中树中按 `Request.SendAccessible` 查找。相关文件属于其他工作范围。
