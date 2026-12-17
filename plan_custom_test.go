package pagelayout_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/internal/warningtest"
)

func TestCustomHostForcedBreak(t *testing.T) {
	box, err := layout.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	fixed := content.LoadOptions{ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
		return box, src.Name == "div", nil
	}}
	for _, tc := range []struct {
		name string
		opts content.LoadOptions
	}{{"fixed", fixed}, {"responsive", warningtest.New(t).Options()}} {
		t.Run(tc.name, func(t *testing.T) {
			plan := func(markup string) (*pagelayout.SpanPlan, error) {
				t.Helper()
				doc, err := content.Load(strings.NewReader("<body><p>A</p>"+markup+"</body>"), tc.opts)
				if err != nil {
					t.Fatal(err)
				}
				return pagelayout.Plan(doc)
			}
			bad, err := plan(`<div style="break-before:page"></div>`)
			var detail *pagelayout.PlanError
			if bad != nil || !errors.As(err, &detail) || !errors.Is(err, pagelayout.ErrInvalidPlan) {
				t.Fatal(bad, err)
			}
			if ds := detail.Diagnostics(); len(ds) != 1 || ds[0].Code != "unsupported-break-location" {
				t.Fatal(ds)
			}
			good, err := plan(`<section style="break-before:page"><div></div></section>`)
			if err != nil || len(good.Spans()) != 2 {
				t.Fatal(good, err)
			}
		})
	}
}
