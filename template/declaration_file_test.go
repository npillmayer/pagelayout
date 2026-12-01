package template_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/pagelayout/template/dsl"
)

func TestCA04FileLoaders(t *testing.T) {
	valid, err := os.ReadFile("testdata/constraint-authoring/main-notes.html")
	if err != nil {
		t.Fatal(err)
	}
	invalid, err := os.ReadFile("testdata/constraint-authoring/late-syntax_err.html")
	if err != nil {
		t.Fatal(err)
	}
	closeErr := errors.New("close failed")
	for _, entry := range []string{"FS", "FSWithOptions", "File", "FileWithOptions"} {
		for _, mode := range []string{"success", "syntax", "syntax and close", "close", "options", "limit", "stylesheet"} {
			if (mode == "options" || mode == "limit" || mode == "stylesheet") && (entry == "FS" || entry == "File") {
				continue
			}
			t.Run(entry+"/"+mode, func(t *testing.T) {
				data := valid
				if mode == "syntax" || mode == "syntax and close" {
					data = invalid
				}
				files := &collectionFS{FS: fstest.MapFS{"pages.html": &fstest.MapFile{Data: data}}}
				if mode == "close" || mode == "syntax and close" {
					files.closeErr = closeErr
				}
				opts := template.LoadOptions{SourceName: "ignored.html"}
				switch mode {
				case "options":
					opts.ConstraintLimits = dsl.Limits{Tokens: -1}
				case "limit":
					opts.ConstraintLimits = dsl.Limits{Equations: 1}
				case "stylesheet":
					opts.Stylesheets = []template.Stylesheet{{SourceName: "height.css", CSS: "#notes{height:210px}"}}
				}
				dir := filepath.Join("config", "templates")
				host := &collectionIO{configDir: "config", roots: map[string]fs.FS{dir: files, ".": fstest.MapFS{"pages.html": &fstest.MapFile{Data: valid}}}}
				var catalog *template.Catalog
				var err error
				name := "pages.html"
				switch entry {
				case "FS":
					catalog, err = template.LoadFS(files, name)
				case "FSWithOptions":
					catalog, err = template.LoadFSWithOptions(files, name, opts)
				case "File":
					catalog, err = template.LoadFile(name, host)
					name = filepath.Join(dir, name)
				case "FileWithOptions":
					catalog, err = template.LoadFileWithOptions(name, host, opts)
					name = filepath.Join(dir, name)
				}
				if files.closes != 1 {
					t.Fatal("file not closed exactly once")
				}
				if (entry == "File" || entry == "FileWithOptions") && !reflect.DeepEqual(host.dirs, []string{dir}) {
					t.Fatal("unexpected search fallback", host.dirs)
				}
				if mode == "success" || mode == "stylesheet" {
					if err != nil {
						t.Fatal(err)
					}
					page := lookup(t, catalog, "article")
					want := float32(190)
					if mode == "stylesheet" {
						want = 210
					}
					if page.Frames()[0].ContentBox.H != want || page.Frames()[0].Source.Name != name {
						t.Fatal("wrong source/options/default", page.Frames())
					}
					return
				}
				ds := fileDiagnostics(t, catalog, err)
				for _, d := range ds {
					if d.Source.Name != name {
						t.Fatal("selected path lost", d)
					}
				}
				switch mode {
				case "syntax", "syntax and close":
					if !errors.Is(err, dsl.ErrSyntax) || ds[0].DSL.Line != 1 || ds[0].DSL.Column != 12 || ds[0].Source.TemplateID != "declared-page" {
						t.Fatal("syntax cause/location lost", err)
					}
				case "options":
					if !errors.Is(err, dsl.ErrOptions) || ds[0].DSL != (template.DSLLocation{}) {
						t.Fatal("invalid configuration", err)
					}
				case "limit":
					if !errors.Is(err, dsl.ErrLimit) || ds[0].Code != "constraints.dsl.limit" || ds[0].DSL.Line == 0 {
						t.Fatal("limit not propagated", err)
					}
				}
				if files.closeErr != nil && (!errors.Is(err, closeErr) || ds[len(ds)-1].Code != "input.close") {
					t.Fatal("close error ordering/cause", err)
				}
			})
		}
	}
	// Only absence falls back from the configuration repository to cwd.
	host := &collectionIO{configDir: "config", roots: map[string]fs.FS{".": fstest.MapFS{"pages.html": &fstest.MapFile{Data: valid}}}}
	catalog, err := template.LoadFile("pages.html", host)
	if err != nil || !reflect.DeepEqual(host.dirs, []string{filepath.Join("config", "templates"), "."}) {
		t.Fatal("missing-file fallback", err, host.dirs)
	}
	if lookup(t, catalog, "article").Page().Source.Name != "pages.html" {
		t.Fatal("cwd path lost")
	}
}
