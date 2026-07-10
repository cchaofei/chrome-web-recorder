#!/bin/bash
set -e

cd "$(dirname "$0")"

# 1. 检查 Go 版本 >= 1.22
GO_MIN="1.22"
if ! command -v go &> /dev/null; then
  echo "Error: go not found in PATH"
  exit 1
fi
GO_CUR=$(go version | awk '{print $3}' | sed 's/go//')
if [ "$(printf '%s\n' "$GO_MIN" "$GO_CUR" | sort -V | head -1)" != "$GO_MIN" ]; then
  echo "Error: Go $GO_MIN+ required, got $GO_CUR"
  exit 1
fi
echo "Go version: $GO_CUR (>= $GO_MIN ✓)"

mkdir -p bin

# 2. 4 平台交叉编译
# macOS 二进制必须设 MACOSX_DEPLOYMENT_TARGET=11.0，否则在 macOS 11 上会因
# SecTrustCopyCertificateChain 符号缺失崩溃（Go 1.21+ crypto/x509 引用 macOS 12 符号）。
#
# 关键：Go 1.25 默认用 internal linking（cmd/link 自己写 mach-o 头），internal linking
# 下 LC_BUILD_VERSION.minos 被 cmd/link/internal/ld/macho.go 硬编码为 12.0.0，完全不读
# MACOSX_DEPLOYMENT_TARGET 环境变量。因此必须加 -ldflags="-linkmode=external" 强制走
# external linking（经 cc/ld），此时 clang 才会读取 MACOSX_DEPLOYMENT_TARGET=11.0 并
# 生成 minos=11.0 的 LC_BUILD_VERSION。
echo "Building darwin/arm64..."
MACOSX_DEPLOYMENT_TARGET=11.0 GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 \
  go build -ldflags="-linkmode=external" -o bin/web-recorder-service-darwin-arm64 .

echo "Building darwin/amd64..."
MACOSX_DEPLOYMENT_TARGET=11.0 GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 \
  go build -ldflags="-linkmode=external" -o bin/web-recorder-service-darwin-amd64 .

echo "Building linux/arm64..."
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/web-recorder-service-linux-arm64 .

echo "Building linux/amd64..."
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/web-recorder-service-linux-amd64 .

# 3. 验证 macOS 二进制部署目标（关键）
# 现代 macOS SDK 用 LC_BUILD_VERSION（不是旧的 LC_BUILD_MACOSX_VERSION），其中 minos
# 字段就是部署目标。这里提取 minos 并验证为 11.0.0。
if [[ "$(uname)" == "Darwin" ]]; then
  echo ""
  echo "Verifying macOS deployment target..."
  for arch in arm64 amd64; do
    bin="bin/web-recorder-service-darwin-$arch"
    # otool 输出 LC_BUILD_VERSION 段形如:
    #       cmd LC_BUILD_VERSION
    #   cmdsize 32
    #  platform 1
    #     minos 11.0
    #       sdk 26.5
    # 提取 minos 行的字段值（如 11.0），规范化为 x.y.0 形式
    ver=$(otool -l "$bin" 2>/dev/null | awk '
      /LC_BUILD_VERSION/ {found=1}
      found && /minos/ {print $2; exit}
    ')
    # 规范化：11.0 -> 11.0.0，11.0.0 -> 11.0.0
    ver_norm=$(printf '%s.0' "$ver" | awk -F. '{print $1"."$2"."$3}')
    if [[ "$ver_norm" == "11.0.0" ]]; then
      echo "  ✓ $arch: deployment target = $ver_norm"
    else
      echo "  ✗ $arch: deployment target = ${ver_norm:-unknown}, expected 11.0.0"
      echo "    MACOSX_DEPLOYMENT_TARGET did not take effect. macOS 11 will crash."
      echo "    (Go 1.25 internal linking hardcodes 12.0; need -linkmode=external)"
      exit 1
    fi
  done
fi

echo ""
echo "Build complete. Binaries in bin/:"
ls -lh bin/
