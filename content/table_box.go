package content

import (
	"errors"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// ErrUnsupportedRepetition indicates a header with source effects that cannot repeat.
var ErrUnsupportedRepetition = errors.New("unsupported header presentation repetition")

type retainedTable struct {
	geometry     layout.TableSnapshot
	header       layout.Box
	rows         []layout.Box
	source, body Box
	style        layout.ComputedStyle
	repeatable   bool
}

// Table exposes immutable, completed native table material. Header and Rows are
// finished subtrees, shared by fragments. Body wrappers imply no grouping.
type Table struct{ data *retainedTable }

// Valid reports whether t describes a completed native table.
func (t Table) Valid() bool { return t.data != nil }

// Header returns the complete header group shared by successive fragments.
func (t Table) Header() layout.Box {
	if !t.Valid() {
		return layout.Box{}
	}
	return t.data.header
}

// Rows returns a copy of the body row handles in source order.
func (t Table) Rows() []layout.Box {
	if !t.Valid() {
		return nil
	}
	return slices.Clone(t.data.rows)
}

// Geometry returns the immutable row, cell and column geometry in CSS pixels.
func (t Table) Geometry() layout.TableSnapshot {
	if !t.Valid() {
		return layout.TableSnapshot{}
	}
	return t.data.geometry
}

// BoxTable inspects a completed native table root, without layout or preparation.
// A plain Box or an enclosing CSS block is not implicitly converted to a table.
func BoxTable(box layout.Box) (Table, error) {
	a, err := box.Attachment()
	if err != nil {
		return Table{}, err
	}
	p, ok := a.Payload.(*finishedBoxPayload)
	if !ok || p == nil || p.table == nil {
		return Table{}, layout.ErrUnsupportedTable
	}
	return Table{p.table}, nil
}

func retainTable(input *FitFragment) (*retainedTable, error) {
	root := input.root.node()
	used := layout.UsedValuesTable{}
	geometry := layout.LayoutGeometryTable{}
	for b, u := range input.used {
		used[b.id] = u
	}
	for b, g := range input.geometry {
		geometry[b.id] = g
	}
	shape, err := layout.SnapshotTable(root, used, geometry)
	if err != nil {
		return nil, err
	}
	return retainTableParts(input, shape)
}

func retainTableParts(input *FitFragment, shape layout.TableSnapshot) (*retainedTable, error) {
	source := input.root
	d := sourceDetacher{owners: map[*snapshot]*snapshot{}}
	info, _ := source.Info()
	out := &retainedTable{geometry: shape, source: d.retain(source), style: cloneComputedStyle(info.Constraints), repeatable: true}
	header := Box{source.owner, source.tree, shape.HeaderGroup()}
	var err error
	out.header, err = retainedTablePart(input, header)
	if err != nil {
		return nil, err
	}
	for _, row := range shape.Rows() {
		if row.Header {
			continue
		}
		b, e := retainedTablePart(input, Box{source.owner, source.tree, row.Row})
		if e != nil {
			return nil, e
		}
		out.rows = append(out.rows, b)
	}
	if shape.BodyGroup() != 0 {
		out.body = d.retain(Box{source.owner, source.tree, shape.BodyGroup()})
	}
	// Source effects are checked before detachment, including glyph-free owning
	// anchors. Ordinary links/IDs retain provenance but do not grant ownership.
	headerSource := header.node().NodeID
	for _, event := range source.owner.events {
		if !event.Active || event.Kind == SourceTargetID {
			continue
		}
		for id := event.Source.NodeID; id != 0; id = source.owner.sources[id].Parent {
			if id == headerSource {
				out.repeatable = false
				break
			}
		}
	}
	return out, nil
}

func retainedTablePart(input *FitFragment, root Box) (layout.Box, error) {
	selected, ok := input.Selected(root)
	if !ok {
		return layout.Box{}, ErrPreparationProtocol
	}
	included := map[Box]bool{}
	var visit func(SelectedBox)
	visit = func(n SelectedBox) {
		included[n.Box()] = true
		for _, c := range n.Children() {
			visit(c)
		}
	}
	visit(selected)
	g := input.geometry[root]
	w, h := g.Frame.W, g.Frame.H
	f := &FitFragment{root: root, extent: layout.InlineExtent{W: w, H: h}, allocationBounds: layout.Rect{W: w, H: h}, contentBounds: layout.Rect{W: w, H: h}, geometry: map[Box]layout.LayoutGeometry{}, used: map[Box]layout.UsedValues{}}
	byID := map[layout.BoxID]layout.LayoutGeometry{}
	for b := range included {
		if v, ok := input.geometry[b]; ok {
			if b == root {
				v.Content.X -= v.Frame.X
				v.Content.Y -= v.Frame.Y
				v.Frame.X = 0
				v.Frame.Y = 0
				v.RelativeTo = 0
			}
			f.geometry[b] = v
			byID[b.id] = v
		}
		if u, ok := input.used[b]; ok {
			f.used[b] = u
		}
	}
	for _, c := range input.containers {
		if included[c.Box] {
			c.Geometry = f.geometry[c.Box]
			f.containers = append(f.containers, c)
		}
	}
	for _, p := range input.paragraphs {
		if included[p.Group] {
			p.X, p.Y = 0, 0
			for id := p.Owner.id; id != 0; {
				v, ok := byID[id]
				if !ok {
					return layout.Box{}, ErrPreparationProtocol
				}
				p.X += v.Content.X
				p.Y += v.Content.Y
				id = v.RelativeTo
			}
			f.paragraphs = append(f.paragraphs, p)
		}
	}
	detached, attachment, claims, err := detachFragment(f)
	if err != nil {
		return layout.Box{}, err
	}
	attachment.Payload = &finishedBoxPayload{fragment: detached, claims: claims}
	return layout.NewRetainedBox(layout.CompositionSpec{Width: w, Height: h}, attachment)
}

// TableBreakSpec explicitly declares grouping and a client fragmenter capability.
// Groups lists consecutive data-row counts; empty means one row per group.
// It never refers to incidental thead/tbody wrappers or guessed continuations.
type TableBreakSpec struct {
	Capability layout.Capability
	Groups     []int
}
type headerPermission struct{ sequence layout.SequenceIdentity }

// NewTableBlock admits one finished native table for repeated-header splitting.
// Column/cell layout stays fixed. The header subtree is shared, with a checked
// sequence-qualified presentation permission; owning events are unsupported.
// Native table identity/paint remain intact; CSS coordinates the outer wrapper.
func NewTableBlock(box layout.Box, spec TableBreakSpec) (Block, error) {
	if !spec.Capability.Valid() {
		return Block{}, layout.ErrInvalidCapability
	}
	if err := ValidateBox(box); err != nil {
		return Block{}, err
	}
	table, err := BoxTable(box)
	if err != nil {
		return Block{}, err
	}
	t := table.data
	if !t.repeatable {
		return Block{}, ErrUnsupportedRepetition
	}
	if len(t.rows) == 0 {
		return Block{}, layout.ErrUnsupportedTable
	}
	var cuts []int
	total := 0
	for _, n := range spec.Groups {
		if n <= 0 || n > len(t.rows)-total {
			return Block{}, layout.ErrFitProtocol
		}
		total += n
		cuts = append(cuts, total)
	}
	if len(spec.Groups) > 0 && total != len(t.rows) {
		return Block{}, layout.ErrFitProtocol
	}
	permit := &headerPermission{}
	hi, _ := t.header.Info()
	prefix, err := layout.NewRetainedBox(layout.CompositionSpec{Width: hi.Width, Height: hi.Height, Children: []layout.Placement{{Box: t.header}}}, layout.BoxAttachment{Payload: &finishedBoxPayload{header: permit}})
	if err != nil {
		return Block{}, err
	}
	sx, sy := t.geometry.Spacing()
	interior, err := layout.NewFragmentSequence(layout.FragmentSequenceSpec{Tracks: t.geometry.Columns(), Capability: spec.Capability, Prefix: prefix, Units: t.rows, Cuts: cuts, Width: t.geometry.Width(), InsetX: sx, SpacingY: sy})
	if err != nil {
		return Block{}, err
	}
	permit.sequence = interior.Sequence().Identity() // construction-only, before publication
	fixed, err := layout.FixedBlock(interior)
	if err != nil {
		return Block{}, err
	}
	style := cloneComputedStyle(t.style)
	style.Table = nil
	style.Width = layout.Length{Kind: layout.LenPx, Value: t.geometry.Width()}
	b, err := NewBlock(BlockSpec{Content: fixed, Style: style})
	if err != nil {
		return Block{}, err
	}
	data := *b.data
	data.source = t.source
	data.tableBody = t.body
	return Block{&data}, nil
}
