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
attest_dir="$workspace/attest"
attest_path="gno.land/p/$DEPLOYER_ADDRESS/stele/attest"
mkdir "$package_dir" "$attest_dir"
touch "$workspace/gnowork.toml"

stage_package() {
  local src=$1 dest=$2 path=$3 file
  sed "s|^module = .*|module = \"$path\"|" "$src/gnomod.toml" > "$dest/gnomod.toml"
  for file in "$src"/*.gno; do
    sed "s|\"gno.land/p/stele/attest\"|\"$attest_path\"|g" "$file" > "$dest/${file##*/}"
  done
}

stage_package "$realm_dir/../../p/attest" "$attest_dir" "$attest_path"
stage_package "$realm_dir" "$package_dir" "$package_path"
(cd "$workspace" && gno test ./...)
rm -f -- "$package_dir"/*_test.gno "$attest_dir"/*_test.gno

add_package() {
  printf 'Submitting %s (simulate=%s)\n' "$1" "$simulation"
  gnokey maketx addpkg -pkgpath "$1" -pkgdir "$2" \
    -chainid onyx-1 -remote "$rpc" -broadcast -simulate "$simulation" \
    -max-deposit 50000000ugnot -gas-fee 20000ugnot -gas-wanted 10000000 \
    "$DEPLOYER_KEY"
}

# A simulated or pending package cannot satisfy an on-chain import.
metadata=$(gnokey query vm/qpkgmeta_json -data "$attest_path" -remote "$rpc")
status=$(printf '%s\n' "$metadata" | sed -nE 's/.*"status"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p')
case "$status" in
  absent)
    add_package "$attest_path" "$attest_dir"
    printf 'Only attest was processed. Publish and enable it before simulating the realm.\n'
    exit 0 ;;
  inert)
    printf 'Waiting for approval of %s. Retry when live.\n' "$attest_path" >&2
    exit 1 ;;
  live) add_package "$package_path" "$package_dir" ;;
  *) printf 'Unexpected package metadata: %s\n' "$metadata" >&2; exit 1 ;;
esac

printf 'Package path: %s\n' "$package_path"
printf 'gnoweb URL: https://onyx.testnets.gno.land/%s\n' "${package_path#gno.land/}"
