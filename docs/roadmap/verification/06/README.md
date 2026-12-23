# 响应诊断 06a–06c 验收

- [英文浅色](assertions-en-light.png)和[中文深色](assertions-zh-dark.png)来自 Viva 无窗口渲染，尺寸为 1586 × 992。两张图均显示绿色 HTTP 200 状态、独立的断言失败条和原始 JSON 数据。断言结果没有结构化 JSON 路径，所以响应正文不标记字段。
- `TestResponseDiagnosticsAcrossSendsAndTabs` 在同一 POST 标签依次注入超时、401、200 和 204，以另一个标签的通用失败检验状态隔离。401 保留服务端响应和失败计数，认证动作显示已有集合来源。查看测试将 50 个通过项之后的第一项失败置顶，204 提供查看响应头入口。
- `TestResponseDiagnosticsTimeoutTraceNavigation` 覆盖有链路时的一步导航。没有链路的用例打开本请求的超时配置。两个用例均检查导航没有重发 POST。
- `TestResponseDiagnosticsCancelAndResend` 验证停止等待、草稿保留和下一次成功发送清除取消提示。
- `TestResponseTLSErrorRecoveryAndTrustedCA` 和 `TestCertificateDialogTrustsLocalServer` 使用回环 HTTPS 服务验证 TLS 分类、证书设置导航，以及添加受信任 CA 后由用户再次发送。

在 PowerShell 从仓库根目录复现截图。

```powershell
$env:REVA_DIAGNOSTICS_CAPTURE_DIR = (Resolve-Path docs/roadmap/verification/06).Path
go test ./internal/gui -run '^TestResponseDiagnosticsAcrossSendsAndTabs$' -count=1
```
