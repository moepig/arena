#!/bin/sh
set -eu

version=2.16.0
if command -v golangci-lint >/dev/null && [ "$(golangci-lint version --short)" = "$version" ]; then
    exec golangci-lint run --no-config --timeout=10m ./...
fi

if [ "$(uname -sm)" != "Linux x86_64" ]; then
    echo "Install golangci-lint $version and retry." >&2
    exit 1
fi

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
asset=golangci-lint-$version-linux-amd64
curl -fsSL --retry 3 "https://github.com/golangci/golangci-lint/releases/download/v$version/$asset.tar.gz" -o "$dir/lint.tar.gz"
echo "9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758  $dir/lint.tar.gz" | sha256sum -c -
tar -xzf "$dir/lint.tar.gz" -C "$dir" "$asset/golangci-lint"
"$dir/$asset/golangci-lint" run --no-config --timeout=10m ./...
