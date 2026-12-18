package content

import (
	"context"
	"errors"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func warningDeclaration(t *testing.T) ContainerDeclaration {
	t.Helper()
	key, err := layout.NewCapability("warning")
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewContainerDeclaration(key, generatedInput(t), generatedInput(t))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestResolveContainerMainTree(t *testing.T) {
	const input = `<body><p>A</p><aside style="flow-into:notes">Note</aside><div style="display:none"></div>` +
		`<section></section><div id="warning" style="padding:6px;background-color:#fff6df"></div><p>B</p></body>`
	ordinary := loaded(t, input, LoadOptions{})
	panel, err := layout.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	warning := warningDeclaration(t)
	var visits []string
	doc := loaded(t, input, LoadOptions{
		ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
			visits = append(visits, "fixed "+src.Name)
			clear(src.Attributes)
			clear(src.Children)
			return panel, src.Name == "section", nil
		},
		ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
			visits = append(visits, "responsive "+src.Name)
			want, ok := ordinary.NodeSource(src.Source.NodeID)
			if !ok || !reflect.DeepEqual(src, want) {
				t.Fatalf("changed source %+v", src)
			}
			clear(src.Attributes)
			clear(src.Children)
			return warning, src.Name == "div", nil
		},
	})
	want := []string{"fixed body", "responsive body", "fixed p", "responsive p", "fixed section", "fixed div", "responsive div", "fixed p", "responsive p"}
	if !slices.Equal(visits, want) {
		t.Fatal(visits)
	}
	tree := doc.Residual()
	children := tree.Root.node().Children
	if len(children) != 4 || children[1].Custom.Fixed() != panel || children[2].Custom != warning.block || doc.Bank().Len() != 2 {
		t.Fatal("unexpected bindings or branches")
	}
	host := Box{doc.material, tree.Tree, children[2].BoxID}
	info, ok := host.Info()
	src := materialSource(t, ordinary, "warning")
	if !ok || info.Kind != layout.BoxCustom || !info.EstablishesBFC || info.Source != src.Source ||
		info.Constraints.Padding.Left.Value != 6 || info.Paint.Background != (color.NRGBA{R: 255, G: 246, B: 223, A: 255}) ||
		!reflect.DeepEqual(materialSource(t, doc, "warning"), src) {
		t.Fatalf("host lost style or identity: %+v", info)
	}
}

func TestResolveContainerIdentity(t *testing.T) {
	const input = `<body><div></div><section></section></body>`
	a, b := warningDeclaration(t), warningDeclaration(t)
	opts := LoadOptions{ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
		switch src.Name {
		case "div":
			return a, true, nil
		case "section":
			return b, true, nil
		}
		return ContainerDeclaration{}, false, nil
	}}
	// Equal names are independent. Reservations belong to a single load.
	for range 2 {
		children := loaded(t, input, opts).Residual().Root.node().Children
		if len(children) != 2 || children[0].Custom != a.block || children[1].Custom != b.block {
			t.Fatal("lost capability identity")
		}
	}
}

func TestResolveContainerFailure(t *testing.T) {
	first := warningDeclaration(t)
	again := warningDeclaration(t)
	again.block, _ = layout.FormattedBlock(first.block.Capability(), again.block.Children()...)
	fault := errors.New("missing warning")
	for _, tc := range []struct {
		name    string
		block   ContainerDeclaration
		bind    bool
		failure error
	}{
		{"invalid", ContainerDeclaration{}, true, nil},

		{"duplicate capability", again, true, nil},
		{"error on decline", first, false, fault},
		{"error on bind", ContainerDeclaration{}, true, fault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var host SourceRef
			doc, err := Load(strings.NewReader(`<body><div></div><section></section><footer></footer></body>`), LoadOptions{
				SourceName: "report.html",
				ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
					switch src.Name {
					case "div":
						return first, true, nil
					case "section":
						host = src.Source
						return tc.block, tc.bind, tc.failure
					case "footer":
						t.Fatal("continued after failed binding")
					}
					return ContainerDeclaration{}, false, nil
				},
				ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
					if src.Name != "body" {
						t.Fatalf("unexpected fallback for %s", src.Name)
					}
					return Structure{}, false, nil
				},
			})
			if tc.failure != nil {
				checkBoxLoadFailure(t, doc, err, host, "box.resolve", fault)
			} else {
				checkBoxLoadFailure(t, doc, err, host, "box.interior", layout.ErrInvalidCapability)
			}
		})
	}
}

func generatedInput(t *testing.T) PreparedInput { in, _ := generatedFixture(t); return in }
func generatedFixture(t *testing.T) (PreparedInput, *PreparationSession) {
	t.Helper()
	p, s, err := PrepareText(textRequest("AB", "normal"), &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	g := p.Groups()[0]
	start, err := p.ParagraphChild(g.Owner, FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	in, err := NewPreparedInput(p, g.Group, start)
	if err != nil {
		t.Fatal(err)
	}
	return in, s
}

func trialParagraph(t *testing.T, in PreparedInput, s *PreparationSession, width, height float32) (layout.Box, FitContinuation) {
	t.Helper()
	p := in.Prepared()
	f, err := NewFitterFrom(p, s, in.from)
	if err != nil {
		t.Fatal(err)
	}
	choice := selectedFit(t, p, s, f, FitRequest{Width: width, Height: height, Continuation: in.from}, neutralFitter{})[0]
	box, err := choice.Box()
	if err != nil {
		t.Fatal(err)
	}
	return box, choice.Continuation()
}

func TestResolveContainerReservations(t *testing.T) {
	a, s := generatedFixture(t)
	prefix, rest := trialParagraph(t, a, s, 100, 10)
	tail, err := NewPreparedInput(a.Prepared(), a.root, rest)
	if err != nil {
		t.Fatal(err)
	}
	suffix, _ := trialParagraph(t, tail, s, 100, 10)
	key, _ := layout.NewCapability("first")
	other, _ := layout.NewCapability("second")
	if _, err := NewContainerDeclaration(key, a, a); !errors.Is(err, ErrOverlappingContent) {
		t.Fatal(err)
	}
	for _, inputs := range [][]PreparedInput{nil, {{}}, {tail}} {
		if _, err := NewContainerDeclaration(key, inputs...); !errors.Is(err, layout.ErrUnsupportedCapability) {
			t.Fatal(err)
		}
	}
	first, err := NewContainerDeclaration(key, a)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewContainerDeclaration(other, generatedInput(t), a)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, fixed string
		box         layout.Box
	}{
		{"shared child", "", layout.Box{}}, {"fixed prefix first", "div", prefix}, {"fixed suffix last", "section", suffix},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var host SourceRef
			doc, err := Load(strings.NewReader("<div></div><section></section>"), LoadOptions{
				SourceName: "report.html",
				ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
					if src.Name == "section" {
						host = src.Source
					}
					return tc.box, src.Name == tc.fixed, nil
				},
				ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
					if src.Name == "div" {
						return first, true, nil
					}
					return second, src.Name == "section", nil
				},
			})
			checkBoxLoadFailure(t, doc, err, host, "box.interior", ErrOverlappingContent)
			var conflict *CoverageError
			if !errors.As(err, &conflict) || conflict.Source != a.root.SourceIdentity() {
				t.Fatal(err)
			}
		})
	}
}

type uncheckedExecutor struct {
	layout.ContainerExecutor
	output layout.Box
}

func (e uncheckedExecutor) ComposeContainer(context.Context, layout.Capability, layout.ContainerRequest) (layout.Box, error) {
	return e.output, nil
}

func TestContainerTrialCoverage(t *testing.T) {
	a, sa := generatedFixture(t)
	b, sb := generatedFixture(t)
	key, _ := layout.NewCapability("warning")
	d, err := NewContainerDeclaration(key, a, b)
	if err != nil {
		t.Fatal(err)
	}
	assemble := func(boxes ...layout.Box) layout.Box {
		t.Helper()
		box, err := layout.VBox(boxes...)
		if err != nil {
			t.Fatal(err)
		}
		return box
	}
	gap, err := layout.VSpace(4)
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{100, 60} {
		x, _ := trialParagraph(t, a, sa, width, 20)
		y, _ := trialParagraph(t, b, sb, width, 20)
		whole := assemble(x, gap, y)
		req := layout.ContainerRequest{Width: width}
		if got, err := d.compose(t.Context(), uncheckedExecutor{output: whole}, req); err != nil || got != whole {
			t.Fatal(err)
		}
		prefix, rest := trialParagraph(t, a, sa, width, 10)
		tail, err := NewPreparedInput(a.Prepared(), a.root, rest)
		if err != nil {
			t.Fatal(err)
		}
		suffix, _ := trialParagraph(t, tail, sa, width, 10)
		image, err := NewImageBox(ImageSpec{Name: "chart", Width: 10, Height: 10, Output: &neutralFitPayload{}})
		if err != nil {
			t.Fatal(err)
		}
		foreign, err := layout.NewRetainedBox(layout.CompositionSpec{}, layout.BoxAttachment{Payload: &neutralFitPayload{}})
		if err != nil {
			t.Fatal(err)
		}
		c, sc := generatedFixture(t)
		extra, _ := trialParagraph(t, c, sc, width, 20)
		for _, tc := range []struct {
			name string
			box  layout.Box
			want error
		}{
			{"missing", x, ErrIncompleteComposition},
			{"duplicate", assemble(whole, x), ErrOverlappingContent},
			{"prefix", assemble(prefix, y), ErrIncompleteComposition},
			{"suffix", assemble(suffix, y), ErrIncompleteComposition},
			{"split", assemble(prefix, suffix, y), ErrIncompleteComposition},
			{"substitution", assemble(extra, y), ErrIncompleteComposition},
			{"image", assemble(whole, image), ErrIncompleteComposition},
			{"foreign", assemble(whole, foreign), ErrUnsupportedBox},
		} {
			if got, err := d.compose(t.Context(), uncheckedExecutor{output: tc.box}, req); got != (layout.Box{}) || !errors.Is(err, tc.want) {
				t.Fatalf("%s: %v, %v", tc.name, got, err)
			}
		}
	}
}

func TestContainerOwnerEdges(t *testing.T) {
	a, s := generatedFixture(t)
	p := a.Prepared()
	g := p.Groups()[0]
	f, err := NewFitter(p, s, g.Owner)
	if err != nil {
		t.Fatal(err)
	}
	choice := selectedFit(t, p, s, f, FitRequest{Width: 100, Complete: true}, neutralFitter{})[0]
	box, err := choice.Box()
	if err != nil {
		t.Fatal(err)
	}
	claims := make(map[layout.BoxSourceRef][]boxClaim)
	if err := validateBoxClaims(box, claims); err != nil {
		t.Fatal(err)
	}
	if len(claims[g.Owner.SourceIdentity()]) != 2 || len(claims[g.Group.SourceIdentity()]) != 2 {
		t.Fatalf("expected owner edges, paragraph range and completion: %+v", claims)
	}
	key, _ := layout.NewCapability("owner")
	d, err := NewContainerDeclaration(key, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.compose(t.Context(), uncheckedExecutor{output: box}, layout.ContainerRequest{Width: 100}); err != nil {
		t.Fatal(err)
	}
}
