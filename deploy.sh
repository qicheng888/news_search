#!/bin/zsh

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
RUNTIME_DIR="$ROOT_DIR/.runtime"
LOG_DIR="$RUNTIME_DIR/logs"
LAUNCHD_DIR="$RUNTIME_DIR/launchd"
BIN_DIR="$ROOT_DIR/bin"

FRONTEND_PORT=9940
API_PORT=9941
CRAWLERD_PORT=9942
RANKERD_PORT=9943

GO_BIN="${GO_BIN:-/usr/local/go/bin/go}"
APP_CONFIG="${APP_CONFIG:-$ROOT_DIR/configs/app.yaml}"
LAUNCHCTL_DOMAIN="gui/$(id -u)"

BACKEND_BUILT=0
FRONTEND_PREPARED=0

mkdir -p "$LOG_DIR" "$LAUNCHD_DIR" "$BIN_DIR"

usage() {
  cat <<'EOF'
Usage:
  ./deploy.sh start [all|frontend|api|crawlerd|rankerd]
  ./deploy.sh stop [all|frontend|api|crawlerd|rankerd]
  ./deploy.sh restart [all|frontend|api|crawlerd|rankerd]
  ./deploy.sh status [all|frontend|api|crawlerd|rankerd]
EOF
}

require_launchctl() {
  if [[ "$(uname -s)" != "Darwin" ]] || ! command -v launchctl >/dev/null 2>&1; then
    echo "[error] deploy.sh currently requires macOS launchctl"
    exit 1
  fi
}

xml_escape() {
  local value="$1"
  value="${value//&/&amp;}"
  value="${value//</&lt;}"
  value="${value//>/&gt;}"
  value="${value//\"/&quot;}"
  value="${value//\'/&apos;}"
  print -r -- "$value"
}

program_arg_xml() {
  printf '      <string>%s</string>\n' "$(xml_escape "$1")"
}

env_entry_xml() {
  printf '      <key>%s</key>\n' "$(xml_escape "$1")"
  printf '      <string>%s</string>\n' "$(xml_escape "$2")"
}

service_label() {
  echo "com.newssearch.$1"
}

service_port() {
  case "$1" in
    frontend) echo "$FRONTEND_PORT" ;;
    api) echo "$API_PORT" ;;
    crawlerd) echo "$CRAWLERD_PORT" ;;
    rankerd) echo "$RANKERD_PORT" ;;
    *)
      echo ""
      ;;
  esac
}

service_log_file() {
  echo "$LOG_DIR/$1.log"
}

service_launchd_log_file() {
  case "$1" in
    crawlerd) echo "$LOG_DIR/crawlerd.launchd.log" ;;
    *)
      echo "$LOG_DIR/$1.log"
      ;;
  esac
}

service_plist_file() {
  echo "$LAUNCHD_DIR/$(service_label "$1").plist"
}

service_health_path() {
  case "$1" in
    frontend) echo "/" ;;
    api|crawlerd|rankerd) echo "/api/health" ;;
    *)
      echo ""
      ;;
  esac
}

service_status_path() {
  case "$1" in
    frontend) echo "/" ;;
    api|crawlerd|rankerd) echo "/api/status" ;;
    *)
      echo ""
      ;;
  esac
}

service_pid() {
  local label
  label="$(service_label "$1")"
  launchctl print "$LAUNCHCTL_DOMAIN/$label" 2>/dev/null | sed -n 's/.*pid = \([0-9][0-9]*\).*/\1/p' | head -1 || true
}

http_is_healthy() {
  local service="$1"
  local port request_path
  port="$(service_port "$service")"
  request_path="$(service_health_path "$service")"

  [[ -n "$port" && -n "$request_path" ]] || return 1
  curl -fsS "http://127.0.0.1:${port}${request_path}" >/dev/null 2>&1
}

wait_for_http() {
  local port="$1"
  local request_path="${2:-/api/health}"

  for _ in {1..30}; do
    if curl -fsS "http://127.0.0.1:${port}${request_path}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done

  return 1
}

wait_for_stop() {
  local service="$1"
  for _ in {1..20}; do
    if ! http_is_healthy "$service"; then
      return 0
    fi
    sleep 1
  done
  return 1
}

build_backend() {
  if [[ "$BACKEND_BUILT" -eq 1 ]]; then
    return 0
  fi

  echo "[build] backend binaries"
  GOCACHE=/tmp/go-build GOMODCACHE=/tmp/go-mod-cache "$GO_BIN" build -o "$BIN_DIR/api" ./cmd/api
  GOCACHE=/tmp/go-build GOMODCACHE=/tmp/go-mod-cache "$GO_BIN" build -o "$BIN_DIR/crawlerd" ./cmd/crawlerd
  GOCACHE=/tmp/go-build GOMODCACHE=/tmp/go-mod-cache "$GO_BIN" build -o "$BIN_DIR/rankerd" ./cmd/rankerd
  BACKEND_BUILT=1
}

prepare_frontend() {
  if [[ "$FRONTEND_PREPARED" -eq 1 ]]; then
    return 0
  fi

  echo "[prepare] frontend dependencies"
  if [[ ! -d "$ROOT_DIR/frontend/node_modules" ]]; then
    (cd "$ROOT_DIR/frontend" && npm install)
  fi
  FRONTEND_PREPARED=1
}

write_plist() {
  local service="$1"
  local label plist_file log_file launchd_log_file working_directory
  local args_xml env_xml

  label="$(service_label "$service")"
  plist_file="$(service_plist_file "$service")"
  log_file="$(service_log_file "$service")"
  launchd_log_file="$(service_launchd_log_file "$service")"
  working_directory="$ROOT_DIR"
  args_xml=""
  env_xml=""

  case "$service" in
    frontend)
      working_directory="$ROOT_DIR/frontend"
      args_xml+="$(program_arg_xml "/bin/zsh")"
      args_xml+="$(program_arg_xml "-lc")"
      args_xml+="$(program_arg_xml "cd \"$ROOT_DIR/frontend\" && npm run dev -- --host 0.0.0.0 --port $FRONTEND_PORT")"
      env_xml+="$(env_entry_xml "PATH" "$PATH")"
      env_xml+="$(env_entry_xml "HOME" "$HOME")"
      env_xml+="$(env_entry_xml "VITE_PROXY_TARGET" "http://127.0.0.1:$API_PORT")"
      ;;
    api)
      args_xml+="$(program_arg_xml "$BIN_DIR/api")"
      env_xml+="$(env_entry_xml "PATH" "$PATH")"
      env_xml+="$(env_entry_xml "HOME" "$HOME")"
      env_xml+="$(env_entry_xml "APP_CONFIG" "$APP_CONFIG")"
      env_xml+="$(env_entry_xml "NEWS_SEARCH_HTTP_ADDR" ":$API_PORT")"
      ;;
    crawlerd)
      args_xml+="$(program_arg_xml "$BIN_DIR/crawlerd")"
      env_xml+="$(env_entry_xml "PATH" "$PATH")"
      env_xml+="$(env_entry_xml "HOME" "$HOME")"
      env_xml+="$(env_entry_xml "APP_CONFIG" "$APP_CONFIG")"
      env_xml+="$(env_entry_xml "NEWS_SEARCH_HTTP_ADDR" ":$CRAWLERD_PORT")"
      env_xml+="$(env_entry_xml "NEWS_SEARCH_CRAWLERD_LOG_PATH" "$log_file")"
      env_xml+="$(env_entry_xml "NEWS_SEARCH_CRAWLERD_LOG_MAX_MB" "20")"
      env_xml+="$(env_entry_xml "NEWS_SEARCH_CRAWLERD_LOG_MAX_BACKUPS" "7")"
      ;;
    rankerd)
      args_xml+="$(program_arg_xml "$BIN_DIR/rankerd")"
      env_xml+="$(env_entry_xml "PATH" "$PATH")"
      env_xml+="$(env_entry_xml "HOME" "$HOME")"
      env_xml+="$(env_entry_xml "APP_CONFIG" "$APP_CONFIG")"
      env_xml+="$(env_entry_xml "NEWS_SEARCH_HTTP_ADDR" ":$RANKERD_PORT")"
      ;;
    *)
      echo "[error] unsupported service: $service"
      exit 1
      ;;
  esac

  cat >"$plist_file" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
  <dict>
    <key>Label</key>
    <string>$(xml_escape "$label")</string>
    <key>WorkingDirectory</key>
    <string>$(xml_escape "$working_directory")</string>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>$(xml_escape "$launchd_log_file")</string>
    <key>StandardErrorPath</key>
    <string>$(xml_escape "$launchd_log_file")</string>
    <key>EnvironmentVariables</key>
    <dict>
$env_xml
    </dict>
    <key>ProgramArguments</key>
    <array>
$args_xml
    </array>
  </dict>
</plist>
EOF
}

load_service() {
  local service="$1"
  local plist_file label
  plist_file="$(service_plist_file "$service")"
  label="$(service_label "$service")"

  launchctl bootout "$LAUNCHCTL_DOMAIN" "$plist_file" >/dev/null 2>&1 || true
  launchctl bootstrap "$LAUNCHCTL_DOMAIN" "$plist_file"
  launchctl kickstart -k "$LAUNCHCTL_DOMAIN/$label" >/dev/null 2>&1 || true
}

start_service() {
  local service="$1"
  local port request_path
  port="$(service_port "$service")"
  request_path="$(service_health_path "$service")"

  if http_is_healthy "$service"; then
    echo "[skip] $service already running"
    return 0
  fi

  case "$service" in
    frontend) prepare_frontend ;;
    api|crawlerd|rankerd) build_backend ;;
  esac

  write_plist "$service"
  load_service "$service"

  wait_for_http "$port" "$request_path" || {
    echo "[error] $service failed to start, check $(service_log_file "$service")"
    return 1
  }

  echo "[ok] $service started on http://127.0.0.1:$port"
}

stop_service() {
  local service="$1"
  local plist_file label
  plist_file="$(service_plist_file "$service")"
  label="$(service_label "$service")"

  if ! launchctl print "$LAUNCHCTL_DOMAIN/$label" >/dev/null 2>&1; then
    echo "[skip] $service is not running"
    return 0
  fi

  launchctl bootout "$LAUNCHCTL_DOMAIN" "$plist_file" >/dev/null 2>&1 || launchctl bootout "$LAUNCHCTL_DOMAIN/$label" >/dev/null 2>&1 || true
  wait_for_stop "$service" || true
  echo "[ok] stopped $service"
}

status_service() {
  local service="$1"
  local port request_path payload pid label
  port="$(service_port "$service")"
  request_path="$(service_status_path "$service")"
  label="$(service_label "$service")"
  pid="$(service_pid "$service")"
  [[ -n "$pid" ]] || pid="-"

  if http_is_healthy "$service"; then
    if [[ "$service" == "frontend" ]]; then
      echo "$service: running pid=$pid url=http://127.0.0.1:$port"
      return 0
    fi

    payload="$(curl -fsS "http://127.0.0.1:${port}${request_path}" 2>/dev/null || true)"
    echo "$service: running pid=$pid url=http://127.0.0.1:$port status=${payload:-unavailable}"
    return 0
  fi

  if launchctl print "$LAUNCHCTL_DOMAIN/$label" >/dev/null 2>&1; then
    echo "$service: loaded pid=$pid health=unreachable"
    return 0
  fi

  echo "$service: stopped"
}

start_target() {
  case "$1" in
    all)
      start_service api
      start_service crawlerd
      start_service rankerd
      start_service frontend
      ;;
    frontend|api|crawlerd|rankerd)
      start_service "$1"
      ;;
    *)
      usage
      return 1
      ;;
  esac
}

stop_target() {
  case "$1" in
    all)
      stop_service frontend
      stop_service rankerd
      stop_service crawlerd
      stop_service api
      ;;
    frontend|api|crawlerd|rankerd)
      stop_service "$1"
      ;;
    *)
      usage
      return 1
      ;;
  esac
}

status_target() {
  case "$1" in
    all)
      status_service frontend
      status_service api
      status_service crawlerd
      status_service rankerd
      ;;
    frontend|api|crawlerd|rankerd)
      status_service "$1"
      ;;
    *)
      usage
      return 1
      ;;
  esac
}

main() {
  require_launchctl

  local action="${1:-}"
  local target="${2:-all}"

  case "$action" in
    start)
      start_target "$target"
      ;;
    stop)
      stop_target "$target"
      ;;
    restart)
      stop_target "$target"
      start_target "$target"
      ;;
    status)
      status_target "$target"
      ;;
    *)
      usage
      return 1
      ;;
  esac
}

main "$@"
