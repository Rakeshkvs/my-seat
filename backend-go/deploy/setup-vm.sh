#!/usr/bin/env bash
set -euo pipefail

# Idempotent Ubuntu 24.04 provisioning script for My Seat VM (1 GB RAM E2.1.Micro)
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

export DEBIAN_FRONTEND=noninteractive

apt-get update -y
apt-get install -y curl gnupg ca-certificates apt-transport-https sqlite3 iptables-persistent netfilter-persistent

if ! command -v caddy >/dev/null 2>&1; then
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | tee /etc/apt/sources.list.d/caddy-stable.list >/dev/null
  apt-get update -y
  apt-get install -y caddy
fi

# Open TCP 80/443 in iptables idempotently (Oracle Cloud / Ubuntu iptables)
for port in 80 443; do
  if ! iptables -C INPUT -p tcp -m state --state NEW -m tcp --dport "$port" -j ACCEPT >/dev/null 2>&1; then
    reject_line="$(iptables -L INPUT --line-numbers -n 2>/dev/null | awk '$2 == "REJECT" { print $1; exit }' || true)"
    insert_idx="${reject_line:-1}"
    iptables -I INPUT "$insert_idx" -m state --state NEW -p tcp --dport "$port" -j ACCEPT
  fi
done
netfilter-persistent save

install -d -o root -g ubuntu -m 0750 /opt/myseat
install -d -o ubuntu -g ubuntu -m 0700 /opt/myseat/data

if [ -f "${SCRIPT_DIR}/myseat.service" ]; then
  install -m 0644 "${SCRIPT_DIR}/myseat.service" /etc/systemd/system/myseat.service
fi

if [ -f "${SCRIPT_DIR}/Caddyfile" ]; then
  install -m 0644 "${SCRIPT_DIR}/Caddyfile" /etc/caddy/Caddyfile
fi

if [ ! -f /opt/myseat/.env ] && [ -f "${SCRIPT_DIR}/env.example" ]; then
  install -o root -g ubuntu -m 0640 "${SCRIPT_DIR}/env.example" /opt/myseat/.env
elif [ -f /opt/myseat/.env ]; then
  chown root:ubuntu /opt/myseat/.env
  chmod 0640 /opt/myseat/.env
fi

if [ -f /opt/myseat/.env ]; then
  myseat_domain="$(awk -F= '/^[[:space:]]*MYSEAT_DOMAIN[[:space:]]*=/{sub(/^[^=]*=/, ""); gsub(/^[[:space:]]+|[[:space:]]+$/, ""); gsub(/^["'\'']|["'\'']$/, ""); print; exit}' /opt/myseat/.env || true)"
  if [ -n "$myseat_domain" ] && [ "$myseat_domain" != "myseat.example.com" ]; then
    if [[ ! "$myseat_domain" =~ ^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$ ]]; then
      echo "ERROR: MYSEAT_DOMAIN in /opt/myseat/.env is not a valid DNS hostname" >&2
      exit 1
    fi
    install -d -m 0755 /etc/systemd/system/caddy.service.d
    cat > /etc/systemd/system/caddy.service.d/myseat.conf <<EOF
[Service]
Environment="MYSEAT_DOMAIN=${myseat_domain}"
EOF
    chmod 0644 /etc/systemd/system/caddy.service.d/myseat.conf
  fi
fi

systemctl daemon-reload
systemctl enable myseat.service caddy.service
if [ -x /opt/myseat/myseat-server ]; then
  systemctl restart myseat.service
fi
systemctl restart caddy.service

echo "My Seat VM setup complete. Edit /opt/myseat/.env, copy /opt/myseat/myseat-server, and restart myseat & caddy."
