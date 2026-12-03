package shell

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllowlist(t *testing.T) {
	ok := []string{"https://github.com/reeper316099/OutbreakScope", "https://doi.org/10.1000/xyz", "https://pmc.ncbi.nlm.nih.gov/articles/PMC7121484/", "https://data.cdc.gov/d/ua7e-t2fy", "https://www2.census.gov/x.pdf", "https://github.com:443/x"}
	bad := []string{"http://github.com/", "https://evil.com/", "https://github.com.evil.com/", "https://user:pw@github.com/", "https://github.com:8443/", "javascript:alert(1)", "file:///etc/passwd", "ftp://github.com/", "not a url", "", "https://GITHUB.com.attacker.example/", "//github.com/x"}
	for _, u := range ok {
		if !IsAllowedExternalURL(u) {
			t.Errorf("%s should be allowed", u)
		}
	}
	for _, u := range bad {
		if IsAllowedExternalURL(u) {
			t.Errorf("%s must be refused", u)
		}
	}
}

func TestSanitizeFileName(t *testing.T) {
	cases := map[[2]string]string{
		{"scenario.json", "json"}:                  "scenario.json",
		{"my:file*name?.txt", "csv"}:               "my_file_name_.csv",
		{"../../etc/passwd", "csv"}:                "passwd.csv",
		{"/a/b/c.report.csv", "csv"}:               "c.report.csv",
		{"..", "png"}:                              "..png",
		{"", "csv"}:                                "outbreakscope.csv",
		{".hidden", "csv"}:                         "outbreakscope.csv",
		{"win\\path\\file.csv", "csv"}:             "win_path_file.csv",
		{"tab\there.csv", "csv"}:                   "tab_here.csv",
		{strings.Repeat("a", 300) + ".csv", "csv"}: strings.Repeat("a", 120) + ".csv",
		{"naïve data — 2026.csv", "csv"}:           "naïve data — 2026.csv",
	}
	for in, want := range cases {
		if got := SanitizeFileName(in[0], in[1]); got != want {
			t.Errorf("SanitizeFileName(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestReadOpenedFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	csv, _ := OpenFilter(KindCSV)
	scen, _ := OpenFilter(KindScenario)
	if r := ReadOpenedFile(write("a.csv", []byte("x,y\n1,2\n")), csv); !r.OK || r.Name != "a.csv" || r.Text != "x,y\n1,2\n" {
		t.Errorf("good file: %+v", r)
	}
	if r := ReadOpenedFile(write("B.CSV", []byte("1")), csv); !r.OK {
		t.Errorf("extensions are case-insensitive: %+v", r)
	}
	if r := ReadOpenedFile(write("a.json", []byte("{}")), csv); r.OK || r.Reason != "wrong_type" {
		t.Errorf("wrong extension: %+v", r)
	}
	if r := ReadOpenedFile(write("s.json", []byte("{}")), scen); !r.OK {
		t.Errorf("scenario file: %+v", r)
	}
	if r := ReadOpenedFile(write("bin.csv", []byte{'a', 0, 'b'}), csv); r.OK || r.Reason != "wrong_type" || !strings.Contains(r.Message, "binary") {
		t.Errorf("binary file: %+v", r)
	}
	if r := ReadOpenedFile(write("big.csv", bytes.Repeat([]byte("a"), MaxOpenBytes+1)), csv); r.OK || r.Reason != "too_large" {
		t.Errorf("too large: %+v", r)
	}
	if r := ReadOpenedFile(write("limit.csv", bytes.Repeat([]byte("a"), MaxOpenBytes)), csv); !r.OK {
		t.Errorf("exactly the limit is fine: %v", r.Reason)
	}
	if r := ReadOpenedFile(filepath.Join(dir, "missing.csv"), csv); r.OK || r.Reason != "read_error" {
		t.Errorf("missing file: %+v", r)
	}
	if err := os.Mkdir(filepath.Join(dir, "d.csv"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := ReadOpenedFile(filepath.Join(dir, "d.csv"), csv); r.OK || r.Reason != "wrong_type" {
		t.Errorf("a directory is not a file: %+v", r)
	}
	if r := ReadOpenedFile(write("bad.csv", []byte("a\xffb")), csv); !r.OK || r.Text != "a�b" {
		t.Errorf("invalid UTF-8 becomes the replacement character: %+v", r)
	}
}

func TestPrepareSave(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G'})
	good := []SaveFileRequest{{"csv", "out.csv", "a,b\n", "utf8"}, {"scenario", "s.json", "{}", "utf8"}, {"png", "chart.png", png, "base64"}}
	for _, r := range good {
		p, bad := PrepareSave(r)
		if bad != nil || len(p.Bytes) == 0 || !strings.HasSuffix(p.DefaultName, "."+p.Filter.Extensions[0]) {
			t.Errorf("%+v rejected: %+v", r, bad)
		}
	}
	if p, _ := PrepareSave(good[2]); !bytes.Equal(p.Bytes, []byte{0x89, 'P', 'N', 'G'}) {
		t.Error("base64 is decoded")
	}
	rejects := map[string]SaveFileRequest{
		"unknown kind":   {"exe", "a.exe", "x", "utf8"},
		"empty name":     {"csv", "", "x", "utf8"},
		"long name":      {"csv", strings.Repeat("a", 201), "x", "utf8"},
		"bad encoding":   {"csv", "a.csv", "x", "hex"},
		"png as text":    {"png", "a.png", "x", "utf8"},
		"text as base64": {"csv", "a.csv", png, "base64"},
		"broken base64":  {"png", "a.png", "!!!", "base64"},
		"too much data":  {"csv", "a.csv", strings.Repeat("a", MaxSaveBytes+1), "utf8"},
	}
	for name, r := range rejects {
		if _, bad := PrepareSave(r); bad == nil || bad.OK {
			t.Errorf("%s must be rejected", name)
		}
	}
	if _, bad := PrepareSave(rejects["too much data"]); bad.Reason != "invalid" {
		t.Errorf("oversized requests are refused up front: %s", bad.Reason)
	}
}

func TestWriteSaved(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.csv")
	if r := WriteSaved(p, []byte("hi")); !r.OK || r.Name != "x.csv" {
		t.Errorf("write: %+v", r)
	}
	if b, _ := os.ReadFile(p); string(b) != "hi" {
		t.Error("content")
	}
	if r := WriteSaved(filepath.Join(dir, "nope", "x.csv"), []byte("hi")); r.OK || r.Reason != "write_error" {
		t.Errorf("unwritable path: %+v", r)
	}
}

func TestWindowState(t *testing.T) {
	dir := t.TempDir()
	if LoadWindowState(dir) != DefaultWindowState {
		t.Error("missing file gives the default")
	}
	x, y := 40, 50
	want := WindowState{Width: 1400, Height: 900, X: &x, Y: &y, Maximized: true}
	SaveWindowState(dir, want)
	got := LoadWindowState(dir)
	if got.Width != 1400 || got.Height != 900 || *got.X != 40 || *got.Y != 50 || !got.Maximized {
		t.Errorf("round trip: %+v", got)
	}
	for _, bad := range []string{`{`, `[]`, `{"width":500,"height":900,"maximized":false}`, `{"width":1400,"height":900}`, `{"width":"x","height":900,"maximized":false}`, `{"width":99999,"height":900,"maximized":false}`} {
		if err := os.WriteFile(StateFile(dir), []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if LoadWindowState(dir) != DefaultWindowState {
			t.Errorf("%s must fall back to the default", bad)
		}
	}
	screens := [][2]int{{1920, 1080}}
	far := 5000
	if !OnScreen(WindowState{Width: 1280, Height: 800, X: &x, Y: &y}, screens) || OnScreen(WindowState{Width: 1280, Height: 800, X: &far, Y: &y}, screens) || !OnScreen(WindowState{Width: 1280, Height: 800}, screens) {
		t.Error("an off-screen position must be dropped")
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := Headers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/index.html", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "worker-src 'self'", "connect-src 'none'", "object-src 'none'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP lacks %s: %s", want, csp)
		}
	}
	if strings.Contains(csp, "unsafe-") {
		t.Error("the policy must not allow unsafe-inline or unsafe-eval")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" || rec.Body.String() != "ok" {
		t.Error("headers and pass-through")
	}
}
