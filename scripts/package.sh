#!/usr/bin/env bash
# 从仓库根目录通过 make package 调用。不将 dist 目录整体打包。
set -euo pipefail
export LC_ALL=C TZ=UTC
arch=${1:-amd64}
case "$arch" in
  amd64|arm64) ;;
  *) echo "不支持的 Linux 架构：$arch" >&2; exit 1 ;;
esac
version=$(cat VERSION)
archive="live-monitor_${version}_linux_${arch}.zip"
tmp=$(mktemp -d "$PWD/dist/.package.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
stage="$tmp/stage"
mkdir -p "$stage/licenses"
cp dist/live-monitor.so VERSION LICENSE "$stage/"
cp docs/install.md "$stage/INSTALL.md"
cp ".github/release-notes/v${version}.md" "$stage/RELEASE.md"

# 只从实际链接的模块收集许可，不打包仓库配置、测试依赖或本机路径。
go version -m "$stage/live-monitor.so" > "$tmp/modules"
for setting in GOOS=linux "GOARCH=$arch" -buildmode=c-shared CGO_ENABLED=1; do
  grep -Fqx $'\tbuild\t'"$setting" "$tmp/modules" || { echo "构建参数不匹配: $setting" >&2; exit 1; }
done
if grep -q $'^\t=>\t' "$tmp/modules"; then echo '不允许打包替换依赖' >&2; exit 1; fi
{
  echo "live-monitor $version linux/$arch"
  awk 'NR==1 {print $NF} $1=="dep" {print $2, $3}' "$tmp/modules"
} > "$stage/build-info.txt"

goroot=$(go env GOROOT)
go_license="$goroot/LICENSE"
# Homebrew 将 LICENSE 放在 libexec 上一级。
if [[ ! -f "$go_license" && "$goroot" == */libexec ]]; then go_license="$goroot/../LICENSE"; fi
cp "$go_license" "$stage/licenses/Go-LICENSE"
cp "$goroot/PATENTS" "$stage/licenses/Go-PATENTS"
svelte_license="frontend/node_modules/svelte/LICENSE.md"
if [[ ! -f "$svelte_license" ]]; then
  echo '缺少 Svelte 许可文件，请先执行 make frontend' >&2
  exit 1
fi
cp "$svelte_license" "$stage/licenses/npm_svelte-LICENSE"
cp "frontend/src/assets/model-icons/LICENSE" "$stage/licenses/model-icons-LICENSE"
while read -r module; do
  dir=$(go list -m -f '{{.Dir}}' "$module")
  prefix="$stage/licenses/${module//\//_}"
  cp "$dir/LICENSE" "$prefix-LICENSE"
  for extra in PATENTS NOTICE; do
    if [[ -f "$dir/$extra" ]]; then cp "$dir/$extra" "$prefix-$extra"; fi
  done
done < <(awk '$1=="dep" {print $2}' "$tmp/modules")

# 在空目录创建全新 ZIP，固定时戳和权限，避免旧版本残留条目。
(
  cd "$stage"
  files=(INSTALL.md LICENSE RELEASE.md VERSION build-info.txt live-monitor.so licenses/*)
  shasum -a 256 "${files[@]}" > checksums.sha256
  files+=(checksums.sha256)
  chmod 644 "${files[@]}"
  chmod 755 live-monitor.so
  touch -t 200001010000 "${files[@]}"
  zip -qX "$tmp/$archive" "${files[@]}"
)
(
  cd "$tmp"
  unzip -q "$archive" -d verify
  (cd verify && shasum -a 256 -c checksums.sha256)
  shasum -a 256 "$archive" > "$archive.sha256"
  cp "$archive.sha256" checksums.txt
)
mv "$tmp/$archive" "$tmp/$archive.sha256" "$tmp/checksums.txt" dist/
echo "dist/$archive"
