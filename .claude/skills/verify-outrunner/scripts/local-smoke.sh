#!/usr/bin/env bash
# Offline startup checks for outrunner: build, flags, config validation.
# Never reaches GitHub: every case fails before a scaleset client is used,
# and the environment is wiped so no real token can be picked up.
#
# Usage: local-smoke.sh [evidence-dir]
# Default evidence dir: ~/outrunner-verify/<UTC timestamp>-local
set -u
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
ev=${1:-$HOME/outrunner-verify/$(date -u +%Y%m%dT%H%M%SZ)-local}
mkdir -p "$ev/fixtures" "$ev/cases"
rev=$(git -C "$repo" rev-parse --short HEAD)
dirty=$(git -C "$repo" status --porcelain --untracked-files=no | grep -q . && echo "-dirty" || true)
ver="verify-$rev$dirty"

echo "evidence: $ev"
echo "building $ver"
(cd "$repo" && go build -trimpath -ldflags "-X main.version=$ver" -o "$ev/outrunner" ./cmd/outrunner) || { echo "FAIL build"; exit 1; }

f=$ev/fixtures
cat > "$f/no-runners.yml" <<'Y'
url: https://github.com/example/example
runners: {}
Y
cat > "$f/no-labels.yml" <<'Y'
url: https://github.com/example/example
runners:
  linux:
    docker: {image: outrunner-runner:latest}
Y
cat > "$f/no-provisioner.yml" <<'Y'
url: https://github.com/example/example
runners:
  linux:
    labels: [self-hosted, linux]
Y
cat > "$f/no-token.yml" <<'Y'
url: https://github.com/example/example
runners:
  linux:
    labels: [self-hosted, linux]
    docker: {image: outrunner-runner:latest}
Y

pass=0; fail=0
# check <id> <want-exit: 0|nonzero> <want-substring> -- <args...>
check() {
  local id=$1 want=$2 needle=$3; shift 4
  local out="$ev/cases/$id.txt"
  { echo "\$ outrunner $*"; } > "$out"
  env -i PATH="$PATH" HOME="$HOME" "$ev/outrunner" "$@" >> "$out" 2>&1
  local code=$?
  echo "exit: $code" >> "$out"
  local ok=1
  if [ "$want" = 0 ]; then [ $code -eq 0 ] || ok=0; else [ $code -ne 0 ] || ok=0; fi
  grep -qF -- "$needle" "$out" || ok=0
  if [ $ok = 1 ]; then pass=$((pass+1)); echo "PASS $id"; else fail=$((fail+1)); echo "FAIL $id (exit $code, want $want, needle '$needle') -> $out"; fi
}

check help            0       "--log-level"                             -- --help
check version         0       "$ver"                                    -- --version
check bad-log-level   nonzero 'invalid log level "loud"'                -- --log-level loud --config "$f/no-token.yml"
check log-level-case  nonzero "no runners configured"                   -- --log-level DEBUG --config "$f/no-runners.yml"
check missing-config  nonzero "read config"                             -- --config "$f/does-not-exist.yml"
check no-runners      nonzero "no runners configured"                   -- --config "$f/no-runners.yml"
check no-labels       nonzero 'runner "linux": labels are required'     -- --config "$f/no-labels.yml"
check no-provisioner  nonzero "must specify docker, libvirt, or tart"   -- --config "$f/no-provisioner.yml"
check no-token        nonzero "no token provided"                       -- --config "$f/no-token.yml"

echo "$pass passed, $fail failed" | tee "$ev/summary.txt"
[ $fail -eq 0 ]
