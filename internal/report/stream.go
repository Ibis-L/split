package report

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Stream sends a growing log file to the browser as server-sent events.
func Stream(file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flush, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		// A browser that reconnects says which line it saw last.
		skip, _ := strconv.Atoi(r.Header.Get("Last-Event-ID"))
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flush.Flush()
		var f *os.File
		for f == nil {
			var err error
			if f, err = os.Open(file); err != nil {
				f = nil
				if !wait(r) {
					return
				}
			}
		}
		defer f.Close()
		in := bufio.NewReader(f)
		partial, n := "", 0
		for {
			chunk, err := in.ReadString('\n')
			partial += chunk
			if err == io.EOF { // caught up: wait for more
				flush.Flush()
				if !wait(r) {
					return
				}
				continue
			}
			if err != nil {
				return
			}
			n++
			if n > skip {
				fmt.Fprintf(w, "id: %d\ndata: %s\n\n", n, strings.TrimSuffix(partial, "\n"))
			}
			partial = ""
		}
	}
}

// wait pauses briefly. It returns false once the browser has gone.
func wait(r *http.Request) bool {
	select {
	case <-r.Context().Done():
		return false
	case <-time.After(200 * time.Millisecond):
		return true
	}
}

// LocalOnly refuses requests addressed to any other host name. This
// stops a hostile web page from reading the log through DNS rebinding.
func LocalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "localhost" && host != "127.0.0.1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
