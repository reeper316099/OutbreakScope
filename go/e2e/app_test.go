package e2e

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/outbreakscope/internal/dataio"
)

type e2eStep struct {
	Step string `json:"step"`
	OK   bool   `json:"ok"`
	Info string `json:"info"`
}

// TestDriveTheApp drives the real app, window hidden, through ensembles, fits, cancelling, file dialogs and the security rules.
//
// Build a test binary first (go: wails build -tags testhooks), then run:  OUTBREAKSCOPE_E2E_BIN=/path/to/executable go test ./e2e -v
func TestDriveTheApp(t *testing.T) {
	bin := os.Getenv("OUTBREAKSCOPE_E2E_BIN")
	if bin == "" {
		t.Skip("set OUTBREAKSCOPE_E2E_BIN to a build made with -tags testhooks")
	}
	dir := t.TempDir()
	saved := filepath.Join(dir, "saved.json")
	script, _ := filepath.Abs("driver.js")
	csv, _ := filepath.Abs(filepath.Join("..", "..", "tests", "fixtures", "csv", "good-weekly.csv"))
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "OUTBREAKSCOPE_HIDDEN=1", "OUTBREAKSCOPE_METRICS=1", "OUTBREAKSCOPE_USER_DATA="+dir,
		"OUTBREAKSCOPE_TEST_SCRIPT="+script, "OUTBREAKSCOPE_TEST_SAVE="+saved, "OUTBREAKSCOPE_TEST_OPEN="+csv)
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
	steps := map[string]e2eStep{}
	deadline := time.After(240 * time.Second)
loop:
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("the app exited early")
			}
			if strings.HasPrefix(line, "LOG E2E_DONE") {
				break loop
			}
			if rest, found := strings.CutPrefix(line, "LOG E2E "); found {
				var s e2eStep
				if err := json.Unmarshal([]byte(rest), &s); err != nil {
					t.Fatalf("bad line %q: %v", rest, err)
				}
				steps[s.Step] = s
				t.Logf("%-18s ok=%v %s", s.Step, s.OK, s.Info)
			} else if strings.HasPrefix(line, "LOG ") {
				t.Log(line)
			}
		case <-deadline:
			t.Fatalf("timed out; finished steps: %v", steps)
		}
	}
	for _, name := range []string{"ensemble", "ensemble-cancel", "fit", "fit-cancel", "open-csv", "save-scenario", "network-blocked", "bad-link-refused"} {
		s, ok := steps[name]
		if !ok || !s.OK {
			t.Errorf("step %s failed or missing: %+v", name, s)
		}
	}
	if s := steps["fit"]; !strings.Contains(s.Info, `"converged":"true"`) {
		t.Errorf("the fit must converge: %s", s.Info)
	}
	text, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("the scenario was not written: %v", err)
	}
	if r := dataio.ParseScenarioFile(string(text)); !r.OK {
		t.Errorf("the saved scenario must open again (in Go): %s", r.Message)
	}
}
