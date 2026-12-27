package content

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Each paragraph in this fixture fits in one line. Report exactly the
// authored events from the prepared handle for that line.
type arrangedEvents []GroupEvent

func (e arrangedEvents) Clone() layout.FitPayload   { return slices.Clone(e) }
func (e arrangedEvents) PlacedEvents() []GroupEvent { return slices.Clone(e) }

type arrangedEventLines struct{ sequenceLines }

func (b arrangedEventLines) FitGroup(ctx context.Context, h GroupHandle, r GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.sequenceLines.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		if events := h.(*mockGroupHandle).input.Events; len(events) > 0 {
			a.Output = arrangedEvents(events)
		}
		return yield(a)
	})
}

func twoHeadings(t *testing.T) columnProgram {
	t.Helper()
	d := loaded(t, `<style>body,p{margin:0;hyphens:none}</style><body><article id="panel">
        <section id="left"><p><a data-flow-anchor href="#note">A</a></p></section>
        <section id="right"><p>A</p></section>
    </article><aside id="note" style="flow-into:notes">Note</aside></body>`, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, childPrefixFor(t, d, "panel", "right", "H"), childPrefixFor(t, d, "panel", "left", "H"))
	panel, left, right := sequencePanelInputs(t, p)
	args := []PreparedInput{left, right}
	for i, c := range args {
		h, _ := p.Prefix(c.Root())
		body := interiorChildren(t, p, c.Root())
		var err error
		args[i], err = BindSequenceChild(panel, c, []layout.ParagraphKeep{{Start: 0, End: 2}}, h, body[0])
		if err != nil {
			t.Fatal(err)
		}
	}
	return sequenceColumns(t, s, panel, args...)
}

func TestArrangementSequencePlacement(t *testing.T) {
	cols := twoHeadings(t)
	frag, row := cols.selectedRow(t, 80, arrangedEventLines{})
	groups := cols.p.Groups()
	left, _ := cols.p.Input(groups[0].Group)
	events, err := cols.p.PlacedEvents(frag)
	if err != nil || len(events) != 1 || !slices.Equal(events, left.Events) || len(frag.arranged.blocks) != 4 {
		t.Fatalf("expected the original anchor and four authored block claims, got %v and %d: %v", events, len(frag.arranged.blocks), err)
	}
	for i, slot := range cols.in.arrangement.children {
		part := arrangedPart(t, row, i)
		ps := part.Paragraphs()
		h := slot.sequence.interior.prefix.SourceIdentity()
		if len(ps) != 2 || ps[0].Owner.SourceIdentity() != h || ps[0].Group.SourceIdentity() != groups[len(groups)-2+i].Group.SourceIdentity() ||
			ps[1].Group.SourceIdentity() != groups[i].Group.SourceIdentity() || frag.arranged.blocks[h] {
			t.Fatalf("wrong heading, body or generated boundary in slot %d", i)
		}
		for _, b := range []Box{slot.root, groups[i].Owner} {
			before := b.owner.logical(b.tree, cols.f.before[b], SourceRef{})
			after := b.owner.logical(b.tree, cols.f.after[b], SourceRef{})
			if !frag.ContainsBoundary(before) || !frag.ContainsBoundary(after) {
				t.Fatalf("missing authored edges in slot %d", i)
			}
		}
	}
}

func TestArrangementSequenceForeignPlacement(t *testing.T) {
	cols := twoHeadings(t)
	_, row := cols.selectedRow(t, 80, arrangedEventLines{})
	left, right := arrangedPart(t, row, 0), arrangedPart(t, row, 1)
	other := twoHeadings(t)
	_, foreignRow := other.selectedRow(t, 80, arrangedEventLines{})
	foreign := arrangedPart(t, foreignRow, 0)
	if left.paragraphs[0].Group.id != foreign.paragraphs[0].Group.id || left.paragraphs[0].Group.SourceIdentity() == foreign.paragraphs[0].Group.SourceIdentity() {
		t.Fatal("expected identical local IDs in different source scopes")
	}
	// Probe placement independently of the earlier receipt check. Work on
	// detached copies so each bad selection differs in just one respect.
	for _, tc := range []struct {
		name   string
		change func(*FitFragment)
	}{
		{"sibling block", func(p *FitFragment) { p.containers = append(p.containers, right.containers[0]) }},
		{"sibling paragraph", func(p *FitFragment) { p.paragraphs[1] = right.paragraphs[1] }},
		{"sibling heading", func(p *FitFragment) { p.paragraphs[0] = right.paragraphs[0] }},
		{"wrong owner", func(p *FitFragment) { p.paragraphs[0].Owner = right.paragraphs[0].Owner }},
		{"wrong group", func(p *FitFragment) { p.paragraphs[0].Group = right.paragraphs[0].Group }},
		{"same local group ID", func(p *FitFragment) { p.paragraphs[0].Group = foreign.paragraphs[0].Group }},
		{"same local owner ID", func(p *FitFragment) { p.paragraphs[0].Owner = foreign.paragraphs[0].Owner }},
		{"missing heading", func(p *FitFragment) { p.paragraphs = p.paragraphs[1:] }},
		{"fictitious heading event", func(p *FitFragment) { p.paragraphs[0].Output = p.paragraphs[1].Output }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := *left
			bad.containers = slices.Clone(left.containers)
			bad.paragraphs = slices.Clone(left.paragraphs)
			tc.change(&bad)
			var a arrangementPlacement
			if err := a.collectChild(cols.f, cols.p.data, cols.in.arrangement.children[0], &bad); !errors.Is(err, ErrPreparationProtocol) {
				t.Fatal("accepted foreign placement", err)
			}
		})
	}
}
