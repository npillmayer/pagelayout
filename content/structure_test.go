package content

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/style"
)

func TestNewStructureOwnsParagraphsAndKeeps(t *testing.T) {
	heading := StructuredParagraph{Text: textRequest("Keep a backup", "normal")}
	heading.Text.Style.Weight = 700
	heading.Text.Origin.Template = layout.NewBoxSourceScope().Ref(1)
	body := StructuredParagraph{Text: textRequest("Save a copy.", "normal"), SpaceBefore: 4}
	tail := StructuredParagraph{Text: textRequest("  Check\tthe copy. ", "normal"), SpaceBefore: 2.5}
	groups := []ParagraphGroup{
		{Paragraphs: []StructuredParagraph{heading, body}, KeepTogether: true},
		{Paragraphs: []StructuredParagraph{body}, KeepTogether: true},
		{Paragraphs: []StructuredParagraph{tail, body}},
		{Paragraphs: []StructuredParagraph{tail}, KeepTogether: true},
	}
	s, err := NewStructure(groups...)
	if err != nil || !s.Valid() {
		t.Fatal("invalid declaration", err)
	}

	// Repeated names and text are independent occurrences. Neither caller
	// edits nor copying the declaration may change their order or grouping.
	again := s
	for _, group := range groups {
		clear(group.Paragraphs)
	}
	clear(groups)
	want := []StructuredParagraph{heading, body, body, tail, body, tail}
	keeps := []layout.ParagraphKeep{{Start: 0, End: 2}, {Start: 2, End: 3}, {Start: 5, End: 6}}
	for _, got := range []Structure{s, again} {
		if !got.Valid() || !slices.Equal(got.data.paragraphs, want) || !slices.Equal(got.data.keeps, keeps) {
			t.Fatalf("changed declaration: %+v", got.data)
		}
	}
}

func TestNewStructurePreservesLiteralInput(t *testing.T) {
	for _, p := range []StructuredParagraph{
		{Text: textRequest("\n\t  ", "pre")},
		{Text: textRequest("\u00a0", "normal")}, // nonbreaking space survives CSS collapse
		{Text: textRequest("über <em>界</em> \ufffc", "normal"), SpaceBefore: math.MaxFloat32},
	} {
		s, err := NewStructure(ParagraphGroup{Paragraphs: []StructuredParagraph{p}})
		if err != nil || !s.Valid() || len(s.data.keeps) != 0 || !slices.Equal(s.data.paragraphs, []StructuredParagraph{p}) {
			t.Fatalf("changed literal input %q: %v", p.Text.Text, err)
		}
	}
}

func TestNewStructureRejectsEmptyGroups(t *testing.T) {
	good := ParagraphGroup{Paragraphs: []StructuredParagraph{{Text: textRequest("Heading", "normal")}}}
	for _, tc := range []struct {
		groups []ParagraphGroup
		group  int
	}{
		{nil, 0},
		{[]ParagraphGroup{{}}, 1},
		{[]ParagraphGroup{good, {KeepTogether: true}}, 2},
	} {
		s, err := NewStructure(tc.groups...)
		var location *StructureError
		if s != (Structure{}) || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &location) ||
			location.Group != tc.group || location.Paragraph != 0 {
			t.Fatalf("expected group %d failure and zero declaration, got %+v, %v", tc.group, s, err)
		}
	}
}

func TestNewStructureRejectsLateParagraph(t *testing.T) {
	good := StructuredParagraph{Text: textRequest("Save a copy.", "normal")}
	for _, tc := range []struct {
		name string
		edit func(*StructuredParagraph)
	}{
		{"empty", func(p *StructuredParagraph) { p.Text.Text = "" }},
		{"empty pre", func(p *StructuredParagraph) { p.Text = textRequest("", "pre") }},
		{"collapsible", func(p *StructuredParagraph) { p.Text.Text = " \t\r\n\f" }},
		{"UTF-8", func(p *StructuredParagraph) { p.Text.Text = "\xff" }},
		{"origin", func(p *StructuredParagraph) { p.Text.Origin.Name = "  " }},
		{"template", func(p *StructuredParagraph) { p.Text.Origin.Template = layout.BoxSourceScope{}.Ref(1) }},
		{"font", func(p *StructuredParagraph) { p.Text.Style.FontSize = 0 }},
		{"color", func(p *StructuredParagraph) { p.Text.Style.Color = "bad-color" }},
		{"foreground", func(p *StructuredParagraph) { p.Text.Style.Foreground.A = 0 }},
		{"whitespace", func(p *StructuredParagraph) { p.Text.Style.WhiteSpace = "pre-wrap" }},
		{"hyphens", func(p *StructuredParagraph) { p.Text.Style.Hyphens = "auto" }},
		{"negative", func(p *StructuredParagraph) { p.SpaceBefore = -0.5 }},
		{"NaN", func(p *StructuredParagraph) { p.SpaceBefore = float32(math.NaN()) }},
		{"+Inf", func(p *StructuredParagraph) { p.SpaceBefore = float32(math.Inf(1)) }},
		{"-Inf", func(p *StructuredParagraph) { p.SpaceBefore = float32(math.Inf(-1)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := good
			tc.edit(&bad)
			s, err := NewStructure(
				ParagraphGroup{Paragraphs: []StructuredParagraph{good, good}, KeepTogether: true},
				ParagraphGroup{Paragraphs: []StructuredParagraph{good, good, bad}},
			)
			var location *StructureError
			var prep *PreparationError
			if s != (Structure{}) || !errors.As(err, &location) || location.Group != 2 || location.Paragraph != 3 ||
				!errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &prep) ||
				prep.Stage != StagePreflight || prep.Generated != bad.Text.Origin {
				t.Fatalf("expected group 2 paragraph 3 failure and zero declaration, got %+v, %v", s, err)
			}
			if tc.name == "color" && !errors.Is(err, style.ErrInvalidValue) {
				t.Fatal("lost original color error", err)
			}
		})
	}
}

func TestStructureValidRejectsInvalidRanges(t *testing.T) {
	if (Structure{}).Valid() || (Structure{&structureData{}}).Valid() {
		t.Fatal("admitted an empty declaration")
	}
	p := StructuredParagraph{Text: textRequest("Keep a backup", "normal")}
	for _, keeps := range [][]layout.ParagraphKeep{
		{{Start: 0, End: 3}},
		{{Start: 0, End: 2}, {Start: 1, End: 2}},
	} {
		s := Structure{&structureData{paragraphs: []StructuredParagraph{p, p}, keeps: keeps}}
		if s.Valid() {
			t.Fatalf("admitted invalid keeps %v", keeps)
		}
	}
}
