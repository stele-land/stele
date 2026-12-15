#!/usr/bin/env bash
# Exercise real staged Gno tests with a local stand-in for the Onyx CLI.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export DEPLOYER_ADDRESS=g1wdjkuer9wgc47h6lta047h6lta047h6l56jtjc DEPLOYER_KEY=test
export PATH="$tmp:$PATH" LOG="$tmp/log"
cat > "$tmp/gnokey" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
attest="gno.land/p/$DEPLOYER_ADDRESS/stele/attest"
if [[ $1 == query ]]; then
  [[ $2 == vm/qpkgmeta_json && $4 == "$attest" ]]
  printf 'data: {"status":"%s"}\n' "$STATUS"
  exit
fi
[[ $1 == maketx && $2 == addpkg ]]
grep -Fq "module = \"$4\"" "$6/gnomod.toml"
if compgen -G "$6/*_test.gno" >/dev/null; then exit 1; fi
if [[ $STATUS == live ]]; then
  [[ $4 == "gno.land/r/$DEPLOYER_ADDRESS/stele/v2" ]]
  grep -Fq "\"$attest\"" "$6/quorum.gno"
else
  [[ $STATUS == absent && $4 == "$attest" ]]
fi
echo "${13}" >> "$LOG"
STUB
chmod +x "$tmp/gnokey"
STATUS=absent ./deploy-onyx.sh v2
STATUS=live ./deploy-onyx.sh v2 --broadcast
if STATUS=inert ./deploy-onyx.sh v2; then exit 1; fi
[[ $(cat "$LOG") == $'only\ntest' ]]
