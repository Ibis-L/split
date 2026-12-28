package report

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamResumesAndWaitsForWholeLines(t *testing.T) {
	file := filepath.Join(t.TempDir(), "e.jsonl")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	log := NewLog(f)
	log.Add(Event{Type: "start"})
	log.Add(Event{Type: "trial", Set: []int{1}})
	f.WriteString(`{"type":"do`) // a line still being written
	srv := httptest.NewServer(Stream(file))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL, nil)
	req.Header.Set("Last-Event-ID", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	next := func() string {
		for lines.Scan() {
			if d, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				return d
			}
		}
		t.Fatal("stream ended")
		return ""
	}
	if got := next(); !strings.Contains(got, `"trial"`) {
		t.Fatalf("got %s", got)
	}
	f.WriteString("ne\"}\n")
	if got := next(); got != `{"type":"done"}` {
		t.Fatalf("got %s", got)
	}
}

func TestLocalOnly(t *testing.T) {
	h := LocalOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for host, want := range map[string]int{"localhost:8000": 200, "127.0.0.1:8000": 200, "evil.example:8000": 403} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s: got %d", host, rec.Code)
		}
	}
}
