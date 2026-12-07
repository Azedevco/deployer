# A Docker Compose stack. The live checkout keeps its .env (not in git) across deploys.
DIR=$HOME/apps/shop
REPO=your-org/shop
BRANCH=main
DB_CONTAINER=shop-db-1; DB_USER=shop; DB_NAME=shop

check() {
  # Tests in throwaway containers, apart from the live stack.
  docker compose -p shop-check -f compose.test.yml run --rm --build tests
  docker compose -p shop-check -f compose.test.yml down -v
}

release() {
  docker compose build
  # Migrate while the old web still serves: a failed migration leaves the site up on the old code.
  docker compose run --rm migrate
  docker compose up -d --remove-orphans
  docker image prune -f >/dev/null || true
  docker builder prune -f --keep-storage 5GB >/dev/null || true
}

health() {
  for _ in $(seq 1 60); do
    [ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/health)" = 200 ] && return 0
    sleep 2
  done
  docker compose logs --tail 80 web; return 1
}
