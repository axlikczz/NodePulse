#!/bin/sh
# Install the NodePulse dashboard on a Docker host.
set -eu

fail() { printf '%s\n' "Chyba: $*" >&2; exit 1; }

as_root() {
  if [ "$(id -u)" = 0 ]; then "$@"
  elif command -v sudo >/dev/null; then sudo "$@"
  else fail "Spusťte instalaci jako root nebo nainstalujte sudo."
  fi
}

apt_install() {
  as_root env DEBIAN_FRONTEND=noninteractive apt-get install -y --no-remove "$@"
}

prepare() {
  if ! command -v curl >/dev/null || ! command -v tar >/dev/null ||
     ! command -v openssl >/dev/null || ! docker compose version >/dev/null 2>&1 ||
     ! docker buildx version >/dev/null 2>&1; then
    [ -r /etc/os-release ] || fail "Automatická instalace vyžaduje Debian nebo Ubuntu."
    . /etc/os-release
    case "$ID" in debian|ubuntu) ;; *) fail "Na tomto systému nejdřív nainstalujte Docker Compose, Buildx, curl, tar a OpenSSL." ;; esac
    as_root apt-get update
    apt_install ca-certificates curl tar openssl
    if ! command -v docker >/dev/null; then
      base="https://download.docker.com/linux/$ID"
      as_root install -d -m 0755 /etc/apt/keyrings
      curl -fsSL --retry 3 "$base/gpg" -o "$tmp/docker.asc"
      as_root install -m 0644 "$tmp/docker.asc" /etc/apt/keyrings/nodepulse-docker.asc
      printf 'deb [arch=%s signed-by=/etc/apt/keyrings/nodepulse-docker.asc] %s %s stable\n' \
        "$(dpkg --print-architecture)" "$base" "${UBUNTU_CODENAME:-$VERSION_CODENAME}" > "$tmp/docker.list"
      as_root install -m 0644 "$tmp/docker.list" /etc/apt/sources.list.d/nodepulse-docker.list
      as_root apt-get update
      apt_install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
    else
      if ! docker compose version >/dev/null 2>&1; then
        if apt-cache show docker-compose-plugin >/dev/null 2>&1; then apt_install docker-compose-plugin
        elif [ "$ID" = ubuntu ]; then apt_install docker-compose-v2
        else apt_install docker-compose
        fi
      fi
      if ! docker buildx version >/dev/null 2>&1; then
        if apt-cache show docker-buildx-plugin >/dev/null 2>&1; then apt_install docker-buildx-plugin
        else apt_install docker-buildx
        fi
      fi
    fi
  fi
  privileged=no
  if ! docker info >/dev/null 2>&1; then
    privileged=yes
    if ! as_root docker info >/dev/null 2>&1; then as_root systemctl enable --now docker; fi
  fi
  engine info >/dev/null
  engine compose version >/dev/null
  engine buildx version >/dev/null
}

engine() {
  if [ "$privileged" = yes ]; then as_root docker "$@"; else docker "$@"; fi
}

set_access() {
  [ -f compose.override.yaml ] && grep -qx "COMPOSE_PROJECT_NAME=$project" .env &&
    grep -qx "NODEPULSE_PORT=$port" .env &&
    grep -Eq '^NODEPULSE_BIND=(127\.0\.0\.1|0\.0\.0\.0)$' .env ||
    fail "Neznámá konfigurace v $dir. Nic jsem nezměnil."
  bind=127.0.0.1
  if [ "$mode" = --public ]; then
    bind=0.0.0.0
    engine compose exec -T server wget -qO- http://127.0.0.1:8080/api/session |
      grep -q '"setupRequired":false' || fail "Nejdřív spusťte server a vytvořte účet správce."
  fi
  cp .env "$tmp/old"
  sed "s/^NODEPULSE_BIND=.*/NODEPULSE_BIND=$bind/" "$tmp/old" > .env
  if ! engine compose up -d --no-build --no-deps --wait --wait-timeout 90 server ||
     ! curl --noproxy '*' -fsS --max-time 5 "http://127.0.0.1:$port/healthz" >/dev/null; then
    cp "$tmp/old" .env
    engine compose up -d --no-build --no-deps server
    fail "Změna se nezdařila, obnovil jsem původní konfiguraci."
  fi
  if [ "$mode" = --public ]; then
    echo "Veřejný režim: http://VEREJNA_IP:$port (všechna IPv4 rozhraní)."
    echo "HTTP není šifrované. Pro přihlášení přes internet použijte HTTPS."
    echo "Pokud spojení nefunguje, zkontrolujte příchozí TCP $port u poskytovatele."
  else
    echo "Pouze místní přístup: http://localhost:$port"
  fi
}

main() {
  mode=${1:-install}
  case "$mode" in install|--public|--local) ;; *) fail "Použijte --public nebo --local." ;; esac
  unset NODEPULSE_PORT NODEPULSE_BIND COMPOSE_FILE COMPOSE_PROJECT_NAME
  port=8091
  dir="${NODEPULSE_DIR:-$HOME/nodepulse}"
  project=nodepulse8091
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  if [ "$mode" != install ] && [ -f "$dir/.env" ]; then
    cd "$dir"
    privileged=no
    if ! docker info >/dev/null 2>&1; then privileged=yes; fi
    set_access
    return
  fi
  [ "$mode" != --local ] || fail "Instalace nenalezena v $dir."
  prepare
  [ ! -e "$dir" ] || fail "Cíl $dir už existuje. Pro jiný adresář nastavte NODEPULSE_DIR."
  used=$(engine ps -aq --filter "label=com.docker.compose.project=$project")
  [ -z "$used" ] || fail "Projekt $project už existuje."
  volumes=$(engine volume ls -q --filter "label=com.docker.compose.project=$project")
  [ -z "$volumes" ] || fail "Projekt již má uložená data. Použijte původní složku."
  if curl --noproxy '*' -s --max-time 2 http://127.0.0.1:$port/ -o /dev/null; then fail "Port $port je obsazený."; fi
  umask 077
  echo "Stahuji NodePulse z GitHubu…"
  curl -fsSL --proto '=https' --retry 3 https://codeload.github.com/axlikczz/NodePulse/tar.gz/refs/heads/main -o "$tmp/src.tgz"
  mkdir -p "$(dirname "$dir")"
  mkdir "$dir"
  tar -xzf "$tmp/src.tgz" -C "$dir" --strip-components=1
  cd "$dir"
  chmod 0644 deploy/install.sh
  unset NODEPULSE_PORT NODEPULSE_BIND COMPOSE_FILE COMPOSE_PROJECT_NAME
  printf '%s\n' "NODEPULSE_PORT=$port" "NODEPULSE_BIND=127.0.0.1" "COMPOSE_PROJECT_NAME=$project" > .env
  cat > compose.override.yaml <<'YAML'
services:
  server:
    image: nodepulse8091-server
  agent:
    image: nodepulse8091-agent
YAML
  engine compose config --quiet
  if [ "${NODEPULSE_AGENT:-true}" = false ]; then
    engine compose up -d --build --wait --wait-timeout 90 server
  else
    engine compose up -d --build --wait --wait-timeout 90
  fi
  curl --noproxy '*' -fsS --max-time 5 http://127.0.0.1:$port/healthz >/dev/null
  password=$(openssl rand -hex 18)
  printf '{"username":"admin","password":"%s"}' "$password" |
    curl --noproxy '*' -fsS --max-time 15 -H 'Content-Type: application/json' --data-binary @- "http://127.0.0.1:$port/api/setup" -o /dev/null
  printf 'Hotovo. http://localhost:%s\nUživatel: admin\nHeslo: %s\nHeslo si uložte. Znovu se nezobrazí.\n' "$port" "$password"
  echo "Soubory: $dir"
  if [ "$mode" = --public ]; then set_access; return; fi
  echo "Pro přístup z jiného počítače použijte ssh -L 8091:127.0.0.1:8091 uzivatel@server"
}
main "$@"
