package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// startedAt is when the process began (used for the start-up metric).
var startedAt = time.Now()

// App holds the methods the web UI can call.
type App struct {
	once sync.Once
}

// Ready is called by the page when it has drawn its first result; with OUTBREAKSCOPE_METRICS=1 it prints the elapsed start-up time.
func (a *App) Ready() {
	a.once.Do(func() {
		if os.Getenv("OUTBREAKSCOPE_METRICS") == "1" {
			fmt.Printf("READY %d\n", time.Since(startedAt).Milliseconds())
		}
	})
}
