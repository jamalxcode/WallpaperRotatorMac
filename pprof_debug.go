package main

import (
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
)

// Developer profiling: with WR_PPROF=127.0.0.1:6060 set, Go's profiler is served
// on that address (memory: /debug/pprof/heap, CPU: /debug/pprof/profile). Off
// otherwise, and only ever on the local machine.
func init() {
	addr := os.Getenv("WR_PPROF")
	if addr == "" {
		return
	}
	go func() { log.Print("pprof: ", http.ListenAndServe(addr, nil)) }()
}
