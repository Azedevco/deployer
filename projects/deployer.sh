# Deployer özü: bu repoya push → server ~/deployer-i yeniləyir və webhook servisini restart edir.
# Deploy prosesi webhook-dan ayrılıb (setsid -f), ona görə restart onu öldürmür.
DIR=$HOME/deployer
REPO=Azedevco/deployer
BRANCH=main

check() {
  for f in bin/deploy bootstrap.sh projects/*.sh; do bash -n "$f"; done
  python3 -m py_compile webhook/server.py
}

release() {
  chmod +x bin/deploy webhook/server.py bootstrap.sh
  pm2 restart deploy-webhook --update-env >/dev/null
}

health() {
  for _ in $(seq 1 10); do curl -fsS http://127.0.0.1:9000/health >/dev/null 2>&1 && return 0; sleep 1; done
  pm2 logs deploy-webhook --lines 30 --nostream; return 1
}
