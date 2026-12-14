package typography

import (
	"errors"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	typestyle "github.com/npillmayer/typography/style"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestSuppliedTextBackendFailureKeepsOriginAndPriorContent(t *testing.T) {
	for _, mode := range []string{"coverage", "unavailable face", "shaping"} {
		t.Run(mode, func(t *testing.T) {
			b, calls := testBackend(t)
			style := textstyle.Initial()
			style.Hyphens = "none"
			request := content.TextRequest{Text: "Page 7", Style: style, Origin: content.GeneratedOrigin{Name: "folio"}}
			good, session, err := content.PrepareText(request, b)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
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
			bad, failed, err := content.PrepareText(request, b)
			var located *content.PreparationError
			if bad != nil || failed != nil || !errors.Is(err, calls.cause) || !errors.As(err, &located) || located.Generated != request.Origin || located.Source != (content.SourceRef{}) || located.Stage != wantStage {
				t.Fatal("lost generated failure location", bad, err)
			}
			calls.failRune, calls.failCheck, calls.failShape = 0, 0, 0
			checkPreparedParagraph(t, good, session, 100)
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
	prior, firstSession, err := content.PrepareGroup(input, rec)
	if err != nil {
		t.Fatal(err)
	}
	defer firstSession.Close()
	for _, stage := range []content.PreparationStage{"itemization", content.StagePreparation} {
		if stage == "itemization" {
			calls.failRune = 'r'
		} else {
			calls.failShape = calls.created + 1
		}
		bad, failed, err := content.PrepareGroup(input, rec)
		var detail *content.PreparationError
		if bad != nil || failed != nil || !errors.Is(err, calls.cause) || !errors.As(err, &detail) ||
			detail.Group != input.Group || detail.Owner != input.Owner || detail.Source != input.Source ||
			detail.Generated != input.Generated || detail.Stage != stage || len(rec.handles) != 1 || rec.handles[0].paragraph == nil {
			t.Fatal("lost failure location or changed the live preparation", stage, err)
		}
		checkFinished(t, calls)
		calls.failRune, calls.failShape = 0, 0
	}
	retry, secondSession, err := content.PrepareGroup(input, rec)
	if err != nil {
		t.Fatal(err)
	}
	defer secondSession.Close()
	checkPreparedParagraph(t, prior, firstSession, 180)
	checkPreparedParagraph(t, retry, secondSession, 180)
	if err := errors.Join(firstSession.Close(), secondSession.Close()); err != nil || rec.calls != 4 || len(rec.handles) != 2 {
		t.Fatal("unexpected preparation count or cleanup", rec.calls, err)
	}
	checkFinished(t, calls)
	for _, h := range rec.handles {
		if h.paragraph != nil || h.input.Group.Valid() || h.bindings != nil {
			t.Fatal("closed session retained a prepared paragraph")
		}
	}
}

func checkPreparedParagraph(t *testing.T, p *content.PreparedSnapshot, s *content.PreparationSession, width float32) {
	t.Helper()
	f, err := content.NewFitter(p, s, p.Groups()[0].Owner)
	if err != nil {
		t.Fatal(err)
	}
	choices := fitted(t, p, s, f, fitRequest(width, 300, content.FitContinuation{}))
	if len(choices) == 0 || !choices[0].Progress() || !choices[0].Complete() {
		t.Fatal("failed to reuse prepared paragraph")
	}
}
