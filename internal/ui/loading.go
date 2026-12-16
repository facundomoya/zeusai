package ui

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

const loadingWidth = 7

// Loading shows Zeus's loading bar until the AI's first output arrives.
// It is an io.Writer: the first write clears the bar and passes the text through untouched.
type Loading struct {
	out     io.Writer
	mu      sync.Mutex
	stopped bool
	done    chan struct{}
}

// StartLoading starts the loading bar on out.
func StartLoading(out io.Writer) *Loading {
	l := &Loading{out: out, done: make(chan struct{})}
	go l.animate()
	return l
}

func (l *Loading) animate() {
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for frame := 0; ; frame++ {
		l.mu.Lock()
		if !l.stopped {
			fmt.Fprintf(l.out, "\r ZEUS %s", loadingBar(frame))
		}
		l.mu.Unlock()
		select {
		case <-l.done:
			return
		case <-ticker.C:
		}
	}
}

// loadingBar returns a bar with three filled cells that bounce from side to side.
func loadingBar(frame int) string {
	steps := loadingWidth - 3
	pos := frame % (2 * steps)
	if pos > steps {
		pos = 2*steps - pos
	}
	return strings.Repeat("▱", pos) + "▰▰▰" + strings.Repeat("▱", steps-pos)
}

// Write stops the bar and writes p to the output.
func (l *Loading) Write(p []byte) (int, error) {
	l.Stop()
	return l.out.Write(p)
}

// Stop clears the bar. It is safe to call more than once.
func (l *Loading) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped {
		return
	}
	l.stopped = true
	close(l.done)
	fmt.Fprintf(l.out, "\r%s\r", strings.Repeat(" ", loadingWidth+6))
}

// AnswerHeader names the AI and model giving the answer, such as "Claude Code  model: default".
func AnswerHeader(provider, model string) string {
	if model == "" {
		model = "default" // the tool's own default model until the router picks one
	}
	return fmt.Sprintf(" %s  model: %s", provider, model)
}
