package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"ediary/internal/relay"
)

func main() {
	addr := flag.String("addr", envOr("EDIARY_RELAY_ADDR", ":8790"), "listen address")
	dataDir := flag.String("data", envOr("EDIARY_RELAY_DATA", "./relay-data"), "encrypted vault storage directory")
	flag.Parse()

	srv := relay.NewServer(*dataDir)
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	fmt.Printf("ediary-relay (zero-knowledge E2EE) listening on %s (data=%s)\n", *addr, *dataDir)
	log.Fatal(httpSrv.ListenAndServe())
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
