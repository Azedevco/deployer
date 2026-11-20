# Bordaz — API serverdə (pm2 bordaz-api :3001), web Cloudflare Pages-də (layihə: bordaz).
DIR=/home/azedev/Projects/bordaz
REPO=Azedevco/bordaz
BRANCH=main
KEPT=$HOME/deployer/cache/bordaz-web-assets
DB_CONTAINER=bordaz-db; DB_USER=bordaz; DB_NAME=bordaz   # nüsxə üçün
UPLOADS=$DIR/packages/api/uploads                        # istifadəçilərin yüklədiyi fayllar (git-də yoxdur)

# Testlər üçün müvəqqəti Postgres: tmpfs-də, yalnız 127.0.0.1-də, hər check-də təzə (Postgres-də təkrar db:push
# unique constraint-ləri itirir). DİQQƏT: bu hostda localhost:5432 CANLI bazadır — testlər heç vaxt ona getməməlidir,
# ona görə .env iş qovluğunda sıfırdan yazılır (canlı .env kopyalanmır) və DATABASE_URL açıq verilir.
TEST_DB_PORT=55432
TEST_DB_NAME=bordaz-check-db
TEST_API_PORT=55433

test_db_up() {
  docker rm -f "$TEST_DB_NAME" >/dev/null 2>&1 || true
  docker run -d --rm --name "$TEST_DB_NAME" --tmpfs /var/lib/postgresql/data -p "127.0.0.1:$TEST_DB_PORT:5432" \
    -e POSTGRES_USER=bordaz -e POSTGRES_PASSWORD=check -e POSTGRES_DB=bordaz_test postgres:17-alpine >/dev/null
  for _ in $(seq 1 30); do docker exec "$TEST_DB_NAME" pg_isready -U bordaz -d bordaz_test >/dev/null 2>&1 && return 0; sleep 1; done
  echo "test bazası qalxmadı"; return 1
}
test_db_down() { docker rm -f "$TEST_DB_NAME" >/dev/null 2>&1 || true; }

check() {
  bun install --frozen-lockfile
  bun run check
  bun run typecheck

  local url="postgres://bordaz:check@127.0.0.1:$TEST_DB_PORT/bordaz_test"
  # Testlərin oxuduğu .env (--env-file=../../.env): yalnız test bazası, poçt/ödəniş/bildiriş açarları yoxdur.
  # API_PORT: e2e testləri src/index-i import edir, o da serveri qaldırır — :3001 canlı API-dir, başqa port lazımdır.
  printf 'NODE_ENV=development\nDATABASE_URL=%s\nAPI_PORT=%s\nSITE_URL=http://localhost:4173\nAPI_ALLOWED_ORIGINS=http://localhost:4173\n' \
    "$url" "$TEST_API_PORT" > .env
  # check öz subshell-ində (set -e) işləyir: EXIT uğurda da, yıxılanda da test bazasını silir.
  trap test_db_down EXIT
  test_db_up
  (cd packages/db && DATABASE_URL="$url" bunx drizzle-kit push --force >/dev/null && DATABASE_URL="$url" bun src/seed.ts >/dev/null)
  # --continue: bir paket yıxılsa da qalanları işləyir, logda bütün yıxılan testlər görünür (check yenə yıxılır).
  DATABASE_URL="$url" bun run test --continue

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
  pages_deploy apps/web/dist/client bordaz
}
