package content

import (
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestSequenceChildMembership(t *testing.T) {
	d := loaded(t, sequencePanel, LoadOptions{})
	p, _ := prepared(t, d, &mockPreparer{})
	panel, _, right := sequencePanelInputs(t, p)
	body := interiorInput(t, p, d.Residual().Root, FitContinuation{})
	other := interiorChildren(t, p, body.Root())[1]
	leaves := interiorChildren(t, p, right.Root())
	q, _ := prepared(t, d, &mockPreparer{})
	_, _, reprepared := sequencePanelInputs(t, q)
	foreign, _ := prepared(t, loaded(t, sequencePanel, LoadOptions{}), &mockPreparer{})
	_, _, reloaded := sequencePanelInputs(t, foreign)
	note := interiorInput(t, p, d.Branches("notes")[0].Root, FitContinuation{})
	for _, tc := range []struct {
		name          string
		parent, child PreparedInput
		at            int
		cause         error
	}{
		{"zero parent", PreparedInput{}, right, -1, ErrInvalidPreparation},
		{"zero child", panel, PreparedInput{}, -1, ErrInvalidPreparation},
		{"main root", body, panel, -1, layout.ErrUnsupportedCapability},
		{"nested parent", right, leaves[0], -1, layout.ErrUnsupportedCapability},
		{"different panel", other, right, -1, ErrInvalidPreparation},
		{"descendant", panel, leaves[0], -1, ErrInvalidPreparation},
		{"routed", panel, note, -1, ErrInvalidPreparation},
		{"same tree different preparation", panel, reprepared, 1, ErrInvalidPreparation},
		{"same markup different document", panel, reloaded, -1, ErrInvalidPreparation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BindSequenceChild(tc.parent, tc.child, nil, leaves...)
			checkSequenceChildError(t, tc.parent, got, err, tc.at, tc.cause)
		})
	}

	// Model an ambiguous normalized occurrence in this private fixture.
	n := panel.Root().node()
	n.Children = append(n.Children, right.Root().node())
	got, err := BindSequenceChild(panel, right, nil, leaves...)
	checkSequenceChildError(t, panel, got, err, 2, ErrInvalidPreparation)
}

func TestSequenceChildProfile(t *testing.T) {
	for _, tc := range []struct{ name, markup string }{
		{"different source parent", "<span><section><p>A</p></section></span>"},
		{"mixed", "<section>Text<p>A</p></section>"},
		{"visible marker", `<section><p style="display:list-item;list-style:disc">A</p></section>`},
		{"atomic", `<section><p><span style="display:inline-block">A</span></p></section>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, "<body><article><p>First</p>"+tc.markup+"</article></body>", LoadOptions{})
			p, _ := prepared(t, d, &mockPreparer{})
			panel, _, section := sequencePanelInputs(t, p)
			got, err := BindSequenceChild(panel, section, nil, interiorChildren(t, p, section.Root())...)
			checkSequenceChildError(t, panel, got, err, 1, layout.ErrUnsupportedCapability)
		})
	}

	// This subtree meets the arrangement profile. Its first child is a
	// container with a nested paragraph. The error belongs to the section.
	d := loaded(t, "<body><article><p>First</p><section><div><p>A</p></div></section></article></body>", LoadOptions{})
	p, _ := prepared(t, d, &mockPreparer{})
	panel, _, section := sequencePanelInputs(t, p)
	bindTestArrangement(t, panel, arrangementKey(t))
	got, err := BindSequenceChild(panel, section, nil, interiorChildren(t, p, section.Root())...)
	checkSequenceChildError(t, section, got, err, 0, layout.ErrUnsupportedCapability)

	// A top-level section with its own heading cannot act as the panel.
	d = loaded(t, prefixWarning, LoadOptions{})
	p, _ = preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", "H"))
	host := interiorChildren(t, p, d.Residual().Root)[1]
	first := interiorChildren(t, p, host.Root())[0]
	got, err = BindSequenceChild(host, first, nil, interiorChildren(t, p, first.Root())...)
	checkSequenceChildError(t, host, got, err, -1, layout.ErrUnsupportedCapability)
}

func TestSequenceChildCheckpoints(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><article><section><p>AB</p></section><section><p>C</p></section></article></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	panel, left, right := sequencePanelInputs(t, p)
	leaf := interiorChildren(t, p, left.Root())[0]
	fit := func(root PreparedInput, complete bool) PreparedInput {
		t.Helper()
		f, err := NewFitter(p, s, root.Root())
		if err != nil {
			t.Fatal(err)
		}
		req := FitRequest{Width: 100, Complete: complete}
		if !complete {
			req.Height = 10
		}
		c := selectedFit(t, p, s, f, req, neutralFitter{})[0]
		if !c.Progress() || c.Complete() != complete {
			t.Fatalf("expected a progressing fit with complete=%t", complete)
		}
		return interiorInput(t, p, root.Root(), c.Continuation())
	}
	project := func(parent, child PreparedInput) PreparedInput {
		t.Helper()
		from, err := p.BlockChild(parent.Root(), parent.Continuation(), child.Root())
		if err != nil || !from.Valid() {
			t.Fatal("expected a projected child", err)
		}
		return interiorInput(t, p, child.Root(), from)
	}
	// Only A has been consumed. The projected right section still contains
	// all its text, but it belongs to a specific fitting program.
	rest := fit(panel, false)
	partial := project(rest, left)
	pending := project(rest, right)
	got, err := BindSequenceChild(panel, pending, nil, interiorChildren(t, p, right.Root())...)
	checkSequenceChildError(t, panel, got, err, 1, ErrInvalidPreparation)
	for _, parent := range []PreparedInput{rest, fit(panel, true)} {
		got, err := BindSequenceChild(parent, left, nil, leaf)
		checkSequenceChildError(t, parent, got, err, -1, ErrInvalidPreparation)
	}
	for _, child := range []PreparedInput{partial, fit(left, true)} {
		got, err := BindSequenceChild(panel, child, nil, leaf)
		checkSequenceChildError(t, panel, got, err, 0, ErrInvalidPreparation)
	}
	for _, paragraph := range []PreparedInput{project(partial, leaf), fit(leaf, true)} {
		got, err := BindSequenceChild(panel, left, nil, paragraph)
		checkSequenceChildError(t, left, got, err, 0, ErrInvalidPreparation)
	}
}

func TestSequenceChildConsumers(t *testing.T) {
	x := newAccessTrial(t)
	panel := interiorInput(t, x.p, x.binding.host, FitContinuation{})
	left, right := x.args[0], x.args[1]
	body := interiorChildren(t, x.p, left.Root())
	// The empty second paragraph must be present.
	got, err := BindSequenceChild(panel, left, nil, body[0])
	checkSequenceChildError(t, left, got, err, 1, ErrInvalidPreparation)
	bound, err := BindSequenceChild(panel, left, []layout.ParagraphKeep{{Start: 0, End: 2}}, body...)
	if err != nil {
		t.Fatal(err)
	}
	got, err = BindSequenceChild(panel, bound, nil, body...)
	checkSequenceChildError(t, panel, got, err, 0, ErrInvalidPreparation)
	got, err = BindSequenceChild(bound, body[0], nil, body...)
	checkSequenceChildError(t, bound, got, err, -1, ErrInvalidPreparation)
	checkInteriorFailure(t, bound, body, -1, ErrInvalidPreparation)
	checkInteriorFailure(t, panel, []PreparedInput{bound, right}, 0, ErrInvalidPreparation)
	rejectInteriorBatch(t, x.p, x.s, left.Root(), ErrInvalidPreparation, bound.sequence.interior)
	if decl, err := NewContainerDeclaration(x.key, bound); decl.block.Capability().Valid() || !errors.Is(err, layout.ErrUnsupportedCapability) {
		t.Fatal("load-time container admitted a document child", err)
	}

	// A new arrangement retains the keep. The existing ordinary binding
	// still requires its original input even though the roots coincide.
	in, err := BindArrangement(panel, x.key, bound, right)
	if err != nil || !in.Valid() || in.arrangement.children[0].sequence != bound.sequence {
		t.Fatal("lost the checked child", err)
	}
	err = x.s.withAccess(x.p, func(st *preparationState) error {
		return st.withChildMeasurements(t.Context(), x.binding, x.key, neutralFitter{}, func(view ChildMeasurements) error {
			if err := view.Check(x.key, left, right); err != nil {
				t.Fatal(err)
			}
			return view.Check(x.key, bound, right)
		})
	})
	checkInteriorCause(t, panel, err, 0, ErrInvalidPreparation)
}
