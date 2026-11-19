# deployer

AzeDev serverindəki layihələrin GitHub Actions-sız deployu.

```
push → GitHub webhook → https://deploy.azedev.com/hook (nginx)
     → deploy-webhook (pm2, 127.0.0.1:9000, imza yoxlanılır)
     → deploy <layihə>
```

Hər deploy: **check** (ayrıca iş qovluğunda lint/test/build) → **release** (canlı qovluqda) → **health** → **publish** (məs. Cloudflare Pages).
- Check yıxılsa canlıya toxunulmur.
- Release/health yıxılsa əvvəlki commit-ə qaytarılır və yenidən qaldırılır. **DB miqrasiyaları geri qaytarılmır** — miqrasiyalar geriyə uyğun yazılmalıdır.
- Bir layihənin deployları növbəyə düşür; yıxılmış commit avtomatik təkrarlanmır.
- Nəticə commit-in yanında `deploy/azedev` statusu (✓/✗) və Telegram mesajı kimi görünür.

## Serverdə əmrlər (`ssh azedev`)

```
deploy status                 hamısının son nəticəsi
deploy <ad>                   origin/main-i deploy et (dəyişiklik yoxdursa heç nə etmir)
FORCE=1 deploy <ad>           eyni / yıxılmış commit-i yenidən
deploy <ad> --ref <sha>       konkret commit
deploy <ad> --check-only     yalnız test/build, canlıya toxunmur
deploy <ad> --rollback        əvvəlki uğurlu deploya qayıt
deploy logs <ad> [N]          son log
SKIP_CHECK=1 deploy <ad>      testsiz (yalnız təcili hal)
```

## Yeni layihə əlavə etmək

1. `projects/<ad>.sh` yarat (nümunə: `projects/edutech.sh`):
   - `DIR` — serverdəki canlı checkout, `REPO` — `Org/Repo` (webhook bununla tanıyır), `BRANCH`, `ENV_FILES` (iş qovluğuna kopyalanan git-də olmayan fayllar).
   - `check` / `release` / `health` / `publish` — lazım olanlar. Hər biri `set -e` ilə işləyir.
2. PR → `main`-ə merge. Server özünü yeniləyir (bu repo da `projects/deployer.sh` ilə deploy olunur).
3. Layihə reposuna webhook: URL `https://deploy.azedev.com/hook`, content type `application/json`, secret serverdəki `~/deployer/secrets.env`-dəki `WEBHOOK_SECRET`, event: yalnız `push`.
4. İşlədiyini gördükdən sonra layihənin `.github/workflows/deploy.yml`-ini sil.

## Quraşdırma (bir dəfə)

```
git clone git@github-deployer:Azedevco/deployer.git ~/deployer && ~/deployer/bootstrap.sh
```
Sonra `~/deployer/secrets.env`-i doldur və `nginx/deploy.azedev.com.conf`-u qoş (sudo + certbot, Cloudflare DNS).

**Gizli məlumat bu repoya yazılmır** — token-lər yalnız serverdəki `secrets.env`-dədir (600).
