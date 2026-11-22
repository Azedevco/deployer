# deployer

AzeDev serverindəki layihələrin GitHub Actions-sız deployu.

```
push → GitHub webhook → https://deploy.azedev.com/hook (nginx → Cloudflare proxy arxasında)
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
deploy backup                 bütün bazaların və yüklənmiş faylların nüsxəsi (gecəlik cron bunu işlədir)
```

## Nüsxələr (`~/backups`)

Layihə faylında `DB_CONTAINER` / `DB_USER` / `DB_NAME` (postgres konteyneri) və istəyə görə `UPLOADS` (diskdəki fayllar) varsa:
- **Hər release-dən əvvəl** baza nüsxəsi: `<ad>-predeploy-<vaxt>-<commit>.sql.gz` (hər layihədən son 20-si qalır). Nüsxə alınmasa release başlamır.
- **Hər gecə 02:40** (`deploy backup`, cron-u `projects/deployer.sh` qoyur): `nightly/<tarix>/<ad>.sql.gz` və `<ad>-uploads.tar.gz`, 14 gün saxlanılır. Yıxılsa Telegram-a yazır; log `logs/backup.log`.
- Nüsxələr serverin öz diskindədir. Kənar kopya üçün `secrets.env`-ə `BACKUP_RCLONE_REMOTE=<rclone hədəfi>` yaz (məs. `gdrive:AzedevBackups`) — hər gecənin qovluğu ora da kopyalanır.
- Bərpa: `zcat <fayl>.sql.gz | docker exec -i <konteyner> psql -U <istifadəçi> <baza>` (əvvəl boş bazada yoxla).

## Yeni layihə əlavə etmək

1. `projects/<ad>.sh` yarat (nümunə: `projects/edutech.sh`):
   - `DIR` — serverdəki canlı checkout, `REPO` — `Org/Repo` (webhook bununla tanıyır), `BRANCH`.
   - `check` / `release` / `health` / `publish` — lazım olanlar. Hər biri `set -e` ilə işləyir.
   - Bazası varsa `DB_CONTAINER` / `DB_USER` / `DB_NAME`, diskdə faylı varsa `UPLOADS` — nüsxələrə düşsün.
2. PR → `main`-ə merge. Server özünü yeniləyir (bu repo da `projects/deployer.sh` ilə deploy olunur).
3. Layihə reposuna webhook: URL `https://deploy.azedev.com/hook`, content type `application/json`, secret serverdəki `~/deployer/secrets.env`-dəki `WEBHOOK_SECRET`, event: yalnız `push`.
4. İşlədiyini gördükdən sonra layihənin `.github/workflows/deploy.yml`-ini sil.

## Quraşdırma (bir dəfə)

```
git clone git@github-deployer:Azedevco/deployer.git ~/deployer && ~/deployer/bootstrap.sh
```
Sonra `~/deployer/secrets.env`-i doldur və `nginx/deploy.azedev.com.conf`-u qoş (sudo + certbot, Cloudflare DNS).

`secrets.env`-də `GITHUB_PACKAGES_TOKEN` (yalnız `read:packages`) — `@azedevco/*` paketləri üçün; yalnız `bun`/`bunx`/`docker compose build` əmrlərinə ötürülür.

**Gizli məlumat bu repoya yazılmır** — token-lər yalnız serverdəki `secrets.env`-dədir (600).
