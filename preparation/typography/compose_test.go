package typography

import (
	"reflect"
	"testing"

	"github.com/npillmayer/pagelayout/content"
)

func TestCompositionRejectsCompletedLocalOverflowRealFont(t *testing.T) {
	for _, tc := range []struct{ name, source string }{
		{"paragraph", `<aside style="flow-into:notes;width:1px"><span style="color:red">W</span><span style="color:blue">i</span></aside>`},
		{"atomic-interior", `<aside style="flow-into:notes;width:120px"><span style="display:inline-block;width:1px"><span style="color:red">W</span><span style="color:blue">i</span></span></aside>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
			d := load(t, `<body style="hyphens:none;font-size:20px">`+tc.source+`</body>`)
			p, session, err := content.Prepare(d, backend)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })
			f, err := content.NewFitter(p, session, d.Branches("notes")[0].Root)
			if err != nil {
				t.Fatal(err)
			}
			finite, err := content.Fit(t.Context(), p, session, f, content.FitRequest{Width: 300, Height: 100}, FittingAdapter())
			if err != nil || len(finite) != 0 {
				t.Fatalf("finite fit: %d choices, %v", len(finite), err)
			}
			complete, err := content.Fit(t.Context(), p, session, f, content.FitRequest{Width: 300, Complete: true}, FittingAdapter())
			if err != nil || len(complete) != 1 || !complete[0].Complete() {
				t.Fatalf("completion: %d choices, %v", len(complete), err)
			}
			part := complete[0].Fragment()
			before := part.Paragraphs()
			counts := calls.counts()
			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
			calls.sealed.Store(true)
			composed, err := content.ComposeFragments(300, 100, []*content.FitFragment{part})
			if err != nil || composed.Fits {
				t.Fatal("composition accepted locally overfull real text", err)
			}
			if calls.counts() != counts || !reflect.DeepEqual(before, part.Paragraphs()) {
				t.Fatal("composition changed retained text or reentered preparation")
			}
			bundle, err := InspectFragment(composed.Fragments[0])
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, id := range bundle.Groups() {
				g, _ := bundle.Group(id)
				if g.Input.Text == "Wi" {
					found = true
					if len(g.Input.Paint) != 2 || g.Input.Paint[0].Start != 0 || g.Input.Paint[0].End != 1 || g.Input.Paint[0].Color.R != 255 || g.Input.Paint[1].Start != 1 || g.Input.Paint[1].End != 2 || g.Input.Paint[1].Color.B != 255 || len(g.Coverage) == 0 || len(g.Paragraph.Lines()) != 1 {
						t.Fatal("rejected composition lost frozen source/paint/line evidence", g)
					}
				}
			}
			if !found {
				t.Fatal("missing retained overfull paragraph")
			}
		})
	}
}
