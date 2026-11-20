#!/usr/bin/env python3
"""GitHub webhook → deploy. Yalnız stdlib.

nginx (deploy.azedev.com) → 127.0.0.1:9000/hook. Hər push imzası (X-Hub-Signature-256,
WEBHOOK_SECRET) yoxlanılır; repo + branch projects/*.sh-dakı REPO/BRANCH ilə uyğun gəlirsə
`deploy <ad>` arxa planda başladılır. Eyni layihənin deployları `deploy` daxilindəki flock ilə
növbəyə düşür; növbədəki deploy həmişə origin-in son commit-ini götürür.
"""
import hashlib
import hmac
import json
import os
import re
import subprocess
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

ROOT = Path(os.environ.get("DEPLOYER_ROOT", Path.home() / "deployer"))
PORT = int(os.environ.get("WEBHOOK_PORT", "9000"))


def load_secrets():
    env = {}
    f = ROOT / "secrets.env"
    if f.exists():
        for line in f.read_text().splitlines():
            m = re.match(r"\s*([A-Z_][A-Z0-9_]*)=(.*)", line)
            if m:
                env[m[1]] = m[2].strip().strip("'\"")
    return env


def load_projects():
    """{(repo, branch): ad} — projects/<ad>.sh-dan REPO= və BRANCH= sətirləri."""
    out = {}
    for f in sorted((ROOT / "projects").glob("*.sh")):
        text = f.read_text()
        repo = re.search(r'^REPO="?([^"\s]+)"?', text, re.M)
        branch = re.search(r'^BRANCH="?([^"\s]+)"?', text, re.M)
        if repo:
            out[(repo[1].lower(), branch[1] if branch else "main")] = f.stem
    return out


SECRET = (os.environ.get("WEBHOOK_SECRET") or load_secrets().get("WEBHOOK_SECRET", "")).encode()
if not SECRET:
    sys.exit("WEBHOOK_SECRET yoxdur (secrets.env)")


# pm2-nin öz mühiti deploy-a keçməməlidir: NODE_CHANNEL_FD bun/node-a mövcud olmayan IPC fd-sini
# göstərir (posix_spawn EBADF), pm_*/status və s. isə layihə skriptlərini çaşdıra bilər.
PM2_KEYS = {"name", "namespace", "exec_interpreter", "merge_logs", "vizion", "autostart", "autorestart",
            "watch", "instance_var", "pmx", "automation", "treekill", "username", "windowsHide",
            "kill_retry_time", "exec_mode", "instances", "km_link", "vizion_running", "unique_id", "status",
            "created_at", "restart_time", "unstable_restarts", "prev_restart_delay", "exit_code",
            "NODE_APP_INSTANCE", "PM2_USAGE", "PM2_HOME", "WEBHOOK_SECRET"}


def clean_env():
    # secrets.env-dəki adlar da çıxarılır: deploy onları özü fayldan oxuyur, mühitə export etmir.
    drop = PM2_KEYS | set(load_secrets())
    return {k: v for k, v in os.environ.items()
            if k not in drop and not k.startswith(("NODE_CHANNEL", "pm_"))}


class Handler(BaseHTTPRequestHandler):
    def reply(self, code, msg):
        body = (msg + "\n").encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        self.reply(200, "ok") if self.path == "/health" else self.reply(404, "not found")

    def do_POST(self):
        if self.path != "/hook":
            return self.reply(404, "not found")
        length = int(self.headers.get("Content-Length") or 0)
        if length > 5_000_000:
            return self.reply(413, "too large")
        body = self.rfile.read(length)
        sig = self.headers.get("X-Hub-Signature-256", "")
        good = "sha256=" + hmac.new(SECRET, body, hashlib.sha256).hexdigest()
        if not hmac.compare_digest(sig, good):
            return self.reply(401, "bad signature")

        event = self.headers.get("X-GitHub-Event", "")
        if event == "ping":
            return self.reply(200, "pong")
        if event != "push":
            return self.reply(202, f"ignored event {event}")
        try:
            p = json.loads(body)
        except ValueError:
            return self.reply(400, "bad json")

        repo = (p.get("repository") or {}).get("full_name", "").lower()
        branch = (p.get("ref") or "").removeprefix("refs/heads/")
        if p.get("deleted"):
            return self.reply(202, "branch deleted, ignored")
        name = load_projects().get((repo, branch))
        if not name:
            return self.reply(202, f"no project for {repo}@{branch}")

        # setsid -f: deploy webhook-un uşağı olmur (init-ə keçir). Webhook dərhal cavab verir
        # (GitHub 10 s gözləyir), pm2 restart deploy-webhook isə gedən deployu öldürmür.
        # with: uşaq log faylını miras alır, webhook öz nüsxəsini bağlayır (hər push bir fd sızdırırdı).
        with open(ROOT / "logs" / "webhook-spawn.log", "ab") as logf:
            subprocess.Popen(["setsid", "-f", str(ROOT / "bin" / "deploy"), name], stdin=subprocess.DEVNULL,
                             stdout=logf, stderr=logf, env=clean_env())
        self.log_message("deploy %s başladı (%s %s)", name, repo, (p.get("after") or "")[:8])
        return self.reply(202, f"deploy {name} started")


if __name__ == "__main__":
    (ROOT / "logs").mkdir(parents=True, exist_ok=True)
    print(f"webhook dinləyir: 127.0.0.1:{PORT}, layihələr: {sorted(load_projects().values())}", flush=True)
    ThreadingHTTPServer(("127.0.0.1", PORT), Handler).serve_forever()
