package template

import (
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestFC02ConstraintInputSourceAndCopies(t *testing.T) {
	input := `<!doctype html><title>Frames &amp; notes</title>
<style>.page{width:100px;height:100px}.frame{position:fixed;left:0;top:0;width:20px;height:20px;flow-from:main}</style>
<body><!--collection--><template id="inert"><p>inert &amp; text<!--omit--><script>unexecuted()</script></p></template>
<template id="a" data-type="page" data-program="stacked"><div class="page">
<!--before--><div id="Main" class="frame" DATA-RELATION="Notes &amp; Main"></div>
<div id="Notes" class="frame" style="top:20px;flow-from:notes"></div>
</div></template>
<template id="b" data-type="page"><div class="page"><div id="other" class="frame"></div></div></template>`
	in := fc02Input(t, input)
	if in.TemplateID() != "a" || in.Page().Width != 100 || len(in.Frames()) != 2 || in.Document().Name() != "#document" || in.TemplateElement().Name() != "template" {
		t.Fatal("invalid loading input")
	}
	if value, ok := in.TemplateElement().Attr("DATA-PROGRAM"); !ok || value != "stacked" {
		t.Fatal("storage wrapper is missing from the original source view")
	}
	for id, want := range map[string]FrameID{"Main": 1, "Notes": 2, "main": 0, "other": 0, "a": 0, "": 0} {
		got, ok := in.FrameByHTMLID(id)
		if got != want || ok != (want != 0) {
			t.Fatalf("scoped HTML-ID lookup %q = %d, %v", id, got, ok)
		}
	}
	frame, ok := in.Frame(1)
	node, nodeOK := in.FrameElement(1)
	if !ok || !nodeOK || node.Source() != frame.Source || node.Name() != "div" || node.Source().NodeID == 0 || !strings.Contains(node.Source().Path, "/template[2]/") {
		t.Fatal("frame source must be the original collection identity", frame, node.Source())
	}
	if value, ok := node.Attr("data-RELATION"); !ok || value != "Notes & Main" {
		t.Fatal("source attributes must be decoded and case-insensitive")
	}
	frames := in.Frames()
	frames[0].Flow = "mutated"
	frames[0].BorderBox.W = 900
	frames[0].Source.Path = "mutated"
	page := in.Page()
	page.Width = 900
	if got, _ := in.Frame(1); got != frame || in.Page().Width != 100 {
		t.Fatal("accessors exposed mutable geometry")
	}
	children := in.Document().Children()
	if len(children) != 2 || children[0].Name() != "#doctype" || children[0].Text() != "" || children[1].Name() != "html" {
		t.Fatal("repaired document/doctype missing")
	}
	children[0] = sourceNode{}
	if in.Document().Children()[0].Name() != "#doctype" {
		t.Fatal("child slice is shared")
	}
	var inert, comment sourceNode
	var visit func(sourceNode)
	visit = func(n sourceNode) {
		if id, _ := n.Attr("id"); id == "inert" {
			inert = n
		}
		if n.Name() == "#comment" && n.Text() == "collection" {
			comment = n
		}
		for _, child := range n.Children() {
			visit(child)
		}
	}
	visit(in.Document())
	if inert.Text() != "inert & textunexecuted()" || comment.Text() != "collection" || comment.Source().NodeID == 0 || !strings.Contains(in.Document().Text(), "inert & textunexecuted()") {
		t.Fatal("source text did not preserve inert/decoded text or excluded comments incorrectly")
	}
	// Namespace filtering does not expose foreign attributes as HTML ones.
	foreign := sourceNode{node: &html.Node{Type: html.ElementNode, Data: "div", Attr: []html.Attribute{{Namespace: "foreign", Key: "href", Val: "hidden"}, {Key: "href", Val: "visible"}}}}
	if value, ok := foreign.Attr("HREF"); !ok || value != "visible" {
		t.Fatal("attribute namespaces were ignored")
	}
	geometry := in.data.geometry
	copy := newConstraintInput(in.data.source, in.data.definition, geometry)
	geometry.frames[0].borderBox.W = 999
	if copy.Frames()[0].BorderBox.W != 20 {
		t.Fatal("input retained caller's geometry slice")
	}
}

func TestFC02ZeroLoadingHandles(t *testing.T) {
	in := constraintInput{}
	if in.TemplateID() != "" || in.Page() != (PageInfo{}) || len(in.Frames()) != 0 || in.Document().Name() != "" || in.TemplateElement().Name() != "" {
		t.Fatal("zero input is not empty")
	}
	if f, ok := in.Frame(1); ok || f != (FrameInfo{}) {
		t.Fatal("zero frame lookup succeeded")
	}
	if id, ok := in.FrameByHTMLID("x"); ok || id != 0 {
		t.Fatal("zero HTML-ID lookup succeeded")
	}
	if n, ok := in.FrameElement(1); ok || n.Name() != "" {
		t.Fatal("zero source lookup succeeded")
	}
	n := sourceNode{}
	if n.Name() != "" || n.Text() != "" || len(n.Children()) != 0 || n.Source() != (SourceRef{}) {
		t.Fatal("zero source node is not empty")
	}
	if value, ok := n.Attr("id"); value != "" || ok {
		t.Fatal("zero attribute lookup succeeded")
	}
	live := fc02Input(t, fc02Source(t, "fixed.html"))
	for _, id := range []FrameID{0, 99} {
		if f, ok := live.Frame(id); ok || !reflect.DeepEqual(f, FrameInfo{}) {
			t.Fatal("unknown frame lookup succeeded")
		}
		if n, ok := live.FrameElement(id); ok || n.Name() != "" {
			t.Fatal("unknown element lookup succeeded")
		}
	}
}
