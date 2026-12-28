package content

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestHostPathSharedAncestors(t *testing.T) {
	// Text before the first article produces an anonymous sibling. Neither
	// the routed aside nor the suppressed block occupies a normalized slot.
	const html = `<body>
 <div id="direct"><p>X</p></div>
 <main id="main">Intro
   <article id="first" style="padding:7px;border:1px solid red">
     <p>Before</p>
     <aside id="notes" style="flow-into:notes"><p>Notes</p></aside>
     <div style="display:none">Hidden</div>
     <section id="a"><p>X</p></section>
     <section id="b"><p>X</p></section>
   </article>
   <div id="second"><div id="c"><p>X</p></div></div>
   <div id="one"></div>
 </main></body>`
	d := loaded(t, html, LoadOptions{SourceName: "article.html"})
	root := d.Residual().Root
	before := cloneTrialTree(root.node())
	groups := d.Groups(root.tree)
	cases := []struct {
		name     string
		ordinals []int
	}{
		{"direct", []int{0}},
		{"one", []int{1, 3}},
		{"a", []int{1, 1, 1}},
		{"b", []int{1, 1, 2}},
		{"c", []int{1, 2, 0}},
	}
	for range 2 {
		paths := d.newHostPaths(StagePreflight)
		found := make(map[string]*hostPath)
		for _, tc := range cases {
			ref := materialSource(t, d, tc.name).Source
			path, err := paths.forSource(d.SourceID(), ref)
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			found[tc.name] = path
			if path.box.node().NodeID != ref.NodeID {
				t.Fatalf("wrong source for %s", tc.name)
			}
			// Check both the recorded ordinal and the original node at every step.
			p := path
			for _, ordinal := range slices.Backward(tc.ordinals) {
				if p.parent == nil || p.ordinal != ordinal || p.parent.box.node().Children[ordinal] != p.box.node() {
					t.Fatalf("%s: invalid path step at slot %d: %+v", tc.name, ordinal, p)
				}
				p = p.parent
			}
			if p.parent != nil || p.ordinal != -1 || p.box != root {
				t.Fatalf("%s: wrong path root", tc.name)
			}
			if again, err := paths.forBox(path.box); err != nil || again != path {
				t.Fatalf("%s: repeated resolution: %v", tc.name, err)
			}
		}
		a, b, c := found["a"], found["b"], found["c"]
		if a == b || a.parent != b.parent || a.parent == c.parent || a.parent.parent != c.parent.parent {
			t.Fatal("expected distinct siblings and shared ancestor paths")
		}
		// Only the body, main and two section containers were inspected as parents.
		if len(paths.slots) != 4 {
			t.Fatalf("indexed %d parents, want 4", len(paths.slots))
		}
		slices.Reverse(cases)
	}
	if !reflect.DeepEqual(before, root.node()) || !reflect.DeepEqual(groups, d.Groups(root.tree)) {
		t.Fatal("path lookup changed the document")
	}
}

func TestHostPathDeep(t *testing.T) {
	const depth = 96
	d := loaded(t, "<body>"+strings.Repeat("<div>", depth)+`<section id="w"><p>A</p></section>`+strings.Repeat("</div>", depth), LoadOptions{})
	p, err := d.newHostPaths(StageAccess).forSource(d.SourceID(), materialSource(t, d, "w").Source)
	if err != nil {
		t.Fatal(err)
	}
	var edges int
	for p.parent != nil {
		edges++
		p = p.parent
	}
	if edges != depth+1 || p.box != d.Residual().Root {
		t.Fatalf("got %d edges to %v", edges, p.box)
	}
}

func checkHostPathFailure(t *testing.T, path *hostPath, err, cause error, stage PreparationStage) *PreparationError {
	t.Helper()
	var detail *PreparationError
	if path != nil || !errors.Is(err, cause) || !errors.As(err, &detail) || detail.Stage != stage {
		t.Fatalf("path %v, error %v, want no path and %v during %s", path, err, cause, stage)
	}
	return detail
}

func TestHostPathIdentity(t *testing.T) {
	const html = `<body><main><section id="w"><p>A</p></section></main>
 <aside style="flow-into:notes"><p>Notes</p></aside></body>`
	d := loaded(t, html, LoadOptions{})
	foreign := loaded(t, html, LoadOptions{})
	paths := d.newHostPaths(StageAccess)
	ref := materialSource(t, d, "w").Source
	// Warm the index before trying the same numeric IDs from a second load.
	good, err := paths.forSource(d.SourceID(), ref)
	if err != nil {
		t.Fatal(err)
	}
	forged := ref
	forged.Path += "/p"
	for _, tc := range []struct {
		document SourceID
		source   SourceRef
	}{
		{SourceID{}, ref}, {foreign.SourceID(), ref}, {d.SourceID(), forged}, {d.SourceID(), SourceRef{}},
	} {
		got, err := paths.forSource(tc.document, tc.source)
		checkHostPathFailure(t, got, err, ErrInvalidPreparation, StageAccess)
	}
	for _, b := range []Box{{}, {foreign.material, good.box.tree, good.box.id}} {
		got, err := paths.forBox(b)
		checkHostPathFailure(t, got, err, ErrInvalidPreparation, StageAccess)
	}
	for _, b := range []Box{d.Residual().Root, d.Branches("notes")[0].Root} {
		got, err := paths.forBox(b)
		checkHostPathFailure(t, got, err, layout.ErrUnsupportedCapability, StageAccess)
	}
	if got, err := paths.forBox(good.box); err != nil || got != good {
		t.Fatalf("valid lookup after failures: %v", err)
	}
}

func TestHostPathExactBox(t *testing.T) {
	d := loaded(t, prefixPanel, LoadOptions{})
	root := d.Residual().Root
	panel := root.node().Children[0]
	original, other := panel.Children[0], panel.Children[1]
	// A second box carrying the same source outside the requested
	// branch cannot use the original occurrence's cached path.
	panel.Children = panel.Children[:1]
	root.node().Children = append(root.node().Children, other)
	other.NodeID = original.NodeID
	paths := d.newHostPaths(StageAccess)
	want := Box{root.owner, root.tree, original.BoxID}
	if path, err := paths.forBox(want); err != nil || path.box != want {
		t.Fatalf("original occurrence: %v, %v", path, err)
	}
	got, err := paths.forBox(Box{root.owner, root.tree, other.BoxID})
	checkHostPathFailure(t, got, err, ErrInvalidPreparation, StageAccess)
}

func TestHostPathUnsupported(t *testing.T) {
	const section = `<section id="w"><p>A</p></section>`
	for _, tc := range []struct{ name, body string }{
		{"inline split", "<span>" + section + "</span>"},
		{"atomic", `<div style="display:inline-block">` + section + "</div>"},
		{"visible marker", `<div style="display:list-item;list-style:disc">` + section + "</div>"},
		{"named flow", `<div style="flow-into:notes">` + section + "</div>"},
		{"hidden", `<div style="display:none">` + section + "</div>"},
		{"suppressed body", `<body style="display:none">` + section + "</body>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, tc.body, LoadOptions{SourceName: "unsupported.html"})
			ref := materialSource(t, d, "w").Source
			got, err := d.newHostPaths(StagePreflight).forSource(d.SourceID(), ref)
			detail := checkHostPathFailure(t, got, err, layout.ErrUnsupportedCapability, StagePreflight)
			if detail.Source.Name != ref.Name || detail.Source.Path == "" || !strings.HasPrefix(ref.Path, detail.Source.Path) {
				t.Fatalf("expected a location along %s, got %+v", ref.Path, detail.Source)
			}
		})
	}
}

func TestHostPathNormalizedMembership(t *testing.T) {
	key, err := layout.NewCapability("custom")
	if err != nil {
		t.Fatal(err)
	}
	custom, err := layout.FormattedBlock(key)
	if err != nil {
		t.Fatal(err)
	}

	// The HTML parentage remains valid in every case. Only the private
	// normalized fixture changes. "m" and "w" identify the failing edge.
	for _, tc := range []struct {
		name, source, slot string
		cause              error
		change             func(root, parent, host *layout.LayoutNode)
	}{
		{"duplicate ancestor", "m", "slot 1", ErrInvalidPreparation, func(r, p, h *layout.LayoutNode) {
			r.Children = append(r.Children, p, p)
		}},
		{"duplicate host", "w", "slot 2", ErrInvalidPreparation, func(r, p, h *layout.LayoutNode) {
			p.Children = append(p.Children, h)
		}},
		{"moved host", "w", "", layout.ErrUnsupportedCapability, func(r, p, h *layout.LayoutNode) {
			p.Children = p.Children[:1]
			r.Children = append(r.Children, h)
		}},
		{"copied occurrence", "w", "slot 1", ErrInvalidPreparation, func(r, p, h *layout.LayoutNode) {
			other := *h
			p.Children[1] = &other
		}},
		{"positioned ancestor", "m", "slot 0", layout.ErrUnsupportedCapability, func(r, p, h *layout.LayoutNode) {
			p.Style.Position = layout.PositionFixed
		}},
		{"replaced ancestor", "m", "slot 0", layout.ErrUnsupportedCapability, func(r, p, h *layout.LayoutNode) {
			p.Replaced = &layout.ReplacedContent{Height: 10}
		}},
		{"table ancestor", "m", "slot 0", layout.ErrUnsupportedCapability, func(r, p, h *layout.LayoutNode) {
			p.Box = layout.BoxTable
		}},
		{"custom ancestor", "m", "slot 0", layout.ErrUnsupportedCapability, func(r, p, h *layout.LayoutNode) {
			p.Custom = custom
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, `<body><main id="m"><p>Before</p><section id="w"><p>A</p></section></main></body>`, LoadOptions{})
			root := d.Residual().Root
			parent := root.node().Children[0]
			tc.change(root.node(), parent, parent.Children[1])
			ref := materialSource(t, d, "w").Source
			got, err := d.newHostPaths(StageFitting).forSource(d.SourceID(), ref)
			detail := checkHostPathFailure(t, got, err, tc.cause, StageFitting)
			owner := root
			if tc.source == "w" {
				owner = Box{root.owner, root.tree, parent.BoxID}
			}
			if detail.Source != materialSource(t, d, tc.source).Source || detail.Owner != owner || !strings.Contains(err.Error(), tc.slot) {
				t.Fatalf("wrong source or normalized slot: %+v", detail)
			}
		})
	}
}

func TestHostPathMalformedSource(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*SourceInfo)
	}{
		{"missing parent", func(s *SourceInfo) { s.Parent = 0 }},
		{"cycle", func(s *SourceInfo) { s.Parent = s.Source.NodeID }},
		{"wrong identity", func(s *SourceInfo) { s.Source.NodeID = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, prefixPanel, LoadOptions{})
			ref := materialSource(t, d, "w").Source
			tc.change(&d.material.sources[materialSource(t, d, "panel").Source.NodeID])
			got, err := d.newHostPaths(StagePreflight).forSource(d.SourceID(), ref)
			checkHostPathFailure(t, got, err, ErrInvalidPreparation, StagePreflight)
		})
	}
}
