// Package report records what a search does and serves it to a browser.
package report

import (
	"encoding/json"
	"io"
	"sync"
)

// Event is one line of the log. Only the fields that fit its Type are set.
type Event struct {
	Type     string   `json:"type"` // timeline, start, trial, done, error
	Proc     string   `json:"proc,omitempty"`
	Rows     []Row    `json:"rows,omitempty"`
	Suspects []string `json:"suspects,omitempty"`
	Set      []int    `json:"set,omitempty"` // positions in Suspects
	Passed   bool     `json:"passed,omitempty"`
	Verdict  string   `json:"verdict,omitempty"`
	OK       int      `json:"ok,omitempty"`
	Of       int      `json:"of,omitempty"`
	Message  string   `json:"message,omitempty"`
}

// Row is one line of the side-by-side timeline.
type Row struct {
	Good  string `json:"good,omitempty"`
	Bad   string `json:"bad,omitempty"`
	Split bool   `json:"split,omitempty"`
}

// Log writes events as JSON lines. A nil Log discards them, so callers
// need not check whether logging is on.
type Log struct {
	mu sync.Mutex
	w  io.Writer
}

func NewLog(w io.Writer) *Log { return &Log{w: w} }

// Add appends one event. Each line goes out in a single Write.
func (l *Log) Add(e Event) error {
	if l == nil {
		return nil
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.w.Write(append(line, '\n'))
	return err
}
