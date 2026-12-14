> **已归档：** 本项目的只读文件浏览与审计能力已合并进 [TailRemote](https://github.com/Lxy-code-c/tailremote) v1.1.0。Tailscale 方向只保留 TailRemote 一个主线，本仓库不再单独发版，Release 仅作历史留存。

# Tailnet Gateway

真实 Tailscale 节点 + 个人内网远程入口。不是 UI 仿品，不是演示数据：网关进程本身就是一条真实的 Tailscale 连接，使用官方 `tailscale.com` 网络栈加入你的 tailnet。

- 上游版本：`tailscale.com v1.106.5`
- 网关实现：官方 `tsnet` 库，`tngateway` 作为独立节点出现在 Tailscale 后台
- 同时提供由同一份上游源码编译的 `tailscaled` 与 `tailscale` CLI

## 界面（本地调试模式）

![控制台](docs/dashboard-local-debug.png)

上图是 `-local` 调试模式，页面会明确标注 `LOCAL DEBUG · NOT IN TAILNET`。真实模式节点名与 tailnet IP 来自 tsnet 状态。

## 它做什么

在 tailnet 内提供一个受控的网页入口，把"回家/回教室"的常用动作收在一页：

| 能力 | 行为 | 边界 |
| --- | --- | --- |
| 文件浏览 | 只读列目录、预览/下载 ≤20 MB 文件 | 仅限配置的根目录；拒绝 `..`、绝对路径、符号链接；无写入/上传 |
| 远程开机 | 发送标准 Wake-on-LAN 魔术包 | 仅配置内的 MAC；只能同一广播域，跨网段需路由器或常开中继 |
| RDP | 生成 `.rdp` 文件，交给系统远程桌面客户端 | 不保存密码，不自动登录，不绕过目标机认证 |
| VNC | 输出 `vnc://host:port` 地址 | 需目标机已开启 VNC 且你自行提供凭据 |
| SSH | 输出 `ssh user@host -p port` 命令 | 不代执行命令，不内置终端 |
| 审计 | 登录、文件访问、唤醒、连接入口全部落盘 | 环形保留 2000 条，页面可查 |

明确不做：隐藏后门、任意命令执行、无凭据登录、绕过目标机锁屏、自动刷commit、把网关当 VPN 服务端卖。

## 架构

```
你的设备 (Tailscale 客户端)
        │  加密 WireGuard
        ▼
tailnet 100.x.y.z
        │
        ▼
tngateway  ← 独立 tsnet 节点，:443 TLS
   ├─ /            内嵌控制台（token 登录）
   ├─ /api/files   只读文件（白名单根目录）
   ├─ /api/wol     Wake-on-LAN
   └─ /api/connect RDP / VNC / SSH 连接信息
        │
        └─ 审计日志 data/audit.jsonl
```

`tngateway` 不改 `tailscaled` 内核，只依赖上游库。这样升级 Tailscale 只需改 `go.mod` 一行，也不会把扩展代码混进上游。

## 快速开始

### 1. 准备

- Go ≥ 1.27.4（设置 `GOTOOLCHAIN=auto` 会自动下载对应工具链）
- 一个 Tailscale 账号
- Tailscale 后台 **DNS** 页开启 **HTTPS Certificates**（tsnet 申请证书需要）

### 2. 编译

```bash
git clone https://github.com/Lxy-code-c/tailnet-gateway.git
cd tailnet-gateway
export GOTOOLCHAIN=auto GOFLAGS=-mod=mod
./scripts/build.sh
```

产物：

```
bin/tailscaled   官方守护进程（43 MB）
bin/tailscale    官方 CLI（23 MB）
bin/tngateway    网关（22 MB）
```

等价的单条命令：

```bash
go build -trimpath -ldflags "-s -w" -o bin/tailscaled tailscale.com/cmd/tailscaled
go build -trimpath -ldflags "-s -w" -o bin/tailscale  tailscale.com/cmd/tailscale
go build -trimpath -ldflags "-s -w" -o bin/tngateway  ./cmd/tngateway
```

### 3. 生成 auth key

Tailscale 后台 → **Settings → Keys → Generate auth key**。建议：

- 勾选 **Reusable** 只在需要重装时勾，平时用一次性更安全
- 勾选 **Ephemeral** 会让节点下线后自动移除；常驻网关不要勾
- 给 key 打标签（tag），配合 ACL 限制它能访问什么

### 4. 配置

复制 `config.example.json` 为 `config.json`，按实际环境改：

```json
{
  "listen": ":443",
  "tsnetHostname": "tngateway",
  "stateDir": "data/tsnet",
  "allowedRoots": ["D:/共享/只读资料"],
  "wol": [
    {"name": "home-nas", "mac": "AA:BB:CC:DD:EE:FF", "broadcast": "192.168.1.255"}
  ],
  "connect": [
    {"name": "classroom-pc", "protocol": "rdp", "host": "100.88.12.3", "port": 3389, "username": "student"},
    {"name": "home-nas", "protocol": "ssh", "host": "100.88.12.2", "port": 22, "username": "root"}
  ]
}
```

字段说明：

| 字段 | 说明 |
| --- | --- |
| `listen` | tsnet 内监听地址，默认 `:443` |
| `tsnetHostname` | 节点在 tailnet 中的名字，也是 HTTPS 域名前缀 |
| `stateDir` | 节点状态目录，保存节点身份，勿删 |
| `allowedRoots` | 文件浏览白名单，绝对路径，可多个 |
| `wol[].name` | 页面显示名，也是 API 唯一接受的标识 |
| `wol[].mac` | 目标网卡 MAC，必须是配置内的值 |
| `wol[].broadcast` | 广播地址，如 `192.168.1.255`；跨网段无效 |
| `wol[].password` | 可选，SecureOn 密码，不会回显到页面 |
| `connect[].protocol` | 仅 `rdp` / `vnc` / `ssh` |
| `connect[].host` | tailnet IP 或 MagicDNS 名称 |
| `connect[].username` | 可选，仅用于生成连接信息 |

Token 不写配置文件，只从环境变量读取：

```bash
export TS_AUTHKEY="tskey-auth-xxxx"
export TNGATEWAY_TOKEN="至少十六个字符的随机串"
./bin/tngateway -config config.json
```

首次启动会注册节点并申请证书，日志出现 `tsnet running state path ...` 与监听地址即成功。后台 Devices 页会出现 `tngateway`。

### 5. 访问

在同一 tailnet 的另一台设备打开：

```
https://tngateway.<你的-tailnet>.ts.net
```

输入 `TNGATEWAY_TOKEN` 登录。

## 部署

Linux systemd：参考 `scripts/tngateway.service`，环境变量放 `/etc/tailnet-gateway.env`（`chmod 600`）。

```bash
sudo useradd -r -s /usr/sbin/nologin tailnet
sudo mkdir -p /opt/tailnet-gateway
sudo cp tngateway config.json /opt/tailnet-gateway/
sudo install -m 600 /dev/null /etc/tailnet-gateway.env
# 写入 TS_AUTHKEY 与 TNGATEWAY_TOKEN
sudo systemctl enable --now tngateway
```

Windows：把 `tngateway.exe`、`config.json` 放同一目录，设置用户级环境变量后用计划任务开机启动，或直接运行 `run-windows.ps1`。

macOS：`launchd` 加载 `tngateway`，`stateDir` 放 `~/Library/Application Support/tngateway`。

## 使用上游客户端

发布包里的 `tailscaled` / `tailscale` 与官方客户端等价：

```bash
sudo ./tailscaled --state=/var/lib/tailscale/tailscaled.state --socket=/var/run/tailscale/tailscaled.sock
sudo ./tailscale --socket=/var/run/tailscale/tailscaled.sock up --authkey "$TS_AUTHKEY"
./tailscale --socket=/var/run/tailscale/tailscaled.sock status
```

Windows 以管理员运行 `tailscaled.exe` 注册服务，再用 `tailscale.exe up`。两个二进制均由 `tailscale.com v1.106.5` 源码编译，带版本戳，不是第三方改包。

## HTTP API

所有 `/api/*` 需要登录 cookie（`tngw_session`）。

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| GET | `/healthz` | 存活检查，无需登录 |
| POST | `/login` | 表单登录，失败限流 |
| GET | `/api/info` | 主机名、tailnet IP、WoL/连接清单 |
| GET | `/api/audit` | 最近审计记录 |
| POST | `/api/wol` | `{"name":"home-nas"}` |
| GET | `/api/files?root=&path=` | 列目录或读文件 |
| GET | `/api/connect/{name}` | RDP 返回文件，VNC/SSH 返回 JSON |

## 安全模型

- **网络层**：只有 tailnet 内、且被 ACL 允许的设备能连到 443；未加入 tailnet 的公网请求到不了。
- **应用层**：所有页面与 API 需要 token；cookie 为 HttpOnly、SameSite=Lax，TLS 下加 Secure；登录失败按 IP 限流。
- **文件层**：白名单根目录 + 逐段解析符号链接 + 拒绝 `..`；只读；单文件 20 MB；目录列表限流防爆破。
- **远程入口**：只生成连接信息，不保存密码、不代登录、不执行命令。
- **审计**：关键动作带时间、来源 IP、结果，落盘保留。
- **CSP**：`default-src 'self'`，页面无外部依赖。

威胁模型里不防的：拿到你 tailnet 设备的人、拿到 token 的人、目标机本地已登录用户。token 泄露请立即更换并重启。

## 开发

```bash
go test ./...
go vet ./...
```

测试覆盖：配置校验、WoL 魔术包、`safeJoin` 路径穿越与符号链接、登录鉴权、文件列表、唤醒白名单。

本地调试（不加入 tailnet，仅看 UI）：

```bash
TNGATEWAY_TOKEN=0123456789abcdef ./bin/tngateway -local 127.0.0.1:8443 -config config.json
```

`-local` 模式没有真实网络栈，页面会标注 `LOCAL DEBUG`，不要用于生产。

## 已知限制

- 远程开机只能同广播域；跨网段要路由器做定向广播或保留一台常开设备做中继。
- RDP/VNC 必须目标机已启用对应服务，且你有合法凭据；网关不会替你登录。
- tsnet 证书依赖 tailnet 开启 HTTPS Certificates；未开启时 `:443` 启动会失败。
- 用 module 方式编译的上游二进制，版本戳由构建脚本注入；不打戳会显示 `ERR-BuildInfo`，不影响功能。
- 当前不提供文件写入、上传、内嵌 VNC 画面、命令执行，这是刻意的最小权限设计。

## 许可证

本项目 MIT。`tailscale.com` 上游为 BSD 3-Clause，全文见 `THIRD_PARTY_TAILSCALE_LICENSE`。Tailscale 是 Tailscale Inc. 的商标，本项目与官方无隶属关系。
