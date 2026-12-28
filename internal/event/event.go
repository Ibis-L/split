// Package event defines the data every later stage of Split consumes.
package event

// Event is one finished system call.
type Event struct {
	Seq     int     `json:"seq"`
	PID     int     `json:"pid"`
	Start   float64 `json:"start"`           // when the call was entered
	Time    float64 `json:"time"`
	Syscall string  `json:"syscall"`
	Dir     string  `json:"dir,omitempty"`   // directory or file behind the first argument
	DirFD   int     `json:"dirfd,omitempty"` // descriptor a relative path starts from
	Target  string  `json:"target,omitempty"` // path or network address
	Result  int64   `json:"result"`
	Errno   string  `json:"errno,omitempty"`
	Thread  bool    `json:"thread,omitempty"` // clone made a thread, not a process
}

// Failed reports whether the kernel returned an error.
func (e Event) Failed() bool { return e.Errno != "" }
