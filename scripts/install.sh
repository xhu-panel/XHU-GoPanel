#!/usr/bin/env bash
# 预览版一键安装脚本（v0.7.0-preview）
# 用法：sudo bash scripts/install.sh
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INSTALL_DIR="/opt/panel-go"

echo "==> 检查环境"
for cmd in go node npm nginx systemctl; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "缺少依赖：$cmd，请先安装"; exit 1; }
done
[ "$(id -u)" -eq 0 ] || { echo "请以 root 运行：sudo bash scripts/install.sh"; exit 1; }

mkdir -p "$INSTALL_DIR/ui" "$INSTALL_DIR/data"

echo "==> 编译后端"
(cd "$ROOT_DIR/backend" && GOOS=linux GOARCH=amd64 go build -o "$INSTALL_DIR/panel-go" .)

echo "==> 构建前端"
(cd "$ROOT_DIR" && npm ci && npm run build)

echo "==> 部署文件"
cp -r "$ROOT_DIR/dist/." "$INSTALL_DIR/ui/"
chmod +x "$INSTALL_DIR/panel-go"

echo "==> 安装 systemd 服务"
cp "$ROOT_DIR/deploy/panel-go.service" /etc/systemd/system/panel-go.service
systemctl daemon-reload
systemctl enable --now panel-go

echo "==> 安装 Nginx 示例配置"
if [ -e /etc/nginx/conf.d/panel.conf ]; then
  echo "已存在 /etc/nginx/conf.d/panel.conf，跳过覆盖（可手动对照 deploy/nginx.conf.example）"
else
  cp "$ROOT_DIR/deploy/nginx.conf.example" /etc/nginx/conf.d/panel.conf
  echo "已写入 /etc/nginx/conf.d/panel.conf，请修改 server_name 并配置 HTTPS"
fi
nginx -t
systemctl reload nginx

echo "==> 完成"
echo "后端状态：$(systemctl is-active panel-go)"
echo "请务必：1) 修改 Nginx server_name 并启用 HTTPS；2) 确认 PANEL_REQUIRE_AUTH=1 已生效；3) 做好防火墙与访问控制。"
echo "注意：当前为 v0.7 预览版，不建议用于生产环境。"
