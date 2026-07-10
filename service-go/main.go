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
		// HTTP 和 WS 在同一个进程，WS 用 goroutine 起
		go func() {
			if err := RunWS(st, cfg); err != nil {
				log.Printf("ws server: %v", err)
			}
		}()
		if err := Run(st, cfg); err != nil {
			log.Fatalf("http receiver: %v", err)
		}
	case "mcp":
		if err := RunMCPServer(st, cfg.HTTPPort); err != nil {
			log.Fatalf("mcp server: %v", err)
		}
	}
}
