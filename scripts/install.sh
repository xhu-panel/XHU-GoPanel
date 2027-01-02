#!/usr/bin/env bash
# 熙弧面板 · XHU-GoPanel —— 一键安装脚本
# 只安装面板本体（自带随机端口 + 8 位安全入口），不安装任何运行环境；
# Nginx / MySQL / PHP / Docker 等请登录面板后在「软件商店」自行选择安装。
# 用法：sudo bash install.sh
# 更新已有面板（无需重装）：sudo bash <(wget -qO- https://raw.githubusercontent.com/xhu-panel/XHU-GoPanel/main/scripts/update.sh)
# 可选：sudo VERSION=v1.4.0 PANEL_ADMIN_USER=admin PANEL_ADMIN_PASSWORD='your-pass' bash install.sh
# 可选：sudo PANEL_PORT=38271 PANEL_ENTRY=a7Kp9Qm2 bash install.sh（手动指定入口，不推荐）
set -euo pipefail

VERSION="${VERSION:-v1.4.0}"
REPO="xhu-panel/XHU-GoPanel"
INSTALL_DIR="${INSTALL_DIR:-/opt/panel-go}"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
UPSTREAM="http://127.0.0.1:8777"
LOG_FILE="/var/log/xhu-panel-install.log"

[ "$(id -u)" -eq 0 ] || { echo "请以 root 运行：sudo bash install.sh"; exit 1; }
for cmd in tar systemctl; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "缺少依赖：$cmd，请先安装"; exit 1; }
done

# FD 3 保留真实终端，安装过程所有子命令输出全部重定向到日志
exec 3>&1
: > "$LOG_FILE" 2>/dev/null || true
TMP_DIR="$(mktemp -d)"
PROG_STATE="${TMP_DIR}/progress"
BAR_PID=""

# ---------- 进度条 ----------
FULL_BLOCK='██████████████████████████████'
EMPTY_BLOCK='░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░'
set_stage() {
  printf '%s|%s|%s\n' "$1" "$2" "$3" > "$PROG_STATE"
}
progress_loop() {
  local cur=0 ceil=0 label='初始化' width=30 pct
  while [ -f "$PROG_STATE" ]; do
    IFS='|' read -r cur ceil label < "$PROG_STATE" 2>/dev/null || true
    [ -n "${ceil:-}" ] || ceil=0
    [ -n "${label:-}" ] || label='初始化'
    if [ "$cur" -lt "$ceil" ]; then
      cur=$((cur + 1))
      printf '%s|%s|%s\n' "$cur" "$ceil" "$label" > "$PROG_STATE"
    fi
    pct=$((cur * width / 100))
    [ "$pct" -le "$width" ] || pct="$width"
    printf '\r\033[K 熙弧面板安装中  [%s%s] %3d%%  %s' \
      "${FULL_BLOCK:0:pct}" "${EMPTY_BLOCK:0:width-pct}" "$cur" "$label" >&3
    sleep 0.18
  done
}

cleanup() {
  local rc=$?
  [ -n "$BAR_PID" ] && kill "$BAR_PID" 2>/dev/null || true
  [ -n "$BAR_PID" ] && wait "$BAR_PID" 2>/dev/null || true
  if [ "$rc" -ne 0 ]; then
    printf '\r\033[K\n' >&3
    echo "安装失败（退出码 ${rc}），日志：${LOG_FILE}" >&3
    tail -n 15 "$LOG_FILE" 2>/dev/null >&3 || true
  fi
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

# ---------- 工具函数 ----------
env_get() {
  local key="$1" file="${INSTALL_DIR}/data/panel.env"
  [ -f "$file" ] || return 0
  grep -E "^${key}=" "$file" | tail -n 1 | cut -d= -f2- || true
}

env_set() {
  local key="$1" val="$2" file="${INSTALL_DIR}/data/panel.env" tmp
  mkdir -p "$(dirname "$file")"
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
  fi
  cat "$tmp" > "$file"
  chmod 0600 "$file"
  rm -f "$tmp"
}

env_unset() {
  local key="$1" file="${INSTALL_DIR}/data/panel.env" tmp
  [ -f "$file" ] || return 0
  tmp="$(mktemp)"
  awk -v k="$key" 'index($0, k "=") != 1 { print }' "$file" > "$tmp"
  cat "$tmp" > "$file"
  chmod 0600 "$file"
  rm -f "$tmp"
}

random_str() {
  local len="$1" chars="$2" out='' b
  local n=${#chars}
  for b in $(od -An -tu1 -N"$len" /dev/urandom); do
    out+="${chars:$((b % n)):1}"
  done
  printf '%s' "$out"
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
  echo "无法分配可用随机端口，请手动指定 PANEL_PORT" >&3
  return 1
}

random_entry() {
  # 去掉 0/O/1/l/I 等易混字符，8 位字母数字混合
  random_str 8 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'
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

os_get() {
  [ -f /etc/os-release ] || return 0
  grep -E "^$1=" /etc/os-release | head -n 1 | cut -d= -f2- | tr -d '"'
}

# 纯净系统可能缺少 curl，按发行版自动补装；所有输出由 install_main 重定向到日志
ensure_curl() {
  command -v curl >/dev/null 2>&1 && return 0
  echo "[deps] 未检测到 curl，自动补装"
  local dep_id dep_codename
  dep_id="$(os_get ID)"
  dep_codename="$(os_get VERSION_CODENAME)"
  case "$dep_id" in
    debian|ubuntu|anduinos|linuxmint|raspbian|kali)
      if ! apt-get update -qq; then
        if [ "$dep_codename" = "bullseye" ] || [ "$dep_codename" = "buster" ] || [ "$dep_codename" = "stretch" ]; then
          echo "[deps] 检测到 EOL 系统（${dep_codename}），切换归档源"
          if [ -f /etc/apt/sources.list ]; then
            sed -i 's|deb.debian.org/debian-security|archive.debian.org/debian-security|g; s|deb.debian.org/debian|archive.debian.org/debian|g' /etc/apt/sources.list
          fi
          printf 'Acquire::Check-Valid-Until "false";\n' > /etc/apt/apt.conf.d/99no-check-valid-until
          apt-get -o Acquire::Check-Valid-Until=false update -qq || {
            printf 'deb [check-valid-until=no] http://archive.debian.org/debian %s main\ndeb [check-valid-until=no] http://archive.debian.org/debian-security %s-security main\n' \
              "$dep_codename" "$dep_codename" > /etc/apt/sources.list
            apt-get -o Acquire::Check-Valid-Until=false update -qq
          }
        fi
      fi
      DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl
      ;;
    centos|rhel|rocky|almalinux|ol|fedora)
      if command -v dnf >/dev/null 2>&1; then
        dnf install -y -q curl
      elif command -v yum >/dev/null 2>&1; then
        yum install -y -q curl
      else
        echo "[deps] 未找到 dnf/yum，无法自动补装 curl" >&2
        return 1
      fi
      ;;
    alpine)
      apk add --no-cache -q curl
      ;;
    arch|manjaro)
      pacman -Sy --noconfirm curl
      ;;
    *)
      echo "[deps] 未识别发行版（${dep_id:-unknown}），请手动安装 curl" >&2
      return 1
      ;;
  esac
  command -v curl >/dev/null 2>&1 || { echo "[deps] curl 补装失败" >&2; return 1; }
  echo "[deps] curl 已就绪"
}

# 安装前识别系统并执行对应的软件源索引更新（不安装任何环境；失败不阻断面板安装）
preflight_system() {
  OS_PRETTY="$(os_get PRETTY_NAME)"
  [ -n "$OS_PRETTY" ] || OS_PRETTY="$(uname -s)"
  OS_ID="$(os_get ID)"
  OS_VERSION="$(os_get VERSION_ID)"
  OS_CODENAME="$(os_get VERSION_CODENAME)"
  UPDATE_CMD=""
  UPDATE_STATUS=""
  UPDATE_FIX=""

  case "$OS_ID" in
    debian|ubuntu|anduinos|linuxmint|raspbian|kali)
      UPDATE_CMD="apt-get update"
      if apt-get update -qq; then
        UPDATE_STATUS="已更新（${UPDATE_CMD}）"
      else
        if [ "$OS_CODENAME" = "bullseye" ] || [ "$OS_CODENAME" = "buster" ] || [ "$OS_CODENAME" = "stretch" ]; then
          UPDATE_STATUS="需要修复（系统已过维护期）"
          UPDATE_FIX="printf 'deb [check-valid-until=no] http://archive.debian.org/debian ${OS_CODENAME} main\\ndeb [check-valid-until=no] http://archive.debian.org/debian-security ${OS_CODENAME}-security main\\n' > /etc/apt/sources.list && apt-get -o Acquire::Check-Valid-Until=false update"
        else
          UPDATE_STATUS="更新失败（不影响面板安装）"
          UPDATE_FIX="${UPDATE_CMD}"
        fi
      fi
      ;;
    centos|rhel|rocky|almalinux|ol|fedora)
      if command -v dnf >/dev/null 2>&1; then
        UPDATE_CMD="dnf makecache"
      elif command -v yum >/dev/null 2>&1; then
        UPDATE_CMD="yum makecache"
      fi
      if [ -n "$UPDATE_CMD" ]; then
        if $UPDATE_CMD -q >/dev/null 2>&1; then
          UPDATE_STATUS="已更新（${UPDATE_CMD}）"
        else
          UPDATE_STATUS="更新失败（不影响面板安装）"
          UPDATE_FIX="${UPDATE_CMD}"
        fi
      fi
      ;;
    alpine)
      UPDATE_CMD="apk update"
      if apk update -q >/dev/null 2>&1; then
        UPDATE_STATUS="已更新（${UPDATE_CMD}）"
      else
        UPDATE_STATUS="更新失败（不影响面板安装）"
        UPDATE_FIX="${UPDATE_CMD}"
      fi
      ;;
    *)
      UPDATE_STATUS="未识别发行版，已跳过"
      ;;
  esac
  # 预检与修复建议仅写入安装日志，不在终端展示
  echo "[preflight] OS=${OS_PRETTY} update=${UPDATE_STATUS}"
  if [ -n "$UPDATE_FIX" ]; then
    echo "[preflight] fix=${UPDATE_FIX}"
  fi
  return 0
}

# ---------- 安装主流程（日志静默） ----------
install_main() {
  ENV_FILE="${INSTALL_DIR}/data/panel.env"

  # 1. 自动补装 curl（纯净系统）、系统预检与软件源索引更新
  set_stage 0 10 "识别系统并更新软件源"
  ensure_curl
  preflight_system
  set_stage 10 12 "识别系统并更新软件源"

  # 2. 下载面板本体
  set_stage 12 26 "下载面板本体"
  curl -fsSL --retry 3 -o "$TMP_DIR/panel-go" "${BASE_URL}/panel-go-linux-amd64"
  curl -fsSL --retry 3 -o "$TMP_DIR/ui.tar.gz" "${BASE_URL}/dist.tar.gz"
  set_stage 26 30 "下载面板本体"

  # 3. 安装面板文件
  set_stage 30 42 "安装面板文件"
  systemctl disable --now panel-go >/dev/null 2>&1 || true
  mkdir -p "${INSTALL_DIR}/ui" "${INSTALL_DIR}/data"
  tar -xzf "$TMP_DIR/ui.tar.gz" -C "${INSTALL_DIR}/ui"
  install -m 0755 "$TMP_DIR/panel-go" "${INSTALL_DIR}/panel-go"
  set_stage 42 46 "安装面板文件"

  # 4. 每次安装都重新随机生成账号、密码、端口、安全入口
  set_stage 46 58 "生成随机凭据与安全入口"
  if [ -n "${PANEL_ADMIN_USER:-}" ]; then
    ADMIN_USER="$PANEL_ADMIN_USER"
  else
    ADMIN_USER="xhu$(random_str 6 'abcdefghjkmnpqrstuvwxyz23456789')"
  fi
  if [ -n "${PANEL_ADMIN_PASSWORD:-}" ]; then
    ADMIN_PWD="$PANEL_ADMIN_PASSWORD"
  else
    ADMIN_PWD="$(random_str 16 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnopqrstuvwxyz23456789')"
  fi
  env_set PANEL_REQUIRE_AUTH 1
  env_set PANEL_ADMIN_USER "$ADMIN_USER"
  env_set PANEL_ADMIN_PASSWORD "$ADMIN_PWD"
  # 清除在线改密生成的 PBKDF2 哈希，否则会优先于新明文密码
  env_unset PANEL_ADMIN_PASSWORD_HASH

  if [ -n "${PANEL_PORT:-}" ]; then
    PANEL_PORT="$PANEL_PORT"
  else
    PANEL_PORT="$(random_port)"
  fi
  if [ -n "${PANEL_ENTRY:-}" ]; then
    PANEL_ENTRY="$PANEL_ENTRY"
  else
    PANEL_ENTRY="$(random_entry)"
  fi
  env_set PANEL_PORT "$PANEL_PORT"
  env_set PANEL_ENTRY "$PANEL_ENTRY"
  env_set PANEL_VERSION "$VERSION"
  set_stage 58 62 "生成随机凭据与安全入口"

  # 5. 安装 systemd 服务
  set_stage 62 74 "配置系统服务"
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
  set_stage 74 78 "配置系统服务"

  # 6. 移除旧版安装器生成的 Nginx 面板入口配置（新版由面板自带入口，避免端口冲突）
  set_stage 78 86 "清理旧入口配置"
  if [ -f /etc/nginx/conf.d/panel.conf ] && grep -q 'XHU-GoPanel install.sh' /etc/nginx/conf.d/panel.conf; then
    rm -f /etc/nginx/conf.d/panel.conf
    if command -v nginx >/dev/null 2>&1 && systemctl is-active --quiet nginx; then
      nginx -t >/dev/null 2>&1 && systemctl reload nginx >/dev/null 2>&1 || true
    fi
  fi
  set_stage 86 88 "清理旧入口配置"

  # 7. 放行防火墙端口
  set_stage 88 92 "放行防火墙端口"
  allow_firewall_port "$PANEL_PORT"
  set_stage 92 94 "放行防火墙端口"

  # 8. 安装 xhu 管理命令（xhu gopanel ...），并保留 xhu-panel 兼容入口
  cat > /usr/local/bin/xhu <<'XHU_CLI'
#!/usr/bin/env bash
# 熙弧面板 · XHU-GoPanel 命令行管理入口
set -uo pipefail

ENV_FILE="${XHU_GOPANEL_ENV:-XHU_DEFAULT_ENV_FILE}"
SERVICE="panel-go"
INSTALL_DIR="$(dirname "$(dirname "$ENV_FILE")")"
LOG_FILE="/var/log/xhu-panel-install.log"

env_get() {
  [ -f "$ENV_FILE" ] || return 0
  grep -E "^${1}=" "$ENV_FILE" | tail -n 1 | cut -d= -f2- || true
}
env_set() {
  local key="$1" val="$2" tmp
  mkdir -p "$(dirname "$ENV_FILE")"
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
  fi
  cat "$tmp" > "$ENV_FILE"
  chmod 0600 "$ENV_FILE"
  rm -f "$tmp"
}
env_unset() {
  local key="$1" tmp
  [ -f "$ENV_FILE" ] || return 0
  tmp="$(mktemp)"
  awk -v k="$key" 'index($0, k "=") != 1 { print }' "$ENV_FILE" > "$tmp"
  cat "$tmp" > "$ENV_FILE"
  chmod 0600 "$ENV_FILE"
  rm -f "$tmp"
}
panel_ip() {
  local ip
  ip="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
  [ -n "$ip" ] || ip="$(ip -4 addr show scope global 2>/dev/null | awk '/inet /{print $2;exit}' | cut -d/ -f1 || true)"
  printf '%s' "${ip:-<服务器IP>}"
}
panel_url() {
  local port entry
  port="$(env_get PANEL_PORT)"
  entry="$(env_get PANEL_ENTRY)"
  printf 'http://%s:%s/%s/\n' "$(panel_ip)" "${port:-未配置}" "${entry:-未配置}"
}
show_info() {
  local status port entry user ver
  status="$(systemctl is-active "$SERVICE" 2>/dev/null || echo unknown)"
  port="$(env_get PANEL_PORT)"
  entry="$(env_get PANEL_ENTRY)"
  user="$(env_get PANEL_ADMIN_USER)"
  ver="$(env_get PANEL_VERSION)"
  cat <<EOF

==================== 熙弧面板 · 面板信息 ====================
面板版本：${ver:-未知}
面板状态：${status}
访问地址：$(panel_url)
面板端口：${port:-未配置}
安全入口：/${entry:-未配置}/
管理账号：${user:-未配置}
凭据文件：${ENV_FILE}（0600）
安装日志：${LOG_FILE}
============================================================
EOF
}
usage() {
  cat <<EOF
熙弧面板 · XHU-GoPanel 管理命令

用法：xhu [gopanel] <子命令> [参数]

  info                     查看面板信息（默认）
  url                      仅输出访问地址
  update [版本]            更新面板到指定版本或最新版（保留端口/入口/账号/数据）
  update --check           仅检查是否有新版本
  rollback [备份名]        回滚到最近一次更新前的面板程序
  start|stop|restart       启动 / 停止 / 重启面板服务
  status                   查看面板服务状态
  log [-n N]               查看面板运行日志（默认 50 行）
  passwd <新密码>          修改管理员密码（至少 8 位）
  uninstall [--keep-data]  卸载面板（--keep-data 保留数据目录）

示例：
  xhu gopanel
  xhu gopanel update
  xhu gopanel update v1.4.0
  xhu gopanel rollback
  xhu gopanel restart
  xhu gopanel passwd 'MyNewPass123'
  xhu gopanel uninstall --keep-data
EOF
}

cmd="${1:-}"
[ $# -gt 0 ] && shift || true
if [ "$cmd" = "gopanel" ] || [ "$cmd" = "panel" ]; then
  if [ $# -gt 0 ]; then cmd="$1"; shift; else cmd="info"; fi
elif [ -z "$cmd" ]; then
  cmd="menu"
fi

case "$cmd" in
  menu)
    show_info
    echo
    usage
    ;;
  info)
    show_info
    ;;
  url)
    panel_url
    ;;
  update|rollback)
    if [ ! -x /usr/local/bin/xhu-update ]; then
      echo "更新执行器缺失，正在引导安装..." >&2
      curl -fsSL -m 20 -o /tmp/xhu-update-bootstrap "https://raw.githubusercontent.com/xhu-panel/XHU-GoPanel/main/scripts/update.sh" \
        || { echo "下载更新执行器失败，请检查网络后重试" >&2; exit 1; }
      install -m 0755 /tmp/xhu-update-bootstrap /usr/local/bin/xhu-update
      rm -f /tmp/xhu-update-bootstrap
    fi
    if [ "$cmd" = "update" ]; then
      exec /usr/local/bin/xhu-update "$@"
    fi
    exec /usr/local/bin/xhu-update --rollback "$@"
    ;;
  start|stop|restart|status)
    systemctl "$cmd" "$SERVICE"
    ;;
  log)
    lines=50
    if [ "${1:-}" = "-n" ]; then lines="${2:-50}"; fi
    if command -v journalctl >/dev/null 2>&1; then
      journalctl -u "$SERVICE" -n "$lines" --no-pager 2>/dev/null || tail -n "$lines" "$LOG_FILE"
    else
      tail -n "$lines" "$LOG_FILE" 2>/dev/null || echo "日志文件不存在：${LOG_FILE}"
    fi
    ;;
  passwd)
    new="${1:-}"
    if [ -z "$new" ] || [ "${#new}" -lt 8 ]; then
      echo "用法：xhu gopanel passwd <新密码>（至少 8 位）" >&2
      exit 1
    fi
    if [ ! -f "$ENV_FILE" ]; then
      echo "未找到凭据文件：${ENV_FILE}" >&2
      exit 1
    fi
    env_set PANEL_ADMIN_PASSWORD "$new"
    env_unset PANEL_ADMIN_PASSWORD_HASH
    systemctl restart "$SERVICE"
    echo "管理员密码已更新，请使用新密码登录面板。"
    ;;
  uninstall)
    keep_data=0
    [ "${1:-}" = "--keep-data" ] && keep_data=1
    if [ "$keep_data" -eq 0 ] && [ "${1:-}" != "--yes" ]; then
      echo "警告：将停止并删除面板服务、命令与面板文件，数据目录 ${INSTALL_DIR}/data 也会被删除且不可恢复。" >&2
      printf '确认卸载请输入 yes：'
      read -r confirm || true
      [ "$confirm" = "yes" ] || { echo "已取消"; exit 0; }
    fi
    systemctl disable --now "$SERVICE" >/dev/null 2>&1 || true
    rm -f "/etc/systemd/system/${SERVICE}.service" /usr/local/bin/xhu /usr/local/bin/xhu-panel /usr/local/bin/xhu-update
    systemctl daemon-reload >/dev/null 2>&1 || true
    if [ "$keep_data" -eq 0 ]; then
      rm -rf "$INSTALL_DIR"
    else
      rm -f "${INSTALL_DIR}/panel-go"
      rm -rf "${INSTALL_DIR}/ui"
      echo "已保留数据目录：${INSTALL_DIR}/data"
    fi
    if [ -f /etc/nginx/conf.d/panel.conf ] && grep -q 'XHU-GoPanel install.sh' /etc/nginx/conf.d/panel.conf; then
      rm -f /etc/nginx/conf.d/panel.conf
      if command -v nginx >/dev/null 2>&1 && nginx -t >/dev/null 2>&1; then
        systemctl reload nginx >/dev/null 2>&1 || true
      fi
    fi
    echo "熙弧面板已卸载。"
    ;;
  help|-h|--help)
    usage
    ;;
  *)
    echo "未知子命令：${cmd}" >&2
    usage >&2
    exit 1
    ;;
esac
XHU_CLI
  sed -i "s#XHU_DEFAULT_ENV_FILE#${ENV_FILE}#g" /usr/local/bin/xhu
  chmod 0755 /usr/local/bin/xhu
  cat > /usr/local/bin/xhu-panel <<'EOF'
#!/usr/bin/env bash
exec /usr/local/bin/xhu gopanel info "$@"
EOF
  chmod 0755 /usr/local/bin/xhu-panel

  # 8.1 安装面板更新执行器（供面板内一键更新与 xhu gopanel update 使用；失败不阻断安装）
  if curl -fsSL -m 20 -o "$TMP_DIR/xhu-update" "https://raw.githubusercontent.com/${REPO}/main/scripts/update.sh"; then
    install -m 0755 "$TMP_DIR/xhu-update" /usr/local/bin/xhu-update
  else
    echo "[update] 更新执行器下载失败，可稍后运行引导更新脚本获取" >> "$LOG_FILE"
  fi

  # 9. 本地验证（面板自带入口 + 后端 API 反代）
  set_stage 94 99 "校验面板服务"
  curl -fsS -m 5 "${UPSTREAM}/api/health" >/dev/null
  [ "$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "http://127.0.0.1:${PANEL_PORT}/${PANEL_ENTRY}/")" = "200" ]
  curl -fsS -m 5 "http://127.0.0.1:${PANEL_PORT}/${PANEL_ENTRY}/api/auth/status" >/dev/null
  set_stage 99 100 "校验面板服务"
}

# 启动进度条并静默执行安装
set_stage 0 2 "识别系统并更新软件源"
progress_loop &
BAR_PID=$!
install_main > "$LOG_FILE" 2>&1

# 收尾进度条，只输出面板信息
kill "$BAR_PID" 2>/dev/null || true
wait "$BAR_PID" 2>/dev/null || true
BAR_PID=""
printf '\r\033[K' >&3

PUBLIC_IP="$(detect_public_ip)"
PANEL_STATUS="$(systemctl is-active panel-go 2>/dev/null || echo unknown)"
cat >&3 <<EOF

==================== 熙弧面板 · 安装完成 ====================
面板状态：${PANEL_STATUS}
访问地址：http://${PUBLIC_IP}:${PANEL_PORT}/${PANEL_ENTRY}/
面板端口：${PANEL_PORT}（随机 5 位数字）
安全入口：/${PANEL_ENTRY}/（随机 8 位字母数字）
管理账号：${ADMIN_USER}（每次安装随机生成）
管理密码：${ADMIN_PWD}（每次安装随机生成）
查询命令：xhu gopanel
============================================================
EOF
