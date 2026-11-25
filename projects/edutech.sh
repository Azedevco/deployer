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
  # .env və override git-də deyil. Ardıcıllıq: build → miqrasiya → web. `up` web konteynerini migrate-dən
  # ƏVVƏL silir (2026-11-19 logu), ona görə miqrasiya ayrıca, köhnə web hələ işləyərkən gedir: yıxılsa sayt
  # köhnə kodla açıq qalır və release burada dayanır. `up` içindəki ikinci migrate tətbiq ediləcək heç nə tapmır.
  # /api/health "commit" göstərsin (Dockerfile ARG GIT_COMMIT, compose build.args); verilməsə "unknown" olur
  export GIT_COMMIT; GIT_COMMIT=$(git rev-parse --short HEAD)
  docker compose build
  docker compose run --rm migrate
  docker compose up -d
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
