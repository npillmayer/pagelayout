package content

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	boxtext "github.com/npillmayer/css-box-layout/text"
	"golang.org/x/net/html"
)

// Exercise the decoded-source boundary without admitting pre into the loader.
// HTML removes one initial newline and normalizes literal CRLF before processing.
func TestPreSourceProcessingBeforeAdmission(t *testing.T) {
	const source = "<pre>\r\n\r\n\té<span> \tאב</span>\n</pre>"
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	var pre *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "pre" {
			pre = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	if pre == nil {
		t.Fatal("missing pre")
	}
	in := boxtext.InlineInput{Scopes: []boxtext.InlineScope{{Parent: -1, WhiteSpace: boxtext.WhiteSpacePre}}, Tabs: boxtext.ExpandTabsToFourSpaces}
	var raw strings.Builder
	var walk func(*html.Node, int)
	walk = func(n *html.Node, scope int) {
		if n.Type == html.ElementNode {
			in.Scopes = append(in.Scopes, boxtext.InlineScope{Parent: scope, WhiteSpace: boxtext.WhiteSpacePre})
			scope = len(in.Scopes) - 1
		}
		if n.Type == html.TextNode {
			start := uint64(raw.Len())
			raw.WriteString(n.Data)
			in.Runs = append(in.Runs, boxtext.InlineRun{Range: boxtext.TextRange{Start: start, End: uint64(raw.Len())}, Scope: scope})
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, scope)
		}
	}
	for c := pre.FirstChild; c != nil; c = c.NextSibling {
		walk(c, 0)
	}
	in.Source = raw.String()
	if in.Source != "\n\té \tאב\n" {
		t.Fatalf("decoded source %q", in.Source)
	}
	p, err := boxtext.PrepareInline(in)
	if err != nil {
		t.Fatal(err)
	}
	want := []boxtext.Span{{Start: 0, End: 1, SourceStart: 0, SourceEnd: 1}, {Start: 1, End: 5, SourceStart: 1, SourceEnd: 2, Kind: "expanded"}, {Start: 5, End: 8, SourceStart: 2, SourceEnd: 5}, {Start: 8, End: 12, SourceStart: 5, SourceEnd: 6, Kind: "expanded"}, {Start: 12, End: 17, SourceStart: 6, SourceEnd: 11}}
	if p.Text != "\n    é     אב\n" || !reflect.DeepEqual(p.Spans, want) {
		t.Fatal("lost parser/source correspondence", p)
	}
	if len(p.Runs) != 3 || p.Runs[1].InputRun != 1 || p.Runs[1].Range != (boxtext.TextRange{Start: 7, End: 16}) || !p.Runs[1].Preserve {
		t.Fatal("lost inline ownership", p.Runs)
	}
	// This pure processing capability must not enable public document preparation.
	snapshot, err := Load(strings.NewReader(source), LoadOptions{})
	var failure *LoadError
	if snapshot != nil || !errors.As(err, &failure) || failure.diagnostics()[0].css.value != "pre" {
		t.Fatal("pre admission changed", snapshot, err)
	}
	snapshot = loaded(t, source, LoadOptions{Stylesheets: []Stylesheet{{SourceName: "normal.css", CSS: "pre { white-space: normal }"}}})
	groups := extractAllGroups(t, snapshot)
	if len(groups) != 1 || groups[0].Text != "é אב" {
		t.Fatal("normal override changed", groups)
	}
}
