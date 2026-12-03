// Package e2e launches the real desktop app and checks that it starts, draws its first result and passes its own security
// self-checks. The app window stays hidden (it is never shown or focused).
//
// Build the app first, then run:  OUTBREAKSCOPE_BIN=/path/to/executable go test ./e2e
// Without OUTBREAKSCOPE_BIN the test is skipped.
package e2e

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type checks struct {
	Checks []struct {
		ID   string `json:"id"`
		OK   bool   `json:"ok"`
		Text string `json:"text"`
	} `json:"checks"`
}

func TestAppStartsAndPassesItsSelfChecks(t *testing.T) {
	bin := os.Getenv("OUTBREAKSCOPE_BIN")
	if bin == "" {
		t.Skip("set OUTBREAKSCOPE_BIN to the built executable")
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "OUTBREAKSCOPE_HIDDEN=1", "OUTBREAKSCOPE_METRICS=1", "OUTBREAKSCOPE_USER_DATA="+t.TempDir())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	deadline := time.After(60 * time.Second)
	var seen []string
	ready := false
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("the app exited early; output: %v", seen)
			}
			seen = append(seen, line)
			ready = ready || strings.HasPrefix(line, "READY ")
			if rest, found := strings.CutPrefix(line, "CHECKS "); found {
				var c checks
				if err := json.Unmarshal([]byte(rest), &c); err != nil {
					t.Fatalf("bad CHECKS line: %v", err)
				}
				want := map[string]bool{"check-no-node": false, "check-api": false, "check-worker": false}
				for _, x := range c.Checks {
					if !x.OK {
						t.Errorf("self-check failed: %s", x.Text)
					}
					if _, listed := want[x.ID]; listed {
						want[x.ID] = true
					}
				}
				for id, present := range want {
					if !present {
						t.Errorf("self-check %s did not run", id)
					}
				}
				if !ready {
					t.Error("READY was not reported")
				}
				return
			}
		case <-deadline:
			t.Fatalf("the app did not report ready within 60 s; output: %v", seen)
		}
	}
}
