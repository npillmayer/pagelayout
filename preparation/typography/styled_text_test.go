package typography

import (
	"errors"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/cords/styled/inline"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
	typestyle "github.com/npillmayer/typography/style"
	"github.com/npillmayer/uax/bidi"
	"github.com/npillmayer/w3c-dom/style"
)

type authoredRun struct {
	text  string
	style styled.Style
}

func authoredParagraph(t *testing.T, owner typestyle.Style, runs ...authoredRun) StyledTextRequest {
	t.Helper()
	b := styled.NewTextBuilder()
	for _, r := range runs {
		if err := b.AppendString(r.text, r.style); err != nil {
			t.Fatal(err)
		}
	}
	return StyledTextRequest{Text: b.Text(), Owner: owner, Origin: content.GeneratedOrigin{Name: "caption"}}
}

func TestGroupFromStyledTextSourceRanges(t *testing.T) {
	regular := typestyle.Initial()
	bold, red := regular, regular
	bold.Weight = 700
	red.Color = "#a52244"
	req := authoredParagraph(t, regular, authoredRun{" Héllo ", bold}, authoredRun{" Zürich", red})
	g, err := GroupFromStyledText(req)
	if err != nil {
		t.Fatal(err)
	}
	if g.Text != "Héllo Zürich" || g.Generated != req.Origin || g.Source != (content.SourceRef{}) ||
		g.TextStyle.Weight != 400 || g.TextStyle.Hyphens != "none" || len(g.Styles) != 2 ||
		g.Styles[0].Start != 0 || g.Styles[0].End != 7 || g.Styles[0].Style.Weight != 700 ||
		g.Styles[1].Start != 7 || g.Styles[1].End != 14 || g.Styles[1].Style.Color != red.Color ||
		!slices.Equal(g.Paint, []content.TextPaintSpan{
			{Start: 0, End: 7, Color: color.NRGBA{A: 255}},
			{Start: 7, End: 14, Color: color.NRGBA{R: 165, G: 34, B: 68, A: 255}},
		}) {
		t.Fatal("wrong owner, text or processed spans", g)
	}
	if len(g.TextSources) != 5 || g.TextSources[0].Kind != "omitted" {
		t.Fatal("missing raw contributors", g.TextSources)
	}
	for i, start := range []uint64{7, 8} {
		s := g.TextSources[2+i]
		if s.Kind != "collapsed" || s.Start != 6 || s.End != 7 ||
			s.Range != (boxtext.TextRange{Start: start, End: start + 1}) || s.Style != g.Styles[i].Style {
			t.Fatal("wrong collapsed source", s)
		}
	}
	if _, err := content.AdmitGroup(g); err != nil {
		t.Fatal(err)
	}
	g.Styles[0].Style.Weight = 1
	again, err := GroupFromStyledText(req)
	if err != nil || again.Styles[0].Style.Weight != 700 || again.Group.SourceIdentity() == g.Group.SourceIdentity() {
		t.Fatal("reused mutable state or source identity", err)
	}
}

func TestGroupFromStyledTextEmptyAndPreformatted(t *testing.T) {
	s := typestyle.Initial()
	s.EmSize += 1
	for _, req := range []StyledTextRequest{
		{Owner: s, Origin: content.GeneratedOrigin{Name: "empty"}},
		authoredParagraph(t, s),
		authoredParagraph(t, s, authoredRun{" \n\t", s}),
	} {
		g, err := GroupFromStyledText(req)
		if err != nil || !g.Group.Valid() || g.Text != "" || g.TextStyle.FontSize.Points() != s.EmSize.Points() || len(g.Styles) != 0 {
			t.Fatal("lost defaults on empty paragraph", g, err)
		}
		if _, err := content.AdmitGroup(g); err != nil {
			t.Fatal(err)
		}
	}
	s.WhiteSpace, s.Direction = "pre", bidi.RightToLeft
	accent := s
	accent.Slant = "italic"
	// Traverse multiple cord chunks and multiple reads of a single run.
	prefix := strings.Repeat("é", 4096)
	const literal = "<b>{page}</b>\ufffc"
	req := authoredParagraph(t, s, authoredRun{prefix, s}, authoredRun{"\t" + literal, accent})
	g, err := GroupFromStyledText(req)
	if err != nil || g.Text != prefix+"    "+literal || !g.AllowTextOverflow || len(g.Occurrences) != 0 ||
		len(g.TextSources) != 3 || g.TextSources[1].Kind != "expanded" ||
		g.TextSources[1].Range != (boxtext.TextRange{Start: 8192, End: 8193}) ||
		g.TextSources[1].Start != 8192 || g.TextSources[1].End != 8196 || g.TextSources[1].Style.Slant != "italic" {
		t.Fatal("incorrect original bytes or preformatted mapping", err)
	}
}

func TestGroupFromStyledTextRejectsInvalidRuns(t *testing.T) {
	s := typestyle.Initial()
	size, paint, current, isolate, pre, rtl := s, s, s, s, s, s
	size.EmSize, paint.Color, current.Color = dimen.Fil, "#zzzzzz", "currentColor"
	isolate.UnicodeBidi, pre.WhiteSpace, rtl.Direction = "isolate", "pre", bidi.RightToLeft
	for _, tc := range []struct {
		name  string
		style styled.Style
		cause error
	}{
		{"missing", nil, nil},
		{"foreign", inline.BoldStyle, nil},
		{"pointer", &s, nil},
		{"typed nil", (*typestyle.Style)(nil), nil},
		{"size", size, dimen.ErrConversion},
		{"color", paint, style.ErrInvalidValue},
		{"unresolved", current, nil},
		{"isolate", isolate, nil},
		{"mixed whitespace", pre, nil},
		{"mixed direction", rtl, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The invalid trailing space would disappear during processing.
			req := authoredParagraph(t, s, authoredRun{" é ", s}, authoredRun{" ", tc.style})
			got, err := GroupFromStyledText(req)
			var e *content.PreparationError
			if !reflect.DeepEqual(got, content.GroupInput{}) || !errors.As(err, &e) ||
				!errors.Is(err, content.ErrInvalidPreparation) || tc.cause != nil && !errors.Is(err, tc.cause) ||
				e.Stage != content.StagePreflight || e.Generated != req.Origin || !e.HasRange ||
				e.Range != (boxtext.TextRange{Start: 4, End: 5}) {
				t.Fatal("invalid run escaped or lost its raw byte location", got, err, e)
			}
		})
	}
}

func TestGroupFromStyledTextRejectsIncompleteInput(t *testing.T) {
	s := typestyle.Initial()
	req := StyledTextRequest{Text: styled.TextFromString("é"), Owner: s, Origin: content.GeneratedOrigin{Name: "label"}}
	got, err := GroupFromStyledText(req)
	var e *content.PreparationError
	if !reflect.DeepEqual(got, content.GroupInput{}) || !errors.As(err, &e) || !e.HasRange ||
		e.Range != (boxtext.TextRange{End: 2}) || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatal("owner silently supplied missing style", err)
	}
	bold := s
	bold.Weight = 700
	req.Text, err = req.Text.Style(s, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	req.Text, err = req.Text.Style(bold, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if g, err := GroupFromStyledText(req); !reflect.DeepEqual(g, content.GroupInput{}) || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatal("style boundary inside rune escaped", err)
	}
	req = authoredParagraph(t, s)
	req.Owner.EmSize = 0
	if g, err := GroupFromStyledText(req); !reflect.DeepEqual(g, content.GroupInput{}) || !errors.As(err, &e) ||
		e.Generated != req.Origin || e.HasRange || !errors.Is(err, dimen.ErrConversion) {
		t.Fatal("invalid owner escaped or lost origin", err)
	}
	req.Owner, req.Origin = s, content.GeneratedOrigin{}
	if g, err := GroupFromStyledText(req); !reflect.DeepEqual(g, content.GroupInput{}) || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatal("unnamed paragraph accepted", err)
	}
	s.WhiteSpace = "pre"
	req = authoredParagraph(t, s, authoredRun{"é\u2028", s})
	if g, err := GroupFromStyledText(req); !reflect.DeepEqual(g, content.GroupInput{}) || !errors.Is(err, boxtext.ErrPreservedSeparator) ||
		!errors.As(err, &e) || e.Generated != req.Origin || e.Stage != content.StageExtraction || !e.HasRange ||
		e.Range != (boxtext.TextRange{Start: 2, End: 5}) {
		t.Fatal("lost whitespace processor diagnostic", err)
	}
}

func TestGroupFromStyledTextServiceAndProducer(t *testing.T) {
	s := typestyle.Initial()
	accent := s
	accent.Color = "#a52244"
	req := authoredParagraph(t, s, authoredRun{"sun", s}, authoredRun{"light", accent})
	input, err := GroupFromStyledText(req)
	if err != nil {
		t.Fatal(err)
	}
	backend, calls := testBackend(t)
	service, err := extension.NewTextService(backend, FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	direct, err := service.PrepareGroup(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	producer, err := extension.NewProducer("caption", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	callback := extension.ProducerFunc(func(r extension.ProduceRequest) (extension.Content, error) {
		g, err := GroupFromStyledText(req)
		if err != nil {
			return extension.Content{}, err
		}
		return r.Services.PrepareGroup(g)
	})
	execution, err := extension.NewExecution(extension.ExecutionConfig{
		TextService: service,
		Producers:   []extension.ProducerBinding{{Producer: producer, Callback: callback}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer execution.Close()
	scoped, err := execution.Produce(t.Context(), producer)
	if err != nil || scoped.Producer() != producer.Capability() {
		t.Fatal("producer did not publish its paragraph", err)
	}
	for _, paragraph := range []extension.Content{direct, scoped} {
		result, err := service.Layout(t.Context(), paragraph, extension.LayoutRequest{Width: 180})
		if err != nil || !result.Progress() || !result.Rest().Empty() {
			t.Fatal("incomplete layout", err)
		}
		f, err := InspectFragment(extensionFragment(result))
		if err != nil || len(f.Groups()) != 1 {
			t.Fatal("missing paragraph", err)
		}
		got, ok := f.Group(f.Groups()[0])
		if !ok || got.Input.Generated != req.Origin || got.Input.Text != "sunlight" ||
			!slices.Equal(got.Input.Paint, input.Paint) || !slices.Equal(got.Input.Styles, input.Styles) {
			t.Fatal("prepared styles or origin changed", got.Input)
		}
	}
	if !slices.Equal(calls.shapes, []shapeCall{{"sunlight", s.EmSize}, {"sunlight", s.EmSize}}) {
		t.Fatal("paint boundary split shaping or layout reshaped the text", calls.shapes)
	}
	checkFinished(t, calls)
}
