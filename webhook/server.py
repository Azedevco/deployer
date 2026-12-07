#!/usr/bin/env python3
"""GitHub webhook → deploy. Standard library only.

A reverse proxy (nginx, Caddy) → 127.0.0.1:$WEBHOOK_PORT$WEBHOOK_PATH. Every push's signature
(X-Hub-Signature-256, WEBHOOK_SECRET) is checked; when its repository and branch match a project's
REPO / BRANCH in config/projects/*.sh, `deploy <name>` starts in the background. Deploys of one project
queue on the flock inside `deploy`; a queued deploy always takes origin's newest commit.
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
CONFIG = Path(os.environ.get("DEPLOYER_CONFIG", ROOT / "config"))
PORT = int(os.environ.get("WEBHOOK_PORT", "9000"))
HOOK_PATH = os.environ.get("WEBHOOK_PATH", "/hook")


def load_secrets():
    env = {}
    f = CONFIG / "secrets.env"
    if not f.exists():
        f = ROOT / "secrets.env"  # the pre-config/ location
    if f.exists():
        for line in f.read_text().splitlines():
            m = re.match(r"\s*([A-Z_][A-Z0-9_]*)=(.*)", line)
            if m:
                env[m[1]] = m[2].strip().strip("'\"")
    return env


def load_projects():
    """{(repo, branch): name} from the REPO= and BRANCH= lines of config/projects/<name>.sh."""
    out = {}
    for f in sorted((CONFIG / "projects").glob("*.sh")):
        text = f.read_text()
        repo = re.search(r'^REPO="?([^"\s]+)"?', text, re.M)
        branch = re.search(r'^BRANCH="?([^"\s]+)"?', text, re.M)
        if repo:
            out[(repo[1].lower(), branch[1] if branch else "main")] = f.stem
    return out


SECRET = (os.environ.get("WEBHOOK_SECRET") or load_secrets().get("WEBHOOK_SECRET", "")).encode()
if not SECRET:
    sys.exit("WEBHOOK_SECRET is not set (config/secrets.env)")


# pm2's own environment must not reach deploy: NODE_CHANNEL_FD points bun/node at an IPC fd that does
# not exist (posix_spawn EBADF), and pm_*/status and the like can confuse project scripts.
PM2_KEYS = {"name", "namespace", "exec_interpreter", "merge_logs", "vizion", "autostart", "autorestart",
            "watch", "instance_var", "pmx", "automation", "treekill", "username", "windowsHide",
            "kill_retry_time", "exec_mode", "instances", "km_link", "vizion_running", "unique_id", "status",
            "created_at", "restart_time", "unstable_restarts", "prev_restart_delay", "exit_code",
            "NODE_APP_INSTANCE", "PM2_USAGE", "PM2_HOME", "WEBHOOK_SECRET"}


def clean_env():
    # Names from secrets.env go too: deploy reads them from the file itself and never exports them.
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
        if self.path != HOOK_PATH:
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

        # setsid -f: deploy is not the webhook's child (it moves to init). The webhook answers at once
        # (GitHub waits 10 s), and restarting the webhook never kills a running deploy.
        # with: the child inherits the log file and the webhook closes its own copy (no fd leak per push).
        with open(ROOT / "logs" / "webhook-spawn.log", "ab") as logf:
            subprocess.Popen(["setsid", "-f", str(ROOT / "bin" / "deploy"), name], stdin=subprocess.DEVNULL,
                             stdout=logf, stderr=logf, env=clean_env())
        self.log_message("deploy %s started (%s %s)", name, repo, (p.get("after") or "")[:8])
        return self.reply(202, f"deploy {name} started")


if __name__ == "__main__":
    (ROOT / "logs").mkdir(parents=True, exist_ok=True)
    print(f"webhook listening on 127.0.0.1:{PORT}{HOOK_PATH}, projects: {sorted(load_projects().values())}", flush=True)
    ThreadingHTTPServer(("127.0.0.1", PORT), Handler).serve_forever()
