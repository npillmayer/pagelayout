package content

import (
	"errors"
	"image/color"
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
	with := loaded(t, input, LoadOptions{ResolveBox: func(SourceInfo) (layout.Box, bool, error) {
		return layout.Box{}, false, nil
	}})
	// An ordinary empty block still owns an empty anonymous inline group.
	for _, d := range []*Document{without, with} {
		g := checkGroups(t, d, d.Residual().Tree, "ordinary")[0]
		if info, _ := g.Owner.Info(); info.Kind != layout.BoxBlock || g.Owner.node().Custom.Valid() {
			t.Fatalf("unexpected ordinary block %+v", info)
		}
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
	// A second host cannot consume the same image through a different
	// assembly. The failure must not reserve the image for future loads.
	var second SourceRef
	opts := LoadOptions{ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
		switch src.Name {
		case "div":
			return image, true, nil
		case "section":
			second = src.Source
			return panel, true, nil
		}
		return layout.Box{}, false, nil
	}}
	d, err := Load(strings.NewReader(`<div></div><section></section>`), opts)
	var diag Diagnostic
	var conflict *CoverageError
	if d != nil || !errors.As(err, &diag) || diag.Source != second ||
		!errors.As(err, &conflict) || !errors.Is(err, ErrOverlappingContent) {
		t.Fatalf("expected conflicting claims at the second host, got %v, %v", d, err)
	}
	loaded(t, `<section></section>`, opts)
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
	for _, tc := range []struct {
		name, input string
		box         layout.Box
		code        string
		cause       error
	}{
		{"inline", `<div style="display:inline"></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"atomic ancestor", `<section style="display:inline-block"><div></div></section>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"text", `<div>A</div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"suppressed child", `<div><span style="display:none"></span></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"routed child", `<div><aside style="flow-into:notes">Note</aside></div>`, fixed, "box.host", layout.ErrUnsupportedCapability},
		{"invalid box", `<div></div>`, layout.Box{}, "box.interior", layout.ErrInvalidBox},
		{"declared cuts", `<div></div>`, split, "box.interior", layout.ErrUnsupportedCapability},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var host SourceRef
			d, err := Load(strings.NewReader(tc.input), LoadOptions{ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
				if src.Name != "div" {
					return layout.Box{}, false, nil
				}
				host = src.Source
				return tc.box, true, nil
			}})
			var diag Diagnostic
			if d != nil || !errors.As(err, &diag) || !errors.Is(err, tc.cause) ||
				diag.Code != tc.code || diag.Source != host || host.NodeID == 0 {
				t.Fatalf("expected rejection at %+v, got %v, %v", host, d, err)
			}
		})
	}
}
