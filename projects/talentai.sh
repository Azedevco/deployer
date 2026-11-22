# TalentAI — monorepo (Azedevco/TalentAI): packages/api (Hono, pm2 talentai-api :8010 + talentai-worker), apps/web (SvelteKit → Cloudflare Pages "talentai").
# Bun 1.4 ayrıca qovluqdadır (~/.bun-1.4); Bordaz hələ ~/.bun (1.3) istifadə edir.
DIR=/home/azedev/Projects/TalentAI/TalentAI
REPO=Azedevco/TalentAI
BRANCH=main
DB_CONTAINER=talentai-backend-postgres-1; DB_USER=talentai; DB_NAME=talentai   # nüsxə üçün
UPLOADS=$DIR/uploads                                                           # yüklənmiş CV-lər (git-də yoxdur)
export PATH="$HOME/.bun-1.4/bin:$PATH"
export PUBLIC_BACKEND_URL=https://api.talentai.azedev.com                     # web build-də bundle-a yazılır

check() {
  bun install --frozen-lockfile
  bun run typecheck
  bun run lint
  bun run test
  bun run --cwd apps/web build
}

release() {
  bun install --frozen-lockfile
  # Miqrasiyalar geriyə uyğun olmalıdır: köhnə proses hələ işləyərkən tətbiq olunur.
  bun --env-file="$DIR/.env" run --cwd packages/db scripts/migrate.ts
  pm2 startOrReload ecosystem.config.cjs --update-env && pm2 save
}

health() {
  want=$(git rev-parse --short HEAD)
  for _ in $(seq 1 30); do
    curl -fsS http://127.0.0.1:8010/health 2>/dev/null | grep -q "\"commit\":\"$want\"" && return 0
    sleep 2
  done
  return 1
}

publish() {
  bun run --cwd apps/web build
  pages_deploy apps/web/build talentai
}
