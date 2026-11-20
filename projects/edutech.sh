# EduTech veb — docker compose (edutech_web :3010, edutech_postgres :5435, edutech-migrate).
DIR=/home/azedev/Projects/EduTech
REPO=Azedevco/EduTech
BRANCH=main
DB_CONTAINER=edutech_postgres; DB_USER=edutech_user; DB_NAME=edutech_db   # nüsxə üçün (videolar S3-dədir)

check() {
  bun install --frozen-lockfile
  bun run lint
  bun run typecheck
  bun run check:arch
  bun run check:contract
  bunx drizzle-kit check
  bun run test          # PGlite, DB lazım deyil
}

release() {
  # migrate servisi əvvəl işləyir; web yalnız o uğurlu olanda qalxır. .env və override git-də deyil.
  docker compose up -d --build
  docker image prune -f >/dev/null || true
  # Build keşi hər deployda böyüyür (5 günə 34 GB). Yaş filtri kömək etmir (hamısı təzədir), ona görə ölçü
  # həddi: ən son işlənən 5 GB qalır, build-lər keşdən istifadə etməyə davam edir.
  docker builder prune -f --keep-storage 5GB >/dev/null || true
}

health() {
  addr=$(docker compose port web 3000 | tail -1)
  for _ in $(seq 1 60); do
    [ "$(curl -s -o /dev/null -w '%{http_code}' "http://$addr/")" = 200 ] && break
    sleep 2
  done
  [ "$(curl -s -o /dev/null -w '%{http_code}' "http://$addr/")" = 200 ] \
    || { docker compose logs --tail 80 web; return 1; }
  bash scripts/deploy/install-cron.sh
}
