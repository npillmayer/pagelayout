package typography

import (
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	domdimen "github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestDimensionConversionPreservesLocatedCauses(t *testing.T) {
	b, _ := testBackend(t)
	d := load(t, `<body style="hyphens:none;margin:0">a</body>`)
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := d.Residual().Root
	f, err := content.NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(float64(dimen.Fil) / 49152)} {
		full, layoutErr := Layout(p, s, root, LayoutRequest{width, paragraph.FirstFit})
		choices, fitErr := Fit(t.Context(), p, s, f, fitRequest(width, 100, content.FitContinuation{}))
		if full != nil || choices != nil {
			t.Fatal("invalid width published output")
		}
		for i, err := range []error{layoutErr, fitErr} {
			var located *content.PreparationError
			if !errors.Is(err, contracts.ErrIllegalArguments) || !errors.Is(err, dimen.ErrConversion) || !errors.As(err, &located) || located.Owner != root {
				t.Fatal("lost conversion cause/location", err)
			}
			wantStage := content.StageLayout
			if i == 1 {
				wantStage = content.StageFitting
			}
			if located.Stage != wantStage {
				t.Fatal("wrong failure stage", located.Stage)
			}
		}
	}
	// Signed margins remain valid; a negative size must fail before rounding
	// could erase its sign. The dimension library itself accepts signed values.
	if got, err := cssToDU(-1.0/32768, true, dimen.Nearest); err != nil || got != -2 {
		t.Fatal(got, err)
	}
	if _, err := cssToDU(-math.SmallestNonzeroFloat32, false, dimen.Nearest); !errors.Is(err, contracts.ErrIllegalArguments) {
		t.Fatal("negative size", err)
	}
	if full, err := Layout(p, s, root, LayoutRequest{100, paragraph.FirstFit}); err != nil || full == nil {
		t.Fatal("failed conversion poisoned preparation", err)
	}

	style := textstyle.Initial()
	style.FontSize = domdimen.DU(dimen.Fil)
	if _, err := mapStyle(style); !errors.Is(err, khipu.ErrUnsupportedPolicy) || !errors.Is(err, dimen.ErrConversion) {
		t.Fatal("lost font-size conversion cause", err)
	}
}

func TestLayoutAndFitRetainWidthQuantization(t *testing.T) {
	b, _ := testBackend(t)
	d := load(t, `<body style="hyphens:none;margin:0;font-size:20px">a</body>`)
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := d.Residual().Root
	// This exactly represented CSS width has a fractional remainder of .75 DU.
	// Diagnostic complete layout keeps nearest; finite fitting keeps floor.
	width := float32(20 + 1.0/65536)
	full, err := Layout(p, s, root, LayoutRequest{width, paragraph.FirstFit})
	if err != nil {
		t.Fatal(err)
	}
	g, _ := full.Group(full.Groups()[0].Group)
	if got := g.Paragraph.VList.Lines()[0].Horizontal.TargetWidth; got != 20*49152+1 {
		t.Fatal("layout rounding changed", got)
	}
	f, err := content.NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	choices := fitted(t, p, s, f, fitRequest(width, 100, content.FitContinuation{}))
	if len(choices) == 0 || !choices[0].Complete() {
		t.Fatal("no complete fit")
	}
	fragment := choices[0].Fragment()
	group, _ := fragment.Group(fragment.Groups()[0])
	if got := group.Paragraph.Lines()[0].Horizontal.TargetWidth; got != 20*49152 {
		t.Fatal("fitting rounding changed", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if g.Paragraph.VList.Lines()[0].Horizontal.TargetWidth != 20*49152+1 || group.Paragraph.Lines()[0].Horizontal.TargetWidth != 20*49152 {
		t.Fatal("closure changed retained widths")
	}
}
