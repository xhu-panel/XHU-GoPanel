# 熙弧面板 · XHU-GoPanel

> ✅ **v1.4.0 · 12/12 模块完整交付 · 稳定版（只装面板本体，自带随机端口 + 8 位安全入口，软件商店常用环境一键安装 + 完整错误日志，面板内/命令行一键更新与回滚，无固定默认管理员账号）**

**熙弧（XHU = Xi Hu）** 是一个基于 **Go + Vue 3** 的轻量 Linux 服务器运维面板：单二进制后端、零第三方 Go 依赖，前端使用 Vite + Ant Design Vue + ECharts，把网站、数据库、文件、日志、Web 终端、计划任务、Docker、防火墙、安全与系统设置收进一个界面。

面板**只提供管理能力**：不预装、不捆绑 Nginx / MySQL / PHP / Docker 等运行环境，也不代为建站；用户名下需要什么环境，由用户自行安装、自行创建站点，再在面板中管理。

[English](#english) | [快速开始](#快速开始) | [功能清单](#功能清单) | [安全说明](#安全说明)

## 功能清单

| 模块 | 已实现能力 |
| --- | --- |
| 概览 | CPU / 内存 / 磁盘 / 网络实时监控、历史曲线、WS 实时推送、top 进程 |
| 网站 | 建站与删除、Nginx 配置编辑与预览、伪静态、PHP 版本切换、站点启停、SSL 证书（ACME HTTP-01 / DNS-01、续订、商用 CSR）、站点备份恢复 |
| 数据库 | MySQL / MariaDB / PostgreSQL / Redis 管理与备份 |
| 文件 | 网站目录（`/www/wwwroot`）与系统根目录双作用域切换、上传下载、编辑、回收站 |
| 日志 | 面板操作日志、接口与 MCP 调用日志、面板日志、应用安装日志、保留策略与 CSV 导出 |
| 终端 | 本机 bash 与 SSH 多标签会话、主机指纹校验、凭据加密存储、主题与常用命令、会话记录回放 |
| 计划任务 | 5 段 Cron 解析与调度、Shell / 备份网站 / 备份数据库 / 备份目录 / 清理旧文件、执行日志 |
| 软件商店 | 全目录应用一键安装/卸载/服务管理（含 PHP 5.6～8.4 多版本）、真实服务状态、任务日志 |
| 登录与安全 | PBKDF2 管理员凭据、HttpOnly Cookie + Bearer 双通道、24h 会话与自动登录、在线改密、会话踢出、SSH 加固项与 root 公钥管理、fail2ban 状态 |
| Docker | 容器与镜像列表、容器启停/创建/删除、容器 Web 终端 |
| 防火墙 | nftables 独立表管理、INPUT 默认 drop 模式、规则增删改与快照、SSH 端口保护 |
| 系统设置 | 面板名称与主题持久化、管理员改密、会话管理、数据备份/下载/恢复、自动备份、平滑重启、**面板在线更新与版本回滚** |

## 截图

![概览](docs/screenshots/overview.png)
![网站](docs/screenshots/sites.png)
![终端](docs/screenshots/terminal.png)
![计划任务](docs/screenshots/cron.png)
![文件](docs/screenshots/files.png)
![日志](docs/screenshots/logs.png)

## 快速开始

环境要求：Linux x86_64（Debian / Ubuntu / CentOS 等）+ systemd + `tar`。**无需预装 `curl`**：纯净系统缺少 `curl` 时安装脚本会自动按发行版补装（Debian EOL 自动切换归档源）。**面板不预装、不捆绑任何运行环境**（Nginx / MySQL / PHP / Docker 等），Web 入口由面板后端自带，安装器不依赖 apt / yum 安装软件包。

### 1. 一键安装（下载预编译版本，推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/xhu-panel/XHU-GoPanel/main/scripts/install.sh -o install.sh
sudo bash install.sh
```

纯净系统没有 `curl` 时，用 `wget` 把脚本拉下来即可（脚本会自动补装 `curl`）：

```bash
wget -qO install.sh https://raw.githubusercontent.com/xhu-panel/XHU-GoPanel/main/scripts/install.sh
sudo bash install.sh
```

连 `wget` 也没有时可用 `python3 -c "import urllib.request;open('install.sh','wb').write(urllib.request.urlopen('https://raw.githubusercontent.com/xhu-panel/XHU-GoPanel/main/scripts/install.sh').read())" && sudo bash install.sh`。

安装前会自动补装缺失的 `curl`，识别系统（Debian / Ubuntu / CentOS / Rocky / Alma / Fedora / Alpine 等）并执行对应的软件源索引更新命令（如 `apt-get update`、`dnf makecache`），源异常时给出针对性修复建议，但**不阻断面板安装**。

脚本只下载 Release 中的 `panel-go-linux-amd64` 与 `dist.tar.gz`，安装到 `/opt/panel-go`、注册 `panel-go.service`，由面板后端**自带安全入口**：

- **随机 5 位数字端口**（`10000–65535`，自动避开已占用端口）
- **随机 8 位字母数字安全入口**（如 `/a7Kp9Qm2`），其他路径一律返回 404
- 后端在 `127.0.0.1:8777` 处理 API，并同时在随机端口提供 `/<入口>/` 静态 UI 与 `/<入口>/api/` 反代（含 WebSocket），无需 Nginx
- 每次安装重新生成随机管理员账号与密码，也可用 `PANEL_ADMIN_USER` / `PANEL_ADMIN_PASSWORD` 指定
- 端口、入口与凭据写入 `/opt/panel-go/data/panel.env`（0600），随时执行 `xhu gopanel` 查看访问地址

安装完成后终端会打印完整地址，例如 `http://1.2.3.4:38271/a7Kp9Qm2/`。全程静默进度条，细节见 `/var/log/xhu-panel-install.log`。

#### 面板管理命令

安装后自带 `xhu` 命令（旧命令 `xhu-panel` 保留兼容）：

| 命令 | 说明 |
| --- | --- |
| `xhu` / `xhu gopanel` | 查看面板状态、访问地址、端口、安全入口、管理账号（并附帮助） |
| `xhu gopanel url` | 仅输出访问地址，便于脚本调用 |
| `xhu gopanel start\|stop\|restart\|status` | 启动 / 停止 / 重启 / 查看服务状态 |
| `xhu gopanel log [-n 50]` | 查看面板运行日志 |
| `xhu gopanel passwd <新密码>` | 修改管理员密码（至少 8 位，自动清除旧哈希） |
| `xhu gopanel update [版本]` | 更新面板到指定版本或 GitHub 最新版（保留端口/入口/账号/数据） |
| `xhu gopanel update --check` | 仅检查是否有新版本 |
| `xhu gopanel rollback [备份名]` | 回滚到最近一次更新前的面板程序 |
| `xhu gopanel uninstall [--keep-data]` | 卸载面板（`--keep-data` 保留数据目录） |

#### 面板更新（开发/日常无需重装系统）

已安装的面板可通过三种方式原地升级，**不重装系统、不重跑安装脚本、不改动随机端口、8 位安全入口、管理员账号密码及 `/opt/panel-go/data` 业务数据**：

1. **面板内一键更新**：进入「设置 → 面板更新」，自动检查最新版本，点击「一键更新」，实时查看进度与日志；支持选择更新前备份手动回滚。
2. **命令行更新**：`xhu gopanel update`（或 `sudo xhu gopanel update v1.4.0` 指定版本）。
3. **开发期本地更新**（无需先发 GitHub Release）：把编译产物 `panel-go` 与 `dist.tar.gz` 传到服务器后执行
   `sudo bash scripts/update.sh --local /path/to/panel-go /path/to/dist.tar.gz`，
   或 `PANEL_UPDATE_BASE_URL=file:///root/builds sudo bash scripts/update.sh v1.4.0`。

旧版（v1.3.1 及更早）升级到带更新功能的新版，只需运行一次引导命令，之后即可用上面的方式更新：

```bash
wget -qO- https://raw.githubusercontent.com/xhu-panel/XHU-GoPanel/main/scripts/update.sh | sudo bash
```

更新引擎位于 `/usr/local/bin/xhu-update`，流程为：**校验下载资产 → 备份当前程序/UI/凭据到 `/opt/panel-go/backups/panel-update-backup-*.tar.gz` → 原子替换 → 重启 panel-go → 健康检查 → 失败自动回滚**；详细日志见 `/var/log/xhu-panel-update.log`，状态见 `/opt/panel-go/data/update_status.json`。

### 2. 自行安装所需环境与站点

登录面板后按实际需要在「软件商店」安装环境，再自行创建站点与数据库，并在面板中管理。面板不替你建站。

「软件商店」目录中的应用**全部开放一键安装/卸载/服务管理**，装哪个版本由用户自行决定：
- 官方源应用：Nginx、Apache、MySQL、MariaDB、PostgreSQL、Redis、Memcached、SQLite、FTP、Java、fail2ban、Docker。
- PHP 5.6～8.4：官方源没有时自动添加 Sury（Debian/Ubuntu）或 Remi（RHEL 系）源，安装对应版本 CLI + FPM 与可用扩展，支持多版本 FPM 共存。
- Node 14～24、Python 3.8～3.13、Go 1.19～1.25：按所选版本安装官方独立运行时到 `/usr/local/node*`、`/usr/local/python*`、`/usr/local/go*`，不覆盖系统自带版本。
- MongoDB / SQL Server / Tomcat / phpMyAdmin：官方源或官方发行包安装，SQL Server 的 SA 密码记录在任务日志中。

安装过程实时写入任务日志，失败时弹出具体错误原因并可查看完整命令输出；Debian 11 等已过维护期系统会自动切换到 `archive.debian.org` 归档源，同时保留第三方源配置。

### 3. 旧版迁移 / 手动配置 Nginx

从 v1.1.0 升级时，安装器会自动移除旧版生成的 `/etc/nginx/conf.d/panel.conf`，改由面板自带入口提供服务。如需自定义 HTTPS、域名或继续用 Nginx 反代，参考 [`deploy/nginx.conf.example`](deploy/nginx.conf.example) 与 [`scripts/setup_nginx.sh`](scripts/setup_nginx.sh)。systemd 服务示例见 [`deploy/panel-go.service`](deploy/panel-go.service)。首次登录请保持 `PANEL_REQUIRE_AUTH=1`，并在面板「设置」中在线改密（自动保存为 PBKDF2 哈希）。

### 4. 从源码编译（可选）

需自行安装 Go 1.19+ 与 Node.js 18+：

```bash
git clone https://github.com/xhu-panel/XHU-GoPanel.git
cd XHU-GoPanel/backend && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /opt/panel-go/panel-go .
cd .. && npm ci && npm run build && sudo cp -r dist/. /opt/panel-go/ui/
```

## 安全说明

- 后端 API 监听 `127.0.0.1:8777`，并自带**随机 5 位端口 + 8 位安全入口**对外提供 UI 与 API 反代（含 WebSocket），未知路径一律 404；生产环境建议再配合 HTTPS。
- 生产环境务必设置 `PANEL_REQUIRE_AUTH=1` 开启接口鉴权；管理员凭据以 PBKDF2 哈希保存（文件权限 0600），会话默认 24 小时。
- 安全入口只是第一层隐蔽，不等于鉴权；请勿泄露完整访问地址，并定期在「设置」中更新密码。
- 面板包含终端、文件与管理系统配置的能力，等同于服务器 root 权限，请仅部署在可信网络或做好访问控制。
- 防火墙模块涉及 nftables 规则变更，默认 drop 模式下请务必先放行 SSH 端口，避免把自己锁在外面。
- 面板在线更新会自动创建更新前备份并在健康检查失败时自动回滚；手动执行其他高风险变更前仍建议备份 `/opt/panel-go/data/`。

## 后续演进

- [ ] WAF 与访问控制策略
- [ ] Docker Compose、镜像加速与在线更新
- [ ] 多服务器纳管与批量操作
- [ ] 国际化与主题扩展

## 参与贡献

欢迎提 Issue 反馈 Bug 与建议，也欢迎 PR。如果觉得项目有意思，点个 Star 就是最大的支持。

## English

**XHU-GoPanel (熙弧面板, "Xi Hu")** is a lightweight Linux server management panel built with Go (single static binary, standard library only) and Vue 3 + Ant Design Vue. v1.4.0 ships all 12 modules: overview monitoring, site & Nginx management with ACME SSL, databases, file manager, operation logs, web terminal (local bash & SSH), cron jobs, software store, authentication & SSH hardening, Docker containers, nftables firewall, and system settings with backup/restore plus in-place panel updates and rollback. The installer only installs the panel itself (no Nginx, MySQL, PHP or Docker bundled) and generates a **random 5-digit port, an 8-character security entry and random admin credentials**, served directly by the Go backend; runtimes are installed by you from the software store after login.

Licensed under Apache-2.0.
