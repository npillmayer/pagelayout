package content_test

import (
	"errors"
	"strings"
	"testing"

	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestStructuredTypography(t *testing.T) {
	services := glyphot.Services{}
	face, err := services.Load(t.Context(), "../../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{
		Default: face.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{face},
	}, services)
	if err != nil {
		t.Fatal(err)
	}
	streams := 0
	backend, err := typography.New(typography.Config{Resolver: mapper, NewShaper: func() (contracts.StreamingShaper, error) {
		streams++
		return glyphot.NewStream(32)
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Force a ranged preflight error in the second occurrence. Both share a
	// name and host. The location must still identify this exact paragraph.
	const mixedSource = `<body style="hyphens:none"><p>A</p><section></section><p>B</p>`
	makeDocument := func(policy string) *content.Document {
		style := textstyle.Initial()
		style.Hyphens = "none"
		h := content.TextRequest{Text: "Warning", Style: style, Origin: content.GeneratedOrigin{Name: "warning"}}
		body := h
		body.Text, body.Style.Hyphens = "  café", policy
		warning, err := content.NewStructure(content.ParagraphGroup{
			Paragraphs: []content.StructuredParagraph{{Text: h}, {Text: body}}, KeepTogether: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		doc, err := content.Load(strings.NewReader(mixedSource), content.LoadOptions{
			ResolveStructure: func(src content.SourceInfo) (content.Structure, bool, error) {
				return warning, src.Name == "section", nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	doc := makeDocument("manual")
	body := doc.Groups(1)[2]
	p, session, err := content.Prepare(doc, backend)
	var e *content.PreparationError
	if p != nil || session != nil || streams != 0 || !errors.Is(err, contracts.ErrIllegalArguments) ||
		!errors.As(err, &e) || e.Stage != content.StagePreflight || e.Group != body.Group || e.Owner != body.Owner ||
		e.Generated != body.Generated || e.Source != body.Source || e.Source.Path == "" || !e.HasRange ||
		e.Range != (boxtext.TextRange{Start: 2, End: 7}) {
		t.Fatalf("wrong generated preflight location or premature shaping: %+v, %d streams", e, streams)
	}
	doc = makeDocument("none")
	p, session, err = content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if p.Document().SourceID() != doc.SourceID() || len(p.Groups()) != 4 || streams == 0 {
		t.Fatal("expected shaped HTML and generated paragraphs in one preparation")
	}
}
