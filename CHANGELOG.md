# Changelog

## v0.1.0 — 2026-12-14

首个可用版本。

### 真实 Tailscale 网络栈
- 依赖 `tailscale.com v1.106.5`，`tngateway` 通过官方 `tsnet` 作为独立节点加入 tailnet。
- 仓库同时提供由上游源码编译的 `tailscaled`、`tailscale` CLI，与官方客户端可互操作。

### 网关功能
- 只读文件浏览：根目录白名单、拒绝路径穿越与符号链接、单文件 20 MB 上限、防目录爆破限流。
- Wake-on-LAN：仅允许配置内的 MAC 与广播地址，密码字段不回显。
- 远程桌面入口：RDP 生成 `.rdp` 文件；VNC 输出 `vnc://` 地址；SSH 输出命令。均不保存密码、不代执行。
- 审计日志：登录、文件访问、唤醒、连接入口生成全部落盘，环形保留 2000 条。
- Token 鉴权：`TNGATEWAY_TOKEN` 至少 16 字符，HttpOnly + SameSite cookie，登录失败限流。
- 内嵌响应式控制台（无 CDN、无外部依赖），CSP 限制脚本来源。

### 工程
- Go 单元测试覆盖配置校验、魔术包、路径安全、鉴权、文件列表。
- 交叉编译脚本：Linux amd64/arm64、Windows amd64、macOS amd64/arm64。
- 发布包按平台打包，附带示例配置与启动脚本。
