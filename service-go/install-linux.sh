#!/usr/bin/env bash
# WebRecorder Service 安装脚本 (Linux, Go binary, systemd user)
# 用法：bash install-linux.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
SERVICE_NAME="webrecorder"
SERVICE_FILE="$HOME/.config/systemd/user/${SERVICE_NAME}.service"
DATA_DIR="$HOME/.webrecorder"
BINARY_DST="$DATA_DIR/bin/web-recorder-service"
LOG_FILE="$DATA_DIR/webrecorder.log"

# 检测架构
ARCH="$(uname -m)"
case "$ARCH" in
  aarch64|arm64) BINARY_NAME="web-recorder-service-linux-arm64" ;;
  x86_64) BINARY_NAME="web-recorder-service-linux-amd64" ;;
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
echo "  日志:      $LOG_FILE"
echo "  Service:   $SERVICE_FILE"
echo ""

mkdir -p "$HOME/.config/systemd/user"
mkdir -p "$DATA_DIR/bin"

cp "$BINARY_SRC" "$BINARY_DST"
chmod +x "$BINARY_DST"

# 升级场景：先停旧的
systemctl --user stop "$SERVICE_NAME" 2>/dev/null || true
systemctl --user disable "$SERVICE_NAME" 2>/dev/null || true

cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=WebRecorder Service
After=network.target

[Service]
Type=simple
ExecStart=$BINARY_DST --http
Restart=on-failure
RestartSec=3
StartLimitBurst=5
StartLimitIntervalSec=60
StandardOutput=append:$LOG_FILE
StandardError=append:$LOG_FILE

[Install]
WantedBy=default.target
EOF

systemctl --user daemon-reload
systemctl --user enable "$SERVICE_NAME"
systemctl --user start "$SERVICE_NAME"

sleep 1
if systemctl --user is-active "$SERVICE_NAME" &>/dev/null; then
  echo "✅ 安装成功，web-recorder-service 已在后台运行（--http 模式）"
  echo "   端口：HTTP 127.0.0.1:9130，WS 127.0.0.1:9131"
  echo ""
  echo "管理命令："
  echo "  停止：systemctl --user stop $SERVICE_NAME"
  echo "  启动：systemctl --user start $SERVICE_NAME"
  echo "  重启：systemctl --user restart $SERVICE_NAME"
  echo "  看日志：journalctl --user -u $SERVICE_NAME -f"
  echo "  数据库：sqlite3 $DATA_DIR/sessions.db"
else
  echo "❌ 安装可能失败，查看日志：journalctl --user -u $SERVICE_NAME"
  exit 1
fi
