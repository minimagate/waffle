package tui

import (
	"os"
	"strings"
	"sync"
	"time"
)

const (
	beginSync = "\x1b[?2026h"
	endSync   = "\x1b[?2026l"
)

type syncedOutput struct {
	*os.File
	mu    sync.Mutex
	timer *time.Timer
	gen   uint64
}

func (o *syncedOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	s := string(p)
	if strings.Contains(s, endSync) && o.timer != nil {
		o.timer.Stop()
		o.timer = nil
		o.gen++
	}
	if !strings.HasPrefix(s, "\r") && !strings.HasPrefix(s, clearAll) {
		return o.File.Write(p)
	}
	if _, err := o.File.WriteString(beginSync); err != nil {
		return 0, err
	}
	if o.timer == nil {
		o.gen++
		gen := o.gen
		o.timer = time.AfterFunc(200*time.Millisecond, func() { o.releaseGen(gen) })
	}
	return o.File.Write(p)
}

func (o *syncedOutput) WriteString(s string) (int, error) { return o.Write([]byte(s)) }

func (o *syncedOutput) releaseGen(gen uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.timer == nil || o.gen != gen {
		return
	}
	o.timer.Stop()
	o.timer = nil
	_, _ = o.File.WriteString(endSync)
}

func (o *syncedOutput) release() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.timer == nil {
		return
	}
	o.timer.Stop()
	o.timer = nil
	o.gen++
	_, _ = o.File.WriteString(endSync)
}
