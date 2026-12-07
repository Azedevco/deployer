# The deployer itself: a push to its repository updates ~/deployer and restarts the webhook.
# deploy runs detached from the webhook (setsid -f), so the restart never kills it.
DIR=$HOME/deployer
REPO=your-org/deployer      # the repository the server clones the deployer from
BRANCH=main

check() { ./check.sh; }

# The nightly backup cron. Idempotent: only its own block (between the markers, any older wording) is replaced.
install_backup_cron() {
  local begin="# >>> deployer backup (managed by deployer)" end="# <<< deployer backup"
  local current others
  current="$(crontab -l 2>/dev/null || true)"
  others="$(printf '%s\n' "$current" | awk -v e="$end" 'index($0, "# >>> deployer backup") == 1 { skip = 1; next } $0 == e { skip = 0; next } !skip')"
  {
    [ -n "$others" ] && printf '%s\n' "$others"
    printf '%s\n' "$begin" "40 2 * * * $DIR/bin/deploy backup >> $DIR/logs/backup.log 2>&1" "$end"
  } | crontab -
}

restart_webhook() {
  if command -v pm2 >/dev/null && pm2 describe deploy-webhook >/dev/null 2>&1; then
    pm2 restart deploy-webhook --update-env >/dev/null
  else
    systemctl --user restart deploy-webhook
  fi
}

release() {
  chmod +x bin/deploy webhook/server.py bootstrap.sh check.sh
  install_backup_cron
  restart_webhook
}

health() {
  for _ in $(seq 1 10); do curl -fsS "http://127.0.0.1:${WEBHOOK_PORT:-9000}/health" >/dev/null 2>&1 && return 0; sleep 1; done
  return 1
}
