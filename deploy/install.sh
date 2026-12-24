#!/usr/bin/env bash
set -euo pipefail

dir=/opt/zehin
release=https://github.com/azrila-com/zehin-ai/releases/latest/download
sysbox_version=0.7.2

declare -A sysbox_sums=(
  [amd64]=50cde0e1124c2f028792ca66ab6b3949730ec38768dca1ef93d669802275ddd9
  [arm64]=b565c1ae4fbd4df4892e771edf121e4308db5b4699402b45768d00cda52ea2e9
)

fail() {
  echo "Zehin AI cannot install: $*" >&2
  exit 1
}

saved() {
  sed -n "s/^$1=//p" "$dir/.env" 2>/dev/null || true
}

check_system() {
  [ "$(id -u)" -eq 0 ] || fail "run the command as root. Put sudo before bash."

  . /etc/os-release
  case "$ID ${VERSION_ID:-}" in
    "ubuntu 22.04" | "ubuntu 24.04" | "ubuntu 26.04" | "debian 12" | "debian 13") ;;
    *) fail "this server runs ${PRETTY_NAME:-an unknown system}. Zehin AI supports Ubuntu 22.04, 24.04 and 26.04, and Debian 12 and 13." ;;
  esac

  arch=$(dpkg --print-architecture)
  [ -n "${sysbox_sums[$arch]:-}" ] || fail "this server has a $arch processor. Zehin AI supports amd64 and arm64."

  command -v docker >/dev/null || fail "Docker is not installed. Install Docker Engine first: https://docs.docker.com/engine/install/"
  [[ $(command -v docker) != /snap/* ]] || fail "Docker comes from snap on this server. Sysbox needs Docker Engine from https://docs.docker.com/engine/install/"
  docker compose version >/dev/null 2>&1 || fail "the Docker Compose plugin is missing. Install the docker-compose-plugin package."
}

check_domain() {
  domain=$(saved ZEHIN_DOMAIN)
  domain=${domain:-${1:-}}

  [ -n "$domain" ] || fail "give the domain name of this server, for example: bash -s -- zehin.example.com"
  [ "${1:-$domain}" = "$domain" ] || fail "this server already uses $domain. To change the domain, edit $dir/.env."

  local address
  address=$(curl -fsS4 --max-time 10 https://checkip.amazonaws.com) || fail "the server cannot reach the internet to find its public address."

  grep -qxF "$address" <<<"$(getent ahostsv4 "$domain" | awk '{ print $1 }')" ||
    fail "$domain does not point to this server. Point its DNS A record to $address, wait until it is active, then run the command again."
}

check_ports() {
  [ -z "$(docker ps -q --filter label=com.docker.compose.project=zehin)" ] || return 0

  local port
  for port in 80 443; do
    if [ -n "$(ss -ltnH "sport = :$port")" ]; then
      fail "port $port is in use by another program on this server. Zehin AI needs ports 80 and 443."
    fi
  done
}

install_sysbox() {
  ! command -v sysbox-runc >/dev/null || return 0

  if [ -n "$(docker ps -aq)" ] && ! grep -qs '"bip"' /etc/docker/daemon.json; then
    fail "Sysbox must restart Docker one time, and this server has Docker containers. Remove them, then run the command again. See https://github.com/nestybox/sysbox/blob/master/docs/user-guide/install-package.md"
  fi

  local folder package
  folder=$(mktemp -d)
  package=sysbox-ce_$sysbox_version.linux_$arch.deb

  curl -fsSL -o "$folder/$package" "https://github.com/nestybox/sysbox/releases/download/v$sysbox_version/$package"
  echo "${sysbox_sums[$arch]}  $folder/$package" | sha256sum --check --quiet

  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq jq
  apt-get install -y -qq "$folder/$package"
  rm -r "$folder"

  grep -q sysbox-runc <<<"$(docker info --format '{{json .Runtimes}}')" ||
    fail "Docker does not list the sysbox-runc runtime after the Sysbox install. Check it with: systemctl status sysbox"
}

start() {
  mkdir -p "$dir/data"
  curl -fsSL -o "$dir/compose.yaml" "$release/compose.yaml"

  if [ ! -f "$dir/.env" ]; then
    local password
    password=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')

    (umask 077 && printf 'ZEHIN_DOMAIN=%s\nPOSTGRES_PASSWORD=%s\n' "$domain" "$password" >"$dir/.env")
  fi

  cd "$dir"
  docker compose pull --quiet
  docker compose up --detach --wait

  nohup docker compose --profile images pull --quiet environment >/dev/null 2>&1 &
}

wait_for_https() {
  for _ in $(seq 60); do
    if [ "$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "https://$domain/api/session")" = 401 ]; then
      return 0
    fi
    sleep 2
  done

  docker compose logs --tail 20 caddy >&2
  fail "https://$domain does not answer. Open ports 80 and 443 to the internet in the firewall of the server and of your provider, then run the command again."
}

report() {
  local link
  link=$(docker compose exec -T server zehin setup-link </dev/null)

  if [ -z "$link" ]; then
    echo "Zehin AI is up to date: https://$domain"
    return 0
  fi

  echo "Zehin AI is ready. Open this link one time to set the owner password:"
  echo "$link"
}

main() {
  check_system
  check_domain "$@"
  check_ports

  install_sysbox
  start

  wait_for_https
  report
}

main "$@"
