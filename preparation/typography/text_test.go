package typography

import (
	"errors"
	"html"
	"reflect"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
	typestyle "github.com/npillmayer/typography/style"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestSuppliedTextMatchesSourcePreparation(t *testing.T) {
	for _, tc := range []struct{ name, text, policy, direction, font string }{
		{"normal", " Page\t7 and a longer label\nwith spaces ", "normal", "ltr", "GentiumPlus-R.ttf"},
		{"pre", "\nPage\t7\n\nLast line\n", "pre", "ltr", "GentiumPlus-R.ttf"},
		{"rtl", "שלום עולם שלום", "normal", "rtl", "NotoSansHebrew-Regular.ttf"},
		{"empty", "", "normal", "ltr", "GentiumPlus-R.ttf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, calls, _ := realBackend(t, tc.font)
			d := load(t, `<body style="font-size:20px;hyphens:none;white-space:`+tc.policy+`;direction:`+tc.direction+`">`+html.EscapeString(tc.text)+`</body>`)
			p, session, err := content.Prepare(d, b)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			sourceService, err := extension.NewLayoutService(p, session, FittingAdapter())
			if err != nil {
				t.Fatal(err)
			}
			defer sourceService.Close()
			whole, err := extension.NewContent(p, d.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			items, err := whole.Items()
			if err != nil || len(items) != 1 {
				t.Fatal(items, err)
			}
			source, err := items[0].Content()
			if err != nil {
				t.Fatal(err)
			}
			service, err := extension.NewTextService(b, FittingAdapter())
			if err != nil {
				t.Fatal(err)
			}
			defer service.Close()
			origin := content.GeneratedOrigin{Name: tc.name, Template: p.Groups()[0].Owner.SourceIdentity()}
			supplied, err := service.PrepareText(t.Context(), extension.TextRequest{Text: tc.text, Style: p.Groups()[0].TextStyle, Origin: origin})
			if err != nil {
				t.Fatal(err)
			}
			base := calls.counts()
			calls.sealed.Store(true)
			for _, width := range []float32{70, 180} {
				a, err := sourceService.Intrinsic(t.Context(), source, extension.IntrinsicRequest{Width: width})
				if err != nil {
					t.Fatal(err)
				}
				z, err := service.Intrinsic(t.Context(), supplied, extension.IntrinsicRequest{Width: width})
				if err != nil || a != z {
					t.Fatal("intrinsic mismatch", a, z, err)
				}
				left, err := sourceService.Layout(t.Context(), source, extension.LayoutRequest{Width: width})
				if err != nil {
					t.Fatal(err)
				}
				right, err := service.Layout(t.Context(), supplied, extension.LayoutRequest{Width: width})
				if err != nil {
					t.Fatal(err)
				}
				lf, err := InspectFragment(extensionFragment(left))
				if err != nil {
					t.Fatal(err)
				}
				rf, err := InspectFragment(extensionFragment(right))
				if err != nil {
					t.Fatal(err)
				}
				lg, _ := lf.Group(lf.Groups()[0])
				rg, _ := rf.Group(rf.Groups()[0])
				li, _ := left.Box().Info()
				ri, _ := right.Box().Info()
				// Independently prepared paragraphs have different incarnations;
				// compare their logical coordinates and retained geometry.
				rg.Info.From.Incarnation = lg.Info.From.Incarnation
				rg.Info.To.Incarnation = lg.Info.To.Incarnation
				if li.Width != ri.Width || li.Height != ri.Height || lg.Info != rg.Info || lg.Input.Text != rg.Input.Text || !reflect.DeepEqual(lg.Paragraph.Lines(), rg.Paragraph.Lines()) {
					t.Fatal("source/supplied paragraph mismatch", li, ri, lg.Info, rg.Info)
				}
				if rg.Input.Generated != origin || rg.Input.Source != (content.SourceRef{}) || len(rg.Events) != 0 {
					t.Fatal("generated provenance", rg.Input)
				}
				for _, c := range rg.Coverage {
					if c.Generated != origin || c.Source != (content.SourceRef{}) || c.Range.End > uint64(len(tc.text)) {
						t.Fatal("generated coverage", c)
					}
				}
				if _, err := extension.HBox(left.Box(), right.Box()); err != nil {
					t.Fatal("mixed source composition", err)
				}
				if width == 70 && rg.Info.Lines > 1 {
					first, err := service.Fill(t.Context(), supplied, extension.FillRequest{Width: width, Height: ri.Height / 2, Policy: extension.MostProgress})
					if err != nil || !first.Progress() || first.Rest().Empty() {
						t.Fatal("generated prefix", first, err)
					}
					last, err := service.Layout(t.Context(), first.Rest(), extension.LayoutRequest{Width: 180})
					if err != nil || !last.Rest().Empty() {
						t.Fatal("changed-width generated suffix", last, err)
					}
					if _, err := extension.VBox(first.Box(), last.Box()); err != nil {
						t.Fatal("generated disjoint coverage", err)
					}
				}
			}
			if calls.counts() != base {
				t.Fatal("repeated base preparation", base, calls.counts())
			}
		})
	}
}

func TestSuppliedTextBackendFailureKeepsOriginAndPriorContent(t *testing.T) {
	for _, mode := range []string{"coverage", "unavailable face", "shaping"} {
		t.Run(mode, func(t *testing.T) {
			b, calls := testBackend(t)
			s, err := extension.NewTextService(b, FittingAdapter())
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			style := textstyle.Initial()
			style.Hyphens = "none"
			request := extension.TextRequest{Text: "Page 7", Style: style, Origin: extension.GeneratedOrigin{Name: "folio"}}
			good, err := s.PrepareText(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			wantStage := content.StagePreparation
			switch mode {
			case "coverage":
				calls.failRune = 'X'
				wantStage = "itemization"
			case "unavailable face":
				calls.failCheck = calls.created + 1
			case "shaping":
				calls.failShape = calls.created + 1
			}
			request.Text = "X"
			bad, err := s.PrepareText(t.Context(), request)
			var located *content.PreparationError
			if bad.Valid() || !errors.Is(err, calls.cause) || !errors.As(err, &located) || located.Generated != request.Origin || located.Source != (content.SourceRef{}) || located.Stage != wantStage {
				t.Fatal("lost generated failure location", bad, err)
			}
			calls.failRune, calls.failCheck, calls.failShape = 0, 0, 0
			if _, err := s.Layout(t.Context(), good, extension.LayoutRequest{Width: 100}); err != nil {
				t.Fatal("prior input damaged", err)
			}
			checkFinished(t, calls)
		})
	}
}

func TestPrepareGroupBackendFailureAndCleanup(t *testing.T) {
	b, calls := testBackend(t)
	doc := load(t, `<body style="hyphens:none">Read <b>this</b> in <span style="color:red">red</span>.</body>`)
	p, session, err := content.Prepare(doc, b)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	input, _ := p.Input(p.Groups()[0].Group)
	checkGroupBackendFailureAndCleanup(t, b, calls, input)
}

func TestPrepareGroupStyledTextFailureAndCleanup(t *testing.T) {
	regular := typestyle.Initial()
	bold, red := regular, regular
	bold.Weight, red.Color = 700, "red"
	req := authoredParagraph(t, regular, authoredRun{"Read  ", regular}, authoredRun{"this", bold},
		authoredRun{" in ", regular}, authoredRun{"red", red})
	input, err := GroupFromStyledText(req)
	if err != nil || input.Generated != req.Origin || input.Source != (content.SourceRef{}) {
		t.Fatal("expected independently authored paragraph", err)
	}
	b, calls := testBackend(t)
	checkGroupBackendFailureAndCleanup(t, b, calls, input)
}

func checkGroupBackendFailureAndCleanup(t *testing.T, b *Backend, calls *testServices, input content.GroupInput) {
	t.Helper()
	rec := &recordingBackend{Backend: b}
	s, err := extension.NewTextService(rec, FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	prior, err := s.PrepareGroup(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []content.PreparationStage{"itemization", content.StagePreparation} {
		if stage == "itemization" {
			calls.failRune = 'r'
		} else {
			calls.failShape = calls.created + 1
		}
		bad, err := s.PrepareGroup(t.Context(), input)
		var detail *content.PreparationError
		if bad.Valid() || !errors.Is(err, calls.cause) || !errors.As(err, &detail) ||
			detail.Group != input.Group || detail.Owner != input.Owner || detail.Source != input.Source ||
			detail.Generated != input.Generated || detail.Stage != stage || len(rec.handles) != 1 || rec.handles[0].paragraph == nil {
			t.Fatal("lost failure location or changed the live preparation", stage, err)
		}
		checkFinished(t, calls)
		calls.failRune, calls.failShape = 0, 0
	}
	retry, err := s.PrepareGroup(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []extension.Content{prior, retry} {
		got, err := s.Layout(t.Context(), c, extension.LayoutRequest{Width: 180})
		if err != nil || !got.Progress() || !got.Rest().Empty() {
			t.Fatal("failed to reuse prepared paragraph", err)
		}
	}
	if err := s.Close(); err != nil || rec.calls != 4 || len(rec.handles) != 2 {
		t.Fatal("unexpected preparation count or cleanup", rec.calls, err)
	}
	checkFinished(t, calls)
	for _, h := range rec.handles {
		if h.paragraph != nil || h.input.Group.Valid() || h.bindings != nil {
			t.Fatal("closed service retained a prepared paragraph")
		}
	}
}
