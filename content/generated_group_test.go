package content

import (
	"errors"
	"image/color"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestNewGeneratedGroupCollapseAcrossRuns(t *testing.T) {
	r := textRequest("Hello  world", "normal")
	bold := r.Style
	bold.Weight = 700
	runs := []GeneratedRun{{0, 6, r.Style}, {6, 12, bold}}
	g, err := NewGeneratedGroup(r, runs)
	if err != nil {
		t.Fatal(err)
	}
	if g.Text != "Hello world" || g.TextStyle != r.Style || g.Generated != r.Origin || g.Source != (SourceRef{}) ||
		!slices.Equal(g.Styles, []TextStyleSpan{{0, 6, r.Style}, {6, 11, bold}}) ||
		!slices.Equal(g.Paint, []TextPaintSpan{{0, 11, r.Style.Foreground}}) {
		t.Fatal("wrong owner, processed text, styles or paint", g)
	}
	if len(g.TextSources) != 4 {
		t.Fatal("expected both space contributors", g.TextSources)
	}
	a, b := g.TextSources[1], g.TextSources[2]
	if a.Box == b.Box || a.Kind != "collapsed" || b.Kind != "collapsed" ||
		a.Start != 5 || a.End != 6 || b.Start != 5 || b.End != 6 ||
		a.Range != (boxtext.TextRange{Start: 5, End: 6}) || b.Range != (boxtext.TextRange{Start: 6, End: 7}) ||
		a.Style != r.Style || b.Style != bold || a.Source != (SourceRef{}) || b.Source != (SourceRef{}) {
		t.Fatal("lost original whitespace contributions", a, b)
	}
	if len(g.Hyphens) != 3 || g.Hyphens[1] != (HyphenationSpan{5, 6, r.Style.Hyphens, a.Box, SourceRef{}, a.Range}) {
		t.Fatal("collapsed policy must belong to first contributor", g.Hyphens)
	}
	for i, box := range []Box{a.Box, b.Box} {
		info, ok := box.Info()
		if !ok || info.Kind != layout.BoxText || info.Generated != r.Origin || info.Source != (SourceRef{}) ||
			info.Context != (SourceRef{}) || box.node().NodeID != 0 || info.TextStyle != runs[i].Style ||
			info.Text.Range != (boxtext.TextRange{Start: runs[i].Start, End: runs[i].End}) {
			t.Fatal("wrong generated leaf", info)
		}
	}
	other, err := NewGeneratedGroup(r, runs)
	if err != nil || other.Group.SourceIdentity() == g.Group.SourceIdentity() || other.Owner == g.Owner {
		t.Fatal("reused paragraph identity", err)
	}

	runs[1] = GeneratedRun{}
	admitted, err := AdmitGroup(g)
	if err != nil {
		t.Fatal(err)
	}
	// Removing only the second contributor still leaves full processed coverage.
	g.TextSources = slices.Delete(g.TextSources, 2, 3)
	if _, err := AdmitGroup(g); !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("altered mapping admitted", err)
	}
	input := admitted.Input()
	backend := &mockPreparer{}
	p, session, err := PrepareGroup(input, backend)
	if err != nil {
		t.Fatal(err)
	}
	input.Styles[1].Style = r.Style
	input.TextSources[2].Range = boxtext.TextRange{}
	if err := session.Close(); err != nil || backend.preflights != 1 || !slices.Equal(backend.calls, []Box{g.Group}) ||
		!slices.Equal(backend.released, backend.calls) {
		t.Fatal("wrong preparation lifecycle", err)
	}
	got, ok := p.Input(g.Group)
	if !ok || p.Document() != nil || got.Styles[1].Style != bold || got.TextSources[2] != b ||
		!reflect.DeepEqual(got, admitted.Input()) || !reflect.DeepEqual(got, backend.handles[0].input) {
		t.Fatal("caller edits or close changed prepared input", got)
	}
}

func TestNewGeneratedGroupOriginalBytesAndColor(t *testing.T) {
	r := textRequest("é\t界\ufffc", "pre")
	r.Style.Direction, r.Style.UnicodeBidi, r.Style.Hyphens = textstyle.RightToLeft, "isolate", "manual"
	large := r.Style
	large.FontSize *= 2
	red := large
	red.Color, red.Foreground = "#ff0000", color.NRGBA{R: 255, A: 255}
	g, err := NewGeneratedGroup(r, []GeneratedRun{{0, 2, large}, {2, 3, red}, {3, 9, large}})
	if err != nil {
		t.Fatal(err)
	}
	if g.Text != "é    界\ufffc" || g.TextStyle != r.Style || !g.AllowTextOverflow || len(g.Whitespace.Scopes) != 1 ||
		len(g.Isolates) != 0 || len(g.Occurrences) != 0 || len(g.TextSources) != 3 ||
		!slices.Equal(g.Styles, []TextStyleSpan{{0, 2, large}, {2, 6, red}, {6, 12, large}}) ||
		!slices.Equal(g.Paint, []TextPaintSpan{{0, 2, large.Foreground}, {2, 6, red.Foreground}, {6, 12, large.Foreground}}) {
		t.Fatal("wrong pre projection", g)
	}
	tab := g.TextSources[1]
	if tab.Kind != "expanded" || tab.Start != 2 || tab.End != 6 || tab.Range != (boxtext.TextRange{Start: 2, End: 3}) ||
		g.TextSources[2].Range != (boxtext.TextRange{Start: 3, End: 9}) {
		t.Fatal("lost tab or multibyte offsets", g.TextSources)
	}
	owner, _ := g.Owner.Info()
	leaf, _ := tab.Box.Info()
	if owner.TextStyle != r.Style || leaf.TextStyle != red || leaf.Constraints.FontSizePx != 2*owner.Constraints.FontSizePx {
		t.Fatal("first run overrode owner or lost its own size")
	}
	if _, err := AdmitGroup(g); err != nil {
		t.Fatal(err)
	}
}

func TestNewGeneratedGroupEmptyAndOmitted(t *testing.T) {
	r := textRequest(" \t ", "normal")
	bold := r.Style
	bold.Weight = 700
	g, err := NewGeneratedGroup(r, []GeneratedRun{{0, 1, bold}, {1, 3, r.Style}})
	if err != nil || g.Text != "" || g.TextStyle != r.Style || len(g.Styles)+len(g.Paint)+len(g.Hyphens) != 0 ||
		len(g.TextSources) != 2 || g.TextSources[0].Kind != "omitted" || g.TextSources[0].Style != bold ||
		g.TextSources[1].Kind != "omitted" || g.TextSources[1].Range != (boxtext.TextRange{Start: 1, End: 3}) {
		t.Fatal("lost omitted input or owner", g, err)
	}
	if _, err := AdmitGroup(g); err != nil {
		t.Fatal(err)
	}
	r.Text = ""
	for _, runs := range [][]GeneratedRun{nil, {}} {
		g, err := NewGeneratedGroup(r, runs)
		if err != nil || g.TextStyle != r.Style || g.Text != "" || len(g.TextSources) != 0 {
			t.Fatal("empty paragraph", g, err)
		}
		if _, err := AdmitGroup(g); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewGeneratedGroupRejectsInvalidCoverage(t *testing.T) {
	r := textRequest("aéb", "normal")
	s := r.Style
	for name, runs := range map[string][]GeneratedRun{
		"missing":     {},
		"gap":         {{0, 1, s}, {3, 4, s}},
		"overlap":     {{0, 3, s}, {1, 4, s}},
		"truncated":   {{0, 3, s}},
		"reversed":    {{0, 3, s}, {3, 1, s}, {1, 4, s}},
		"inside rune": {{0, 2, s}, {2, 4, s}},
		"empty":       {{0, 0, s}, {0, 4, s}},
		"past end":    {{0, ^uint64(0), s}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := NewGeneratedGroup(r, runs)
			var e *PreparationError
			if !reflect.DeepEqual(got, GroupInput{}) || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &e) ||
				e.Generated != r.Origin || e.Stage != StagePreflight {
				t.Fatal("invalid coverage escaped or lost location", got, err)
			}
			if e.HasRange && !validByteRange(r.Text, e.Range.Start, e.Range.End) {
				t.Fatal("invalid diagnostic range", e.Range)
			}
		})
	}
}

func TestNewGeneratedGroupRejectsInvalidStylesEvenWhenOmitted(t *testing.T) {
	r := textRequest("é ", "normal")
	for name, change := range map[string]func(*textstyle.Style){
		"font":       func(s *textstyle.Style) { s.FontSize = 0 },
		"family":     func(s *textstyle.Style) { s.Family = "inherit" },
		"paint":      func(s *textstyle.Style) { s.Color = "red" },
		"direction":  func(s *textstyle.Style) { s.Direction = textstyle.RightToLeft },
		"bidi":       func(s *textstyle.Style) { s.UnicodeBidi = "isolate" },
		"whitespace": func(s *textstyle.Style) { s.WhiteSpace = "pre" },
		"hyphens":    func(s *textstyle.Style) { s.Hyphens = "manual" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := r.Style
			change(&bad)
			got, err := NewGeneratedGroup(r, []GeneratedRun{{0, 2, r.Style}, {2, 3, bad}})
			var e *PreparationError
			if !reflect.DeepEqual(got, GroupInput{}) || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &e) ||
				e.Generated != r.Origin || e.Stage != StagePreflight || !e.HasRange || e.Range != (boxtext.TextRange{Start: 2, End: 3}) {
				t.Fatal("invalid style escaped or lost location", got, err)
			}
		})
	}
}

func TestNewGeneratedGroupProcessingFailure(t *testing.T) {
	r := textRequest("é\u2028", "pre")
	got, err := NewGeneratedGroup(r, []GeneratedRun{{0, 2, r.Style}, {2, 5, r.Style}})
	var e *PreparationError
	if !reflect.DeepEqual(got, GroupInput{}) || !errors.Is(err, boxtext.ErrPreservedSeparator) || !errors.As(err, &e) ||
		e.Generated != r.Origin || e.Stage != StageExtraction || !e.HasRange || e.Range != (boxtext.TextRange{Start: 2, End: 5}) {
		t.Fatal("processing error lost its cause or original byte range", got, err)
	}
}

func TestNewGeneratedGroupOwnerDefault(t *testing.T) {
	r := textRequest("  Page 7 ", "normal")
	g, err := NewGeneratedGroup(r, nil)
	if err != nil || g.Text != "Page 7" || !slices.Equal(g.Styles, []TextStyleSpan{{0, 6, r.Style}}) {
		t.Fatal("missing default style", g, err)
	}
	r.Origin.Template = g.Owner.SourceIdentity()
	p, session, err := PrepareText(r, &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	in, ok := p.Input(p.Groups()[0].Group)
	if !ok || in.Generated != r.Origin || in.Text != g.Text || !slices.Equal(in.Styles, g.Styles) ||
		!slices.Equal(in.Paint, g.Paint) || !reflect.DeepEqual(in.Whitespace, g.Whitespace) || !p.Covers(in.TextSources[0].Box) {
		t.Fatal("single-style preparation changed", in)
	}
	cause := errors.New("unsupported backend")
	_, _, err = PrepareText(r, &mockPreparer{preflight: func([]GroupInput) error { return cause }})
	var e *PreparationError
	if !errors.Is(err, cause) || !errors.As(err, &e) || e.Generated != r.Origin || e.Stage != StagePreflight {
		t.Fatal("unlocated backend failure", err)
	}
}
