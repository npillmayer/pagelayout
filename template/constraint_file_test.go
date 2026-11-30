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
)

func TestConstraintFileWrappers(t *testing.T) {
	source, err := os.ReadFile("testdata/constraints/stacked.html")
	if err != nil {
		t.Fatal(err)
	}
	closeErr := errors.New("cannot close collection")
	for _, discover := range []bool{false, true} {
		for _, mode := range []string{"success", "geometry failure", "close failure"} {
			t.Run(mode+map[bool]string{false: "/fs", true: "/search"}[discover], func(t *testing.T) {
				files := &collectionFS{FS: fstest.MapFS{"pages.html": &fstest.MapFile{Data: source}}}
				opts := template.LoadOptions{SourceName: "ignored", Constraints: stackedLoader{},
					Stylesheets: []template.Stylesheet{{SourceName: "reader.css", CSS: "#notes {height:50px}"}}}
				if mode == "geometry failure" {
					opts.Stylesheets[0].CSS = "#main {min-height:70px}"
				} else if mode == "close failure" {
					files.closeErr = closeErr
				}
				var c *template.Catalog
				var err error
				name := "pages.html"
				if discover {
					dir := filepath.Join("config", "templates")
					name = filepath.Join(dir, name)
					host := &collectionIO{configDir: "config", roots: map[string]fs.FS{dir: files}}
					c, err = template.LoadFileWithOptions("pages.html", host, opts)
					if !reflect.DeepEqual(host.dirs, []string{dir}) {
						t.Fatal("unexpected fallback", host.dirs)
					}
				} else {
					c, err = template.LoadFSWithOptions(files, name, opts)
				}
				if files.closes != 1 {
					t.Fatal("file not closed exactly once")
				}
				if mode == "success" {
					if err != nil {
						t.Fatal(err)
					}
					page := lookup(t, c, "stacked")
					if page.Frames()[0].ContentBox.H != 50 || page.Sizing()[1].PreferredContentBox.H != 50 || page.Frames()[1].Source.Name != name {
						t.Fatal("options/source not propagated")
					}
				} else {
					ds := fileDiagnostics(t, c, err)
					want := "constraints.default"
					if mode == "close failure" {
						want = "input.close"
						if !errors.Is(err, closeErr) {
							t.Fatal("lost close cause", err)
						}
					}
					if len(ds) != 1 || ds[0].Code != want || ds[0].Source.Name != name {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
