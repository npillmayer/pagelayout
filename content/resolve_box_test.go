package content

import (
	"errors"
	"image/color"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestResolveBoxMainTree(t *testing.T) {
	const input = `<body id="main"><p id="a">A</p><aside style="flow-into:notes">Note</aside>` +
		`<section style="display:none"><div></div></section><div id="chart"></div><p id="b">B</p></body>`
	box, err := layout.EmptyBox(40, 20)
	if err != nil {
		t.Fatal(err)
	}
	opts := LoadOptions{
		SourceName:  "report.html",
		Stylesheets: []Stylesheet{{CSS: "#chart {padding-left:4px; background-color:#123456}"}},
	}
	ordinary := loaded(t, input, opts)
	var visited []string
	opts.ResolveBox = func(src SourceInfo) (layout.Box, bool, error) {
		want, ok := ordinary.NodeSource(src.Source.NodeID)
		if !ok || !reflect.DeepEqual(src, want) || src.Classification != SourceResidual || src.Channel != "main" {
			t.Fatalf("unexpected source %+v, want %+v", src, want)
		}
		visited = append(visited, src.Name)
		// The callback owns its inspection slices, even when it declines.
		clear(src.Attributes)
		clear(src.Children)
		return box, src.Name == "div", nil
	}
	doc := loaded(t, input, opts)
	if !slices.Equal(visited, []string{"body", "p", "div", "p"}) {
		t.Fatalf("visited %v", visited)
	}
	for _, id := range []string{"main", "a", "chart", "b"} {
		if !reflect.DeepEqual(materialSource(t, doc, id), materialSource(t, ordinary, id)) {
			t.Fatalf("resolver changed #%s", id)
		}
	}
	tree := doc.Residual()
	checkGroups(t, doc, tree.Tree, "a", "b")
	if root, ok := doc.Bank().First("main"); !ok || root != tree.Root || doc.Bank().Len() != 2 {
		t.Fatal("binding changed branch ownership")
	}
	children := tree.Root.node().Children
	if len(children) != 3 || children[1].Custom.Fixed() != box {
		t.Fatal("missing fixed interior between the paragraphs")
	}
	host := Box{doc.material, tree.Tree, children[1].BoxID}
	info, ok := host.Info()
	if !ok || info.Kind != layout.BoxCustom || !info.EstablishesBFC ||
		info.Source != materialSource(t, doc, "chart").Source ||
		info.Constraints.Padding.Left != (layout.Length{Kind: layout.LenPx, Value: 4}) ||
		info.Paint.Background != (color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}) {
		t.Fatalf("lost host identity or style: %+v", info)
	}
}

func TestResolveBoxDeclined(t *testing.T) {
	const input = `<body><div id="ordinary"></div></body>`
	without := loaded(t, input, LoadOptions{})
	opts := LoadOptions{ResolveBox: func(SourceInfo) (layout.Box, bool, error) {
		return layout.Box{}, false, nil
	}}
	with := loaded(t, input, opts)
	opts.ResolveContainer = func(SourceInfo) (ContainerDeclaration, bool, error) {
		return ContainerDeclaration{}, false, nil
	}
	both := loaded(t, input, opts)
	// An ordinary empty block still owns an empty anonymous inline group.
	for _, d := range []*Document{without, with, both} {
		g := checkGroups(t, d, d.Residual().Tree, "ordinary")[0]
		if info, _ := g.Owner.Info(); info.Kind != layout.BoxBlock || g.Owner.node().Custom.Valid() {
			t.Fatalf("unexpected ordinary block %+v", info)
		}
	}
}

func checkBoxLoadFailure(t *testing.T, doc *Document, err error, host SourceRef, code string, cause error) {
	t.Helper()
	var failure *LoadError
	if doc != nil || !errors.As(err, &failure) {
		t.Fatalf("expected no document and a LoadError, got %v, %v", doc, err)
	}
	var diag Diagnostic
	if !errors.As(err, &diag) || len(failure.Diagnostics()) != 1 || diag.Stage != "normalization" || diag.Code != code {
		t.Fatalf("expected one normalization diagnostic with code %s, got %v", code, err)
	}
	if diag.Source != host || host.Name != "report.html" || host.NodeID == 0 || host.Path == "" {
		t.Fatalf("expected failure at %+v, got %+v", host, diag.Source)
	}
	if !errors.Is(err, cause) || !errors.Is(diag, cause) {
		t.Fatalf("lost cause %v in %v", cause, err)
	}
}

func TestResolveBoxRequiresValidPartition(t *testing.T) {
	for _, tc := range []struct{ name, input, stage string }{
		{"positioned host", `<div style="position:fixed"></div>`, "profile"},
		{"replaced element", `<img>`, "input"},
		{"invalid route", `<span style="flow-into:notes"></span>`, "routing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Even an earlier valid element must wait for whole-source validation.
			doc, err := Load(strings.NewReader(`<section></section>`+tc.input), LoadOptions{
				ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
					t.Fatalf("resolved %s before %s validation", src.Name, tc.stage)
					return layout.Box{}, false, nil
				},
			})
			var diag Diagnostic
			if doc != nil || !errors.As(err, &diag) || diag.Stage != tc.stage {
				t.Fatalf("expected %s rejection, got %v, %v", tc.stage, doc, err)
			}
		})
	}
}

func TestResolveBoxError(t *testing.T) {
	const input = `<body><div></div><section></section><footer></footer></body>`
	first, err := layout.EmptyBox(40, 20)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		box  layout.Box
		bind bool
	}{
		{"declined with error", first, false},
		{"invalid box with error", layout.Box{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The error takes precedence over both the binding decision and
			// box validation, even after an earlier host was accepted.
			fault := &fs.PathError{Op: "open", Path: "chart.svg", Err: fs.ErrNotExist}
			var host SourceRef
			var visited []string
			opts := LoadOptions{SourceName: "report.html", ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
				visited = append(visited, src.Name)
				switch src.Name {
				case "div":
					return first, true, nil
				case "section":
					host = src.Source
					return tc.box, tc.bind, fault
				}
				return layout.Box{}, false, nil
			}}
			opts.ResolveContainer = func(src SourceInfo) (ContainerDeclaration, bool, error) {
				if src.Name != "body" {
					t.Fatalf("unexpected fallback for %s", src.Name)
				}
				return ContainerDeclaration{}, false, nil
			}
			doc, err := Load(strings.NewReader(input), opts)
			checkBoxLoadFailure(t, doc, err, host, "box.resolve", fs.ErrNotExist)
			var original *fs.PathError
			if !errors.As(err, &original) || original != fault {
				t.Fatal("lost original resolver error", err)
			}
			if !slices.Equal(visited, []string{"body", "div", "section"}) {
				t.Fatalf("expected resolution to stop at the failing host, visited %v", visited)
			}
		})
	}
}

func TestResolveBoxClaimScope(t *testing.T) {
	image, err := NewImageBox(ImageSpec{Name: "chart", Width: 40, Height: 20, Output: &neutralFitPayload{}})
	if err != nil {
		t.Fatal(err)
	}
	panel, err := layout.VBox(image)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := layout.HBox(panel, panel)
	if err != nil {
		t.Fatal(err)
	}
	info, ok, err := BoxImage(image)
	if err != nil || !ok {
		t.Fatal("missing image identity", err)
	}
	for _, tc := range []struct {
		name  string
		input string
		box   layout.Box
		path  []int
	}{
		{"within one host", `<section></section>`, duplicate, []int{1, 0}},
		{"across hosts", `<div></div><section></section>`, panel, []int{0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var host SourceRef
			opts := LoadOptions{SourceName: "report.html", ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
				switch src.Name {
				case "div":
					return image, true, nil
				case "section":
					host = src.Source
					return tc.box, true, nil
				}
				return layout.Box{}, false, nil
			}}
			doc, err := Load(strings.NewReader(tc.input), opts)
			checkBoxLoadFailure(t, doc, err, host, "box.interior", ErrOverlappingContent)
			var conflict *CoverageError
			if !errors.As(err, &conflict) || conflict.Source != info.Source || !slices.Equal(conflict.Path, tc.path) {
				t.Fatalf("expected image conflict at placement %v, got %v", tc.path, conflict)
			}
			// A failed load must not reserve the image for future loads.
			loaded(t, `<div></div>`, opts)
		})
	}
}

func TestResolveBoxParagraphClaims(t *testing.T) {
	// Fit the paragraph alone so only its text ranges and completion are
	// claimed. A repeated CSS opening edge would mask a range conflict.
	source := loaded(t, `<p>AB</p>`, LoadOptions{})
	p, session := prepared(t, source, &mockPreparer{})
	g := p.Groups()[0]
	start, err := p.ParagraphChild(g.Owner, FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFitterFrom(p, session, start)
	if err != nil {
		t.Fatal(err)
	}
	fit := func(from FitContinuation, height float32, want string) (layout.Box, FitContinuation) {
		t.Helper()
		req := FitRequest{Width: 100, Height: height, Continuation: from}
		choice := selectedFit(t, p, session, f, req, neutralFitter{})[0]
		paragraphs := choice.Fragment().Paragraphs()
		if len(paragraphs) != 1 || string(paragraphs[0].Output.(*neutralFitPayload).text) != want {
			t.Fatalf("expected a selection of %q, got %+v", want, paragraphs)
		}
		box, err := choice.Box()
		if err != nil {
			t.Fatal(err)
		}
		return box, choice.Continuation()
	}
	prefix, rest := fit(start, 10, "A")
	suffix, _ := fit(rest, 10, "B")
	whole, _ := fit(start, 20, "AB")
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}

	const input = `<div></div><section></section>`
	var host SourceRef
	second := whole
	opts := LoadOptions{SourceName: "report.html", ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
		switch src.Name {
		case "div":
			return prefix, true, nil
		case "section":
			host = src.Source
			return second, true, nil
		}
		return layout.Box{}, false, nil
	}}
	doc, err := Load(strings.NewReader(input), opts)
	checkBoxLoadFailure(t, doc, err, host, "box.interior", ErrOverlappingContent)
	var conflict *CoverageError
	if !errors.As(err, &conflict) || conflict.Source != g.Group.SourceIdentity() {
		t.Fatal("expected overlap on the original paragraph", err)
	}
	// The same two hosts can consume adjacent ranges of that paragraph.
	second = suffix
	loaded(t, input, opts)
}

func TestResolveBoxAdmission(t *testing.T) {
	fixed, err := layout.EmptyBox(40, 20)
	if err != nil {
		t.Fatal(err)
	}
	stack, err := layout.VBox(fixed, fixed)
	if err != nil {
		t.Fatal(err)
	}
	split, err := layout.WithVerticalBreaks(stack)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := layout.NewRetainedBox(layout.CompositionSpec{}, layout.BoxAttachment{Payload: &neutralFitPayload{}})
	if err != nil {
		t.Fatal(err)
	}
	image, err := NewImageBox(ImageSpec{Name: "chart", Width: 40, Height: 20, Output: &neutralFitPayload{}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := image.Attachment()
	if err != nil {
		t.Fatal(err)
	}
	a.Allocations = nil
	resized, err := layout.NewRetainedBox(layout.CompositionSpec{Width: 40, Height: 1}, a)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, input string
		box         layout.Box
		code        string
		cause       error
	}{
		{"inline", `<div style="display:inline"></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"inline block", `<div style="display:inline-block"></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"markerless list item", `<div style="display:list-item;list-style:none"></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"inline ancestor", `<span><div></div></span>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"atomic ancestor", `<section style="display:inline-block"><div></div></section>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"marked ancestor", `<ul><li><div></div></li></ul>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"table ancestor", `<table><thead><tr><th style="vertical-align:top"><div></div></th></tr></thead></table>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"text", `<div>A</div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"collapsible whitespace", `<div> </div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"empty child", `<div><span></span></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"suppressed child", `<div><span style="display:none"></span></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"routed child", `<div><aside style="flow-into:notes">Note</aside></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"invalid box", `<div></div>`, layout.Box{}, "box.interior", layout.ErrInvalidBox},
		{"declared cuts", `<div></div>`, split, "box.interior", layout.ErrUnsupportedCapability},
		{"foreign attachment", `<div></div>`, foreign, "box.interior", ErrUnsupportedBox},
		{"resized image", `<div></div>`, resized, "box.interior", ErrUnsupportedBox},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var host SourceRef
			d, err := Load(strings.NewReader(tc.input), LoadOptions{SourceName: "report.html", ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
				if src.Name != "div" {
					return layout.Box{}, false, nil
				}
				host = src.Source
				return tc.box, true, nil
			}})
			checkBoxLoadFailure(t, d, err, host, tc.code, tc.cause)
			if tc.code == "box.host" {
				d, err = Load(strings.NewReader(tc.input), LoadOptions{SourceName: "report.html", ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
					if src.Name != "div" {
						return ContainerDeclaration{}, false, nil
					}
					host = src.Source
					return warningDeclaration(t), true, nil
				}})
				checkBoxLoadFailure(t, d, err, host, tc.code, tc.cause)
				d, err = Load(strings.NewReader(tc.input), LoadOptions{SourceName: "report.html", ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
					if src.Name != "div" {
						return Structure{}, false, nil
					}
					host = src.Source
					return structuredWarning(t), true, nil
				}})
				checkBoxLoadFailure(t, d, err, host, tc.code, tc.cause)
			}
		})
	}
}
