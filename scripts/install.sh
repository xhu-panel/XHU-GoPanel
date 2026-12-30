#!/usr/bin/env bash
# 熙弧面板 · XHU-GoPanel —— 面板本体安装脚本
# 仅安装面板二进制、前端静态资源与 systemd 服务；不安装任何运行环境（Nginx / MySQL / PHP / Docker 等由用户自行安装）
# 用法：sudo bash install.sh
# 可选：sudo VERSION=v1.0.1 PANEL_ADMIN_USER=admin PANEL_ADMIN_PASSWORD='your-pass' bash install.sh
set -euo pipefail

VERSION="${VERSION:-v1.0.1}"
REPO="xhu-panel/XHU-GoPanel"
INSTALL_DIR="${INSTALL_DIR:-/opt/panel-go}"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"

[ "$(id -u)" -eq 0 ] || { echo "请以 root 运行：sudo bash install.sh"; exit 1; }
for cmd in curl tar systemctl; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "缺少依赖：$cmd，请先安装"; exit 1; }
done

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "==> 下载 XHU-GoPanel ${VERSION} 面板本体"
curl -fL --retry 3 -o "$TMP_DIR/panel-go" "${BASE_URL}/panel-go-linux-amd64"
curl -fL --retry 3 -o "$TMP_DIR/ui.tar.gz" "${BASE_URL}/dist.tar.gz"

echo "==> 安装面板文件到 ${INSTALL_DIR}"
systemctl disable --now panel-go >/dev/null 2>&1 || true
mkdir -p "${INSTALL_DIR}/ui" "${INSTALL_DIR}/data"
tar -xzf "$TMP_DIR/ui.tar.gz" -C "${INSTALL_DIR}/ui"
install -m 0755 "$TMP_DIR/panel-go" "${INSTALL_DIR}/panel-go"

ENV_FILE="${INSTALL_DIR}/data/panel.env"
GENERATED_PWD=""
if [ ! -f "$ENV_FILE" ]; then
  ADMIN_USER="${PANEL_ADMIN_USER:-admin}"
  if [ -n "${PANEL_ADMIN_PASSWORD:-}" ]; then
    ADMIN_PWD="$PANEL_ADMIN_PASSWORD"
  else
    ADMIN_PWD="$(od -An -tx1 -N12 /dev/urandom | tr -d ' \n')"
    GENERATED_PWD="$ADMIN_PWD"
  fi
  cat > "$ENV_FILE" <<EOF
# 面板鉴权与管理员凭据（本文件权限 0600）
# 生产环境务必保持 PANEL_REQUIRE_AUTH=1
PANEL_REQUIRE_AUTH=1
PANEL_ADMIN_USER=${ADMIN_USER}
PANEL_ADMIN_PASSWORD=${ADMIN_PWD}
EOF
  chmod 0600 "$ENV_FILE"
fi

echo "==> 安装 systemd 服务"
cat > /etc/systemd/system/panel-go.service <<EOF
[Unit]
Description=XHU-GoPanel (熙弧面板) backend
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=${ENV_FILE}
User=root
Group=root
WorkingDirectory=${INSTALL_DIR}
ExecStart=${INSTALL_DIR}/panel-go
Restart=on-failure
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable --now panel-go
sleep 1

echo "==> 完成，面板状态：$(systemctl is-active panel-go)"
if [ -n "$GENERATED_PWD" ]; then
  echo "初始管理员账号：${PANEL_ADMIN_USER:-admin}"
  echo "初始管理员密码：${GENERATED_PWD}"
  echo "请登录后立即在「设置」中修改密码（在线改密会自动转为 PBKDF2 哈希）。"
fi
cat <<'EOF'

面板本体已安装，后端默认监听 127.0.0.1:8777。

本脚本不安装、不捆绑任何运行环境：
  - Nginx / MySQL / PHP / Docker / 防火墙等，请按需自行安装；
  - 如需通过域名访问，请自行安装 Nginx 后参照仓库 deploy/nginx.conf.example 配置反代与 HTTPS；
  - 面板仅负责管理，站点与运行环境由你自己创建和维护；
  - 面板等同服务器 root 权限，请仅部署在可信网络并做好访问控制。
EOF
