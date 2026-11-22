# azedev-mail — mərkəzi e-poçt servisi (pm2 azedev-mail, 127.0.0.1 + docker bridge :8091). SQLite növbəsi: data/ (git-də deyil).
DIR=/home/azedev/Projects/azedev-mail
REPO=Azedevco/azedev-mail
BRANCH=main
UPLOADS=$DIR/data/backups   # servisin öz gündəlik SQLite nüsxələri gecəlik backup-a düşsün

check() {
  bun install --frozen-lockfile
  bunx tsc --noEmit
  bun test
}

release() {
  bun install --frozen-lockfile
  # Worker cari göndərişi bitirsin (kill_timeout 15s); növbə SQLite-dadır, restartda itmir.
  pm2 startOrReload ecosystem.config.cjs --update-env && pm2 save
}

health() {
  want=$(git rev-parse --short HEAD)
  for _ in $(seq 1 20); do
    curl -fsS http://127.0.0.1:8091/health 2>/dev/null | grep -q "\"commit\":\"$want\"" && return 0
    sleep 2
  done
  return 1
}
