package main

import (
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", ":8095", "listen address")
	flag.Parse()
	srv := &http.Server{Addr: *addr, Handler: NewServer(), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("fixtures listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
