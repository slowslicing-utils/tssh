#!/usr/bin/env bash
set -euo pipefail
version=${1:?请传入版本号，例如 v1.0.1}
if [[ ! "$version" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo '版本分支名称必须为 v主版本.次版本.修订号' >&2
  exit 1
fi
out="dist/$version"
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
awk -v title="## $version" '
  /^## / { selected = ($0 == title); if (selected) count++; next }
  selected { print; if (NF) content = 1 }
  END { if (count != 1 || !content) exit 1 }
' CHANGELOG.md > "$tmp/RELEASE_NOTES.md" || {
  echo "更新日志必须包含唯一且非空的章节 ## $version" >&2
  exit 1
}
mv "$tmp/RELEASE_NOTES.md" "$out/"
bins=(tssh tssh-arms tssh-db tssh-k8s tssh-net)
assets=()
for os in darwin linux windows; do
  for arch in amd64 arm64; do
    name="tssh-${version}-${os}-${arch}"
    dir="$tmp/$name"
    mkdir "$dir"
    echo "构建 $name"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" "${GO_CMD:-go}" build -mod=readonly -trimpath \
      -ldflags="-s -w -X github.com/slowslicing-utils/tssh/internal/version.Value=$version" \
      -o "$dir/" ./cmd/...
    ext=''
    if [[ "$os" == windows ]]; then ext=.exe; fi
    for bin in "${bins[@]}"; do test -s "$dir/$bin$ext"; done
    cp README.md CHANGELOG.md LICENSE "$dir/"
    if [[ "$os" == windows ]]; then
      file="$name.zip"
      (cd "$dir" && zip -q "$tmp/$file" ./*)
    else
      file="$name.tar.gz"
      COPYFILE_DISABLE=1 tar -czf "$tmp/$file" -C "$dir" .
    fi
    mv "$tmp/$file" "$out/$file"
    assets+=("$file")
  done
done
(cd "$out" && shasum -a 256 "${assets[@]}" RELEASE_NOTES.md > SHA256SUMS && shasum -a 256 -c SHA256SUMS)
