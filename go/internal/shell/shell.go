// Package shell holds the rules of the desktop shell that do not depend on any windowing library: which links may be opened,
// how files are validated, read and written, how file names are made safe, how the window position is remembered and which
// security headers every page gets. Keeping them here makes them testable without opening a window.
package shell

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Size limits enforced here (never trusted to the page).
const (
	MaxOpenBytes = 5 * 1024 * 1024
	MaxSaveBytes = 50 * 1024 * 1024
)

// allowedHosts are the only hosts whose https links may be opened in the system browser (exact host match).
var allowedHosts = map[string]bool{
	"github.com": true, "doi.org": true, "pmc.ncbi.nlm.nih.gov": true, "pubmed.ncbi.nlm.nih.gov": true,
	"data.cdc.gov": true, "www.cdc.gov": true, "www.census.gov": true, "www2.census.gov": true, "www.usa.gov": true,
}

// IsAllowedExternalURL is true only for https URLs with no credentials whose host is exactly on the allowlist.
func IsAllowedExternalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	if p := u.Port(); p != "" && p != "443" {
		return false
	}
	return allowedHosts[u.Hostname()]
}

// FileKind names what a file dialog is for.
type FileKind string

// The kinds of files the app opens and saves.
const (
	KindCSV      FileKind = "csv"
	KindScenario FileKind = "scenario"
	KindPNG      FileKind = "png"
)

// Filter is a file dialog filter: a display name and the allowed extensions (without dots).
type Filter struct {
	Name       string
	Extensions []string
}

// Pattern is the dialog pattern, for example "*.csv;*.tsv".
func (f Filter) Pattern() string {
	parts := make([]string, len(f.Extensions))
	for i, e := range f.Extensions {
		parts[i] = "*." + e
	}
	return strings.Join(parts, ";")
}

// OpenFilter returns the open dialog filter for a kind (ok is false for kinds that cannot be opened).
func OpenFilter(k FileKind) (Filter, bool) {
	switch k {
	case KindCSV:
		return Filter{"CSV / text", []string{"csv", "tsv", "txt"}}, true
	case KindScenario:
		return Filter{"OutbreakScope scenario", []string{"json"}}, true
	}
	return Filter{}, false
}

// SaveFilter returns the save dialog filter for a kind.
func SaveFilter(k FileKind) (Filter, bool) {
	switch k {
	case KindScenario:
		return Filter{"OutbreakScope scenario", []string{"json"}}, true
	case KindCSV:
		return Filter{"CSV", []string{"csv"}}, true
	case KindPNG:
		return Filter{"PNG image", []string{"png"}}, true
	}
	return Filter{}, false
}

// OpenFileRequest is what the page sends to open a file.
type OpenFileRequest struct {
	Kind string `json:"kind"`
}

// OpenFileResult is the outcome of opening a file; text is returned unparsed (the page validates it again).
type OpenFileResult struct {
	OK      bool   `json:"ok"`
	Name    string `json:"name"`
	Text    string `json:"text"`
	Reason  string `json:"reason"` // cancelled, too_large, wrong_type or read_error
	Message string `json:"message"`
}

func openFail(reason, message string) OpenFileResult {
	return OpenFileResult{Reason: reason, Message: message}
}

// ReadOpenedFile validates and reads a file the user chose: extension, regular file, size limit, no binary content.
func ReadOpenedFile(path string, filter Filter) OpenFileResult {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	allowed := false
	for _, e := range filter.Extensions {
		allowed = allowed || e == ext
	}
	if !allowed {
		return openFail("wrong_type", "Expected a ."+strings.Join(filter.Extensions, " / .")+" file.")
	}
	info, err := os.Stat(path)
	if err != nil {
		return openFail("read_error", "Could not read that file.")
	}
	if !info.Mode().IsRegular() {
		return openFail("wrong_type", "That is not a regular file.")
	}
	tooLarge := openFail("too_large", fmt.Sprintf("File is larger than %d MB.", MaxOpenBytes/1024/1024))
	if info.Size() > MaxOpenBytes {
		return tooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return openFail("read_error", "Could not read that file.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxOpenBytes+1)) // one byte past the limit catches a file that grew after the stat
	if err != nil {
		return openFail("read_error", "Could not read that file.")
	}
	if len(data) > MaxOpenBytes {
		return tooLarge
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return openFail("wrong_type", "File looks binary, not text.")
	}
	return OpenFileResult{OK: true, Name: filepath.Base(path), Text: strings.ToValidUTF8(string(data), "�")}
}

// SaveFileRequest is what the page sends to save a file.
type SaveFileRequest struct {
	Kind        string `json:"kind"`
	DefaultName string `json:"defaultName"`
	// Data is text for csv and scenario, or base64 (no data: prefix) for png.
	Data     string `json:"data"`
	Encoding string `json:"encoding"` // utf8 or base64
}

// SaveFileResult is the outcome of saving a file.
type SaveFileResult struct {
	OK      bool   `json:"ok"`
	Name    string `json:"name"`
	Reason  string `json:"reason"` // cancelled, too_large, invalid or write_error
	Message string `json:"message"`
}

// SaveFail builds a failed save result.
func SaveFail(reason, message string) SaveFileResult {
	return SaveFileResult{Reason: reason, Message: message}
}

// PreparedSave is a validated save request ready for the save dialog.
type PreparedSave struct {
	Filter      Filter
	DefaultName string
	Bytes       []byte
}

// PrepareSave validates a save request (kind, name length, encoding, size) and decodes its data.
func PrepareSave(r SaveFileRequest) (PreparedSave, *SaveFileResult) {
	reject := func(reason, msg string) (PreparedSave, *SaveFileResult) {
		res := SaveFail(reason, msg)
		return PreparedSave{}, &res
	}
	kind := FileKind(r.Kind)
	filter, ok := SaveFilter(kind)
	if !ok || (r.Encoding != "utf8" && r.Encoding != "base64") || utf8.RuneCountInString(r.DefaultName) < 1 || utf8.RuneCountInString(r.DefaultName) > 200 || len(r.Data) > MaxSaveBytes {
		return reject("invalid", "Invalid save request.")
	}
	if (kind == KindPNG) != (r.Encoding == "base64") {
		return reject("invalid", "PNG must be base64; text must be utf8.")
	}
	data := []byte(r.Data)
	if r.Encoding == "base64" {
		decoded, err := base64.StdEncoding.DecodeString(r.Data)
		if err != nil {
			return reject("invalid", "Invalid save request.")
		}
		data = decoded
	}
	if len(data) > MaxSaveBytes {
		return reject("too_large", "Data is too large to save.")
	}
	return PreparedSave{Filter: filter, DefaultName: SanitizeFileName(r.DefaultName, filter.Extensions[0]), Bytes: data}, nil
}

// SanitizeFileName makes a safe default file name: base name only, no control characters, forced extension.
func SanitizeFileName(name, extension string) string {
	for strings.HasSuffix(name, "/") {
		name = strings.TrimSuffix(name, "/")
	}
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	runes := make([]rune, 0, len(name))
	for _, ch := range name {
		if ch < 32 || strings.ContainsRune(`<>:"/\|?*`, ch) {
			ch = '_'
		}
		runes = append(runes, ch)
	}
	if len(runes) > 120 {
		runes = runes[:120]
	}
	base := string(runes)
	stem := base
	if i := strings.LastIndexByte(base, '.'); i >= 0 {
		stem = base[:i]
	}
	if stem == "" {
		stem = "outbreakscope"
	}
	return stem + "." + extension
}

// WriteSaved writes the validated bytes to the file the user chose.
func WriteSaved(path string, data []byte) SaveFileResult {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return SaveFail("write_error", "Could not write the file.")
	}
	return SaveFileResult{OK: true, Name: filepath.Base(path)}
}

// WindowState is the remembered window geometry.
type WindowState struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	X         *int `json:"x,omitempty"`
	Y         *int `json:"y,omitempty"`
	Maximized bool `json:"maximized"`
}

// DefaultWindowState is used when nothing valid was saved.
var DefaultWindowState = WindowState{Width: 1280, Height: 800}

// ParseWindowState validates saved geometry (sizes within the minimum and a sane maximum); ok is false for anything else.
func ParseWindowState(raw []byte) (WindowState, bool) {
	var probe map[string]json.RawMessage
	if json.Unmarshal(raw, &probe) != nil {
		return WindowState{}, false
	}
	var s WindowState
	dec := json.NewDecoder(bytes.NewReader(raw))
	if dec.Decode(&s) != nil {
		return WindowState{}, false
	}
	if _, ok := probe["maximized"]; !ok || s.Width < 1100 || s.Width > 10000 || s.Height < 720 || s.Height > 10000 {
		return WindowState{}, false
	}
	return s, true
}

// StateFile is the path of the window-state file inside a data directory.
func StateFile(dataDir string) string { return filepath.Join(dataDir, "window-state.json") }

// LoadWindowState loads saved geometry; it falls back to the default on any problem.
func LoadWindowState(dataDir string) WindowState {
	raw, err := os.ReadFile(StateFile(dataDir))
	if err != nil {
		return DefaultWindowState
	}
	if s, ok := ParseWindowState(raw); ok {
		return s
	}
	return DefaultWindowState
}

// SaveWindowState stores geometry; losing it is harmless, so errors are ignored.
func SaveWindowState(dataDir string, s WindowState) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return
	}
	if raw, err := json.Marshal(s); err == nil {
		_ = os.WriteFile(StateFile(dataDir), raw, 0o644)
	}
}

// OnScreen reports whether a saved position would leave the window mostly visible on at least one screen
// (screens are given as logical sizes laid out from the origin; Wails does not report their offsets).
func OnScreen(s WindowState, screens [][2]int) bool {
	if s.X == nil || s.Y == nil {
		return true
	}
	for _, sc := range screens {
		if *s.X < sc[0]-100 && *s.X+s.Width > 100 && *s.Y >= -10 && *s.Y < sc[1]-100 {
			return true
		}
	}
	return false
}

// ContentSecurityPolicy lets a page load only its own files: no inline code, no network, workers from the same origin.
const ContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; worker-src 'self'; img-src 'self' data: blob:; " +
	"font-src 'self'; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Headers wraps a handler so every response carries the content security policy and the other protective headers.
func Headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", ContentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
