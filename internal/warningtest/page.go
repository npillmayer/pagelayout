package warningtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

const Story = `<body style="margin:0"><p style="margin:0">A</p>` + Host + `<p style="margin:0">B</p></body>`

// Page specifies a template ID and the receiving size of its main frame.
type Page struct {
	ID            string
	Width, Height int
}

// Config builds the same page templates for search and replay tests.
func (w *Formatter) Config(t testing.TB, story string, pages ...Page) pagelayout.PaginationConfig {
	t.Helper()
	cfg := w.config(t, story, w.Options(), pages)
	cfg.Containers = w
	return cfg
}

// FixedConfig binds a finished interior without an executor.
func (w *Formatter) FixedConfig(t testing.TB, story string, box layout.Box, page Page) pagelayout.PaginationConfig {
	t.Helper()
	opts := content.LoadOptions{ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
		return box, src.Name == "div", nil
	}}
	return w.config(t, story, opts, []Page{page})
}

func (w *Formatter) config(t testing.TB, story string, opts content.LoadOptions, pages []Page) pagelayout.PaginationConfig {
	t.Helper()
	doc, err := content.Load(strings.NewReader(story), opts)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	p, s, err := content.Prepare(doc, &w.Backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var markup strings.Builder
	markup.WriteString(`<style>.page{width:1000px;height:1000px}.frame{position:fixed;padding:2px;border:1px solid #123456}</style><body>`)
	for _, page := range pages {
		fmt.Fprintf(&markup, `<template id="%s" data-type="page"><div class="page"><div class="frame" style="flow-from:main;left:10px;top:20px;width:%dpx;height:%dpx"></div></div></template>`, page.ID, page.Width, page.Height)
	}
	catalog, err := template.Load(strings.NewReader(markup.String()+"</body>"), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: p, Session: s, Fitter: &w.Backend, Policy: &pagelayout.LossPolicy{Page: 1}}
}

// Order reports the selected source order without depending on speculative call counts.
func Order(page *pagelayout.Page) string {
	var order strings.Builder
	var visit func(content.SelectedBox)
	visit = func(b content.SelectedBox) {
		if b.Interior().Valid() {
			order.WriteString("W")
			return
		}
		if p, ok := b.Paragraph(); ok {
			order.WriteString(p.Output.(Output).Text)
		}
		for _, child := range b.Children() {
			visit(child)
		}
	}
	for _, frame := range page.Frames() {
		for _, f := range frame.Fragments() {
			visit(f.SelectedRoot())
		}
	}
	return order.String()
}
