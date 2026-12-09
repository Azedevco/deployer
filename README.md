# deployer

Push-to-deploy for one server, without a hosted CI. A GitHub webhook starts `deploy <project>`, which
tests the pushed commit in a separate work tree, releases it into the live tree, checks its health, and
rolls back on failure. Bash and a 150-line Python webhook (standard library only); no daemon besides it.

```
git push → GitHub webhook → reverse proxy (nginx / Caddy) → webhook/server.py (127.0.0.1:9000)
         → deploy <project>:  check → release → health → publish
```

- **check** runs in `work/<project>`, a separate checkout: lint, tests, build. If it fails, live is untouched.
- **release** runs in the live checkout (`DIR`), reset to the new commit: install, migrate, restart.
- **health** checks the new code serves. If release or health fails, the live checkout is reset to the
  previous commit and released again. **Database migrations are not rolled back**: write them backward-compatible.
- **publish** runs from the work tree after a healthy release (e.g. a static site to Cloudflare Pages).
- Deploys of a project queue (flock); a commit that failed is not retried automatically.
- Each result shows as a commit status on GitHub (✓/✗) and, optionally, a Telegram message.
- Projects with a Postgres container get a database dump before every release and a nightly backup.

## Commands

```
deploy status                 last result of every project
deploy <name>                 deploy origin/<BRANCH> (does nothing when already there)
FORCE=1 deploy <name>         redeploy the same commit, or retry a failed one
deploy <name> --ref <sha>     a specific commit or branch
deploy <name> --check-only    only test/build; live is untouched
deploy <name> --rollback      back to the last good deploy before the current one
deploy logs <name> [N]        tail of the newest log
SKIP_CHECK=1 deploy <name>    without tests (emergencies only)
deploy backup                 dump every database and uploads folder (run nightly by cron)
deploy list                   configured projects
```

## Install (once per server)

```
git clone https://github.com/Azedevco/deployer.git ~/deployer
~/deployer/bootstrap.sh            # --pm2 or --systemd (default: pm2 when installed)
```

Then:
1. Fill in `~/deployer/config/secrets.env` (see `examples/secrets.env`; `WEBHOOK_SECRET` is generated).
2. Expose only the webhook path through your reverse proxy: `examples/nginx.conf` or `examples/Caddyfile`.
3. Copy `examples/projects/deployer.sh` to `config/projects/deployer.sh` (set its `REPO`), so the deployer
   updates itself on push and installs the nightly backup cron.

With systemd, run `sudo loginctl enable-linger $USER` once so the webhook keeps running after logout.

## Configuration lives on the server

Nothing about your projects is in this repository. Everything is under `config/` (ignored by git;
`DEPLOYER_CONFIG` moves it):

```
config/secrets.env          tokens; read by deploy, never exported to project processes
config/projects/<name>.sh   one file per project
```

## Adding a project

1. Clone the project on the server: that checkout is the live tree (`DIR`). Its untracked files
   (`.env`, uploads) survive deploys.
2. Write `config/projects/<name>.sh`, starting from `examples/projects/`:
   - `DIR` (live checkout), `REPO` (`owner/name`, how the webhook finds the project), `BRANCH` (default `main`).
   - Any of `check`, `release`, `health`, `publish`. Each runs under `set -e`.
   - Optional: `DB_CONTAINER` / `DB_USER` / `DB_NAME` (Postgres container) and `UPLOADS` (a folder) for
     backups; `STATUS_CONTEXT` (the commit status name); `NODE_VERSION` (a pinned Node.js for the check).
   - Secrets from `secrets.env` are shell variables in these functions: pass them to the commands that need
     them explicitly (`TOKEN="$TOKEN" some-command`), never `export` them.
3. Try it: `deploy <name> --check-only`.
4. Add a webhook to the project's repository: payload URL `https://<your host>/hook`, content type
   `application/json`, the `WEBHOOK_SECRET`, only the `push` event.

Helpers available to project files: `pages_deploy <dir> <pages-project>` (Cloudflare Pages through wrangler,
with `CLOUDFLARE_API_TOKEN` / `CLOUDFLARE_ACCOUNT_ID`), `log`, `notify` and `ensure_node`. After a Pages upload,
`pages_verify <site> <list> <zone>` waits `PAGES_VERIFY_WAIT` seconds (75), loads the scripts named in `<list>`
(one `/assets/x.js` path a line) as a desktop, a phone and a tablet browser, and purges those Cloudflare cached as
HTML (then the whole zone; then it fails the publish and notifies). Purging needs the token's Zone → Cache Purge.

## Webhook settings

Environment of `webhook/server.py`: `WEBHOOK_PORT` (default 9000), `WEBHOOK_PATH` (default `/hook`),
`DEPLOYER_ROOT` (default `~/deployer`), `DEPLOYER_CONFIG` (default `$DEPLOYER_ROOT/config`).
It listens on 127.0.0.1 only, checks GitHub's HMAC signature, and starts deploys detached, so
restarting it never stops a deploy.

## Backups

For projects with `DB_CONTAINER`:
- **Before every release**: `~/backups/<name>-predeploy-<time>-<commit>.sql.gz` (newest 20 kept). No dump, no release.
- **Nightly** (`deploy backup`, 02:40 via the deployer project's cron): `~/backups/nightly/<date>/`, kept 14 days.
  With `BACKUP_RCLONE_REMOTE` set, each night's folder is also copied there.
- Restore: `zcat <file>.sql.gz | docker exec -i <container> psql -U <user> <db>` (try it on an empty database first).

## License

MIT
