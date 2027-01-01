#!/bin/sh
# Installs the NodePulse agent as a systemd service.
# Usage: curl -fsSL http://SERVER:8080/install.sh | sudo sh -s -- --server http://SERVER:8080 --token TOKEN [--docker-control]
set -eu

fail() { echo "Chyba: $*" >&2; exit 1; }

main() {
  server="" token="" control=false
  while [ $# -gt 0 ]; do
    case "$1" in
      --server) [ $# -ge 2 ] || fail "za --server chybí adresa"; server="${2%/}"; shift 2 ;;
      --token) [ $# -ge 2 ] || fail "za --token chybí token"; token="$2"; shift 2 ;;
      --docker-control) control=true; shift ;;
      *) fail "neznámý parametr $1" ;;
    esac
  done
  case "$server" in http://?*|https://?*) ;; *) fail "zadejte --server http://ADRESA:8080" ;; esac
  case "$server" in *[[:space:]\"\'\\]*) fail "adresa serveru obsahuje nepovolené znaky" ;; esac
  case "$token" in ""|*[!0-9a-f]*) fail "zadejte platný --token z dashboardu" ;; esac
  [ "$(uname -s)" = Linux ] || fail "agent běží jen na Linuxu"
  [ "$(id -u)" = 0 ] || fail "spusťte příkaz přes sudo"
  command -v systemctl >/dev/null 2>&1 || fail "chybí systemd, agenta spusťte ručně podle README"

  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    armv7*|armv8l) arch=armv7 ;;
    *) fail "architektura $(uname -m) není podporovaná" ;;
  esac
  # Raspberry Pi OS can run a 64-bit kernel with a 32-bit userland
  if [ "$arch" = arm64 ] && [ "$(getconf LONG_BIT 2>/dev/null || echo 64)" = 32 ]; then arch=armv7; fi

  url="$server/download/nodepulse-agent-linux-$arch"
  tmp="$(mktemp)"
  trap 'rm -f "$tmp"' EXIT
  echo "Stahuji agenta ($arch)…"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$tmp" || fail "agenta nejde stáhnout z $url"
  else
    wget -qO "$tmp" "$url" || fail "agenta nejde stáhnout z $url"
  fi
  chmod 755 "$tmp"

  install -m 755 "$tmp" /usr/local/bin/nodepulse-agent
  /usr/local/bin/nodepulse-agent --version >/dev/null 2>&1 || fail "stažený agent na tomto systému nejde spustit"
  (umask 077; printf 'NODEPULSE_SERVER=%s\nNODEPULSE_TOKEN=%s\nNODEPULSE_DOCKER_CONTROL=%s\n' "$server" "$token" "$control" > /etc/nodepulse-agent.env)
  chmod 600 /etc/nodepulse-agent.env
  cat > /etc/systemd/system/nodepulse-agent.service <<'UNIT'
[Unit]
Description=NodePulse agent
Wants=network-online.target
After=network-online.target

[Service]
EnvironmentFile=/etc/nodepulse-agent.env
ExecStart=/usr/local/bin/nodepulse-agent
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict

[Install]
WantedBy=multi-user.target
UNIT
  systemctl daemon-reload
  systemctl enable nodepulse-agent >/dev/null 2>&1
  systemctl restart nodepulse-agent
  echo "Hotovo. Agent běží a za pár sekund ho uvidíte v dashboardu."
}

main "$@"
