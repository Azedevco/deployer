# TalentAI Frontend — SvelteKit, Cloudflare Pages (layihə: talentai). Serverdə heç nə işləmir.
DIR=/home/azedev/Projects/TalentAI/TalentAI-Frontend
REPO=Azedevco/TalentAI-Frontend
BRANCH=main
# Build zamanı bundle-a yazılır (köhnə deploy.yml-dəki env ilə eyni).
export PUBLIC_BACKEND_URL=https://api.talentai.azedev.com

check() {
  bun install --frozen-lockfile
  bun run check
  bun run lint
  bun run build
}

publish() {
  : "${CLOUDFLARE_API_TOKEN:?secrets.env-də CLOUDFLARE_API_TOKEN yoxdur}"
  (cd /tmp && bunx wrangler@4 pages deploy "$OLDPWD/build" --project-name=talentai \
     --branch=main --commit-hash="$(git -C "$OLDPWD" rev-parse HEAD)" --commit-dirty=true)
}
