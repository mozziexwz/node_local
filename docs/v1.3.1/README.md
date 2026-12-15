# v1.3.1 执行引擎同步与验收

2026-12-16。上游为 [网站 v2.22.3](https://github.com/mozziexwz/node/tree/v2.22.3) 的 `e655cae8cc2f`。本次不改变本地数据格式。程序版本由标签构建注入。

## 同步与本机检查

- 排除网站执行机的健康上报和自升级文件及测试，纳入已发布探针的 Python 夹具。同步器测试覆盖过期夹具识别及本地文件保留。
- Windows 下 `go run ./scripts/syncnode -check -source ../MSBOOST.DE` 比对 47 个文件通过。执行版 DD 脚本与清单摘要一致，两个 curl 调用已移除跳过证书校验的参数。原始上游副本保留。
- `go vet ./...`、`go test -count=1 ./...`、前端 `npm run build` 和第三方声明生成通过。检查内嵌重装脚本的测试忽略独立注释和仅供查阅的上游副本。
- Windows 测试不能代替 Linux 的 shell 和 Python 用例。Linux 引擎、竞态检测、同步校验以及 Windows 桌面打包结果见[发布工作流](https://github.com/mozziexwz/node_local/actions)。

## 实机检查

使用临时命令行调用网站和本地版的实际执行引擎，未通过生产控制台或桌面窗口操作。测试服务器初始为 Debian 13、KVM。未提交服务器地址、密码、配置或临时工具。

1. 核对网站执行器及安装脚本与 v2.22.3 一致后全新部署。节点自测通过，探针处于运行状态，摘要以 `ce15a2fe` 开头，`TasksMax=16`。本地版预览识别 8 项，按预览摘要卸载，再次预览为空。
2. 清理旧测试中转后，使用另一台服务器的节点配置创建自备中转。确认同一端口同时监听 TCP 和 UDP。按中转范围全部卸载后，两个监听、服务单元及预览项均为零，未发现对应防火墙残留。测试机未启用 UFW 或 firewalld，未在实机覆盖它们的规则删除。
3. 在已确认可清空的服务器上保留 SSH 端口和密码执行 DD。准备阶段成功，提交重启后按预期断线，结果为 `executed/submitted`。该结果只代表提交成功。重启后等待超过 15 分钟，从两个网络位置核对新的 ED25519 主机指纹，再通过原端口登录。实测系统为 Debian 12.15，SSH 正常，systemd 报告 `running`，旧节点和中转目录已清空。

## 发布核验

[标签 v1.3.1](https://github.com/mozziexwz/node_local/releases/tag/v1.3.1) 对应 `f198597`，于 2026-12-16（北京时间）公开发布。[主分支检查](https://github.com/mozziexwz/node_local/actions/runs/49668634279) 和 [标签构建](https://github.com/mozziexwz/node_local/actions/runs/49669266196) 均通过。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `MSBOOST-Local-v1.3.1-win-x64.zip` | 5,564,540 | `4ef099cfb73c72d89956a4fe59fc7f6179aa6f803410cd18380cec7294d41e15` |
| `MSBOOST-Local-v1.3.1-source.zip` | 631,074 | `9a27eca5528bb64819b6085f54ac9e3143316d0a006fec2ef19147f8739e3bf9` |

- 校验草稿的两个 zip 与摘要清单。程序包 5 项齐全，内部摘要、程序版本、许可证和第三方修改说明通过检查。源码包内 144 个文件逐一与标签归档相同。
- 发布后通过未登录的 GitHub 下载链接重新读取 3 个文件，摘要均与已核验的草稿一致。
- 本机 Defender 未启用，扫描命令失败。发布时没有病毒扫描结果，也未验证 Chrome 下载拦截情况。
