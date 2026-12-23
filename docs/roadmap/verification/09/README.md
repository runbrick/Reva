# 09 离线订单示例验收

按[快速入门](../../../../examples/orders/README.zh-CN.md)操作。发布截图标题用「示例数据」标识，
先显示迭代 1 / 全局序号 2 的失败，再显示修正后四项通过。

```sh
go test ./cmd/reva-mock ./cmd/reva-run ./internal/gui -run TestOrdersExample -count=1 -v
```

- `TestOrdersExampleMockCLI` 加载随附的 Mock 配置，验证占用的回环端口会启动失败。
  另选端口后，两条路由返回固定 JSON。取消 Mock 后可重新绑定该端口。
- `TestOrdersExampleCLI` 将随附的原生文件复制到空的临时工作区。分别在空的个人
  `REVA_HOME` 和已有同名、同 ID 集合的 `REVA_HOME` 下运行。记录本次的集合 `orders`、
  请求 `orders-create`、`orders-read` 和 Mock `orders-mock`，只删除临时工作区中的
  文件，并逐文件核对个人集合、环境及草稿数据未变。
- `TestOrdersExampleHeadlessRunner` 用同一原生集合、Mock 和 CSV，通过 Viva 驱动
  文件选择和运行界面。与 CLI 核对下表的位置、HTTP 状态、断言结果和跳过项。

| 数据与选项 | HTTP 请求数 | 断言通过 | 断言失败 | 请求跳过 | CLI 退出码 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 原始 CSV，遇失败继续 | 4 | 3 | 1 | 0 | 1 |
| 原始 CSV，遇到失败时停止 | 2 | 1 | 1 | 2 | 1 |
| 第一条数据从 3 改为 2 | 4 | 4 | 0 | 0 | 0 |

08 可直接复用原始 CSV。继续模式下，全局序号 1–4 的迭代号为 1、1、2、2，
状态依次为通过、失败、通过、通过。失败行的 HTTP 状态为 200，代码为
`assertion_failed`，执行阶段为 `complete`。失败即停模式仍保留序号 3 和 4，
两项均为跳过。测试不比较耗时。CLI 报告的脱敏规则沿用运行器现有约定。

自动化测试使用系统分配的回环端口，无需真实窗口或外网。
