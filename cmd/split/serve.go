package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"

	"split/internal/report"
	"split/web"
)

func serve(args []string) error {
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	log := f.String("log", "", "file written by solve -log")
	port := f.String("port", "8420", "port to listen on")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *log == "" {
		return errors.New("serve needs -log")
	}
	files, err := web.Files()
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /api/events", report.Stream(*log))
	mux.Handle("GET /", http.FileServerFS(files))
	addr := net.JoinHostPort("127.0.0.1", *port) // never the whole network
	fmt.Printf("open http://%s\n", addr)
	return http.ListenAndServe(addr, report.LocalOnly(mux))
}
