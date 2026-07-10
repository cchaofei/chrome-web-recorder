package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

type Config struct {
	HTTPPort int
	WSPort   int
	DataDir  string
	DBPath   string
}

func defaultConfig() Config {
	home, _ := os.UserHomeDir()
	dataDir := filepath.Join(home, ".webrecorder")
	return Config{
		HTTPPort: 9130,
		WSPort:   9131,
		DataDir:  dataDir,
		DBPath:   filepath.Join(dataDir, "sessions.db"),
	}
}

func Load() Config {
	c := defaultConfig()
	// 环境变量覆盖端口
	if p := os.Getenv("WEBRECORDER_HTTP_PORT"); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			c.HTTPPort = n
		}
	}
	if p := os.Getenv("WEBRECORDER_WS_PORT"); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			c.WSPort = n
		}
	}
	// config.json 覆盖（可选）
	cfgPath := filepath.Join(c.DataDir, "config.json")
	if data, err := os.ReadFile(cfgPath); err == nil {
		var f Config
		if json.Unmarshal(data, &f) == nil {
			if f.HTTPPort != 0 {
				c.HTTPPort = f.HTTPPort
			}
			if f.WSPort != 0 {
				c.WSPort = f.WSPort
			}
		}
	}
	// 确保 dataDir 存在
	os.MkdirAll(c.DataDir, 0755)
	return c
}
