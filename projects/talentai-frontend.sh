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
  pages_deploy build talentai
}
