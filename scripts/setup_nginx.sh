#!/usr/bin/env bash
# 熙弧面板 · XHU-GoPanel —— 一键配置 Nginx 安全入口
# 适用：已用 install.sh 安装面板本体（后端监听 127.0.0.1:8777），
#       或旧版 80 端口面板需要升级为「随机 5 位端口 + 8 位安全入口」。
# 若 panel.env 中已有 PANEL_PORT / PANEL_ENTRY，则沿用原值不变。
# 用法：sudo bash setup_nginx.sh
set -euo pipefail

[ "$(id -u)" -eq 0 ] || { echo "请以 root 运行：sudo bash setup_nginx.sh"; exit 1; }
INSTALL_DIR="${INSTALL_DIR:-/opt/panel-go}"
UI_DIR="${INSTALL_DIR}/ui"
ENV_FILE="${INSTALL_DIR}/data/panel.env"
UPSTREAM="http://127.0.0.1:8777"

env_get() {
  [ -f "$ENV_FILE" ] || return 0
  grep -E "^$1=" "$ENV_FILE" | tail -n 1 | cut -d= -f2- || true
}
env_set() {
  local key="$1" val="$2" tmp
  tmp="$(mktemp)"
  if [ -f "$ENV_FILE" ]; then
    awk -v k="$key" -v v="$val" '
      BEGIN { found = 0 }
      index($0, k "=") == 1 { if (!found) { print k "=" v; found = 1 } next }
      { print }
      END { if (!found) print k "=" v }
    ' "$ENV_FILE" > "$tmp"
  else
    printf '%s=%s\n' "$key" "$val" > "$tmp"
    chmod 0600 "$tmp"
  fi
  cat "$tmp" > "$ENV_FILE"
  chmod 0600 "$ENV_FILE"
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
      printf '%s' "$p"; return 0
    fi
  done
  echo "无法分配可用随机端口" >&2; return 1
}
random_entry() {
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

echo "==> 检查并启动面板后端"
if ! systemctl is-active --quiet panel-go; then
  systemctl enable --now panel-go || true
fi
sleep 1
if ! curl -fsS -m 5 "${UPSTREAM}/api/health" >/dev/null 2>&1; then
  echo "警告：${UPSTREAM}/api/health 暂未响应，请检查 systemctl status panel-go"
fi

PANEL_PORT="$(env_get PANEL_PORT)"
PANEL_ENTRY="$(env_get PANEL_ENTRY)"
if [ -z "$PANEL_PORT" ]; then PANEL_PORT="$(random_port)"; env_set PANEL_PORT "$PANEL_PORT"; fi
if [ -z "$PANEL_ENTRY" ]; then PANEL_ENTRY="$(random_entry)"; env_set PANEL_ENTRY "$PANEL_ENTRY"; fi

echo "==> 安装 Nginx（如未安装）"
if ! command -v nginx >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq nginx
  elif command -v yum >/dev/null 2>&1; then
    yum install -y -q nginx
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y -q nginx
  else
    echo "无法自动安装 Nginx，请手动安装后重试"; exit 1
  fi
fi

echo "==> 写入 Nginx 安全入口配置（端口 ${PANEL_PORT} / 入口 /${PANEL_ENTRY}）"
mkdir -p /etc/nginx/conf.d
cat > /etc/nginx/conf.d/panel.conf <<EOF
# 由 XHU-GoPanel setup_nginx.sh 生成；如需查看访问地址请执行 xhu-panel
server {
    listen ${PANEL_PORT} default_server;
    server_name _;
    root ${UI_DIR};
    index index.html;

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
        alias ${UI_DIR}/;
    }

    location / {
        return 404;
    }

    gzip on;
    gzip_types text/plain text/css application/json application/javascript text/xml application/xml image/svg+xml image/webp;
}
EOF

echo "==> 校验并重载 Nginx"
nginx -t
systemctl enable --now nginx
systemctl reload nginx

echo "==> 放行防火墙端口 ${PANEL_PORT}"
allow_firewall_port "$PANEL_PORT"

cat > /usr/local/bin/xhu-panel <<EOF
#!/usr/bin/env bash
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

echo "==> 本地验证"
curl -fsS -m 5 "${UPSTREAM}/api/health" >/dev/null && echo "后端 API：正常"
curl -sS -m 5 -o /dev/null -w "入口首页 HTTP=%{http_code}\n" "http://127.0.0.1:${PANEL_PORT}/${PANEL_ENTRY}/"
PUBLIC_IP="$(curl -fsS -m 3 https://api.ipify.org 2>/dev/null || hostname -I 2>/dev/null | awk '{print $1}' || echo '<服务器IP>')"
echo "完成：浏览器访问 http://${PUBLIC_IP}:${PANEL_PORT}/${PANEL_ENTRY}/"
