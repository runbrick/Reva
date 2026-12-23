# 离线订单示例快速入门

[English](README.md) | 简体中文

此示例按需运行，使用虚构订单。创建订单返回 HTTP 201 和 `{"id":"42"}`，读取订单返回
HTTP 200 和 `{"id":"42","count":2}`。CSV 第一行故意填入预期数量 3。请在仓库根目录执行
命令，预先准备好 Go 工具链和项目依赖。示例请求只访问 IPv4 回环地址。如果希望桌面会话
完全离线，请在启动前断开外网连接，因为桌面端启动时可能检查更新。

## 1. 复制示例并启动 Mock

在终端 A 创建新的临时目录，复制 `reva-data` 和 `rows.csv`，编译两个 CLI，然后启动 Mock。
记下打印的绝对路径，供终端 B 和清理使用。此次创建的集合 ID 为 `orders`，请求 ID 为
`orders-create` 和 `orders-read`，Mock ID 为 `orders-mock`。日常工作区中已有同名
或同 ID 的集合也可以照常使用。

**PowerShell**

```powershell
$demo = Join-Path ([IO.Path]::GetTempPath()) ("reva-orders-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $demo -ErrorAction Stop | Out-Null
Copy-Item -LiteralPath examples/orders/reva-data -Destination $demo -Recurse -ErrorAction Stop
Copy-Item -LiteralPath examples/orders/rows.csv -Destination $demo -ErrorAction Stop
$demo
go build -o "$demo/reva-mock.exe" ./cmd/reva-mock
go build -o "$demo/reva-run.exe" ./cmd/reva-run
& "$demo/reva-mock.exe" --data-dir "$demo/reva-data" --server orders-mock
```

**macOS 或 Linux**

```sh
demo=$(mktemp -d "${TMPDIR:-/tmp}/reva-orders.XXXXXXXX")
cp -R examples/orders/reva-data "$demo/"
cp examples/orders/rows.csv "$demo/"
printf '%s\n' "$demo"
go build -o "$demo/reva-mock" ./cmd/reva-mock
go build -o "$demo/reva-run" ./cmd/reva-run
"$demo/reva-mock" --data-dir "$demo/reva-data" --server orders-mock
```

终端 A 显示 `serving ... on http://127.0.0.1:18080` 后再运行集合。端口被占用时，
给 Mock 启动命令加上 `--port 18081`，也可用 `--port 0` 让系统分配端口。随后仅修改
临时目录里 `reva-data/collections/orders.json` 的 `baseUrl`，填入 Mock 打印的 URL。
请先修改再打开桌面端，或关闭示例窗口后再修改。如果终端设置了 `REVA_MOCK_API_KEY`，
请在启动 Mock 前清除该终端中的值。示例请求无需访问密钥。

## 2. 运行并定位失败

在终端 B 将 PowerShell 的 `$demo` 或 Shell 的 `demo` 设置为终端 A 打印的绝对路径。

```powershell
& "$demo/reva-run.exe" --data-dir "$demo/reva-data" --collection orders --data-file "$demo/rows.csv"
```

```sh
"$demo/reva-run" --data-dir "$demo/reva-data" --collection orders --data-file "$demo/rows.csv"
```

CLI 退出码为 1，报告中 3 项断言通过、1 项失败。查看迭代 1、全局序号 2，HTTP 状态为
200，结果代码为 `assertion_failed`，断言已执行完毕，所以报告阶段为 `complete`。
全局序号 4 是迭代 2 的同一个读取
请求，断言通过。追加 `--stop-on-failure` 再跑一次，可看到 1 项通过、1 项失败、2 个
请求跳过，报告仍保留原迭代号和序号。

如需用桌面端运行，将本次进程的 `REVA_HOME` 指向临时目录中的 `reva-data`。
PowerShell 用户可在新开的 `powershell -NoProfile` 会话中运行以下命令，用完后退出该会话。

```powershell
$demo = '在此粘贴终端 A 打印的绝对路径'
$env:REVA_HOME = Join-Path $demo 'reva-data'
go run ./cmd/reva
```

```sh
REVA_HOME="$demo/reva-data" go run ./cmd/reva
```

在**集合**中打开
**Orders (sample data)** → **运行集合**。选择整个集合及**不使用环境**，载入临时
`rows.csv`，取消勾选**遇到失败时停止**，再点击**开始运行**。在结果表对照迭代 1
的全局序号 2 与迭代 2 的全局序号 4。若版本提供**只看失败**，可启用它来定位失败行。
若首轮响应详情已不可用，可查看运行记录中的 HTTP 状态和断言结果。勾选**遇到失败时停止**
再跑一次，并与 CLI 核对跳过位置。

集合已内置以下脚本。创建订单的测试捕获响应中的订单号，供当前迭代的下一条请求使用。

```js
pm.test("Capture order ID", () => {
  pm.expect(pm.response.captureJSON("/id", "orderId")).to.equal(true)
})
```

读取订单的测试将 Mock 返回的数量与当前 CSV 行比较。

```js
pm.test("Order count", () => {
  const expected = Number(pm.iterationData.get("expectedCount"))
  pm.expect(pm.response.json().count).to.equal(expected)
})
```

## 3. 修正、停止和清理

把临时 `rows.csv` 第一条数据的 3 改为 2，再运行一次。此时 4 项断言通过、无跳过项，
CLI 退出码为 0。保留仓库里的原始 CSV，以便下次重现失败。用于发布的截图应标注**示例数据**，
按先失败、后修正的顺序展示。

在终端 A 按 **Ctrl+C** 停止 Mock 并释放端口。如果打开了示例 Reva 窗口，请关闭窗口。
删除第 1 步打印的那个临时目录即可清理本次创建的示例文件、可执行文件和桌面运行数据。
日常 Reva 工作区和仓库中的示例可继续使用。
