#!/usr/bin/env bash
set -euo pipefail

# ToolBay one-click launcher (macOS Bash 3.2 + Linux/Alpine compatible).
# Supports zero-clone execution via:
#   curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash

DEFAULT_MODE="stack"
DEFAULT_DIR="./toolbay-stack"
DEFAULT_PORT="6080"
DEFAULT_SANDBOX_PORT="6081"
DEFAULT_PB_PORT="8090"
DEFAULT_EMAIL="admin@toolbay.local"
DEFAULT_TOOLBAY_IMAGE="ghcr.io/sivan757/toolbay:latest"
DEFAULT_PB_IMAGE="ghcr.io/muchobien/pocketbase:latest"

COMMAND=""
MODE="$DEFAULT_MODE"
STACK_DIR="$DEFAULT_DIR"
TOOLBAY_PORT="$DEFAULT_PORT"
TOOLBAY_SANDBOX_PORT="$DEFAULT_SANDBOX_PORT"
PB_PORT="$DEFAULT_PB_PORT"
TOOLBAY_ADMIN_EMAIL="$DEFAULT_EMAIL"
TOOLBAY_ADMIN_PASSWORD=""
TOOLBAY_SECRET=""
TOOLBAY_SEED_DEMOS="true"
TOOLBAY_IMAGE="$DEFAULT_TOOLBAY_IMAGE"
PB_IMAGE="$DEFAULT_PB_IMAGE"

SET_MODE=0
SET_DIR=0
SET_PORT=0
SET_SANDBOX_PORT=0
SET_PB_PORT=0
SET_EMAIL=0
SET_PASSWORD=0
SET_TOOLBAY_IMAGE=0
SET_PB_IMAGE=0

FORCE_ENV=0
NO_PULL=0
REMOVE_VOLUMES=0
YES_MODE=0

COMPOSE_MODE=""

log_info() {
  printf '[toolbay] %s\n' "$1"
}

log_warn() {
  printf '[toolbay] WARN: %s\n' "$1" >&2
}

die() {
  printf '[toolbay] ERROR: %s\n' "$1" >&2
  exit 1
}

usage() {
  cat <<'EOF'
ToolBay One-Click Stack Launcher / 兔贝 ToolBay 一键部署脚本

Usage:
  up.sh [command] [options]

Commands:
  up        Generate config (if missing), pull images, start stack, and verify health (default)
  init      Generate .env and docker-compose.yml in --dir without starting containers
  status    Show container status, health, and access URLs
  logs      Follow container logs (docker compose logs -f --tail=100)
  stop      Stop running containers without removing them
  restart   Restart containers and verify health
  upgrade   Pull latest configured images and recreate containers
  down      Stop and remove containers (add --volumes to also delete data volumes)
  help      Show this help message

Options:
  --mode <stack|standalone>   Deployment mode: PocketBase + ToolBay (stack, default) or ToolBay only (standalone)
  --dir <path>                Target stack directory (default: ./toolbay-stack)
  --port <port>               ToolBay Studio HTTP port (default: 6080)
  --sandbox-port <port>       ToolBay Sandbox HTTP port (default: 6081)
  --pb-port <port>            PocketBase HTTP port in stack mode (default: 8090)
  --email <email>             Initial admin email (default: admin@toolbay.local)
  --password <password>       Initial admin password (auto-generated 16-char password if omitted)
  --toolbay-image <image>     ToolBay Docker image (default: ghcr.io/sivan757/toolbay:latest)
  --pb-image <image>          PocketBase Docker image (default: ghcr.io/muchobien/pocketbase:latest)
  --force-env                 Overwrite existing .env and docker-compose.yml in --dir
  --no-pull                   Skip pulling images before starting containers
  --volumes                   With 'down', also remove persistent volumes (DELETES DATA)
  -y, --yes                   Non-interactive mode (accept defaults without prompting)
  -h, --help                  Show this help message

Examples:
  curl -fsSL https://raw.githubusercontent.com/Sivan757/toolbay/main/scripts/up.sh | bash
  ./scripts/up.sh --dir ./my-toolbay --port 7080 --sandbox-port 7081 --pb-port 8091 -y
  ./scripts/up.sh --mode standalone --dir ./toolbay-solo -y
  ./scripts/up.sh status --dir ./my-toolbay
  ./scripts/up.sh upgrade --dir ./my-toolbay
  ./scripts/up.sh down --dir ./my-toolbay --volumes
EOF
}

is_valid_port() {
  case "$1" in
    ''|*[!0-9]*) return 1 ;;
  esac
  if [ "$1" -lt 1 ] || [ "$1" -gt 65535 ]; then
    return 1
  fi
  return 0
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      up|init|status|logs|stop|restart|upgrade|down|help)
        if [ -n "$COMMAND" ]; then
          die "Unexpected extra command '$1' (already saw '$COMMAND')"
        fi
        COMMAND="$1"
        shift
        ;;
      -h|--help)
        COMMAND="help"
        shift
        ;;
      --mode)
        [ $# -ge 2 ] || die "--mode requires a value (stack or standalone)"
        MODE="$2"
        SET_MODE=1
        shift 2
        ;;
      --mode=*)
        MODE="${1#--mode=}"
        SET_MODE=1
        shift
        ;;
      --dir)
        [ $# -ge 2 ] || die "--dir requires a directory path"
        STACK_DIR="$2"
        SET_DIR=1
        shift 2
        ;;
      --dir=*)
        STACK_DIR="${1#--dir=}"
        SET_DIR=1
        shift
        ;;
      --port)
        [ $# -ge 2 ] || die "--port requires a port number"
        TOOLBAY_PORT="$2"
        SET_PORT=1
        shift 2
        ;;
      --port=*)
        TOOLBAY_PORT="${1#--port=}"
        SET_PORT=1
        shift
        ;;
      --sandbox-port)
        [ $# -ge 2 ] || die "--sandbox-port requires a port number"
        TOOLBAY_SANDBOX_PORT="$2"
        SET_SANDBOX_PORT=1
        shift 2
        ;;
      --sandbox-port=*)
        TOOLBAY_SANDBOX_PORT="${1#--sandbox-port=}"
        SET_SANDBOX_PORT=1
        shift
        ;;
      --pb-port)
        [ $# -ge 2 ] || die "--pb-port requires a port number"
        PB_PORT="$2"
        SET_PB_PORT=1
        shift 2
        ;;
      --pb-port=*)
        PB_PORT="${1#--pb-port=}"
        SET_PB_PORT=1
        shift
        ;;
      --email)
        [ $# -ge 2 ] || die "--email requires an email address"
        TOOLBAY_ADMIN_EMAIL="$2"
        SET_EMAIL=1
        shift 2
        ;;
      --email=*)
        TOOLBAY_ADMIN_EMAIL="${1#--email=}"
        SET_EMAIL=1
        shift
        ;;
      --password)
        [ $# -ge 2 ] || die "--password requires a value"
        TOOLBAY_ADMIN_PASSWORD="$2"
        SET_PASSWORD=1
        shift 2
        ;;
      --password=*)
        TOOLBAY_ADMIN_PASSWORD="${1#--password=}"
        SET_PASSWORD=1
        shift
        ;;
      --toolbay-image)
        [ $# -ge 2 ] || die "--toolbay-image requires an image reference"
        TOOLBAY_IMAGE="$2"
        SET_TOOLBAY_IMAGE=1
        shift 2
        ;;
      --toolbay-image=*)
        TOOLBAY_IMAGE="${1#--toolbay-image=}"
        SET_TOOLBAY_IMAGE=1
        shift
        ;;
      --pb-image)
        [ $# -ge 2 ] || die "--pb-image requires an image reference"
        PB_IMAGE="$2"
        SET_PB_IMAGE=1
        shift 2
        ;;
      --pb-image=*)
        PB_IMAGE="${1#--pb-image=}"
        SET_PB_IMAGE=1
        shift
        ;;
      --force-env)
        FORCE_ENV=1
        shift
        ;;
      --no-pull)
        NO_PULL=1
        shift
        ;;
      --volumes)
        REMOVE_VOLUMES=1
        shift
        ;;
      -y|--yes)
        YES_MODE=1
        shift
        ;;
      *)
        die "Unknown argument: $1 (run with --help for usage)"
        ;;
    esac
  done

  if [ -z "$COMMAND" ]; then
    COMMAND="up"
  fi

  case "$MODE" in
    stack|standalone) ;;
    *) die "Invalid --mode '$MODE': expected 'stack' or 'standalone'" ;;
  esac

  is_valid_port "$TOOLBAY_PORT" || die "Invalid --port '$TOOLBAY_PORT'"
  is_valid_port "$TOOLBAY_SANDBOX_PORT" || die "Invalid --sandbox-port '$TOOLBAY_SANDBOX_PORT'"
  is_valid_port "$PB_PORT" || die "Invalid --pb-port '$PB_PORT'"
}

detect_docker() {
  if ! command -v docker >/dev/null 2>&1; then
    printf '%s\n' \
      "[toolbay] ERROR: 'docker' was not found in PATH." \
      "Install Docker first:" \
      "  - macOS: Docker Desktop (https://www.docker.com/products/docker-desktop/) or OrbStack" \
      "  - Linux: curl -fsSL https://get.docker.com | sh" >&2
    exit 1
  fi

  if ! docker info >/dev/null 2>&1; then
    die "Docker daemon is not running or current user lacks permission. Start Docker and retry."
  fi

  if docker compose version >/dev/null 2>&1; then
    COMPOSE_MODE="plugin"
  elif command -v docker-compose >/dev/null 2>&1; then
    COMPOSE_MODE="standalone"
  else
    die "Neither 'docker compose' plugin nor 'docker-compose' binary was found. Please install Docker Compose v2."
  fi
}

run_compose() {
  (
    cd "$STACK_DIR"
    if [ "$COMPOSE_MODE" = "plugin" ]; then
      docker compose "$@"
    else
      docker-compose "$@"
    fi
  )
}

generate_secret() {
  local secret=""
  if command -v openssl >/dev/null 2>&1; then
    secret="$(openssl rand -hex 32 2>/dev/null || true)"
  fi
  if [ "${#secret}" -lt 64 ] && [ -r /dev/urandom ]; then
    secret="$(od -An -tx1 -N32 /dev/urandom 2>/dev/null | tr -d ' \n\r' || true)"
  fi
  if [ "${#secret}" -lt 64 ] && [ -r /dev/urandom ]; then
    secret="$(dd if=/dev/urandom bs=512 count=1 2>/dev/null | LC_ALL=C tr -dc '0-9a-f' | cut -c1-64 || true)"
  fi
  [ "${#secret}" -ge 32 ] || die "Failed to generate random TOOLBAY_SECRET"
  printf '%s' "$secret" | cut -c1-64
}

generate_password() {
  local pass=""
  if command -v openssl >/dev/null 2>&1; then
    pass="$(openssl rand -base64 48 2>/dev/null | LC_ALL=C tr -dc 'A-Za-z0-9' | cut -c1-16 || true)"
  fi
  if [ "${#pass}" -lt 16 ] && [ -r /dev/urandom ]; then
    pass="$(dd if=/dev/urandom bs=256 count=1 2>/dev/null | LC_ALL=C tr -dc 'A-Za-z0-9' | cut -c1-16 || true)"
  fi
  [ "${#pass}" -ge 12 ] || die "Failed to generate random admin password"
  printf '%s' "$pass"
}

strip_quotes() {
  local v="$1"
  case "$v" in
    \"*\")
      v="${v#\"}"
      v="${v%\"}"
      ;;
    \'*\')
      v="${v#\'}"
      v="${v%\'}"
      ;;
  esac
  printf '%s' "$v"
}

load_existing_env() {
  local env_file="$1"
  local line key val cr
  [ -f "$env_file" ] || return 0
  cr="$(printf '\r')"

  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$cr}"
    case "$line" in
      ''|'#'*) continue ;;
    esac
    case "$line" in
      *=*)
        key="${line%%=*}"
        val="${line#*=}"
        val="$(strip_quotes "$val")"
        case "$key" in
          TOOLBAY_PORT)
            if [ "$SET_PORT" = "0" ] && [ -n "$val" ]; then TOOLBAY_PORT="$val"; fi
            ;;
          TOOLBAY_SANDBOX_PORT)
            if [ "$SET_SANDBOX_PORT" = "0" ] && [ -n "$val" ]; then TOOLBAY_SANDBOX_PORT="$val"; fi
            ;;
          PB_PORT)
            if [ "$SET_PB_PORT" = "0" ] && [ -n "$val" ]; then PB_PORT="$val"; fi
            ;;
          TOOLBAY_IMAGE)
            if [ "$SET_TOOLBAY_IMAGE" = "0" ] && [ -n "$val" ]; then TOOLBAY_IMAGE="$val"; fi
            ;;
          PB_IMAGE)
            if [ "$SET_PB_IMAGE" = "0" ] && [ -n "$val" ]; then PB_IMAGE="$val"; fi
            ;;
          TOOLBAY_ADMIN_EMAIL)
            if [ "$SET_EMAIL" = "0" ] && [ -n "$val" ]; then TOOLBAY_ADMIN_EMAIL="$val"; fi
            ;;
          TOOLBAY_ADMIN_PASSWORD)
            if [ "$SET_PASSWORD" = "0" ] && [ -n "$val" ]; then TOOLBAY_ADMIN_PASSWORD="$val"; fi
            ;;
          TOOLBAY_SECRET)
            if [ -n "$val" ]; then TOOLBAY_SECRET="$val"; fi
            ;;
          TOOLBAY_SEED_DEMOS)
            if [ -n "$val" ]; then TOOLBAY_SEED_DEMOS="$val"; fi
            ;;
        esac
        ;;
    esac
  done < "$env_file"
}

detect_existing_mode() {
  local compose_file="$1"
  if [ "$SET_MODE" = "0" ] && [ -f "$compose_file" ]; then
    if grep -Eq '^[[:space:]]+pocketbase:' "$compose_file" 2>/dev/null; then
      MODE="stack"
    else
      MODE="standalone"
    fi
  fi
}

prompt_interactive() {
  local ans=""
  if [ ! -t 0 ] || [ "$YES_MODE" = "1" ]; then
    return 0
  fi

  printf '\n=== ToolBay Interactive Setup / 兔贝 ToolBay 交互配置 ===\n'

  if [ "$SET_MODE" = "0" ]; then
    printf 'Deployment mode [stack / standalone] (%s): ' "$MODE"
    read -r ans || true
    if [ -n "$ans" ]; then
      case "$ans" in
        stack|standalone) MODE="$ans"; SET_MODE=1 ;;
        *) die "Invalid mode '$ans': expected 'stack' or 'standalone'" ;;
      esac
    fi
  fi

  if [ "$SET_DIR" = "0" ]; then
    printf 'Stack directory (%s): ' "$STACK_DIR"
    read -r ans || true
    if [ -n "$ans" ]; then
      STACK_DIR="$ans"
    fi
  fi

  if [ "$SET_PORT" = "0" ]; then
    printf 'ToolBay Studio port (%s): ' "$TOOLBAY_PORT"
    read -r ans || true
    if [ -n "$ans" ]; then
      is_valid_port "$ans" || die "Invalid port '$ans'"
      TOOLBAY_PORT="$ans"
      SET_PORT=1
    fi
  fi

  if [ "$SET_SANDBOX_PORT" = "0" ]; then
    printf 'ToolBay Sandbox port (%s): ' "$TOOLBAY_SANDBOX_PORT"
    read -r ans || true
    if [ -n "$ans" ]; then
      is_valid_port "$ans" || die "Invalid port '$ans'"
      TOOLBAY_SANDBOX_PORT="$ans"
      SET_SANDBOX_PORT=1
    fi
  fi

  if [ "$MODE" = "stack" ] && [ "$SET_PB_PORT" = "0" ]; then
    printf 'PocketBase port (%s): ' "$PB_PORT"
    read -r ans || true
    if [ -n "$ans" ]; then
      is_valid_port "$ans" || die "Invalid port '$ans'"
      PB_PORT="$ans"
      SET_PB_PORT=1
    fi
  fi

  if [ "$SET_EMAIL" = "0" ]; then
    printf 'Admin email (%s): ' "$TOOLBAY_ADMIN_EMAIL"
    read -r ans || true
    if [ -n "$ans" ]; then
      TOOLBAY_ADMIN_EMAIL="$ans"
      SET_EMAIL=1
    fi
  fi

  if [ "$SET_PASSWORD" = "0" ]; then
    printf 'Admin password (leave blank to auto-generate strong 16-char password): '
    read -r -s ans || true
    printf '\n'
    if [ -n "$ans" ]; then
      TOOLBAY_ADMIN_PASSWORD="$ans"
      SET_PASSWORD=1
    fi
  fi
}

upsert_env_key() {
  local env_file="$1"
  local key="$2"
  local value="$3"
  local tmp_file="${env_file}.tmp.$$"

  awk -v k="$key" -v v="$value" '
    BEGIN { found = 0 }
    index($0, k "=") == 1 {
      if (!found) {
        print k "=" v
        found = 1
      }
      next
    }
    { print }
    END {
      if (!found) {
        print k "=" v
      }
    }
  ' "$env_file" > "$tmp_file"
  mv "$tmp_file" "$env_file"
}

write_new_env() {
  local env_file="$1"
  cat > "$env_file" <<EOF
# ToolBay Stack Configuration (generated by scripts/up.sh)
TOOLBAY_PORT=${TOOLBAY_PORT}
TOOLBAY_SANDBOX_PORT=${TOOLBAY_SANDBOX_PORT}
PB_PORT=${PB_PORT}

TOOLBAY_IMAGE=${TOOLBAY_IMAGE}
PB_IMAGE=${PB_IMAGE}

TOOLBAY_ADMIN_EMAIL=${TOOLBAY_ADMIN_EMAIL}
TOOLBAY_ADMIN_PASSWORD=${TOOLBAY_ADMIN_PASSWORD}
TOOLBAY_SECRET=${TOOLBAY_SECRET}
TOOLBAY_SEED_DEMOS=${TOOLBAY_SEED_DEMOS}

# Optional: public origins & domain isolation
# TOOLBAY_STUDIO_URL=https://toolbay.example.com
# TOOLBAY_SANDBOX_BASE_URL=https://sandbox.example.com
# TOOLBAY_SANDBOX_WILDCARD_DOMAIN=app.example.com
# TOOLBAY_CUSTOM_DOMAINS=www.example.com=home

# Optional: per-user quotas & invite-only signup
# TOOLBAY_MAX_TOOLS_PER_USER=5
# TOOLBAY_MAX_VERSIONS_PER_TOOL=3
# TOOLBAY_REQUIRE_INVITE=false

# Optional: Cloudflare Turnstile anti-bot protection
# TOOLBAY_TURNSTILE_SITE_KEY=
# TOOLBAY_TURNSTILE_SECRET_KEY=
EOF
  chmod 600 "$env_file"
}

write_compose_file() {
  local compose_file="$1"
  if [ "$MODE" = "stack" ]; then
    cat > "$compose_file" <<'EOF'
services:
  pocketbase:
    image: ${PB_IMAGE:-ghcr.io/muchobien/pocketbase:latest}
    restart: unless-stopped
    ports:
      - "${PB_PORT:-8090}:8090"
    environment:
      PB_PORT: "8090"
      PB_ADMIN_EMAIL: ${TOOLBAY_ADMIN_EMAIL:-admin@toolbay.local}
      PB_ADMIN_PASSWORD: ${TOOLBAY_ADMIN_PASSWORD:-change-me-strong-password}
    volumes:
      - pb_data:/pb_data
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8090/api/health"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 5s

  toolbay:
    image: ${TOOLBAY_IMAGE:-ghcr.io/sivan757/toolbay:latest}
    restart: unless-stopped
    depends_on:
      pocketbase:
        condition: service_healthy
    ports:
      - "${TOOLBAY_PORT:-6080}:6080"
      - "${TOOLBAY_SANDBOX_PORT:-6081}:6081"
    environment:
      TOOLBAY_PORT: "6080"
      TOOLBAY_SANDBOX_PORT: "6081"
      TOOLBAY_DATA_DIR: /pb_data
      TOOLBAY_AUTH_PB_URL: http://pocketbase:8090
      TOOLBAY_ADMIN_EMAIL: ${TOOLBAY_ADMIN_EMAIL:-admin@toolbay.local}
      TOOLBAY_ADMIN_PASSWORD: ${TOOLBAY_ADMIN_PASSWORD:-change-me-strong-password}
      TOOLBAY_SECRET: ${TOOLBAY_SECRET:-}
      TOOLBAY_SEED_DEMOS: ${TOOLBAY_SEED_DEMOS:-true}
      TOOLBAY_STUDIO_URL: ${TOOLBAY_STUDIO_URL:-}
      TOOLBAY_SANDBOX_BASE_URL: ${TOOLBAY_SANDBOX_BASE_URL:-}
      TOOLBAY_SANDBOX_WILDCARD_DOMAIN: ${TOOLBAY_SANDBOX_WILDCARD_DOMAIN:-}
      TOOLBAY_CUSTOM_DOMAINS: ${TOOLBAY_CUSTOM_DOMAINS:-}
      TOOLBAY_MAX_TOOLS_PER_USER: ${TOOLBAY_MAX_TOOLS_PER_USER:-5}
      TOOLBAY_MAX_VERSIONS_PER_TOOL: ${TOOLBAY_MAX_VERSIONS_PER_TOOL:-3}
      TOOLBAY_REQUIRE_INVITE: ${TOOLBAY_REQUIRE_INVITE:-false}
      TOOLBAY_TURNSTILE_SITE_KEY: ${TOOLBAY_TURNSTILE_SITE_KEY:-}
      TOOLBAY_TURNSTILE_SECRET_KEY: ${TOOLBAY_TURNSTILE_SECRET_KEY:-}
    volumes:
      - toolbay_data:/pb_data
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:6080/api/toolbay/health"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 10s

volumes:
  pb_data:
  toolbay_data:
EOF
  else
    cat > "$compose_file" <<'EOF'
services:
  toolbay:
    image: ${TOOLBAY_IMAGE:-ghcr.io/sivan757/toolbay:latest}
    restart: unless-stopped
    ports:
      - "${TOOLBAY_PORT:-6080}:6080"
      - "${TOOLBAY_SANDBOX_PORT:-6081}:6081"
    environment:
      TOOLBAY_PORT: "6080"
      TOOLBAY_SANDBOX_PORT: "6081"
      TOOLBAY_DATA_DIR: /pb_data
      TOOLBAY_ADMIN_EMAIL: ${TOOLBAY_ADMIN_EMAIL:-admin@toolbay.local}
      TOOLBAY_ADMIN_PASSWORD: ${TOOLBAY_ADMIN_PASSWORD:-change-me-strong-password}
      TOOLBAY_SECRET: ${TOOLBAY_SECRET:-}
      TOOLBAY_SEED_DEMOS: ${TOOLBAY_SEED_DEMOS:-true}
      TOOLBAY_STUDIO_URL: ${TOOLBAY_STUDIO_URL:-}
      TOOLBAY_SANDBOX_BASE_URL: ${TOOLBAY_SANDBOX_BASE_URL:-}
      TOOLBAY_SANDBOX_WILDCARD_DOMAIN: ${TOOLBAY_SANDBOX_WILDCARD_DOMAIN:-}
      TOOLBAY_CUSTOM_DOMAINS: ${TOOLBAY_CUSTOM_DOMAINS:-}
      TOOLBAY_MAX_TOOLS_PER_USER: ${TOOLBAY_MAX_TOOLS_PER_USER:-5}
      TOOLBAY_MAX_VERSIONS_PER_TOOL: ${TOOLBAY_MAX_VERSIONS_PER_TOOL:-3}
      TOOLBAY_REQUIRE_INVITE: ${TOOLBAY_REQUIRE_INVITE:-false}
      TOOLBAY_TURNSTILE_SITE_KEY: ${TOOLBAY_TURNSTILE_SITE_KEY:-}
      TOOLBAY_TURNSTILE_SECRET_KEY: ${TOOLBAY_TURNSTILE_SECRET_KEY:-}
    volumes:
      - toolbay_data:/pb_data
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:6080/api/toolbay/health"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 10s

volumes:
  toolbay_data:
EOF
  fi
}

stack_owns_port() {
  local target_port="$1"
  local cids cid
  cids="$(run_compose ps -q 2>/dev/null || true)"
  [ -n "$cids" ] || return 1

  for cid in $cids; do
    if docker port "$cid" 2>/dev/null | grep -Eq ":${target_port}[[:space:]]*$"; then
      return 0
    fi
  done
  return 1
}

is_port_listening() {
  local p="$1"
  if command -v lsof >/dev/null 2>&1; then
    if lsof -nP -iTCP:"$p" -sTCP:LISTEN >/dev/null 2>&1; then
      return 0
    fi
    return 1
  elif command -v ss >/dev/null 2>&1; then
    if ss -lnt 2>/dev/null | grep -Eq "[:.]${p}[[:space:]]"; then
      return 0
    fi
    return 1
  elif command -v nc >/dev/null 2>&1; then
    if nc -z 127.0.0.1 "$p" >/dev/null 2>&1; then
      return 0
    fi
    return 1
  fi
  return 1
}

check_ports_available() {
  if [ "$TOOLBAY_PORT" = "$TOOLBAY_SANDBOX_PORT" ]; then
    die "Studio port and Sandbox port cannot be identical ($TOOLBAY_PORT)"
  fi
  if [ "$MODE" = "stack" ]; then
    if [ "$PB_PORT" = "$TOOLBAY_PORT" ] || [ "$PB_PORT" = "$TOOLBAY_SANDBOX_PORT" ]; then
      die "PocketBase port ($PB_PORT) cannot collide with ToolBay ports ($TOOLBAY_PORT, $TOOLBAY_SANDBOX_PORT)"
    fi
  fi

  local ports_to_check="$TOOLBAY_PORT $TOOLBAY_SANDBOX_PORT"
  if [ "$MODE" = "stack" ]; then
    ports_to_check="$ports_to_check $PB_PORT"
  fi

  local p
  for p in $ports_to_check; do
    if stack_owns_port "$p"; then
      continue
    fi
    if is_port_listening "$p"; then
      die "Port $p is already in use by another process. Free port $p or override with --port / --sandbox-port / --pb-port."
    fi
  done
}

http_probe() {
  local url="$1"
  if command -v curl >/dev/null 2>&1; then
    curl -fsS --max-time 2 "$url" >/dev/null 2>&1
    return $?
  elif command -v wget >/dev/null 2>&1; then
    wget -q -T 2 -O /dev/null "$url" >/dev/null 2>&1
    return $?
  fi
  return 1
}

wait_for_health() {
  local has_probe=0
  if command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1; then
    has_probe=1
  fi

  if [ "$has_probe" = "0" ]; then
    log_warn "Neither curl nor wget found; skipping HTTP health check."
    return 0
  fi

  local deadline=60
  local elapsed=0

  if [ "$MODE" = "stack" ]; then
    log_info "Waiting for PocketBase health (http://127.0.0.1:${PB_PORT}/api/health)..."
    while [ "$elapsed" -lt "$deadline" ]; do
      if http_probe "http://127.0.0.1:${PB_PORT}/api/health"; then
        break
      fi
      sleep 2
      elapsed=$((elapsed + 2))
    done
    if [ "$elapsed" -ge "$deadline" ]; then
      run_compose ps || true
      run_compose logs --tail=30 || true
      die "PocketBase did not become healthy within ${deadline}s."
    fi
  fi

  log_info "Waiting for ToolBay health (http://127.0.0.1:${TOOLBAY_PORT}/api/toolbay/health)..."
  while [ "$elapsed" -lt "$deadline" ]; do
    if http_probe "http://127.0.0.1:${TOOLBAY_PORT}/api/toolbay/health"; then
      return 0
    fi
    sleep 2
    elapsed=$((elapsed + 2))
  done

  run_compose ps || true
  run_compose logs --tail=30 || true
  die "ToolBay did not become healthy within ${deadline}s."
}

print_summary() {
  local env_file="$STACK_DIR/.env"
  printf '\n'
  printf '====================================================================\n'
  printf '  ToolBay Stack Ready / 兔贝 ToolBay 已就绪 (%s mode)\n' "$MODE"
  printf '====================================================================\n'
  printf '  ToolBay Studio   : http://localhost:%s\n' "$TOOLBAY_PORT"
  printf '  ToolBay Sandbox  : http://localhost:%s/t/home/\n' "$TOOLBAY_SANDBOX_PORT"
  printf '                     http://localhost:%s/t/lab/\n' "$TOOLBAY_SANDBOX_PORT"
  if [ "$MODE" = "stack" ]; then
    printf '  PocketBase Admin : http://localhost:%s/_/\n' "$PB_PORT"
  else
    printf '  PocketBase Admin : http://localhost:%s/_/\n' "$TOOLBAY_PORT"
  fi
  printf '  Admin Email      : %s\n' "$TOOLBAY_ADMIN_EMAIL"
  printf '  Admin Password   : %s\n' "$TOOLBAY_ADMIN_PASSWORD"
  printf '  Stack Directory  : %s\n' "$STACK_DIR"
  printf '  Env File         : %s (chmod 600)\n' "$env_file"
  printf '%s\n' '--------------------------------------------------------------------'
  printf '  Lifecycle / 运维命令:\n'
  printf '    cd %s && docker compose ps\n' "$STACK_DIR"
  printf '    cd %s && docker compose logs -f --tail=100\n' "$STACK_DIR"
  printf '    ./scripts/up.sh status --dir %s\n' "$STACK_DIR"
  printf '    ./scripts/up.sh upgrade --dir %s\n' "$STACK_DIR"
  printf '    ./scripts/up.sh stop --dir %s\n' "$STACK_DIR"
  printf '    ./scripts/up.sh down --dir %s\n' "$STACK_DIR"
  printf '====================================================================\n'
}

prepare_stack_files() {
  mkdir -p "$STACK_DIR"
  STACK_DIR="$(cd "$STACK_DIR" && pwd)"
  local env_file="$STACK_DIR/.env"
  local compose_file="$STACK_DIR/docker-compose.yml"

  if [ -f "$env_file" ] && [ "$FORCE_ENV" = "0" ]; then
    detect_existing_env_and_sync "$env_file" "$compose_file"
  else
    if [ -z "$TOOLBAY_SECRET" ]; then
      TOOLBAY_SECRET="$(generate_secret)"
    fi
    if [ -z "$TOOLBAY_ADMIN_PASSWORD" ]; then
      TOOLBAY_ADMIN_PASSWORD="$(generate_password)"
    fi
    write_new_env "$env_file"
    log_info "Generated $env_file (chmod 600)"
  fi

  if [ ! -f "$compose_file" ] || [ "$FORCE_ENV" = "1" ] || [ "$SET_MODE" = "1" ]; then
    write_compose_file "$compose_file"
    log_info "Wrote $compose_file (mode: $MODE)"
  fi
}

detect_existing_env_and_sync() {
  local env_file="$1"
  local compose_file="$2"

  load_existing_env "$env_file"
  detect_existing_mode "$compose_file"

  if [ -z "$TOOLBAY_SECRET" ]; then
    TOOLBAY_SECRET="$(generate_secret)"
    upsert_env_key "$env_file" "TOOLBAY_SECRET" "$TOOLBAY_SECRET"
  fi
  if [ -z "$TOOLBAY_ADMIN_PASSWORD" ]; then
    TOOLBAY_ADMIN_PASSWORD="$(generate_password)"
    upsert_env_key "$env_file" "TOOLBAY_ADMIN_PASSWORD" "$TOOLBAY_ADMIN_PASSWORD"
  fi

  if [ "$SET_PORT" = "1" ]; then upsert_env_key "$env_file" "TOOLBAY_PORT" "$TOOLBAY_PORT"; fi
  if [ "$SET_SANDBOX_PORT" = "1" ]; then upsert_env_key "$env_file" "TOOLBAY_SANDBOX_PORT" "$TOOLBAY_SANDBOX_PORT"; fi
  if [ "$SET_PB_PORT" = "1" ]; then upsert_env_key "$env_file" "PB_PORT" "$PB_PORT"; fi
  if [ "$SET_EMAIL" = "1" ]; then upsert_env_key "$env_file" "TOOLBAY_ADMIN_EMAIL" "$TOOLBAY_ADMIN_EMAIL"; fi
  if [ "$SET_PASSWORD" = "1" ]; then upsert_env_key "$env_file" "TOOLBAY_ADMIN_PASSWORD" "$TOOLBAY_ADMIN_PASSWORD"; fi
  if [ "$SET_TOOLBAY_IMAGE" = "1" ]; then upsert_env_key "$env_file" "TOOLBAY_IMAGE" "$TOOLBAY_IMAGE"; fi
  if [ "$SET_PB_IMAGE" = "1" ]; then upsert_env_key "$env_file" "PB_IMAGE" "$PB_IMAGE"; fi

  chmod 600 "$env_file"
  log_info "Using existing $env_file"
}

require_existing_stack() {
  [ -d "$STACK_DIR" ] || die "Stack directory '$STACK_DIR' does not exist. Run 'up' or 'init' first."
  STACK_DIR="$(cd "$STACK_DIR" && pwd)"
  [ -f "$STACK_DIR/docker-compose.yml" ] || die "Missing $STACK_DIR/docker-compose.yml. Run 'up' or 'init' first."
  load_existing_env "$STACK_DIR/.env"
  detect_existing_mode "$STACK_DIR/docker-compose.yml"
}

main() {
  parse_args "$@"

  if [ "$COMMAND" = "help" ]; then
    usage
    exit 0
  fi

  if [ "$COMMAND" != "init" ]; then
    detect_docker
  fi

  case "$COMMAND" in
    init)
      if [ ! -f "$STACK_DIR/.env" ] || [ "$FORCE_ENV" = "1" ]; then
        prompt_interactive
      fi
      prepare_stack_files
      log_info "Initialized stack in $STACK_DIR (mode: $MODE)."
      ;;
    up)
      if [ ! -f "$STACK_DIR/.env" ] || [ "$FORCE_ENV" = "1" ]; then
        prompt_interactive
      fi
      prepare_stack_files
      check_ports_available
      if [ "$NO_PULL" = "0" ]; then
        log_info "Pulling images..."
        run_compose pull
      fi
      log_info "Starting ToolBay stack ($MODE mode)..."
      run_compose up -d
      wait_for_health
      print_summary
      ;;
    status)
      require_existing_stack
      run_compose ps
      print_summary
      ;;
    logs)
      require_existing_stack
      run_compose logs -f --tail=100
      ;;
    stop)
      require_existing_stack
      log_info "Stopping containers in $STACK_DIR..."
      run_compose stop
      ;;
    restart)
      require_existing_stack
      log_info "Restarting containers in $STACK_DIR..."
      run_compose restart
      wait_for_health
      print_summary
      ;;
    upgrade)
      require_existing_stack
      log_info "Pulling latest images in $STACK_DIR..."
      run_compose pull
      log_info "Recreating containers..."
      run_compose up -d --remove-orphans
      wait_for_health
      print_summary
      ;;
    down)
      require_existing_stack
      if [ "$REMOVE_VOLUMES" = "1" ]; then
        log_warn "Stopping containers and removing volumes in $STACK_DIR..."
        run_compose down -v
      else
        log_info "Stopping and removing containers in $STACK_DIR (data volumes preserved)..."
        run_compose down
      fi
      ;;
  esac
}

main "$@"
