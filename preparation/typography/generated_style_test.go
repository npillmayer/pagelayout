package typography

import (
	"errors"
	"image/color"
	"slices"
	"testing"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	typestyle "github.com/npillmayer/typography/style"
	"github.com/npillmayer/uax/bidi"
	domdimen "github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestGeneratedTextStyleDefaults(t *testing.T) {
	got, err := generatedTextStyle(typestyle.Initial())
	want := textstyle.Initial()
	want.Hyphens = "none"
	if err != nil || got != want || got.FontSize != 16*domdimen.PX {
		t.Fatal("document defaults and generated profile differ", got, err)
	}
}

func TestGeneratedTextStyleRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		size       dimen.DU
		color      string
		foreground color.NRGBA
	}{
		{1, "transparent", color.NRGBA{}},
		{12*dimen.BP + 1, "#a5224480", color.NRGBA{R: 165, G: 34, B: 68, A: 128}},
		{15 * dimen.BP, "rebeccapurple", color.NRGBA{R: 102, G: 51, B: 153, A: 255}},
		{dimen.Fil - 1, "rgb(5 10 15 / 50%)", color.NRGBA{R: 5, G: 10, B: 15, A: 128}},
	} {
		s := typestyle.Initial()
		s.Family, s.EmSize = `"Gentium Plus", serif`, tc.size
		s.Weight, s.Slant, s.Color = 700, "italic", tc.color
		s.Language, s.Direction, s.WhiteSpace = "he", bidi.RightToLeft, "pre"
		neutral, err := generatedTextStyle(s)
		if err != nil || neutral.FontSize.Points() != s.EmSize.Points() || neutral.Color != s.Color ||
			neutral.Foreground != tc.foreground || neutral.Direction != textstyle.RightToLeft ||
			neutral.LineHeight != (textstyle.LineHeight{Kind: textstyle.NormalLineHeight}) || neutral.Hyphens != "none" {
			t.Fatal("failed to convert authored style", s, neutral, err)
		}
		back, err := mapStyle(neutral)
		if err != nil || back.Typography() != s.Typography() || back.Color != "" {
			t.Fatal("typography changed or paint entered shaping", s, back, err)
		}
	}
}

func TestGeneratedTextStylePaintAndShaping(t *testing.T) {
	regular := typestyle.Initial()
	red := regular
	red.Color = "#a52244"
	a, err := generatedTextStyle(regular)
	if err != nil {
		t.Fatal(err)
	}
	b, err := generatedTextStyle(red)
	if err != nil {
		t.Fatal(err)
	}
	g, err := content.NewGeneratedGroup(content.TextRequest{
		Text: "sunlight", Style: a, Origin: content.GeneratedOrigin{Name: "caption"},
	}, []content.GeneratedRun{{Start: 0, End: 3, Style: a}, {Start: 3, End: 8, Style: b}})
	if err != nil {
		t.Fatal(err)
	}
	// The initial profile needs no hyphenator, mapper or shaper to map input.
	m, err := (&Backend{}).mapInput(g)
	if err != nil || m.policy != khipu.NoHyphenation || len(m.styles) != 2 ||
		m.styles[0].Style != m.styles[1].Style || m.styles[0].Style.Color != "" || m.owner != m.styles[0].Style {
		t.Fatal("paint changed typography or paragraph policy", m.styles, err)
	}
	backend, services := testBackend(t)
	p, session, err := content.PrepareGroup(g, backend)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	retained, ok := p.Input(g.Group)
	if !ok || !slices.Equal(retained.Paint, []content.TextPaintSpan{
		{Start: 0, End: 3, Color: color.NRGBA{A: 255}},
		{Start: 3, End: 8, Color: color.NRGBA{R: 165, G: 34, B: 68, A: 255}},
	}) || !slices.Equal(services.shapes, []shapeCall{{"sunlight", regular.EmSize}}) {
		t.Fatal("lost paint or split shaping", retained.Paint, services.shapes)
	}
}

func TestGeneratedTextStyleRejectsInvalidInput(t *testing.T) {
	for name, change := range map[string]func(*typestyle.Style){
		"empty":            func(s *typestyle.Style) { *s = typestyle.Style{} },
		"empty family":     func(s *typestyle.Style) { s.Family = "" },
		"inherited family": func(s *typestyle.Style) { s.Family = "inherit" },
		"malformed family": func(s *typestyle.Style) { s.Family = "serif," },
		"low weight":       func(s *typestyle.Style) { s.Weight = 0 },
		"high weight":      func(s *typestyle.Style) { s.Weight = 1001 },
		"slant":            func(s *typestyle.Style) { s.Slant = "initial" },
		"empty language":   func(s *typestyle.Style) { s.Language = "" },
		"language":         func(s *typestyle.Style) { s.Language = "bad_!" },
		"direction":        func(s *typestyle.Style) { s.Direction = bidi.Direction(256) },
		"whitespace":       func(s *typestyle.Style) { s.WhiteSpace = "pre-wrap" },
		"bidi":             func(s *typestyle.Style) { s.UnicodeBidi = "override" },
		"isolate":          func(s *typestyle.Style) { s.UnicodeBidi = "isolate" },
		"empty color":      func(s *typestyle.Style) { s.Color = "" },
		"contextual color": func(s *typestyle.Style) { s.Color = "currentColor" },
		"unresolved color": func(s *typestyle.Style) { s.Color = "inherit" },
		"invalid color":    func(s *typestyle.Style) { s.Color = "#zzzzzz" },
	} {
		t.Run(name, func(t *testing.T) {
			s := typestyle.Initial()
			change(&s)
			got, err := generatedTextStyle(s)
			if got != (textstyle.Style{}) || !errors.Is(err, content.ErrInvalidPreparation) {
				t.Fatal("invalid input escaped", got, err)
			}
			if (name == "invalid color" || name == "malformed family") && !errors.Is(err, style.ErrInvalidValue) {
				t.Fatal("lost CSS parser cause", err)
			}
		})
	}
	for _, size := range []dimen.DU{-1, 0, dimen.Fil, dimen.Fill, dimen.Filll, dimen.Infinity} {
		s := typestyle.Initial()
		s.EmSize = size
		got, err := generatedTextStyle(s)
		if got != (textstyle.Style{}) || !errors.Is(err, content.ErrInvalidPreparation) || !errors.Is(err, dimen.ErrConversion) {
			t.Fatal("invalid em size or lost cause", size, got, err)
		}
	}
}
