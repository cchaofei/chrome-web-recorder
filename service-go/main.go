package main

import (
	"log"
	"os"

	"webrecorder/config"
	"webrecorder/store"
)

func main() {
	mode := "mcp"
	if len(os.Args) > 1 && os.Args[1] == "--http" {
		mode = "http"
	}

	cfg := config.Load()
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	switch mode {
	case "http":
		if err := Run(st, cfg); err != nil {
			log.Fatalf("http receiver: %v", err)
		}
	case "mcp":
		// MCP server 在 Task 7 实现，这里先占位
		log.Fatal("mcp mode not implemented yet")
	}
}
