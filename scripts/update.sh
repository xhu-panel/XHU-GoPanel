#!/usr/bin/env bash
# 熙弧面板 · XHU-GoPanel —— 面板更新引擎（无需重装系统）
# 用法：
#   sudo bash update.sh [v1.4.0]                     更新到指定版本或 GitHub 最新版
#   sudo bash update.sh --check                      仅检查版本
#   sudo bash update.sh --rollback [备份文件名]       回滚到最近一次更新前的面板程序
#   sudo bash update.sh --install-engine             仅安装/刷新更新执行器
# 开发期免 Release：
#   PANEL_UPDATE_BASE_URL=file:///root/builds sudo bash update.sh v1.4.0
#   sudo bash update.sh --local ./panel-go ./dist.tar.gz
# 说明：全程保留 /opt/panel-go/data/panel.env（随机端口、8 位安全入口、账号密码）与全部业务数据。
set -uo pipefail

REPO="xhu-panel/XHU-GoPanel"
INSTALL_DIR="${INSTALL_DIR:-/opt/panel-go}"
ENV_FILE="${INSTALL_DIR}/data/panel.env"
STATUS_FILE="${INSTALL_DIR}/data/update_status.json"
UPDATE_LOG="/var/log/xhu-panel-update.log"
BACKUP_DIR="${INSTALL_DIR}/backups"
ENGINE="${PANEL_UPDATE_ENGINE:-/usr/local/bin/xhu-update}"
UPSTREAM="http://127.0.0.1:8777"
RAW_BASE="https://raw.githubusercontent.com/${REPO}/main"
API_URL="${PANEL_UPDATE_API:-https://api.github.com/repos/${REPO}/releases/latest}"
STARTED_AT="$(date +%s)000"
FROM_VERSION=""
TO_VERSION=""
BACKUP_NAME=""
CURRENT_STEP="初始化"
CURRENT_PROGRESS=0

[ "$(id -u)" -eq 0 ] || { echo "请以 root 运行：sudo bash update.sh" >&2; exit 1; }
mkdir -p "$(dirname "$UPDATE_LOG")" 2>/dev/null || true

# 由面板后端触发时，输出全部写日志，避免污染调用方
if [ "${PANEL_UPDATE_DETACH:-0}" = "1" ]; then
  exec >> "$UPDATE_LOG" 2>&1
fi

log() { printf '[%s] %s\n' "$(date '+%F %T')" "$*" | tee -a "$UPDATE_LOG" 2>/dev/null || true; }
die() { log "ERROR: $*"; write_state "false" "$CURRENT_STEP" "$CURRENT_PROGRESS" "false" "$*" "$(date +%s)000"; exit 1; }

json_escape() {
  printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' -e 's/\r/ /g' -e 's/\n/ /g' | tr '\n' ' '
}

write_state() {
  local running="$1" step="$2" progress="$3" success="$4" err="$5" finished="$6"
  [ -d "$(dirname "$STATUS_FILE")" ] || mkdir -p "$(dirname "$STATUS_FILE")"
  local e_step e_err e_from e_to
  e_step="$(json_escape "$step")"
  e_err="$(json_escape "$err")"
  e_from="$(json_escape "$FROM_VERSION")"
  e_to="$(json_escape "$TO_VERSION")"
  cat > "${STATUS_FILE}.tmp" <<EOF
{"running":${running},"step":"${e_step}","progress":${progress},"fromVersion":"${e_from}","toVersion":"${e_to}","success":${success},"error":"${e_err}","backup":"${BACKUP_NAME}","startedAt":${STARTED_AT},"finishedAt":${finished}}
EOF
  mv -f "${STATUS_FILE}.tmp" "$STATUS_FILE"
  chmod 0600 "$STATUS_FILE"
}

stage() {
  CURRENT_STEP="$1"
  CURRENT_PROGRESS="$2"
  write_state true "$1" "$2" false "" 0
  log "[${2}%] $1"
}

env_get() {
  local key="$1"
  [ -f "$ENV_FILE" ] || return 0
  grep -E "^${key}=" "$ENV_FILE" | tail -n 1 | cut -d= -f2- || true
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

fetch_asset() {
  local url="$1" dest="$2"
  if [[ "$url" == file://* ]]; then
    local src="${url#file://}"
    [ -f "$src" ] || { echo "本地文件不存在：$src" >&2; return 1; }
    cp -f "$src" "$dest"
  else
    curl -fsSL --retry 3 --connect-timeout 10 -m 240 -o "$dest" "$url"
  fi
}

latest_version() {
  command -v curl >/dev/null 2>&1 || { echo "缺少 curl" >&2; return 1; }
  curl -fsSL -m 12 -H 'Accept: application/vnd.github+json' -H 'User-Agent: XHU-GoPanel-Updater' "$API_URL" \
    | grep -m1 '"tag_name"' | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/'
}

panel_health() {
  local port entry
  port="$(env_get PANEL_PORT)"
  entry="$(env_get PANEL_ENTRY)"
  curl -fsS -m 2 "${UPSTREAM}/api/health" >/dev/null 2>&1 || return 1
  if [ -n "$port" ] && [ -n "$entry" ]; then
    curl -fsS -m 2 -o /dev/null "http://127.0.0.1:${port}/${entry}/" || return 1
  fi
  return 0
}

wait_healthy() {
  local i
  for i in $(seq 1 20); do
    if panel_health; then return 0; fi
    sleep 0.5
  done
  return 1
}

refresh_cli() {
  # 引导/更新后顺带刷新 xhu 命令行，使旧版安装也能获得 update 子命令；失败不阻断更新
  local cli_tmp
  cli_tmp="$(mktemp)"
  if curl -fsSL -m 15 -o "$cli_tmp" "${RAW_BASE}/scripts/install.sh" 2>/dev/null \
    && sed -n "/^cat > \/usr\/local\/bin\/xhu <<'XHU_CLI'$/,/^XHU_CLI$/p" "$cli_tmp" \
      | sed '1d;$d' > "${cli_tmp}.cli" \
    && [ -s "${cli_tmp}.cli" ]; then
    local old_env
    old_env="$(env_get XHU_GOPANEL_ENV)"
    [ -n "$old_env" ] || old_env="$ENV_FILE"
    sed -i "s#XHU_DEFAULT_ENV_FILE#${old_env}#g" "${cli_tmp}.cli"
    install -m 0755 "${cli_tmp}.cli" /usr/local/bin/xhu
    log "xhu 命令行已刷新"
  fi
  rm -f "$cli_tmp" "${cli_tmp}.cli"
}

install_engine() {
  if [ "$(readlink -f "$0")" != "$(readlink -f "$ENGINE")" ]; then
    install -m 0755 "$0" "$ENGINE"
    log "更新执行器已安装：${ENGINE}"
  fi
}

do_rollback() {
  local backup="$1"
  local backup_path="${BACKUP_DIR}/${backup}"
  [ -f "$backup_path" ] || die "回滚备份不存在：${backup_path}"
  tar -tzf "$backup_path" | grep -qx 'panel-go' || die "备份内容不含面板程序：${backup}"
  stage "正在回滚面板程序" 55
  local old_version
  old_version="$(env_get PANEL_VERSION)"
  if ! tar -xzf "$backup_path" -C "$INSTALL_DIR" panel-go ui; then
    die "回滚解压失败"
  fi
  chmod 0755 "${INSTALL_DIR}/panel-go"
  if [ -n "$old_version" ]; then env_set PANEL_VERSION "$old_version"; fi
  stage "重启面板服务" 80
  systemctl restart panel-go || die "回滚后重启失败"
  if ! wait_healthy; then die "回滚后面板健康检查未通过，请检查日志：${UPDATE_LOG}"; fi
  stage "回滚完成" 100
  write_state false "回滚完成" 100 true "" "$(date +%s)000"
  log "回滚成功：${backup}"
  show_info "回滚完成"
}

show_info() {
  local title="$1" status port entry
  status="$(systemctl is-active panel-go 2>/dev/null || echo unknown)"
  port="$(env_get PANEL_PORT)"
  entry="$(env_get PANEL_ENTRY)"
  cat <<EOF

==================== 熙弧面板 · ${title} ====================
面板版本：${TO_VERSION:-$(env_get PANEL_VERSION)}
面板状态：${status}
访问地址：http://$(hostname -I 2>/dev/null | awk '{print $1}' || echo '<服务器IP>'):${port:-未配置}/${entry:-未配置}/
端口与入口：保持不变（/${entry:-未配置}/ · ${port:-未配置}）
备份文件：${BACKUP_NAME:-无}
更新日志：${UPDATE_LOG}
============================================================
EOF
}

# ---------- 参数解析 ----------
CMD="update"
TARGET=""
LOCAL_BIN=""
LOCAL_UI=""
while [ $# -gt 0 ]; do
  case "$1" in
    --check) CMD="check"; shift ;;
    --rollback) CMD="rollback"; TARGET="${2:-}"; shift; [ $# -gt 0 ] && shift || true ;;
    --install-engine) CMD="engine"; shift ;;
    --local) CMD="local"; LOCAL_BIN="${2:-}"; LOCAL_UI="${3:-}"; shift 3 ;;
    -h|--help)
      cat <<'EOF'
熙弧面板 · 更新引擎
用法：xhu-update [版本] | --check | --rollback [备份名] | --install-engine | --local <panel-go> <dist.tar.gz>
EOF
      exit 0 ;;
    *) TARGET="$1"; shift ;;
  esac
done

[ -f "$ENV_FILE" ] || die "未找到面板凭据文件：${ENV_FILE}，请先运行安装脚本"
FROM_VERSION="$(env_get PANEL_VERSION)"
[ -n "$FROM_VERSION" ] || FROM_VERSION="v1.3.1(及更早)"
mkdir -p "$BACKUP_DIR"

case "$CMD" in
  engine)
    install_engine
    exit 0
    ;;
  check)
    LATEST="$(latest_version || true)"
    echo "当前版本：${FROM_VERSION}"
    echo "最新版本：${LATEST:-查询失败}"
    if [ -n "$LATEST" ] && [ "$LATEST" != "$FROM_VERSION" ]; then
      echo "状态：有新版本可更新（xhu gopanel update ${LATEST}）"
    else
      echo "状态：已是最新版本"
    fi
    exit 0
    ;;
  rollback)
    install_engine
    if [ -z "$TARGET" ]; then
      TARGET="$(ls -1t "${BACKUP_DIR}"/panel-update-backup-*.tar.gz 2>/dev/null | head -n 1 | xargs -r basename || true)"
    fi
    [ -n "$TARGET" ] || die "没有找到可回滚的更新备份"
    do_rollback "$TARGET"
    exit 0
    ;;
esac

for cmd in curl tar systemctl; do
  command -v "$cmd" >/dev/null 2>&1 || die "缺少依赖：$cmd"
done

TMP_DIR="$(mktemp -d)"
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

if [ "$CMD" = "local" ]; then
  [ -f "$LOCAL_BIN" ] || die "本地面板程序不存在：$LOCAL_BIN"
  [ -f "$LOCAL_UI" ] || die "本地 UI 包不存在：$LOCAL_UI"
  TO_VERSION="${TARGET:-local}"
  cp -f "$LOCAL_BIN" "${TMP_DIR}/panel-go"
  cp -f "$LOCAL_UI" "${TMP_DIR}/dist.tar.gz"
else
  if [ -z "$TARGET" ]; then
    TARGET="${VERSION:-}"
  fi
  if [ -z "$TARGET" ]; then
    stage "查询最新版本" 4
    TARGET="$(latest_version || true)"
    [ -n "$TARGET" ] || die "无法查询 GitHub 最新版本，请检查网络或手动指定版本号"
  fi
  [[ "$TARGET" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "版本号格式无效：$TARGET"
  case "$TARGET" in v*) ;; *) TARGET="v${TARGET}" ;; esac
  TO_VERSION="$TARGET"
  BASE_URL="${PANEL_UPDATE_BASE_URL:-https://github.com/${REPO}/releases/download/${TARGET}}"
  stage "下载面板本体 (${TARGET})" 12
  fetch_asset "${BASE_URL%/}/panel-go-linux-amd64" "${TMP_DIR}/panel-go" || die "下载 panel-go-linux-amd64 失败：${BASE_URL}"
  fetch_asset "${BASE_URL%/}/dist.tar.gz" "${TMP_DIR}/dist.tar.gz" || die "下载 dist.tar.gz 失败：${BASE_URL}"
fi

stage "校验下载文件" 30
[ -s "${TMP_DIR}/panel-go" ] || die "面板程序为空"
[ -s "${TMP_DIR}/dist.tar.gz" ] || die "UI 包为空"
[ "$(head -c 4 "${TMP_DIR}/panel-go" | od -An -tx1 | tr -d ' \n')" = "7f454c46" ] || die "面板程序不是有效的 Linux ELF 可执行文件"
tar -tzf "${TMP_DIR}/dist.tar.gz" >/dev/null || die "UI 包损坏或不是有效的 tar.gz"

stage "备份当前面板程序与数据" 42
BACKUP_NAME="panel-update-backup-$(date +%Y%m%d_%H%M%S).tar.gz"
if ! tar -czf "${BACKUP_DIR}/${BACKUP_NAME}" -C "$INSTALL_DIR" panel-go ui data/panel.env 2>>"$UPDATE_LOG"; then
  rm -f "${BACKUP_DIR}/${BACKUP_NAME}"
  die "更新前备份失败，已中止更新"
fi
log "安全备份已创建：${BACKUP_DIR}/${BACKUP_NAME}"

stage "替换面板程序与 UI" 62
install -m 0755 "${TMP_DIR}/panel-go" "${INSTALL_DIR}/panel-go.new" || die "写入新面板程序失败"
rm -rf "${INSTALL_DIR}/ui.new" "${INSTALL_DIR}/ui.old"
mkdir -p "${INSTALL_DIR}/ui.new"
tar -xzf "${TMP_DIR}/dist.tar.gz" -C "${INSTALL_DIR}/ui.new" || die "解压新 UI 失败"
mv -f "${INSTALL_DIR}/panel-go" "${INSTALL_DIR}/panel-go.old"
mv -f "${INSTALL_DIR}/panel-go.new" "${INSTALL_DIR}/panel-go"
mv -f "${INSTALL_DIR}/ui" "${INSTALL_DIR}/ui.old" \
  && mv -f "${INSTALL_DIR}/ui.new" "${INSTALL_DIR}/ui" || {
    mv -f "${INSTALL_DIR}/ui.old" "${INSTALL_DIR}/ui" 2>/dev/null || true
    mv -f "${INSTALL_DIR}/panel-go.old" "${INSTALL_DIR}/panel-go" 2>/dev/null || true
    die "替换 UI 失败，已恢复原文件"
  }
chmod 0755 "${INSTALL_DIR}/panel-go"
env_set PANEL_VERSION "$TO_VERSION"

stage "重启面板服务" 80
if ! systemctl restart panel-go; then
  log "systemctl restart 返回失败，继续健康检查以决定是否回滚"
fi

stage "校验面板服务" 90
if ! wait_healthy; then
  log "新版本健康检查失败，自动回滚到更新前备份"
  tar -xzf "${BACKUP_DIR}/${BACKUP_NAME}" -C "$INSTALL_DIR" panel-go ui
  chmod 0755 "${INSTALL_DIR}/panel-go"
  env_set PANEL_VERSION "$FROM_VERSION"
  systemctl restart panel-go || true
  die "更新失败并已自动回滚，请查看日志：${UPDATE_LOG}"
fi

rm -rf "${INSTALL_DIR}/ui.old" "${INSTALL_DIR}/panel-go.old"
install_engine
refresh_cli
stage "更新完成" 100
write_state false "更新完成" 100 true "" "$(date +%s)000"
log "更新成功：${FROM_VERSION} -> ${TO_VERSION}（端口与入口保持不变）"
show_info "更新完成"
