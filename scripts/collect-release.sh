#!/usr/bin/env bash
# 从两份独立的 CI 产物中只取本次发版的文件，避免同名 checksums.txt 相互覆盖。
set -euo pipefail
artifacts=$1
out=$2
version=$(cat VERSION)
notes=".github/release-notes/v$version.md"
assets=()

for arch in amd64 arm64; do
  dir="$artifacts/live-monitor-linux-$arch"
  archive="live-monitor_${version}_linux_${arch}.zip"
  (
    cd "$dir"
    shasum -a 256 "$archive" | cmp - checksums.txt
    cmp "$archive.sha256" checksums.txt
  )
  unzip -p "$dir/$archive" VERSION | cmp - VERSION
  unzip -p "$dir/$archive" RELEASE.md | cmp - "$notes"
  target=$(unzip -p "$dir/$archive" build-info.txt | sed -n '1p')
  if [[ "$target" != "live-monitor $version linux/$arch" ]]; then
    echo "$archive 的构建信息与目标架构或版本不符" >&2
    exit 1
  fi
  assets+=("$dir/$archive" "$dir/$archive.sha256")
done

mkdir "$out"
cp "${assets[@]}" "$out/"
(
  cd "$out"
  cat ./*.zip.sha256 > checksums.txt
  shasum -a 256 -c checksums.txt
)
