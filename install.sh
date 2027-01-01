#!/bin/sh
# Install the NodePulse dashboard on a Docker host.
set -eu

fail() { printf '%s\n' "Chyba: $*" >&2; exit 1; }

main() {
  port=8091
  dir="${NODEPULSE_DIR:-$HOME/nodepulse}"
  project=nodepulse8091
  for tool in docker curl tar; do
    command -v "$tool" >/dev/null || fail "Chybí $tool."
  done
  docker compose version >/dev/null 2>&1 || fail "Nainstalujte Docker Compose v2 nebo novější."
  docker info >/dev/null 2>&1 || fail "Docker neběží nebo k němu nemáte přístup."
  [ ! -e "$dir" ] || fail "Cíl $dir už existuje. Pro jiný adresář nastavte NODEPULSE_DIR."
  used=$(docker ps -aq --filter "label=com.docker.compose.project=$project")
  [ -z "$used" ] || fail "Projekt $project už existuje."
  if curl -s --max-time 2 http://127.0.0.1:$port/ -o /dev/null; then fail "Port $port je obsazený."; fi
  umask 077
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  echo "Stahuji NodePulse z GitHubu…"
  curl -fsSL --proto '=https' --retry 3 https://codeload.github.com/axlikczz/NodePulse/tar.gz/refs/heads/main -o "$tmp/src.tgz"
  mkdir -p "$(dirname "$dir")"
  mkdir "$dir"
  tar -xzf "$tmp/src.tgz" -C "$dir" --strip-components=1
  cd "$dir"
  unset NODEPULSE_PORT NODEPULSE_BIND COMPOSE_FILE COMPOSE_PROJECT_NAME
  printf '%s\n' "NODEPULSE_PORT=$port" "NODEPULSE_BIND=127.0.0.1" "COMPOSE_PROJECT_NAME=$project" > .env
  cat > compose.override.yaml <<'YAML'
services:
  server:
    image: nodepulse8091-server
  agent:
    image: nodepulse8091-agent
YAML
  docker compose config --quiet
  if [ "${NODEPULSE_AGENT:-true}" = false ]; then
    docker compose up -d --build --wait --wait-timeout 90 server
  else
    docker compose up -d --build --wait --wait-timeout 90
  fi
  curl -fsS --max-time 5 http://127.0.0.1:$port/healthz >/dev/null
  echo "Hotovo. Otevřete http://localhost:$port a vytvořte účet správce."
  echo "Soubory: $dir"
  echo "Pro přístup z jiného počítače použijte ssh -L 8091:127.0.0.1:8091 uzivatel@server"
}
main "$@"
