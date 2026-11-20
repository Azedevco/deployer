# TalentAI Backend — FastAPI, systemd talentai-backend (:8010) + talentai-worker.
# Unit-lər Restart=always: sudo-suz SIGTERM kifayətdir, systemd diskdəki yeni kodla yenidən qaldırır.
DIR=/home/azedev/Projects/TalentAI/TalentAI-Backend
REPO=Azedevco/TalentAI-Backend
BRANCH=main
DB_CONTAINER=talentai-backend-postgres-1; DB_USER=talentai; DB_NAME=talentai   # nüsxə üçün
UPLOADS=$DIR/uploads                                                           # yüklənmiş CV-lər (git-də yoxdur)

check() {
  uv sync --frozen --group dev
  uv run ruff check app/
  uv run ruff format --check app/
  uv run mypy app/
  uv run python -m pytest -q
}

_pid()   { systemctl show -p MainPID --value "$1"; }
_state() { systemctl show -p ActiveState --value "$1"; }
_term()  { [ "$1" != 0 ] && kill "$1" 2>/dev/null || true; }

release() {
  uv sync --frozen --no-dev
  # Köhnə kod hələ işləyərkən: miqrasiyalar geriyə uyğun olmalıdır.
  uv run --frozen --no-dev python -m tortoise -c app.database.TORTOISE_ORM migrate
  OLD_BACKEND=$(_pid talentai-backend); OLD_WORKER=$(_pid talentai-worker)
  _term "$OLD_BACKEND"
  _term "$OLD_WORKER"   # işləyən CV job-larını bitirir (TimeoutStopSec 90 s)
}

health() {
  for _ in $(seq 1 45); do
    now=$(_pid talentai-backend)
    code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 http://127.0.0.1:8010/ || true)
    if [ "$code" = 200 ] && [ "$now" != 0 ] && [ "$now" != "${OLD_BACKEND:-}" ] && [ "$(_state talentai-backend)" = active ]; then
      echo "backend sağlamdır: pid $now"
      # Worker-in qayıtmaması rollback etmir (backend yeni kodda qalır), sadəcə xəbərdarlıq.
      for _ in $(seq 1 120); do
        [ "$(_state talentai-worker)" = active ] && [ "$(_pid talentai-worker)" != "${OLD_WORKER:-}" ] && { echo "worker sağlamdır"; return 0; }
        [ "$(_state talentai-worker)" = failed ] && break
        sleep 1
      done
      echo "XƏBƏRDARLIQ: worker yeni kodla qalxmadı — systemctl status talentai-worker (failed isə sudo ilə reset-failed + start)"
      return 0
    fi
    sleep 1
  done
  echo "backend health yıxıldı (son http: ${code:-yox})"; return 1
}
