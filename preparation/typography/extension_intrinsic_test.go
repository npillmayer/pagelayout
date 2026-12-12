package typography

import (
	"context"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
)

type intrinsicRequestFact struct {
	hasCheckpoint bool
	consumed      int
}

type intrinsicRecording struct {
	content.GroupFitter
	requests []intrinsicRequestFact
}

func (b *intrinsicRecording) MeasureGroup(ctx context.Context, h content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	b.requests = append(b.requests, intrinsicRequestFact{r.Checkpoint != nil, len(r.ConsumedAtomics)})
	return b.GroupFitter.MeasureGroup(ctx, h, r)
}
func extensionChild(t testing.TB, c extension.Content, index int) extension.Content {
	t.Helper()
	items, err := c.Items()
	if err != nil || len(items) <= index {
		t.Fatal("items", err)
	}
	c, err = items[index].Content()
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func TestRealFontIntrinsicRemainders(t *testing.T) {
	for _, tc := range []struct {
		name, policy, body string
		width, height      float32
		want               *layout.IntrinsicWidths
		unsupported        bool
	}{
		{"manual carry", "manual", "co&shy;operate", 30, 30, nil, false},
		{"consumed percentage atomic", "none", `<span style="display:inline-block;width:50%">A</span> <span style="display:inline-block;width:80px">B</span>`, 100, 40, &layout.IntrinsicWidths{MinContent: 80, MaxContent: 80}, false},
		{"remaining percentage atomic", "none", `<span style="display:inline-block;width:80px">A</span> <span style="display:inline-block;width:50%">B</span>`, 100, 40, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
			backend.config.Hyphenator = &lifetimeRecipe{}
			doc := load(t, `<body style="font-size:20px;hyphens:`+tc.policy+`"><section>`+tc.body+`</section><p>TAIL</p></body>`)
			prepared, session, err := content.Prepare(doc, backend)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			recorder := &intrinsicRecording{GroupFitter: FittingAdapter()}
			service, err := extension.NewLayoutService(prepared, session, recorder)
			if err != nil {
				t.Fatal(err)
			}
			defer service.Close()
			whole, err := extension.NewContent(prepared, doc.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			first, err := service.Fill(t.Context(), whole, extension.FillRequest{Width: tc.width, Height: tc.height, Policy: extension.MostProgress})
			if err != nil || !first.Progress() || first.Rest().Empty() {
				t.Fatal("prefix", err)
			}
			frozen, err := InspectFragment(extensionFragment(first))
			if err != nil {
				t.Fatal(err)
			}
			proofs := realFragmentProofs(t, frozen)
			before := extensionGeometry(extensionFragment(first))
			block := extensionChild(t, first.Rest(), 0)
			para := extensionChild(t, block, 0)
			var want layout.IntrinsicWidths
			if tc.want != nil {
				want = *tc.want
			} else if !tc.unsupported {
				// Independent prepared source for the committed post-break spelling.
				refdoc := load(t, `<body style="font-size:20px;hyphens:none">operate</body>`)
				rp, rs, err := content.Prepare(refdoc, backend)
				if err != nil {
					t.Fatal(err)
				}
				defer rs.Close()
				want, err = MeasureIntrinsic(rp, rs, refdoc.Residual().Root, layout.ResolveContext{})
				if err != nil {
					t.Fatal(err)
				}
			}
			counts := calls.counts()
			for _, scope := range []extension.Content{block, para} {
				for _, width := range []float32{100, 200} {
					recorder.requests = nil
					got, err := service.Intrinsic(t.Context(), scope, extension.IntrinsicRequest{Width: width})
					if tc.unsupported {
						if err == nil || got != (layout.IntrinsicWidths{}) {
							t.Fatal("unresolved percentage measured", got, err)
						}
						continue
					}
					if err != nil || math.Abs(float64(got.MinContent-want.MinContent)) > 1e-4 || math.Abs(float64(got.MaxContent-want.MaxContent)) > 1e-4 {
						t.Fatal("suffix", got, err, "want", want)
					}
					if len(recorder.requests) != 1 || !recorder.requests[0].hasCheckpoint {
						t.Fatal("missing exact group request", recorder.requests)
					}
					if tc.want != nil && recorder.requests[0].consumed != 1 {
						t.Fatal("consumed atomic was not excluded")
					}
				}
			}
			if calls.counts() != counts {
				t.Fatal("measurement consulted shaping/vertical services", counts, calls.counts())
			}
			if !reflect.DeepEqual(before, extensionGeometry(extensionFragment(first))) {
				t.Fatal("prefix geometry changed")
			}
			last, err := service.Layout(t.Context(), block, extension.LayoutRequest{Width: 200})
			if err != nil || !last.Rest().Empty() {
				t.Fatal("measurement damaged resumption", err)
			}
			service.Close()
			session.Close()
			calls.sealed.Store(true)
			if !reflect.DeepEqual(proofs, realFragmentProofs(t, frozen)) {
				t.Fatal("frozen rendering changed")
			}
		})
	}
}

func TestRealFontIntrinsicWholeAndContinuedFixedBlock(t *testing.T) {
	backend, _, _ := realBackend(t, "GentiumPlus-R.ttf")
	doc := load(t, `<body style="font-size:20px;hyphens:none"><section style="width:100px;padding:2px 5px">Alpha beta gamma delta epsilon</section></body>`)
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	recorder := &intrinsicRecording{GroupFitter: FittingAdapter()}
	s, err := extension.NewLayoutService(p, session, recorder)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	whole, err := extension.NewContent(p, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	block := extensionChild(t, whole, 0)
	first, err := s.Fill(t.Context(), block, extension.FillRequest{Width: 120, Height: 32, Policy: extension.MostProgress})
	if err != nil || !first.Progress() || first.Rest().Empty() {
		t.Fatal("fixed block prefix", err)
	}
	for _, c := range []extension.Content{block, first.Rest()} {
		w, err := s.Intrinsic(t.Context(), c, extension.IntrinsicRequest{Width: 20})
		if err != nil || w != (layout.IntrinsicWidths{MinContent: 110, MaxContent: 110}) || len(recorder.requests) != 0 {
			t.Fatal("fixed block measured text", w, err)
		}
	}
	para := extensionChild(t, block, 0)
	original, err := s.Intrinsic(t.Context(), para, extension.IntrinsicRequest{})
	if err != nil || original.MaxContent <= 110 {
		t.Fatal("paragraph inherited fixed width", original, err)
	}
	restpara := extensionChild(t, first.Rest(), 0)
	rest, err := s.Intrinsic(t.Context(), restpara, extension.IntrinsicRequest{})
	if err != nil || rest.MaxContent >= original.MaxContent {
		t.Fatal("paragraph prefix repeated", rest, err)
	}
}
