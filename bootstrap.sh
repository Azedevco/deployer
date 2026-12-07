#!/usr/bin/env bash
# One-time setup, as the user that owns the deployed projects:
#   git clone https://github.com/Azedevco/deployer.git ~/deployer && ~/deployer/bootstrap.sh [--pm2|--systemd]
# The webhook runs under pm2 (--pm2, the default when pm2 is installed) or as a systemd user service
# (--systemd; run `sudo loginctl enable-linger $USER` once so it survives logout).
# Later updates are automatic once the deployer itself is a project (examples/projects/deployer.sh).
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$PWD
CONFIG="${DEPLOYER_CONFIG:-$ROOT/config}"
mode="${1:-}"
[ -n "$mode" ] || { command -v pm2 >/dev/null && mode=--pm2 || mode=--systemd; }

chmod +x bin/deploy webhook/server.py
mkdir -p ~/.local/bin state logs work cache run "$CONFIG/projects" && ln -sf "$ROOT/bin/deploy" ~/.local/bin/deploy
if [ ! -f "$CONFIG/secrets.env" ]; then
  umask 077
  sed "s/^WEBHOOK_SECRET=.*/WEBHOOK_SECRET=$(openssl rand -hex 32)/" examples/secrets.env > "$CONFIG/secrets.env"
  echo "created $CONFIG/secrets.env (WEBHOOK_SECRET generated): fill in the rest"
fi

case "$mode" in
  --pm2)
    if pm2 describe deploy-webhook >/dev/null 2>&1; then
      pm2 restart deploy-webhook --update-env >/dev/null
    else
      pm2 start webhook/server.py --name deploy-webhook --interpreter python3 >/dev/null
    fi
    pm2 save >/dev/null ;;
  --systemd)
    mkdir -p ~/.config/systemd/user
    sed "s#@ROOT@#$ROOT#g" examples/deploy-webhook.service > ~/.config/systemd/user/deploy-webhook.service
    systemctl --user daemon-reload
    systemctl --user enable deploy-webhook >/dev/null 2>&1
    systemctl --user restart deploy-webhook
    loginctl show-user "$USER" -p Linger 2>/dev/null | grep -q yes \
      || echo "note: run 'sudo loginctl enable-linger $USER' so the webhook keeps running after logout" ;;
  *) echo "usage: bootstrap.sh [--pm2|--systemd]" >&2; exit 2 ;;
esac
sleep 1; curl -fsS "http://127.0.0.1:${WEBHOOK_PORT:-9000}/health"
echo "projects: $(bin/deploy list | tr '\n' ' ')"
