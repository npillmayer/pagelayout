package content

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Exercise the native protocol without a facade or a second preparation.
// Generated hosts, if any, have a separate ContainerExecutor.
type nativeColumns struct {
	layout.ContainerExecutor
	inputs map[layout.Capability][]PreparedInput

	measured, composed []float32
	keys               []layout.Capability
	measure            ChildMeasurements
	layouts            ChildLayouts
}

func (e *nativeColumns) bind(t *testing.T, p *PreparedSnapshot, host PreparedInput) PreparedInterior {
	t.Helper()
	if e.inputs == nil {
		e.inputs = make(map[layout.Capability][]PreparedInput)
	}
	key := arrangementKey(t)
	e.inputs[key] = interiorChildren(t, p, host.Root())
	return bindTestArrangement(t, host, key)
}

func (e *nativeColumns) MeasureArrangement(ctx context.Context, key layout.Capability, req layout.ContainerRequest, v ChildMeasurements) (layout.IntrinsicWidths, error) {
	e.measure = v
	e.measured = append(e.measured, req.Width)
	if err := v.Check(key, e.inputs[key]...); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	var w layout.IntrinsicWidths
	for i := range e.inputs[key] {
		child, err := v.Measure(ctx, i, req.Width)
		if err != nil {
			return layout.IntrinsicWidths{}, err
		}
		w.MinContent = max(w.MinContent, child.MinContent)
		w.MaxContent = max(w.MaxContent, child.MaxContent)
	}
	return layout.IntrinsicWidths{MinContent: 2*w.MinContent + 12, MaxContent: 2*w.MaxContent + 12}, nil
}

func (e *nativeColumns) ComposeArrangement(ctx context.Context, key layout.Capability, req layout.ContainerRequest, v ChildLayouts) (layout.Box, error) {
	e.layouts = v
	e.composed = append(e.composed, req.Width)
	e.keys = append(e.keys, key)
	if err := v.Check(key, e.inputs[key]...); err != nil {
		return layout.Box{}, err
	}
	track := (req.Width - 12) / 2
	var columns [2]layout.Box
	for i := range columns {
		child, err := v.Layout(ctx, i, track, 0)
		if err != nil {
			return layout.Box{}, err
		}
		// Track allocation stays fixed even for overflowing children.
		info, _ := child.Info()
		columns[i], err = layout.Compose(layout.CompositionSpec{Width: track, Height: info.Height, Children: []layout.Placement{{Box: child}}})
		if err != nil {
			return layout.Box{}, err
		}
	}
	gap, err := layout.EmptyBox(12, 0)
	if err != nil {
		return layout.Box{}, err
	}
	return layout.HBox(columns[0], gap, columns[1])
}

const columnBody = "<div><p>L</p></div><div><p>RR</p></div>"
const columnHost = "<article>" + columnBody + "</article>"

type columnProgram struct {
	p    *PreparedSnapshot
	s    *PreparationSession
	f    *Fitter
	exec *nativeColumns
	in   PreparedInterior
}

func newColumnProgram(t *testing.T, story string, index int) columnProgram {
	t.Helper()
	d := loaded(t, "<style>body,p{margin:0;hyphens:none}</style><body>"+story+"</body>", LoadOptions{SourceName: "columns.html"})
	p, s := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	e := &nativeColumns{}
	in := e.bind(t, p, interiorChildren(t, p, root)[index])
	f, err := NewFitterWithInteriors(p, s, root, in)
	if err != nil {
		t.Fatal(err)
	}
	return columnProgram{p, s, f, e, in}
}

func (x columnProgram) fit(t *testing.T, req FitRequest) []FitAlternative {
	t.Helper()
	req.Containers = x.exec
	return selectedFit(t, x.p, x.s, x.f, req, neutralFitter{})
}

// Use a different program on the same live pair. Both original paragraphs
// must still be ordinary vertical siblings, even after a failed callback.
func (x columnProgram) ordinary(t *testing.T) {
	t.Helper()
	f, err := NewFitter(x.p, x.s, x.f.Root())
	if err != nil {
		t.Fatal(err)
	}
	all := selectedFit(t, x.p, x.s, f, FitRequest{Width: 412, Complete: true}, neutralFitter{})
	c, ok := all[0].Fragment().Selected(x.in.host)
	doc := x.p.Document()
	authored := doc.Groups(doc.Residual().Tree)
	if !ok || c.Interior().Valid() || len(c.Children()) != 2 || len(all[0].Fragment().Paragraphs()) != len(authored) {
		t.Fatal("ordinary source changed")
	}
	blocks := c.Children()
	left, _ := blocks[0].Container()
	right, _ := blocks[1].Container()
	if right.Geometry.Frame.X != left.Geometry.Frame.X || right.Geometry.Frame.Y != left.Geometry.Frame.Y+left.Geometry.Frame.H {
		t.Fatal("ordinary siblings no longer stack")
	}
	if *x.f.relay != (fitRelay{fitter: x.f}) {
		t.Fatal("relay retained execution state")
	}
}

func TestArrangementFit(t *testing.T) {
	for _, tc := range []struct {
		name, host string
		edge       float32
	}{
		{"plain", columnHost, 0},
		{"decorated", `<article style="padding:5px;border:1px solid black;background-color:#fff6df">` + columnBody + "</article>", 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newColumnProgram(t, tc.host, 0)
			host, exec := x.in.host, x.exec
			original, _ := host.Info()
			leaf := x.f.id.bound.hosts[host]
			if original.Kind != layout.BoxBlock || host.node().Custom.Valid() || leaf == host.node() ||
				leaf.Box != layout.BoxCustom || !leaf.EstablishesBFC || leaf.FC != layout.FCBlock || len(leaf.Children) != 0 ||
				leaf.BoxID != host.id || leaf.NodeID != host.node().NodeID || leaf.Style != host.node().Style ||
				leaf.Custom != x.in.arrangement.block || len(x.f.groups) != 0 {
				t.Fatal("expected a private formatted leaf at the original host")
			}
			// A measurement-only backend suffices. CSS passes the containing
			// width for measurement and the content width for composition.
			m := struct{ GroupMeasurer }{neutralFitter{}}
			width := 412 + 2*tc.edge
			w, err := x.f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: width, Containers: exec}, m)
			want := layout.IntrinsicWidths{MinContent: 14 + 2*tc.edge, MaxContent: 52 + 2*tc.edge}
			if err != nil || w != want || !slices.Equal(exec.measured, []float32{width}) || len(exec.composed) != 0 {
				t.Fatalf("measurement %+v, want %+v (%v): %v", w, want, exec.measured, err)
			}
			if _, ok := exec.measure.(ChildLayouts); ok || !errors.Is(exec.measure.Check(x.in.arrangement.block.Capability()), ErrExpiredChildAccess) {
				t.Fatal("measurement retained access or allowed layout")
			}
			x.ordinary(t)
			var rows []layout.Box
			for _, inner := range []float32{412, 272, 412} {
				all := x.fit(t, FitRequest{Width: inner + 2*tc.edge, Complete: true})
				if len(all) != 1 || !all[0].Progress() || !all[0].Complete() {
					t.Fatal("expected one complete result")
				}
				frag := all[0].Fragment()
				selected, ok := frag.Selected(host)
				c, has := selected.Container()
				row := selected.Interior()
				info, valid := row.Info()
				if !ok || !has || !c.First || !c.Last || c.Box != host || c.Paint != original.Paint ||
					!valid || info.Width != inner || info.Height != 20 || c.Geometry.Content != (layout.Rect{X: tc.edge, Y: tc.edge, W: inner, H: 20}) ||
					c.Geometry.Frame != (layout.Rect{W: inner + 2*tc.edge, H: 20 + 2*tc.edge}) || len(selected.Children()) != 0 ||
					len(frag.Paragraphs()) != 0 || len(frag.interiors) != 1 || len(layout.SplitCuts(row)) != 1 {
					t.Fatalf("incorrect selected host at %g: %+v, %+v", inner, c, info)
				}
				if tc.edge > 0 && (c.Paint.Background.A == 0 || c.Edges.Padding.Left != 5 || c.Edges.Border.Left != 1) {
					t.Fatal("lost host decoration")
				}
				children := row.Children()
				if len(children) != 3 || children[2].X != (inner+12)/2 || children[2].Y != 0 {
					t.Fatal("lost track positions")
				}
				for i, slot := range x.in.arrangement.children {
					child := children[i*2].Box.Children()[0].Box
					part, err := BoxFragment(child)
					if err != nil || part.Root().SourceIdentity() != slot.root.SourceIdentity() || part.Root().node() != nil || len(part.Paragraphs()) != 1 ||
						part.Paragraphs()[0].Group.SourceIdentity() != x.p.Groups()[i].Group.SourceIdentity() {
						t.Fatalf("lost original child %d", i)
					}
				}
				rows = append(rows, row)
			}
			if !slices.Equal(exec.composed, []float32{412, 272, 412}) || rows[0] == rows[2] || rows[0].Children()[2].X != 212 {
				t.Fatal("stale or changed composition", exec.composed)
			}
			if _, err := exec.layouts.Layout(t.Context(), 0, 200, 0); !errors.Is(err, ErrExpiredChildAccess) {
				t.Fatal("layout access escaped", err)
			}
			// The mock lays out L in 10 px and RR in 20 px. No prefix
			// containing only L is legal, even one step below the full row.
			height := 20 + 2*tc.edge
			for _, h := range []float32{0, math.Nextafter32(height, 0), height} {
				all := x.fit(t, FitRequest{Width: width, Height: h, IncludeEmpty: true})
				empty := all[len(all)-1]
				if empty.Progress() || empty.Complete() || empty.Fragment().SelectedRoot().Valid() || len(empty.Fragment().interiors) != 0 {
					t.Fatal("nonprogress selected a row")
				}
				if h < height && len(all) != 1 || h == height && (len(all) != 2 || !all[0].Complete()) {
					t.Fatalf("at height %g got %d choices", h, len(all))
				}
			}
			x.ordinary(t)
		})
	}
}

func TestArrangementSelection(t *testing.T) {
	x := newColumnProgram(t, "<p>A</p>"+columnHost+"<p>B</p>", 1)
	root, host := x.f.Root(), x.in.host
	key := x.in.arrangement.block.Capability()
	for _, child := range x.in.arrangement.children {
		if _, ok := x.f.boxes[child.root.id]; ok {
			t.Fatal("indexed the child twice")
		}
		if _, err := x.f.Boundary(child.root, layout.BoundaryAfter); err == nil {
			t.Fatal("accepted a stop between columns")
		}
	}

	// A fits, but not A plus the wide row. C remains wholly pending.
	first := x.fit(t, FitRequest{Width: 412, Height: math.Nextafter32(30, 0)})
	if len(first) != 1 || first[0].Complete() || first[0].End().Info().Next != host ||
		len(first[0].Fragment().Paragraphs()) != 1 || len(first[0].Fragment().interiors) != 0 ||
		!slices.Equal(x.exec.composed, []float32{412}) {
		t.Fatal("expected only A and a rejected wide trial")
	}
	from := first[0].Continuation()
	pending, err := x.p.Children(root, from)
	if err != nil || len(pending) != 2 || pending[0] != (ChildInfo{Box: host, Ordinal: 1}) {
		t.Fatal("unexpected pending children", pending, err)
	}
	scope, err := x.p.BlockChild(root, from, host)
	if err != nil {
		t.Fatal(err)
	}
	if children, err := x.p.Children(host, scope); err != nil || len(children) != 0 {
		t.Fatal("projected leaf exposes a second path to its children", children, err)
	}
	if _, err := x.p.BlockChild(host, scope, x.in.arrangement.children[0].root); !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("projected an arranged child as an ordinary block", err)
	}
	if children, err := x.p.Children(host, FitContinuation{}); err != nil || len(children) != 2 {
		t.Fatal("lost original source children", err)
	}

	// Rebind both programs to a new executor. Neither checkpoint owns
	// the previous callback, its child access, or any of its alternatives.
	fresh := &nativeColumns{inputs: x.exec.inputs}
	projected, err := NewFitterFrom(x.p, x.s, scope)
	if err != nil {
		t.Fatal(err)
	}
	w, err := projected.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 272, Continuation: scope, Containers: fresh}, neutralFitter{})
	if err != nil || w.MaxContent != 52 || !slices.Equal(fresh.measured, []float32{272}) {
		t.Fatal("projected host lost its measurement callback", w, err)
	}
	one := selectedFit(t, x.p, x.s, projected, FitRequest{Width: 272, Height: 20, Continuation: scope, Containers: fresh}, neutralFitter{})
	if len(one) != 1 || !one[0].Complete() || one[0].Fragment().Root() != host || !one[0].Fragment().SelectedRoot().Interior().Valid() {
		t.Fatal("projected host lost its arrangement")
	}
	resumed, err := NewFitterFrom(x.p, x.s, from)
	if err != nil {
		t.Fatal(err)
	}
	second := selectedFit(t, x.p, x.s, resumed, FitRequest{Width: 272, Height: 30, Continuation: from, Containers: fresh}, neutralFitter{})
	if len(second) != 2 || !second[0].Complete() || second[1].Complete() || len(second[1].Fragment().Paragraphs()) != 0 ||
		!slices.Equal(fresh.keys, []layout.Capability{key, key}) || !slices.Equal(fresh.composed, []float32{272, 272}) || len(x.exec.composed) != 1 {
		t.Fatal("expected C+B and C at the new width", fresh.composed)
	}
	rest := second[0].Fragment()
	row, ok := rest.Selected(host)
	paras := rest.Paragraphs()
	if !ok || row.Interior().Children()[2].X != 142 || len(paras) != 1 || paras[0].Group != x.p.Groups()[3].Group || paras[0].Y != 20 {
		t.Fatal("expected only B in the parent paragraph list")
	}
	// A stop after C consumes the entire row. B needs no executor.
	stop, err := resumed.Boundary(host, layout.BoundaryAfter)
	if err != nil {
		t.Fatal(err)
	}
	only := selectedFit(t, x.p, x.s, resumed, FitRequest{Width: 272, Height: 30, Continuation: from, Stop: stop, Containers: fresh}, neutralFitter{})
	if len(only) != 1 || !only[0].StopReached() || only[0].Complete() || len(only[0].Fragment().interiors) != 1 {
		t.Fatal("stop after C lost its selection")
	}
	w, err = resumed.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 412, Continuation: only[0].Continuation()}, neutralFitter{})
	if err != nil || w.MaxContent != 20 {
		t.Fatal("measurement revisited the consumed host", w, err)
	}
	last := selectedFit(t, x.p, x.s, resumed, FitRequest{Width: 412, Height: 10, Continuation: only[0].Continuation()}, neutralFitter{})
	if len(last) != 1 || !last[0].Complete() || len(last[0].Fragment().interiors) != 0 || last[0].Fragment().Paragraphs()[0].Group != paras[0].Group {
		t.Fatal("resumption repeated the row")
	}
	x.ordinary(t)
	if err := x.s.Close(); err != nil {
		t.Fatal(err)
	}

	// The frozen parent has one wrapper and no second copy of either
	// child. Claims inside its interior still conflict with direct reuse.
	box, err := second[0].Box()
	if err != nil || ValidateBox(box) != nil {
		t.Fatal("failed to detach", err)
	}
	detached, err := BoxFragment(box)
	if err != nil {
		t.Fatal(err)
	}
	children := detached.SelectedRoot().Children()
	if len(children) != 2 || children[0].Box().SourceIdentity() != host.SourceIdentity() || children[0].Box().node() != nil ||
		children[0].Interior() != row.Interior() || len(children[0].Children()) != 0 || len(detached.Paragraphs()) != 1 {
		t.Fatal("detachment changed selected topology")
	}
	for i, slot := range x.in.arrangement.children {
		child := row.Interior().Children()[i*2].Box.Children()[0].Box
		both, err := layout.VBox(box, child)
		if err != nil {
			t.Fatal(err)
		}
		var conflict *CoverageError
		if err := ValidateBox(both); !errors.As(err, &conflict) || conflict.Source != slot.root.SourceIdentity() {
			t.Fatalf("child %d lost its original claims: %v", i, err)
		}
	}
}

func TestArrangementFitMixedHosts(t *testing.T) {
	// Equal-looking siblings, an ordinary sequence, a generated heading
	// and a load-time container all share the main program.
	arg, session := generatedFixture(t)
	generated, err := NewContainerDeclaration(arrangementKey(t), arg)
	if err != nil {
		t.Fatal(err)
	}
	panel, _ := trialParagraph(t, arg, session, 412, 20)
	story := `<style>body,p{margin:0;hyphens:none}</style><body>` + columnHost +
		`<section id="warning"><p>P</p></section><div><p>S</p></div><aside></aside>` + columnHost + "</body>"
	d := loaded(t, story, LoadOptions{ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
		return generated, src.Name == "aside", nil
	}})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", "H"))
	root := d.Residual().Root
	hosts := interiorChildren(t, p, root)
	e := &nativeColumns{ContainerExecutor: uncheckedExecutor{output: panel}}
	first, last := e.bind(t, p, hosts[0]), e.bind(t, p, hosts[4])
	prefix := bindTestPrefix(t, p, hosts[1], layout.ParagraphKeep{Start: 0, End: 2})
	sequence := bindTestInterior(t, p, hosts[2])
	f, err := NewFitterWithInteriors(p, s, root, last, sequence, prefix, first)
	if err != nil {
		t.Fatal(err)
	}
	full := selectedFit(t, p, s, f, FitRequest{Containers: e, Width: 412, Complete: true}, neutralFitter{})[0].Fragment()
	children := full.SelectedRoot().Children()
	if len(children) != 5 || len(full.Paragraphs()) != 3 || !slices.Equal(e.keys, []layout.Capability{first.arrangement.block.Capability(), last.arrangement.block.Capability()}) ||
		!children[0].Interior().Valid() || !children[4].Interior().Valid() || children[3].Interior() != panel ||
		children[1].Children()[0].Box() != prefix.prefix || len(children[2].Children()) != 1 {
		t.Fatal("mixed program changed document order or formatter dispatch")
	}
	for i, child := range children {
		if child.Box() != hosts[i].Root() {
			t.Fatal("wrong original host at", i)
		}
	}
}

func TestArrangementFitEmptyRange(t *testing.T) {
	x := newColumnProgram(t, "<p></p><article><p></p><p></p></article><p></p>", 1)
	root, host := x.f.Root(), x.in.host
	start, end := x.p.Document().TreeBounds(root.tree)
	open := root.owner.logical(root.tree, x.f.before[host], SourceRef{})
	closeHost := root.owner.logical(root.tree, x.f.after[host], SourceRef{})
	inside := root.owner.logical(root.tree, x.f.before[x.in.arrangement.children[1].root], SourceRef{})
	if !x.p.EmptyRange(root, start, end) || !x.f.EmptyRange(x.p, start, open) || !x.f.EmptyRange(x.p, closeHost, end) ||
		x.f.EmptyRange(x.p, start, end) || x.f.EmptyRange(x.p, open, inside) || x.f.EmptyRange(x.p, inside, closeHost) {
		t.Fatal("only ranges intersecting the arrangement should need a fit")
	}
	all := x.fit(t, FitRequest{Width: 412, Height: 0})
	if !all[0].Progress() || !all[0].Complete() || len(all[0].Fragment().interiors) != 1 {
		t.Fatal("the zero-height row must still consume its host")
	}
}
