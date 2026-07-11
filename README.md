# PP-SSH Proxy

> Multi-hop SSH proxy manager with Web UI — SOCKS5 / SOCKS4 / HTTP, cross-platform, single binary.

[中文说明](#中文) | [Features](#features) | [Quick Start](#quick-start) | [Build](#build)

---

## Features

- **Web UI** — Modern dark-themed management interface with i18n (中文/English)
- **Multi-hop SSH** — Chain multiple servers: `Local → Jump-A → Jump-B → Internet`
- **Multi-protocol** — SOCKS5, SOCKS4, HTTP proxy with optional authentication
- **LAN access** — Toggle to expose proxy to local network
- **Auto-start** — System boot auto-launch (macOS LaunchAgent / Linux systemd / Windows Registry)
- **Cross-platform** — Single binary for macOS, Linux, Windows
- **Import/Export** — Encrypted (AES-256-GCM) or plain config backup
- **Real-time stats** — WebSocket traffic monitoring

## Quick Start

Download the binary for your platform from [Releases](https://github.com/example/pp-ssh-proxy/releases) or build from source:

```bash
make build
./pp-ssh-proxy
```

Open **http://localhost:8080**, login with default password `admin`.

### Change Password

Settings → Change Password, or delete `~/.ssh-proxy/password` to reset to `admin`.

### Configure Browser

```bash
# Chrome
chrome --proxy-server="socks5://127.0.0.1:1080"

# Firefox
Settings → Network → SOCKS5: 127.0.0.1:1080

# Terminal
curl --socks5 127.0.0.1:1080 https://httpbin.org/ip
```

## Build

```bash
# Dev
make dev

# Current platform
make build

# All platforms (macOS/Linux/Windows)
make release
```

Output: `dist/pp-ssh-proxy-1.0.0-{os}-{arch}`

## Architecture

```
Browser (Web UI) ←→ Go HTTP (:8080) ←→ SSH Chain ←→ Server(s) ←→ Internet
App ───→ SOCKS5/HTTP(:1080) ───┘
```

---

## 中文

### PP-SSH Proxy — 多级 SSH 代理管理器

基于 Web 的 SSH 代理管理工具，支持 SOCKS5/SOCKS4/HTTP 协议，多级中转，全平台单文件部署。

### 功能

- **Web 界面** — 暗色主题，支持中英文切换
- **多级中转** — 链式 SSH 隧道：`本地 → 跳板A → 跳板B → 互联网`
- **多协议** — SOCKS5、SOCKS4、HTTP 代理，可选认证
- **局域网共享** — 一键开启局域网访问
- **开机自启** — macOS LaunchAgent / Linux systemd / Windows 注册表
- **跨平台** — macOS、Linux、Windows 单文件二进制
- **配置备份** — 支持 AES-256-GCM 加密导出/导入
- **实时监控** — WebSocket 推送流量统计

### 快速开始

```bash
make build
./pp-ssh-proxy
```

浏览器打开 **http://localhost:8080**，默认密码 `admin`。

### 密码管理

- 修改密码：设置 → 修改密码
- 重置密码：删除 `~/.ssh-proxy/password` 文件后重启

### 浏览器配置

```bash
# Chrome
chrome --proxy-server="socks5://127.0.0.1:1080"

# Firefox: 设置 → 网络 → SOCKS5 代理: 127.0.0.1:1080

# 命令行测试
curl --socks5 127.0.0.1:1080 https://httpbin.org/ip
```

### 从源码构建

```bash
# 开发模式
make dev

# 当前平台
make build

# 全平台发布
make release
# 输出: dist/pp-ssh-proxy-1.0.0-{darwin,linux,windows}-{amd64,arm64}
```

## License

MIT
