# Bordaz — API serverdə (pm2 bordaz-api :3001), web Cloudflare Pages-də (layihə: bordaz).
DIR=/home/azedev/Projects/bordaz
REPO=Azedevco/bordaz
BRANCH=main
ENV_FILES=".env"
KEPT=$HOME/deployer/cache/bordaz-web-assets

check() {
  bun install --frozen-lockfile
  bun run check
  bun run typecheck
  VITE_SITE_URL=https://bordaz.app VITE_API_URL=https://api.bordaz.app bun run --cwd apps/web build
}

release() {
  bun i
  # zero-cache (köhnə sync) pre-push replication slot-u silməzdən əvvəl dayanmalıdır.
  pm2 delete bordaz-zero 2>/dev/null && pm2 save || true
  bun run --cwd packages/db db:pre-push
  # Data olan sütunu silmək təsdiq istəyir, burada gəlmir: drizzle-kit 0 ilə çıxır, ona görə uğur sətrini tələb edirik.
  push_log=$(timeout 300 bun run --cwd packages/db db:push < /dev/null 2>&1) || true
  echo "$push_log" | grep -v "Pulling schema"
  echo "$push_log" | grep -q "Changes applied" || { echo "db:push sxemi tətbiq etmədi; API restart edilmir (əl ilə: bun run db:push)"; return 1; }
  bun run db:seed
  # Köhnə yetim bun prosesləri :3001-də köhnə kodla cavab verirdi — portdakı hər dinləyicini öldür.
  pm2 delete bordaz-api 2>/dev/null || true
  pm2 delete bordaz-web 2>/dev/null || true
  ss -ltnpH 'sport = :3001' | grep -o 'pid=[0-9]*' | cut -d= -f2 | sort -u | xargs -r kill || true
  sleep 2
  pm2 start ecosystem.config.cjs --only bordaz-api && pm2 save
  rm -rf zero-data
}

health() {
  want=$(git rev-parse --short HEAD)
  for _ in $(seq 1 30); do
    curl -fsS http://localhost:3001/health 2>/dev/null | grep -q "\"commit\":\"$want\"" && break
    sleep 2
  done
  test "$(ss -ltnpH 'sport = :3001' | grep -o 'pid=[0-9]*' | sort -u | wc -l)" -eq 1
  curl -fsS http://localhost:3001/health | grep -q "\"commit\":\"$want\""
}

publish() {
  # Açıq tablar köhnə build-in hash-li chunk-larını istəyir: son 14 günün /assets fayllarını saxla.
  mkdir -p "$KEPT"
  find "$KEPT" -type f -mtime +14 -delete
  cp -an "$KEPT/." apps/web/dist/client/assets/
  cp -an apps/web/dist/client/assets/. "$KEPT/"
  : "${CLOUDFLARE_API_TOKEN:?secrets.env-də CLOUDFLARE_API_TOKEN yoxdur}"
  (cd /tmp && bunx wrangler@4 pages deploy "$OLDPWD/apps/web/dist/client" --project-name=bordaz \
     --branch=main --commit-hash="$(git -C "$OLDPWD" rev-parse HEAD)" --commit-dirty=true)
}
