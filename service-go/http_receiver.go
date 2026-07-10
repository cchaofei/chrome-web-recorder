package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"webrecorder/config"
	"webrecorder/store"
)

func Run(st *store.Store, cfg config.Config) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", handlePing)
	mux.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int{
			"http_port": cfg.HTTPPort,
			"ws_port":   cfg.WSPort,
		})
	})
	// /session、/session/end、/record、/internal/* 在后续 task 加
	addr := fmt.Sprintf("127.0.0.1:%d", cfg.HTTPPort)
	log.Printf("HTTP receiver listening on %s", addr)
	return http.ListenAndServe(addr, mux)
}

func handlePing(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("pong"))
}
