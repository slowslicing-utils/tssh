# tssh

通过阿里云云助手连接 ECS、执行命令、转发端口。服务器无需公网 IP，运维人员切换网络也不用反复修改安全组。支持 macOS、Linux、Windows，提供 x86-64 和 ARM64 原生程序。

## 推荐安装方式：让助手下载发布包

把下面这段话发给能操作本机终端的助手即可。安装无需 Go 环境，也不需要阿里云密钥。

> 请阅读 https://github.com/slowslicing-utils/tssh 的中文 README，帮我安装 tssh。先检查本机操作系统、处理器架构、已有命令和软链接。从这个仓库的 Releases 下载最新正式版对应的压缩包和 SHA256SUMS。校验通过后，安装到我的用户目录，配置命令搜索路径和当前终端支持的 Tab 补全。保留已有配置和软链接，遇到其他同名程序先问我。执行 tssh version 和 tssh help，报告实际路径、版本与校验结果。不要读取或索取我的密钥，不要连接云端。如果没有匹配的发布包或校验失败，请停下说明原因。

### 下载与校验

打开 [最新正式版](https://github.com/slowslicing-utils/tssh/releases/latest)，下载表中对应的文件和同一版本的 `SHA256SUMS`。文件名里的 `v1.0.1` 是示例。若[发布列表](https://github.com/slowslicing-utils/tssh/releases)为空，说明尚未发布预编译包。GitHub 自动生成的源码压缩包不包含可执行文件。

| 系统 | x86-64（Intel / AMD） | ARM64（含 Apple 芯片） |
|---|---|---|
| macOS | `tssh-v1.0.1-darwin-amd64.tar.gz` | `tssh-v1.0.1-darwin-arm64.tar.gz` |
| Linux | `tssh-v1.0.1-linux-amd64.tar.gz` | `tssh-v1.0.1-linux-arm64.tar.gz` |
| Windows | `tssh-v1.0.1-windows-amd64.zip` | `tssh-v1.0.1-windows-arm64.zip` |

每包包含中文说明、许可证和五个命令。日常使用只需安装 `tssh`，其余四个是按功能拆分的独立入口。

**macOS 和 Linux** 在下载目录执行。下面以 Apple 芯片的 Mac 为例，其他机器请更换文件名。首次安装前用 `type -a tssh` 检查是否已有同名命令。

```sh
(
  set -eu
  file=tssh-v1.0.1-darwin-arm64.tar.gz
  expected=$(awk -v f="$file" '$2==f {print $1}' SHA256SUMS)
  test -n "$expected" && test "$expected" = "$(shasum -a 256 "$file" | awk '{print $1}')" || exit 1
  tmp=$(mktemp -d)
  tar -xzf "$file" -C "$tmp"
  mkdir -p "$HOME/.local/bin"
  target="$HOME/.local/bin/tssh"
  if test -e "$target" || test -L "$target"; then echo "已有程序，请先核对路径"; exit 1; fi
  install -m 755 "$tmp/tssh" "$target"
  "$target" version
)
```

确保 `~/.local/bin` 在 `PATH` 中。若 Linux 没有 `shasum`，可用 `sha256sum "$file"` 计算后与清单逐字比对。

**Windows** 在 PowerShell 中用 `Get-FileHash .\tssh-v1.0.1-windows-amd64.zip -Algorithm SHA256` 计算校验值。确认与清单中相同文件名的值一致后解压，把 `tssh.exe` 放入用户目录下的程序文件夹，例如 `%LOCALAPPDATA%\Programs\tssh`，将该文件夹加入用户 `Path`。重新打开终端执行 `tssh version`。

**升级** 也从发布页下载并校验。退出旧隧道，备份旧程序，核对实际安装路径后替换。内置在线更新已禁用。发布包提供完整性校验，不包含开发者签名或 macOS 公证。

## 首次连接

确保目标 ECS 已安装并启用云助手和会话管理。根据[阿里云授权说明](https://help.aliyun.com/zh/ecs/user-guide/use-ram-to-implement-permission-control)为运维身份授予必要权限。列出实例需要 `ecs:DescribeInstances`，终端和直接转发需要 `ecs:StartTerminalSession`。后者还允许创建终端会话，授权时请限制目标实例。远程执行、文件传输和实例启停需要额外权限。

```sh
tssh auth
tssh sync
tssh list
tssh info my-server
tssh my-server
```

只在本机交互终端输入密钥标识（`KEY_ID`）、密钥（`KEY_SECRET`，输入隐藏）和地域（`REGION_ID`，如 `cn-hangzhou`）。保存时不联网，`sync` 会验证授权并刷新当前地域的实例列表。把示例中的 `my-server` 换成列表中唯一的实例名。

**凭据以明文保存在 `~/.tssh/config.json`。** 在 macOS 和 Linux 上，目录权限为 `0700`，文件权限为 `0600`。Windows 请检查用户目录的访问控制。请勿分享、提交或把该文件交给助手。程序不会自动使用阿里云环境变量或官方客户端的账号。

## 管理账号

| 命令 | 用途 |
|---|---|
| `tssh auth` | 新建或重新配置名为 `default` 的账号 |
| `tssh auth production` | 添加命名账号，不切换当前选择 |
| `tssh profiles` | 列出账号与地域，箭头指向默认账号 |
| `tssh profiles edit production` | 修改名称、密钥标识、密钥和地域，回车保留原值 |
| `tssh profiles delete production` | 确认后删除本地配置，不撤销云端密钥 |
| `tssh use production` | 持久切换，所有终端后续命令生效 |
| `tssh --profile test list` | 仅本次使用指定账号 |
| `tssh use default` | 切回初始账号 |

修改当前账号的名称后，默认选择随之更新。删除当前账号时回到 `default`，若它不存在，请运行 `tssh use 其他账号名` 或 `tssh auth`。删除配置不会清除本地历史、缓存或停止已有隧道。账号名、密钥标识或地域变化后请重新同步。

### Tab 补全

Zsh 在 `compinit` 初始化后加载，使用 Oh My Zsh 时放在其初始化语句之后。选用对应的一行写入终端配置文件即可。

```sh
# ~/.zshrc
source <(tssh completion zsh)
# ~/.bashrc
source <(tssh completion bash)
```

重新打开终端，在 `tssh use `、`tssh profiles edit ` 或 `tssh tunnel ` 后按 Tab。补全只查本地数据，实例名需先同步。

## 用本地工具访问云端服务

将 ECS 本机的 PostgreSQL 端口映射到本机，保留终端窗口，在数据库客户端连接 `127.0.0.1:15432`，仍使用原数据库账号。按 Ctrl+C 停止。

```sh
tssh -L 15432:localhost:5432 my-server
```

常用映射还有 SSH 的 `10022:localhost:22`、Redis 的 `16379:localhost:6379`。按实际监听端口调整。转发只监听本机回环地址，本机其他进程也可能访问，请保留服务自身认证。

```sh
tssh tunnel start my-server -L 15432:localhost:5432
tssh tunnel list
tssh tunnel stop 隧道ID
```

### 批量转发与隧道预设

临时使用时执行 `tssh -N -L 15432:5432 -L 16379:6379 my-server`，按 Ctrl+C 一起关闭。经常使用的映射可以保存为预设。先用 `tssh sync` 同步实例名，也可以直接填完整实例 ID。

```sh
tssh tunnel add dev my-server -L 15432:5432 -L 16379:6379
tssh tunnel list
tssh tunnel info dev
tssh tunnel start dev
tssh tunnel status dev
tssh tunnel edit dev -L 15432:5432 -L 16379:6379 -L 18080:8080
tssh tunnel restart dev
tssh tunnel stop dev
tssh tunnel edit dev --rename dev-db
tssh tunnel delete dev-db
```

- `edit` 可更换目标实例。指定 `-L` 时会替换整组映射，请列全要保留的端口。保存不会中断连接，用 `info` 比对已保存和正在使用的配置。重启会先停止旧监听，再应用新配置，端口冲突时需解决冲突后重新启动。
- 预设按账号名保存在 `~/.tssh/tunnels/<账号名>/presets.json`。可用 `tssh --profile work tunnel list` 查看指定账号。请先停止隧道再改名或删除账号，预设不会随账号迁移。预设改名或删除前也需要停止，删除需确认。
- 启动时任一端口被占用会撤销本次整组监听。首次连接端口时才建立云端会话。用 `status` 查看本地监听和最近的会话错误，远端服务可用性需用对应客户端验证。旧版未登记的进程需先核实归属及连接情况，再手动停止。
- 用 `tssh tunnel help` 查看全部操作，在操作后按 Tab 补全预设名。用 `tssh tunnel stop all` 停止当前账号下所有新版隧道。

后台隧道仅支持目标实例本机端口。前台跨主机转发会在跳板机执行远程命令，需预装 `socat`。代理功能需要 `microsocks`。程序不会自动安装远端软件。

## 更多命令

| 场景 | 示例 |
|---|---|
| 检查授权、连通性与缓存 | `tssh doctor` |
| 查看负载和日志 | `tssh top`、`tssh tail my-server /var/log/syslog` |
| 执行命令、传文件 | `tssh exec my-server hostname`、`tssh cp ./file my-server:/tmp/file` |
| 数据库 | `tssh redis ls`、`tssh rds ls`，独立入口 `tssh-db` |
| 网络与代理 | `tssh socks my-server`、`tssh browser my-server`，独立入口 `tssh-net` |
| 可观测性 | `tssh arms alerts`、`tssh arms dash`，独立入口 `tssh-arms` |
| Kubernetes | `tssh events my-server`、`tssh logs my-server`，独立入口 `tssh-k8s` |

使用 `tssh help` 查看完整命令。部分网络功能依赖操作系统和外部工具。阿里云接口使用 HTTPS，会话仅接受加密的阿里云 WebSocket 地址。若程序提示调试设置可能泄露敏感信息，请关闭 `DEBUG=sdk` 和 `GODEBUG` 中的 `http2debug`。

## 开发与发布

开发需要 Go 1.24 或更新版本。克隆本仓库后执行 `make build`，用 `make vet test` 检查。使用 Bash、tar、zip 和 shasum 执行 `make package VERSION=v1.0.1`，输出位于 `dist/v1.0.1/`。

先在 [更新日志](CHANGELOG.md) 中维护与分支名一致的二级标题，例如 `## v1.0.1`。打包会检查该章节唯一且非空，提取为 `RELEASE_NOTES.md` 作为发布正文，并把完整日志放入每个压缩包。

维护者在 [手动发布](https://github.com/slowslicing-utils/tssh/actions/workflows/release.yml) 中点击 **Run workflow**，从分支下拉框选择形如 `v1.0.1` 的版本分支后运行。工作流按触发时的提交构建，把分支名写入全部程序，校验后创建同名标签并发布六个压缩包、`RELEASE_NOTES.md` 与 `SHA256SUMS`。推送分支不会自动发布。已有同名标签指向其他提交时会停止，不覆盖历史版本。

## 来源与许可

基于 [wangxiuwen/tssh](https://github.com/wangxiuwen/tssh) 的 v1.17.5 继续开发。本仓库独立编号，从 v1.0.0 开始。沿用上游声明的 [MIT 许可证](LICENSE)。
