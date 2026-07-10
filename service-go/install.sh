#!/usr/bin/env bash
# WebRecorder Service 安装脚本 (macOS, Go binary, launchd)
# 用法：bash install.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
LABEL="com.xwx.webrecorder"
PLIST_DST="$HOME/Library/LaunchAgents/com.xwx.webrecorder.plist"
LOG_FILE="$HOME/Library/Logs/webrecorder-service.log"
DATA_DIR="$HOME/.webrecorder"
BINARY_DST="$DATA_DIR/bin/web-recorder-service"

# 检测架构
ARCH="$(uname -m)"
case "$ARCH" in
  arm64) BINARY_NAME="web-recorder-service-darwin-arm64" ;;
  x86_64) BINARY_NAME="web-recorder-service-darwin-amd64" ;;
  *) echo "错误：不支持的架构 $ARCH"; exit 1 ;;
esac
BINARY_SRC="$SCRIPT_DIR/bin/$BINARY_NAME"

if [ ! -f "$BINARY_SRC" ]; then
  echo "错误：找不到二进制 $BINARY_SRC"
  echo "  先在 service-go/ 目录执行 bash build.sh 编译"
  exit 1
fi

echo "检测到环境："
echo "  架构:      $ARCH ($BINARY_NAME)"
echo "  二进制:    $BINARY_SRC"
echo "  安装到:    $BINARY_DST"
echo "  数据目录:  $DATA_DIR"
echo "  运行日志:  $LOG_FILE"
echo "  Plist:     $PLIST_DST"
echo ""

mkdir -p "$HOME/Library/LaunchAgents"
mkdir -p "$HOME/Library/Logs"
mkdir -p "$DATA_DIR/bin"

cp "$BINARY_SRC" "$BINARY_DST"
chmod +x "$BINARY_DST"

# 升级场景：先卸载旧的
if launchctl list 2>/dev/null | grep -q "$LABEL"; then
  echo "检测到旧版本在运行，先卸载..."
  launchctl unload "$PLIST_DST" 2>/dev/null || true
fi

# 生成 launchd plist（注意 ProgramArguments 含 --http）
cat > "$PLIST_DST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>$LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>$BINARY_DST</string>
    <string>--http</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>$LOG_FILE</string>
  <key>StandardErrorPath</key>
  <string>$LOG_FILE</string>
</dict>
</plist>
EOF

launchctl load "$PLIST_DST"

sleep 1
if launchctl list 2>/dev/null | grep -q "$LABEL"; then
  PID="$(launchctl list | grep "$LABEL" | awk '{print $1}')"
  echo "✅ 安装成功，web-recorder-service 已在后台运行（--http 模式）"
  [ "$PID" != "-" ] && echo "   PID: $PID"
  echo "   端口：HTTP 127.0.0.1:9130，WS 127.0.0.1:9131"
  echo ""
  echo "管理命令："
  echo "  停止：launchctl unload $PLIST_DST"
  echo "  启动：launchctl load $PLIST_DST"
  echo "  重启：launchctl unload $PLIST_DST && launchctl load $PLIST_DST"
  echo "  看日志：tail -f $LOG_FILE"
  echo "  数据库：sqlite3 $DATA_DIR/sessions.db"
else
  echo "❌ 安装可能失败，查看日志：tail -f $LOG_FILE"
  exit 1
fi
