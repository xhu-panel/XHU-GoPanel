# 熙弧面板 · XHU-GoPanel

> 🚧 **开发中 · v0.7 Preview（约 70% 完成）· 不建议用于生产环境**

**熙弧（XHU = Xi Hu）** 是一个基于 **Go + Vue 3** 的轻量 Linux 服务器运维面板：单二进制后端、零第三方 Go 依赖，前端使用 Vite + Ant Design Vue + ECharts，提供网站、数据库、文件、日志、Web 终端、计划任务等常用运维能力。

[English](#english) | [快速开始](#快速开始) | [功能清单](#功能清单) | [路线图](#路线图)

## 功能清单

| 模块 | 已实现能力 |
| --- | --- |
| 概览 | CPU / 内存 / 磁盘 / 网络实时监控、历史曲线、WS 实时推送 |
| 网站 | 建站与删除、Nginx 配置编辑与预览、伪静态、PHP 版本切换、站点启停、SSL 证书（ACME HTTP-01 / DNS-01、续订、商用 CSR）、站点备份恢复 |
| 数据库 | MySQL / MariaDB / PostgreSQL / Redis 管理与备份 |
| 文件 | 网站目录（`/www/wwwroot`）与系统根目录双作用域切换、上传下载、编辑、回收站 |
| 日志 | 面板操作日志、接口与 MCP 调用日志、面板日志、应用安装日志、保留策略与 CSV 导出 |
| 终端 | 本机 bash 与 SSH 多标签会话、主机指纹校验、凭据加密存储、主题与常用命令、会话记录回放 |
| 计划任务 | 5 段 Cron 解析与调度、Shell / 备份网站 / 备份数据库 / 备份目录 / 清理旧文件、执行日志 |
| 软件商店 | 应用目录与安装任务日志 |

## 截图

![概览](docs/screenshots/overview.png)
![网站](docs/screenshots/sites.png)
![终端](docs/screenshots/terminal.png)
![计划任务](docs/screenshots/cron.png)
![文件](docs/screenshots/files.png)
![日志](docs/screenshots/logs.png)

## 快速开始

环境要求：Linux（Debian / Ubuntu / CentOS 等）、Go 1.19+、Node.js 18+、Nginx。

```bash
# 1. 克隆并编译后端
git clone https://github.com/ssb85326-eng/XHU-GoPanel.git
cd XHU-GoPanel/backend
GOOS=linux GOARCH=amd64 go build -o panel-go .

# 2. 构建前端
cd ..
npm ci
npm run build

# 3. 部署（示例路径，可按实际调整）
sudo mkdir -p /opt/panel-go/ui
sudo cp -r dist/* /opt/panel-go/ui/
sudo cp backend/panel-go /opt/panel-go/panel-go
sudo chmod +x /opt/panel-go/panel-go
```

一键安装脚本（可选）：`sudo bash scripts/install.sh`。

Nginx 反代示例见 [`deploy/nginx.conf.example`](deploy/nginx.conf.example)，systemd 服务示例见 [`deploy/panel-go.service`](deploy/panel-go.service)：

```bash
sudo cp deploy/panel-go.service /etc/systemd/system/panel-go.service
sudo systemctl daemon-reload
sudo systemctl enable --now panel-go
sudo nginx -t && sudo systemctl reload nginx
```

## 安全说明

- 后端默认只监听 `127.0.0.1:8777`，**必须由 Nginx 反向代理对外提供访问**。
- 生产使用务必设置 `PANEL_REQUIRE_AUTH=1` 开启接口鉴权，并使用 HTTPS 访问。
- 面板包含终端、文件与管理系统配置的能力，等同于服务器 root 权限，请仅部署在可信网络或做好访问控制。
- 当前为预览版，数据结构与配置格式可能调整，升级前请备份 `/opt/panel-go/data/`。

## 路线图

- [ ] Docker 容器管理
- [ ] 安全与登录加固
- [ ] 防火墙管理
- [ ] WAF
- [ ] 系统设置
- [ ] 稳定性测试、文档与一键安装脚本

## 参与贡献

欢迎提 Issue 反馈 Bug 与建议，也欢迎 PR。如果觉得项目有意思，点个 Star 就是最大的支持。

## English

**XHU-GoPanel (熙弧面板, "Xi Hu")** is a lightweight Linux server management panel built with Go (single static binary, standard library only) and Vue 3 + Ant Design Vue. Currently in active development (~70% complete, preview release, not recommended for production).

Implemented: overview monitoring, site & Nginx management with ACME SSL, databases, file manager, operation logs, web terminal (local bash & SSH), cron jobs, and software store. Planned: Docker, security hardening, firewall, WAF, and settings.

Licensed under Apache-2.0.
