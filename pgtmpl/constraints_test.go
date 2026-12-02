package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/npillmayer/pagelayout/template"
)

const constraintExamples = "../examples/constraints/"

// Reenter the command in a subprocess so commando argument parsing, os.Exit,
// stdout and stderr are exercised without building a separate command binary.
func TestConstraintCommandProcess(t *testing.T) {
	if os.Getenv("PGTMPL_TEST_CONSTRAINT_COMMAND") != "1" {
		return
	}
	separator := slices.Index(os.Args, "--")
	if separator < 0 {
		t.Fatal("missing command arguments")
	}
	os.Args = append([]string{"pgtmpl"}, os.Args[separator+1:]...)
	main()
}

func TestConstraintCommands(t *testing.T) {
	absolute, err := filepath.Abs(constraintExamples + "main-notes.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		args   []string
		status int
		want   []string
	}{
		{"stacked", []string{"load", constraintExamples + "stacked.html"}, 0, []string{"(1 templates)"}},
		{"two main", []string{"load", constraintExamples + "main-notes.html"}, 0, []string{"(2 templates)"}},
		{"override", []string{"load", constraintExamples + "main-notes.html", "--css", constraintExamples + "notes-override.css"}, 0, []string{"(2 templates)"}},
		{"missing override", []string{"load", constraintExamples + "main-notes.html", "--css", filepath.Join(t.TempDir(), "missing.css")}, 1, []string{"read additional stylesheet"}},
		{"syntax", []string{"load", constraintExamples + "syntax_err.html"}, 1, []string{
			`syntax_err.html: /html[1]/head[1]/script[1] (template "syntax") (DSL 3:15) [constraints/constraints.dsl.syntax]`,
			`Constraint authoring failed for template "syntax"`, "Constraint block excerpts", "main.bottom = (400px)", "Suggestion:",
		}},
		{"reference", []string{"load", constraintExamples + "reference_err.html"}, 1, []string{
			`reference_err.html: /html[1]/head[1]/script[1] (template "reference") (DSL 3:1) [constraints/constraints.dsl.reference]`,
			"exact, case-sensitive HTML IDs", "Frame IDs in this template", "Suggestion:",
		}},
		{"whole collection fails", []string{"load", constraintExamples + "geometry_err.html"}, 1, []string{
			`(template "overlap")`, "[constraints/constraints.default]", "geometry.overlap",
			"Affected frames:", "Constraint block excerpts", "Suggestion:",
		}},
		{"unresolved", []string{"load", "../template/testdata/constraint-authoring/height-position_err.html"}, 1, []string{
			"constraints.incomplete", "frameA.height releases both", "frameA.top = 10px", "Neither CSS vertical anchor remains",
		}},
		{"find", []string{"find", absolute}, 0, []string{absolute + "\n"}},
		{"find validates", []string{"find", constraintExamples + "syntax_err.html"}, 1, []string{"(DSL 3:15)", "constraints.dsl.syntax"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestConstraintCommandProcess$", "--"}, tc.args...)...)
			command.Env = append(os.Environ(), "PGTMPL_TEST_CONSTRAINT_COMMAND=1")
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			err := command.Run()
			status := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				status = exit.ExitCode()
			}
			if status != tc.status || stderr.Len() != 0 {
				t.Fatalf("exit %d, want %d; stdout=%s stderr=%s", status, tc.status, &stdout, &stderr)
			}
			for _, want := range tc.want {
				if !strings.Contains(stdout.String(), want) {
					t.Fatalf("missing %q in stdout: %s", want, &stdout)
				}
			}
			if tc.args[0] == "find" && status == 0 && stdout.String() != absolute+"\n" {
				t.Fatalf("find must print only the selected path: %s", &stdout)
			}
			if status != 0 && strings.Contains(stdout.String(), "pgtmpl: loaded") {
				t.Fatalf("partial success report: %s", &stdout)
			}
		})
	}
}

func TestConstraintFailuresBeforeListening(t *testing.T) {
	for _, tc := range []struct{ file, code string }{
		{"syntax_err.html", "constraints.dsl.syntax"},
		{"reference_err.html", "constraints.dsl.reference"},
		{"geometry_err.html", "geometry.overlap"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			path := constraintExamples + tc.file
			if catalog, err := loadCollection(path, ""); err == nil || catalog != nil {
				t.Fatalf("invalid collection published a catalog: %v, %v", catalog, err)
			}
			var output bytes.Buffer
			status := runServe(context.Background(), path, "invalid-listen-address", "", &output)
			if status != 1 || !strings.Contains(output.String(), tc.code) || strings.Contains(output.String(), "pgtmpl: serve") {
				t.Fatalf("collection must fail before listening: exit %d: %s", status, &output)
			}
		})
	}
}

func TestConstraintServeDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, file, css string
		ids             []string
		rects           [][]template.Rect
	}{
		{"stacked", "stacked.html", "", []string{"stacked"}, [][]template.Rect{
			{{W: 300, H: 380}, {Y: 380, W: 300, H: 120}},
		}},
		{"two main", "main-notes.html", "", []string{"article", "article-continuation"}, [][]template.Rect{
			{{Y: 10, W: 200, H: 190}, {Y: 200, W: 300, H: 300}, {X: 200, Y: 10, W: 100, H: 190}},
			{{Y: 10, W: 180, H: 130}, {Y: 140, W: 300, H: 360}, {X: 180, Y: 10, W: 120, H: 130}},
		}},
		{"override", "main-notes.html", "notes-override.css", []string{"article", "article-continuation"}, [][]template.Rect{
			{{Y: 10, W: 200, H: 210}, {Y: 220, W: 300, H: 280}, {X: 200, Y: 10, W: 100, H: 210}},
			{{Y: 10, W: 180, H: 170}, {Y: 180, W: 300, H: 320}, {X: 180, Y: 10, W: 120, H: 170}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyExample := func(name string) string {
				data, err := os.ReadFile(constraintExamples + name)
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			path, css := copyExample(tc.file), ""
			if tc.css != "" {
				css = copyExample(tc.css)
			}
			catalog, err := loadCollection(path, css)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(catalog.IDs(), tc.ids) {
				t.Fatalf("template order: %v", catalog.IDs())
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			output, result := make(serveTestOutput, 8), make(chan int, 1)
			go func() { result <- runServe(ctx, path, "127.0.0.1:0", css, output) }()
			t.Cleanup(func() {
				cancel()
				select {
				case status := <-result:
					if status != 0 {
						t.Errorf("server exited with status %d", status)
					}
				case <-time.After(6 * time.Second):
					t.Error("server shutdown timed out")
				}
			})
			var url string
			select {
			case message := <-output:
				for _, field := range strings.Fields(message) {
					if strings.HasPrefix(field, "http://") {
						url = field
					}
				}
				if url == "" {
					t.Fatalf("no server URL: %s", message)
				}
			case <-ctx.Done():
				t.Fatal("server startup timed out")
			}
			// The server must have rendered every page before startup; subsequent
			// file edits cannot change defaults or turn later requests into errors.
			if err := os.WriteFile(path, []byte("invalid collection"), 0600); err != nil {
				t.Fatal(err)
			}
			if css != "" {
				if err := os.WriteFile(css, []byte(".page {width:50%}"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			client := &http.Client{Timeout: 2 * time.Second}
			for i, id := range tc.ids {
				response, err := client.Get(url + "?page=" + strconv.Itoa(i))
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(response.Body)
				response.Body.Close()
				if err != nil || response.StatusCode != http.StatusOK {
					t.Fatalf("preview: status=%d err=%v", response.StatusCode, err)
				}
				doc := parsePreview(t, string(body))
				pages := previewNodes(doc, "svg", "page")
				if len(pages) != 1 || !bytes.Contains(body, []byte("<h1>"+id+"</h1>")) {
					t.Fatalf("preview must show only template %s", id)
				}
				page, _ := catalog.Lookup(id)
				viewport := fmt.Sprintf("0 0 %g %g", page.Page().Width, page.Page().Height)
				if previewAttr(pages[0], "viewBox") != viewport {
					t.Fatalf("wrong viewport for %s", id)
				}
				frames, outlines := page.Frames(), previewNodes(pages[0], "rect", "frame-outline")
				if len(frames) != len(tc.rects[i]) || len(outlines) != len(frames) {
					t.Fatalf("frame counts for %s: catalog=%d preview=%d", id, len(frames), len(outlines))
				}
				for j, frame := range frames {
					if frame.BorderBox != tc.rects[i][j] || frame.ContentBox != tc.rects[i][j] {
						t.Fatalf("%s frame %d: got %+v, want %+v", id, j, frame, tc.rects[i][j])
					}
					assertPreviewRect(t, outlines[j], frame.BorderBox)
				}
				options := previewNodes(doc, "option", "")
				if len(options) != len(tc.ids) {
					t.Fatal("missing template selector options")
				}
				for j, option := range options {
					if previewAttr(option, "value") != strconv.Itoa(j) || option.FirstChild == nil || option.FirstChild.Data != tc.ids[j] {
						t.Fatal("incorrect selector order")
					}
					selected := false
					for _, attr := range option.Attr {
						selected = selected || attr.Key == "selected"
					}
					if selected != (i == j) {
						t.Fatal("incorrect selector selection")
					}
				}
				links := previewNodes(doc, "a", "button")
				if len(links) != len(tc.ids)-1 || (len(links) == 1 && previewAttr(links[0], "href") != "?page="+strconv.Itoa(1-i)) {
					t.Fatal("incorrect previous/next navigation")
				}
			}
		})
	}
}

type constraintFindFS struct {
	fs.FS
	err   error
	opens int
}

func (f *constraintFindFS) Open(name string) (fs.File, error) {
	f.opens++
	if f.err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: f.err}
	}
	return f.FS.Open(name)
}

func TestConstraintFindSearch(t *testing.T) {
	files := func(name string) fs.FS {
		if name == "" {
			return fstest.MapFS{}
		}
		data, err := os.ReadFile(constraintExamples + name)
		if err != nil {
			t.Fatal(err)
		}
		return fstest.MapFS{"pages.html": &fstest.MapFile{Data: data}}
	}
	config := t.TempDir()
	repo := filepath.Join(config, "templates")
	for _, tc := range []struct {
		name, file, code string
		err              error
		localOpens       int
	}{
		{"repository preferred", "main-notes.html", "", nil, 0},
		{"missing repository file", "", "", nil, 1},
		{"syntax stops search", "syntax_err.html", "constraints.dsl.syntax", nil, 0},
		{"reference stops search", "reference_err.html", "constraints.dsl.reference", nil, 0},
		{"geometry stops search", "geometry_err.html", "geometry.overlap", nil, 0},
		{"unreadable stops search", "", "input.open", fs.ErrPermission, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository := &constraintFindFS{FS: files(tc.file), err: tc.err}
			local := &constraintFindFS{FS: files("stacked.html")}
			host := findTestIO{config: config, roots: map[string]fs.FS{repo: repository, ".": local}}
			var output bytes.Buffer
			status := runFind("pages.html", host, &output)
			if repository.opens != 1 || local.opens != tc.localOpens {
				t.Fatalf("search opens: repository=%d local=%d, want 1/%d", repository.opens, local.opens, tc.localOpens)
			}
			wantPath := filepath.Join(repo, "pages.html")
			if tc.code == "" {
				if tc.localOpens != 0 {
					wantPath = "pages.html"
				}
				if status != 0 || output.String() != wantPath+"\n" {
					t.Fatalf("exit %d: want only %q, got %q", status, wantPath, output.String())
				}
			} else if status != 1 || !strings.HasPrefix(output.String(), "pgtmpl: find ") || !strings.Contains(output.String(), wantPath) || !strings.Contains(output.String(), tc.code) {
				t.Fatalf("exit %d: %s", status, &output)
			}
		})
	}
}
