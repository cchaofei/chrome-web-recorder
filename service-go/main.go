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
		if err := RunMCPServer(st); err != nil {
			log.Fatalf("mcp server: %v", err)
		}
	}
}
