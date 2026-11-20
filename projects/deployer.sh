# Deployer özü: bu repoya push → server ~/deployer-i yeniləyir və webhook servisini restart edir.
# Deploy prosesi webhook-dan ayrılıb (setsid -f), ona görə restart onu öldürmür.
DIR=$HOME/deployer
REPO=Azedevco/deployer
BRANCH=main

check() {
  for f in bin/deploy bootstrap.sh projects/*.sh; do bash -n "$f"; done
  python3 -m py_compile webhook/server.py
}

# Gecəlik nüsxə cron-u. İdempotentdir: yalnız öz bloku (markerlər arası) əvəzlənir, qalan sətirlər qalır.
install_backup_cron() {
  local begin="# >>> deployer backup (managed by deployer/projects/deployer.sh)" end="# <<< deployer backup"
  local current others
  current="$(crontab -l 2>/dev/null || true)"
  others="$(printf '%s\n' "$current" | awk -v b="$begin" -v e="$end" '$0 == b { skip = 1; next } $0 == e { skip = 0; next } !skip')"
  {
    [ -n "$others" ] && printf '%s\n' "$others"
    printf '%s\n' "$begin" "40 2 * * * $DIR/bin/deploy backup >> $DIR/logs/backup.log 2>&1" "$end"
  } | crontab -
}

release() {
  chmod +x bin/deploy webhook/server.py bootstrap.sh
  install_backup_cron
  pm2 restart deploy-webhook --update-env >/dev/null
}

health() {
  for _ in $(seq 1 10); do curl -fsS http://127.0.0.1:9000/health >/dev/null 2>&1 && return 0; sleep 1; done
  pm2 logs deploy-webhook --lines 30 --nostream; return 1
}
