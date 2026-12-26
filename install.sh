#!/bin/sh
set -eu

repo=minimagate/waffle
dir=${WAFFLE_INSTALL_DIR:-$HOME/.local/bin}

case $(uname -s) in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo "waffle: macOS and Linux only" >&2; exit 1 ;;
esac
case $(uname -m) in
  arm64 | aarch64) arch=arm64 ;;
  x86_64 | amd64) arch=amd64 ;;
  *) echo "waffle: no build for $(uname -m)" >&2; exit 1 ;;
esac

tag=${WAFFLE_VERSION:-$(curl -fsSL "https://api.github.com/repos/$repo/releases?per_page=1" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)}
if [ -z "$tag" ]; then
  echo "waffle: could not find a release" >&2
  exit 1
fi
case $tag in v*) ;; *) tag=v$tag ;; esac
name=waffle-${tag#v}-$os-$arch

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -o "$tmp/$name.tar.gz" "https://github.com/$repo/releases/download/$tag/$name.tar.gz"
curl -fsSL -o "$tmp/SHA256SUMS" "https://github.com/$repo/releases/download/$tag/SHA256SUMS"
(
  cd "$tmp"
  grep " $name.tar.gz\$" SHA256SUMS > sum || { echo "waffle: $name.tar.gz is not in SHA256SUMS" >&2; exit 1; }
  if command -v sha256sum >/dev/null 2>&1; then sha256sum -c sum >/dev/null; else shasum -a 256 -c sum >/dev/null; fi
)
tar -xzf "$tmp/$name.tar.gz" -C "$tmp"
mkdir -p "$dir"
install -m 755 "$tmp/$name/waffle" "$dir/waffle"

echo "waffle ${tag#v} installed at $dir/waffle"
case :$PATH: in
  *:"$dir":*) ;;
  *) echo "Add $dir to your PATH to run it as waffle." ;;
esac
