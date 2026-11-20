#!/usr/bin/env bash
# Birdəfəlik quraşdırma, serverdə azedev istifadəçisi ilə:
#   git clone git@github-deployer:Azedevco/deployer.git ~/deployer && ~/deployer/bootstrap.sh
# Sonrakı yeniləmələr avtomatikdir (bu repoya push → webhook → deploy deployer).
set -euo pipefail
cd "$(dirname "$0")"
chmod +x bin/deploy webhook/server.py
mkdir -p ~/.local/bin state logs work cache run && ln -sf "$PWD/bin/deploy" ~/.local/bin/deploy
if [ ! -f secrets.env ]; then
  umask 077
  cat > secrets.env <<S
# Deployer gizli dəyərləri (chmod 600, git-də yoxdur)
WEBHOOK_SECRET=$(openssl rand -hex 32)
# Cloudflare Pages (bordaz web, talentai frontend):
CLOUDFLARE_API_TOKEN=
CLOUDFLARE_ACCOUNT_ID=
# Commit-lərdə ✓/✗ statusu (fine-grained token, "Commit statuses: write"):
GITHUB_TOKEN=
# Telegram bildirişi (istəyə görə):
TELEGRAM_BOT_TOKEN=
TELEGRAM_CHAT_ID=
# Gecəlik nüsxələrin kənar kopyası (istəyə görə, rclone hədəfi; məs. gdrive:AzedevBackups):
BACKUP_RCLONE_REMOTE=
S
  echo "secrets.env yaradıldı (WEBHOOK_SECRET generasiya olundu)"
fi
if pm2 describe deploy-webhook >/dev/null 2>&1; then
  pm2 restart deploy-webhook --update-env >/dev/null
else
  pm2 start webhook/server.py --name deploy-webhook --interpreter python3 >/dev/null
fi
pm2 save >/dev/null
sleep 1; curl -fsS http://127.0.0.1:9000/health
echo "layihələr: $(bin/deploy list | tr '\n' ' ')"
