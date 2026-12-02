// appmetrics launches a built desktop app hidden and reports its start-up time and memory (used for the Electron-vs-Go comparison).
// Usage: appmetrics <path-to-executable> <app-bundle-or-dir-for-process-matching> [runs]
// The app must print "READY <ms>" on stdout when OUTBREAKSCOPE_METRICS=1 (the Go app does this).
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type run struct {
	StartMs int64   `json:"startMs"`
	RssMb   float64 `json:"idleRssMb"`
}

// psRows returns pid -> (rssKB, command) for all processes.
func psRows() map[int]struct {
	rss int
	cmd string
} {
	out, _ := exec.Command("ps", "-axo", "pid=,rss=,command=").Output()
	rows := map[int]struct {
		rss int
		cmd string
	}{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		rss, _ := strconv.Atoi(f[1])
		rows[pid] = struct {
			rss int
			cmd string
		}{rss, strings.Join(f[2:], " ")}
	}
	return rows
}

// webkitPids lists the WebKit helper processes currently running (the web view's renderer, network and GPU processes live outside the app bundle).
func webkitPids() map[int]bool {
	m := map[int]bool{}
	for pid, r := range psRows() {
		if strings.Contains(r.cmd, "com.apple.WebKit") {
			m[pid] = true
		}
	}
	return m
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: appmetrics <exe> <match> [runs]")
		os.Exit(2)
	}
	exe, match := os.Args[1], os.Args[2]
	n := 5
	if len(os.Args) > 3 {
		n, _ = strconv.Atoi(os.Args[3])
	}
	var runs []run
	for i := 0; i < n; i++ {
		before := webkitPids()
		dir, _ := os.MkdirTemp("", "osm-go-")
		cmd := exec.Command(exe)
		cmd.Env = append(os.Environ(), "OUTBREAKSCOPE_HIDDEN=1", "OUTBREAKSCOPE_METRICS=1", "OUTBREAKSCOPE_USER_DATA="+dir)
		stdout, _ := cmd.StdoutPipe()
		t0 := time.Now()
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		sc := bufio.NewScanner(stdout)
		var startMs int64 = -1
		done := make(chan struct{})
		go func() {
			for sc.Scan() {
				if strings.HasPrefix(sc.Text(), "READY") {
					startMs = time.Since(t0).Milliseconds()
					close(done)
					return
				}
			}
		}()
		select {
		case <-done:
		case <-time.After(60 * time.Second):
			cmd.Process.Kill()
			fmt.Fprintln(os.Stderr, "timed out waiting for READY")
			os.Exit(1)
		}
		time.Sleep(3 * time.Second)
		rows := psRows()
		kb := 0
		for pid, r := range rows {
			if strings.Contains(r.cmd, match) || (strings.Contains(r.cmd, "com.apple.WebKit") && !before[pid]) {
				kb += r.rss
			}
		}
		runs = append(runs, run{StartMs: startMs, RssMb: float64(kb) / 1024})
		cmd.Process.Kill()
		cmd.Wait()
		os.RemoveAll(dir)
		time.Sleep(500 * time.Millisecond)
	}
	starts := make([]int, len(runs))
	rss := make([]float64, len(runs))
	for i, r := range runs {
		starts[i] = int(r.StartMs)
		rss[i] = r.RssMb
	}
	sort.Ints(starts)
	sort.Float64s(rss)
	out := map[string]any{"runs": runs, "medianStartMs": starts[len(starts)/2], "medianIdleRssMb": rss[len(rss)/2]}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
}
