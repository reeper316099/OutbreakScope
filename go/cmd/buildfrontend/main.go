// buildfrontend builds the web user interface into frontend/dist using esbuild, which is itself a Go library, so building the
// desktop app needs only Go: no Node, no npm. The TypeScript sources in ../src are shared with the Electron app; three modules
// are swapped for Go-backed versions in frontend/bridge, and the two third-party libraries are vendored in frontend/vendor.
//
// Usage (from the go/ folder):
//
//	go run ./cmd/buildfrontend              build the UI (heavy work done by Go)
//	go run ./cmd/buildfrontend -js-compute  same UI, but heavy work in web workers (only used to compare speeds)
//	go run ./cmd/buildfrontend -vendor ../node_modules   regenerate frontend/vendor (only when upgrading a library)
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

//go:embed shim.js
var shim []byte

const shimName = "outbreakscope-shim.js"

var workerURL = regexp.MustCompile(`new URL\('\.\./workers/([a-z]+)\.worker\.ts', import\.meta\.url\)`)

// engines are the web views the app runs in.
var engines = []api.Engine{{Name: api.EngineSafari, Version: "15"}, {Name: api.EngineChrome, Version: "110"}}

// fail prints the problem and stops.
func fail(v ...any) {
	fmt.Fprintln(os.Stderr, v...)
	os.Exit(1)
}

// abs returns the absolute form of a path.
func abs(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		fail(err)
	}
	return a
}

// check stops on esbuild errors.
func check(r api.BuildResult) {
	if len(r.Errors) > 0 {
		for _, m := range api.FormatMessages(r.Errors, api.FormatMessagesOptions{}) {
			fmt.Fprint(os.Stderr, m)
		}
		os.Exit(1)
	}
}

// swaps redirects the modules that differ in the Go app.
func swaps(jsCompute bool) api.Plugin {
	return api.Plugin{Name: "outbreakscope", Setup: func(b api.PluginBuild) {
		names := "datasetFiles"
		if !jsCompute {
			names += "|ensembleClient|fitClient"
		}
		b.OnResolve(api.OnResolveOptions{Filter: `^\./(` + names + `)$`}, func(a api.OnResolveArgs) (api.OnResolveResult, error) {
			return api.OnResolveResult{Path: abs("frontend/bridge/" + strings.TrimPrefix(a.Path, "./") + ".ts")}, nil
		})
		b.OnResolve(api.OnResolveOptions{Filter: `^(chart\.js|zod)$`}, func(a api.OnResolveArgs) (api.OnResolveResult, error) {
			file := "chart.js"
			if a.Path == "zod" {
				file = "zod.js"
			}
			return api.OnResolveResult{Path: abs("frontend/vendor/" + file)}, nil
		})
		// The dataset manifest is wanted as text, not as a parsed object.
		b.OnLoad(api.OnLoadOptions{Filter: `datasets[/\\]manifest\.json$`}, func(a api.OnLoadArgs) (api.OnLoadResult, error) {
			data, err := os.ReadFile(a.Path)
			s := string(data)
			return api.OnLoadResult{Contents: &s, Loader: api.LoaderText}, err
		})
		// Point worker URLs at the built worker files.
		b.OnLoad(api.OnLoadOptions{Filter: `[/\\]src[/\\]ui[/\\].*\.ts$`}, func(a api.OnLoadArgs) (api.OnLoadResult, error) {
			data, err := os.ReadFile(a.Path)
			s := workerURL.ReplaceAllString(string(data), `new URL('./$1.worker.js', import.meta.url)`)
			return api.OnLoadResult{Contents: &s, Loader: api.LoaderTS}, err
		})
	}}
}

// bundle builds one entry point into one file.
func bundle(entry, outfile string, jsCompute bool) {
	check(api.Build(api.BuildOptions{
		EntryPoints: []string{entry}, Outfile: outfile, Bundle: true, Write: true, Format: api.FormatESModule,
		MinifyWhitespace: true, MinifySyntax: true, MinifyIdentifiers: true, Engines: engines, Charset: api.CharsetUTF8,
		Loader: map[string]api.Loader{".csv": api.LoaderText}, Plugins: []api.Plugin{swaps(jsCompute)}, LogLevel: api.LogLevelSilent,
		LegalComments: api.LegalCommentsEndOfFile,
	}))
}

// vendor regenerates the two third-party bundles from an installed node_modules folder, with their licences.
func vendor(nodeModules string) {
	if err := os.MkdirAll("frontend/vendor", 0o755); err != nil {
		fail(err)
	}
	for _, v := range []struct{ out, pkg, license string }{{"chart.js", "chart.js", "chart.js"}, {"zod.js", "zod", "zod"}} /* @kurkle/color, used by Chart.js, keeps its licence in kurkle-color.LICENSE */ {
		check(api.Build(api.BuildOptions{
			Stdin:   &api.StdinOptions{Contents: "export * from '" + v.pkg + "';", ResolveDir: abs(nodeModules + "/.."), Loader: api.LoaderJS},
			Outfile: "frontend/vendor/" + v.out, Bundle: true, Write: true, Format: api.FormatESModule, MinifyWhitespace: true,
			MinifySyntax: true, Engines: engines, LegalComments: api.LegalCommentsEndOfFile, LogLevel: api.LogLevelSilent,
		}))
		for _, name := range []string{"LICENSE", "LICENSE.md"} {
			if data, err := os.ReadFile(filepath.Join(nodeModules, v.license, name)); err == nil {
				if err := os.WriteFile("frontend/vendor/"+v.license+".LICENSE", data, 0o644); err != nil {
					fail(err)
				}
			}
		}
	}
	fmt.Println("vendored libraries into frontend/vendor")
}

func main() {
	jsCompute := flag.Bool("js-compute", false, "keep the heavy work in web workers (for speed comparison only)")
	vendorFrom := flag.String("vendor", "", "regenerate frontend/vendor from this node_modules folder")
	flag.Parse()
	if *vendorFrom != "" {
		vendor(*vendorFrom)
		return
	}
	src := "../src"
	dst := "frontend/dist"
	if err := os.RemoveAll(dst); err != nil {
		fail(err)
	}
	if err := os.MkdirAll(dst+"/assets", 0o755); err != nil {
		fail(err)
	}
	bundle(src+"/main.ts", dst+"/assets/index.js", *jsCompute)
	workers := []string{"ping"}
	if *jsCompute {
		workers = append(workers, "ensemble", "fit", "mcmc")
	}
	for _, w := range workers {
		bundle(src+"/workers/"+w+".worker.ts", dst+"/assets/"+w+".worker.js", true)
	}
	var css strings.Builder
	for _, name := range []string{"tokens", "base", "components"} {
		data, err := os.ReadFile(src + "/styles/" + name + ".css")
		if err != nil {
			fail(err)
		}
		css.Write(data)
		css.WriteString("\n")
	}
	page, err := os.ReadFile(src + "/index.html")
	if err != nil {
		fail(err)
	}
	html := regexp.MustCompile(`[ \t]*<link rel="stylesheet" href="\./styles/[a-z]+\.css" />\n`).ReplaceAllString(string(page), "")
	script := `<script type="module" src="./main.ts"></script>`
	if !strings.Contains(html, script) || !strings.Contains(html, "</head>") {
		fail("src/index.html no longer has the expected script tag or head")
	}
	html = strings.Replace(html, script, `<script type="module" src="./assets/index.js"></script>`, 1)
	// The bridge must run before the page's own (deferred module) script, so it goes first in <head>.
	html = strings.Replace(html, "<head>", "<head>\n    <script src=\"./"+shimName+"\"></script>", 1)
	html = strings.Replace(html, "</head>", "  <link rel=\"stylesheet\" href=\"./assets/index.css\" />\n  </head>", 1)
	for name, data := range map[string][]byte{"index.html": []byte(html), shimName: shim, "assets/index.css": []byte(css.String()), ".gitkeep": nil} {
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			fail(err)
		}
	}
	mode := "Go"
	if *jsCompute {
		mode = "web workers"
	}
	fmt.Println("built", dst, "- heavy work in", mode)
}
