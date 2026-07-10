#!/usr/bin/env bash
# 打包 chrome-web-recorder 扩展为 zip（可直接拖到 chrome://extensions/ 安装）
# 用法：bash build-extension.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

# 1. 从 manifest.json 读 version
VERSION=$(grep '"version"' manifest.json | head -1 | sed 's/.*"version": *"\([^"]*\)".*/\1/')
if [ -z "$VERSION" ]; then
  echo "❌ 无法从 manifest.json 读取 version"
  exit 1
fi

# 2. 检查 manifest 引用的文件都存在
echo "检查 manifest 引用的文件..."
for f in \
  src/background/service-worker.js \
  src/content/content.js \
  src/popup/popup.html \
  src/popup/popup.css \
  src/popup/popup.js \
  src/shared/time.js \
  src/shared/session.js \
  src/shared/classify.js \
  src/shared/filter.js \
  src/shared/recorder.js \
  src/shared/capture.js \
  src/background/ws-client.js; do
  if [ ! -f "$f" ]; then
    echo "❌ 缺少文件: $f"
    exit 1
  fi
done

# 3. 创建 dist + 打包
mkdir -p dist
OUT="dist/chrome-web-recorder-${VERSION}.zip"

# 删除旧包
rm -f "$OUT"

# zip 打包 manifest.json + src/，排除 .DS_Store
# -X 不保留扩展属性（resource fork），避免 macOS 垃圾
zip -r -X "$OUT" manifest.json src/ -x "*.DS_Store" -x "*/node_modules/*" -x "*/.git/*"

echo ""
echo "✅ 打包完成: $OUT"
ls -lh "$OUT" | awk '{print "   大小:", $5}'

# 4. 验证 zip 内容
echo ""
echo "📦 zip 内容:"
unzip -l "$OUT" | sed -e '1,3d' -e '/---------/d' -e '/^$/d' | awk '{printf "   %-40s %s bytes\n", $4, $1}'

echo ""
echo "安装方式："
echo "  1. chrome://extensions/ → 开启开发者模式"
echo "  2. 把 $OUT 拖进 Chrome 窗口"
echo "  或：点「加载已解压的扩展程序」选本目录（开发模式）"
