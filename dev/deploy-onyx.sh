#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf 'Usage: %s vN [--broadcast]\n' "${0##*/}"
  printf 'Set GNOROOT, DEPLOYER_KEY, and DEPLOYER_ADDRESS before running.\n'
}

if [[ ${1:-} == --help ]]; then
  usage
  exit 0
fi

if [[ $# -lt 1 || $# -gt 2 || ! $1 =~ ^v(0|[1-9][0-9]*)$ || ( $# -eq 2 && $2 != --broadcast ) ]]; then
  usage >&2
  exit 2
fi

: "${DEPLOYER_KEY:?Set DEPLOYER_KEY to your gnokey account name}"
: "${DEPLOYER_ADDRESS:?Set DEPLOYER_ADDRESS to the address of that account}"
: "${GNOROOT:?Set GNOROOT to the matching Gno source tree}"
if [[ ! $DEPLOYER_ADDRESS =~ ^g1[023456789acdefghjklmnpqrstuvwxyz]{38}$ ]]; then
  printf 'DEPLOYER_ADDRESS must be a g1 address.\n' >&2
  exit 2
fi
if [[ $GNOROOT != /* || ! -d $GNOROOT/gnovm/stdlibs ]]; then
  printf 'GNOROOT must be an absolute path to the Gno source tree.\n' >&2
  exit 2
fi
export GNOROOT

simulation=only
if [[ ${2:-} == --broadcast ]]; then
  simulation=test
fi

realm_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../realm/r/stele" && pwd)
rpc=https://rpc.onyx.testnets.gno.land:443
package_path="gno.land/r/$DEPLOYER_ADDRESS/stele/$1"
workspace=$(mktemp -d)
trap 'rm -rf -- "$workspace"' EXIT
package_dir="$workspace/stele"
mkdir "$package_dir"
touch "$workspace/gnowork.toml"
cp -R "$realm_dir/../../p/attest" "$workspace/attest"

cp "$realm_dir"/*.gno "$package_dir/"
sed "s|^module = .*|module = \"$package_path\"|" \
  "$realm_dir/gnomod.toml" > "$package_dir/gnomod.toml"
(cd "$workspace" && gno test ./...)
rm -f -- "$package_dir"/*_test.gno

gnokey maketx addpkg -pkgpath "$package_path" -pkgdir "$package_dir" \
  -chainid onyx-1 -remote "$rpc" -broadcast -simulate "$simulation" \
  -max-deposit 50000000ugnot -gas-fee 20000ugnot -gas-wanted 10000000 \
  "$DEPLOYER_KEY"

printf 'Package path: %s\n' "$package_path"
printf 'gnoweb URL: https://onyx.testnets.gno.land/%s\n' "${package_path#gno.land/}"
