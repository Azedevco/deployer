# A Bun/Node monorepo: an API under pm2 and a static web app on Cloudflare Pages.
DIR=$HOME/apps/myapp                 # the live checkout (a git clone of REPO)
REPO=your-org/myapp                  # the webhook matches pushes by this
BRANCH=main
STATUS_CONTEXT=deploy/myapp          # optional: the commit status's name on GitHub
DB_CONTAINER=myapp-postgres-1; DB_USER=myapp; DB_NAME=myapp   # dumped before every release and nightly
UPLOADS=$DIR/uploads                                          # files on disk, copied nightly

check() {
  bun install --frozen-lockfile
  bun run typecheck
  bun run lint
  bun run test
  bun run --cwd apps/web build
}

release() {
  bun install --frozen-lockfile
  # Migrations must stay compatible with the old code: they run while it still serves.
  bun --env-file="$DIR/.env" run --cwd packages/db migrate
  pm2 startOrReload ecosystem.config.cjs --update-env && pm2 save
}

health() {
  # The API reports the commit it runs, so an old process still answering is caught.
  want=$(git rev-parse --short HEAD)
  for _ in $(seq 1 30); do
    curl -fsS http://127.0.0.1:8080/health 2>/dev/null | grep -q "\"commit\":\"$want\"" && return 0
    sleep 2
  done
  return 1
}

publish() {
  pages_deploy apps/web/build myapp
}
