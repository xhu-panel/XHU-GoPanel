#!/usr/bin/env bash
# 熙弧面板 · XHU-GoPanel —— 一键安装脚本
# 安装面板本体 + 自动配置 Nginx 入口（随机 5 位数字端口 + 8 位安全入口）
# 用法：sudo bash install.sh
# 可选：sudo VERSION=v1.1.0 PANEL_ADMIN_USER=admin PANEL_ADMIN_PASSWORD='your-pass' bash install.sh
# 可选：sudo PANEL_PORT=38271 PANEL_ENTRY=a7Kp9Qm2 bash install.sh（手动指定入口，不推荐）
set -euo pipefail

VERSION="${VERSION:-v1.1.0}"
REPO="xhu-panel/XHU-GoPanel"
INSTALL_DIR="${INSTALL_DIR:-/opt/panel-go}"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
UPSTREAM="http://127.0.0.1:8777"

[ "$(id -u)" -eq 0 ] || { echo "请以 root 运行：sudo bash install.sh"; exit 1; }
for cmd in curl tar systemctl; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "缺少依赖：$cmd，请先安装"; exit 1; }
done

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

# ---------- 工具函数 ----------
env_get() {
  local key="$1" file="${INSTALL_DIR}/data/panel.env"
  [ -f "$file" ] || return 0
  grep -E "^${key}=" "$file" | tail -n 1 | cut -d= -f2- || true
}

env_set() {
  local key="$1" val="$2" file="${INSTALL_DIR}/data/panel.env" tmp
  tmp="$(mktemp)"
  if [ -f "$file" ]; then
    awk -v k="$key" -v v="$val" '
      BEGIN { found = 0 }
      index($0, k "=") == 1 { if (!found) { print k "=" v; found = 1 } next }
      { print }
      END { if (!found) print k "=" v }
    ' "$file" > "$tmp"
  else
    printf '%s=%s\n' "$key" "$val" > "$tmp"
    chmod 0600 "$tmp"
  fi
  cat "$tmp" > "$file"
  chmod 0600 "$file"
  rm -f "$tmp"
}

port_in_use() {
  local p="$1"
  if command -v ss >/dev/null 2>&1; then
    ss -tlnH 2>/dev/null | awk '{print $4}' | grep -qE "(:|\.)${p}$"
  elif command -v netstat >/dev/null 2>&1; then
    netstat -tln 2>/dev/null | awk '{print $4}' | grep -qE "(:|\.)${p}$"
  else
    return 1
  fi
}

random_port() {
  local p i
  for i in $(seq 1 60); do
    p=$((10000 + ($(od -An -tu2 -N2 /dev/urandom | tr -d ' ') % 55536)))
    if [ "$p" -ne 8777 ] && ! port_in_use "$p"; then
      printf '%s' "$p"
      return 0
    fi
  done
  echo "无法分配可用随机端口，请手动指定 PANEL_PORT" >&2
  return 1
}

random_entry() {
  # 去掉 0/O/1/l/I 等易混字符，8 位字母数字混合
  local chars='ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'
  local n=${#chars} out='' b
  for b in $(od -An -tu1 -N8 /dev/urandom); do
    out+="${chars:$((b % n)):1}"
  done
  printf '%s' "$out"
}

allow_firewall_port() {
  local p="$1"
  if command -v nft >/dev/null 2>&1 && nft list table inet panel_fw >/dev/null 2>&1; then
    nft "add rule inet panel_fw input tcp dport ${p} accept" 2>/dev/null || true
  fi
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q '^Status: active'; then
    ufw allow "${p}/tcp" >/dev/null 2>&1 || true
  fi
  if command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --add-port="${p}/tcp" >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
  fi
}

detect_public_ip() {
  local ip
  ip="$(curl -fsS -m 3 https://api.ipify.org 2>/dev/null || true)"
  if [ -z "$ip" ]; then
    ip="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
  fi
  printf '%s' "${ip:-<服务器IP>}"
}

# ---------- 1. 下载并安装面板本体 ----------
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

# ---------- 2. 分配随机 5 位端口与 8 位安全入口（已有则保留） ----------
PANEL_PORT="$(env_get PANEL_PORT)"
PANEL_ENTRY="$(env_get PANEL_ENTRY)"
if [ -z "${PANEL_PORT:-}" ]; then
  PANEL_PORT="$(random_port)"
  env_set PANEL_PORT "$PANEL_PORT"
fi
if [ -z "${PANEL_ENTRY:-}" ]; then
  PANEL_ENTRY="$(random_entry)"
  env_set PANEL_ENTRY "$PANEL_ENTRY"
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

# ---------- 3. 自动安装并配置 Nginx 安全入口 ----------
echo "==> 安装 Nginx（如未安装）"
if ! command -v nginx >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq nginx
  elif command -v yum >/dev/null 2>&1; then
    yum install -y -q nginx
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y -q nginx
  else
    echo "无法自动安装 Nginx，请手动安装后重新执行 sudo bash setup_nginx.sh" >&2
    exit 1
  fi
fi

echo "==> 写入 Nginx 安全入口配置（端口 ${PANEL_PORT} / 入口 /${PANEL_ENTRY}）"
mkdir -p /etc/nginx/conf.d
cat > /etc/nginx/conf.d/panel.conf <<EOF
# 由 XHU-GoPanel install.sh 生成；如需查看访问地址请执行 xhu-panel
server {
    listen ${PANEL_PORT} default_server;
    server_name _;
    root ${INSTALL_DIR}/ui;
    index index.html;

    # 仅 /${PANEL_ENTRY}/ 可进入面板，其余路径一律 404
    location = /${PANEL_ENTRY} {
        return 302 /${PANEL_ENTRY}/;
    }

    location ^~ /${PANEL_ENTRY}/api/ {
        proxy_pass ${UPSTREAM}/api/;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_connect_timeout 60s;
        proxy_send_timeout 3600s;
        proxy_read_timeout 3600s;
    }

    # 前端为 hash 路由，alias 直接映射静态目录即可；避免 alias + try_files 的路径歧义
    location ^~ /${PANEL_ENTRY}/ {
        alias ${INSTALL_DIR}/ui/;
    }

    location / {
        return 404;
    }

    gzip on;
    gzip_types text/plain text/css application/json application/javascript text/xml application/xml image/svg+xml image/webp;
}
EOF

nginx -t
systemctl enable --now nginx
systemctl reload nginx

echo "==> 放行防火墙端口 ${PANEL_PORT}"
allow_firewall_port "$PANEL_PORT"

# ---------- 4. 安装查看入口命令 ----------
cat > /usr/local/bin/xhu-panel <<EOF
#!/usr/bin/env bash
# 查看熙弧面板访问入口
ENV_FILE="${ENV_FILE}"
PORT="\$(grep '^PANEL_PORT=' "\$ENV_FILE" 2>/dev/null | tail -n 1 | cut -d= -f2- || true)"
ENTRY="\$(grep '^PANEL_ENTRY=' "\$ENV_FILE" 2>/dev/null | tail -n 1 | cut -d= -f2- || true)"
USER="\$(grep '^PANEL_ADMIN_USER=' "\$ENV_FILE" 2>/dev/null | tail -n 1 | cut -d= -f2- || echo admin)"
echo "面板状态：\$(systemctl is-active panel-go 2>/dev/null || echo unknown)"
echo "访问地址：http://\$(hostname -I 2>/dev/null | awk '{print \$1}'):\${PORT:-未配置}/\${ENTRY:-未配置}/"
echo "管理账号：\${USER}"
echo "凭据文件：\${ENV_FILE}（0600）"
EOF
chmod 0755 /usr/local/bin/xhu-panel

# ---------- 5. 本地验证与输出 ----------
echo "==> 本地验证"
curl -fsS -m 5 "${UPSTREAM}/api/health" >/dev/null && echo "后端 API：正常"
curl -sS -m 5 -o /dev/null -w "入口首页 HTTP=%{http_code}\n" "http://127.0.0.1:${PANEL_PORT}/${PANEL_ENTRY}/"

PUBLIC_IP="$(detect_public_ip)"
echo
echo "==================== 安装完成 ===================="
echo "面板状态：$(systemctl is-active panel-go)"
echo "访问地址：http://${PUBLIC_IP}:${PANEL_PORT}/${PANEL_ENTRY}/"
echo "面板端口：${PANEL_PORT}（随机 5 位数字）"
echo "安全入口：/${PANEL_ENTRY}/（随机 8 位字母数字）"
echo "管理账号：$(env_get PANEL_ADMIN_USER)"
echo "查询命令：xhu-panel"
if [ -n "$GENERATED_PWD" ]; then
  echo "初始管理员密码：${GENERATED_PWD}"
  echo "请登录后立即在「设置 → 管理员账号」修改密码（在线改密会自动转为 PBKDF2 哈希）。"
fi
echo "=================================================="
