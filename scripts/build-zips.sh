#!/usr/bin/env bash
# 打包 chrome-web-recorder 为 4 个 per-platform zip
# 每个含：扩展 + 对应平台 Go 二进制 + install 脚本
# 用法：bash scripts/build-zips.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
DIST_DIR="$REPO_ROOT/dist"
SERVICE_GO="$REPO_ROOT/service-go"

# 从 manifest.json 读版本号
VERSION="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$REPO_ROOT/manifest.json")"
if [ -z "$VERSION" ]; then
  echo "错误：从 manifest.json 读不到 version" >&2
  exit 1
fi

# 1. 编译 Go 二进制（build.sh 含 macOS 部署目标验证）
echo "=== 编译 Go 二进制 ==="
cd "$SERVICE_GO"
bash build.sh

# 2. 验证 4 个二进制都在
for target in darwin-arm64 darwin-amd64 linux-amd64 linux-arm64; do
  bin="$SERVICE_GO/bin/web-recorder-service-$target"
  if [ ! -f "$bin" ]; then
    echo "错误：找不到 $bin（build.sh 可能失败了）" >&2
    exit 1
  fi
done

# 3. 打包
echo ""
echo "=== 打包 4 个 per-platform zip（v${VERSION}）==="
mkdir -p "$DIST_DIR"
rm -f "$DIST_DIR"/web-recorder-*.zip 2>/dev/null || true

STAGING="$(mktemp -d)"
trap 'rm -rf "$STAGING"' EXIT

install_script_for() {
  case "$1" in
    darwin) echo "install.sh" ;;
    linux)  echo "install-linux.sh" ;;
  esac
}

build_zip() {
  local os="$1" arch="$2"
  local install_script
  install_script="$(install_script_for "$os")"
  local zip_name="web-recorder-${VERSION}-${os}-${arch}.zip"
  local staging="$STAGING/web-recorder"

  rm -rf "$staging"
  mkdir -p "$staging/service/bin"

  # 扩展文件
  cp "$REPO_ROOT"/manifest.json "$REPO_ROOT"/package.json "$REPO_ROOT"/README.md "$staging/"
  cp -R "$REPO_ROOT/src" "$staging/"

  # 平台特定二进制 + install 脚本 + service README
  cp "$SERVICE_GO/bin/web-recorder-service-${os}-${arch}" "$staging/service/bin/"
  cp "$SERVICE_GO/$install_script" "$staging/service/"
  cp "$SERVICE_GO/README.md" "$staging/service/"

  find "$staging" -name '.DS_Store' -delete

  (cd "$STAGING" && zip -rq "$DIST_DIR/$zip_name" web-recorder)
  echo "  ✓ $zip_name ($(du -h "$DIST_DIR/$zip_name" | cut -f1))"
}

build_zip "darwin" "arm64"
build_zip "darwin" "amd64"
build_zip "linux" "amd64"
build_zip "linux" "arm64"

echo ""
echo "完成。$DIST_DIR/ 下："
ls -lh "$DIST_DIR/"
