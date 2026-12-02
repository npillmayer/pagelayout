package typography

import (
	"reflect"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestRealFontExtensionChildren(t *testing.T) {
	for _, tc := range []struct {
		name, policy, body string
		width, height      float32
		nextWidth          float32
		paragraph          bool
	}{
		// Gentium's normal line height is about 29.30px; an atomic line is
		// about 36.62px. These receivers admit exactly one such line.
		{"block manual carry", "manual", "co&shy;operate", 30, 30, 120, false},
		{"block accepted atomic", "none", `<span style="display:inline-block;width:50%">One</span> <span style="display:inline-block;width:50%">Two</span>`, 100, 40, 80, false},
		{"paragraph manual carry", "manual", "co&shy;operate", 30, 30, 120, true},
		{"paragraph accepted atomic", "none", `<span style="display:inline-block;width:50%">One</span> <span style="display:inline-block;width:50%">Two</span>`, 100, 40, 80, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
			recipe := &lifetimeRecipe{}
			backend.config.Hyphenator = recipe
			doc := load(t, `<body style="font-size:20px;hyphens:`+tc.policy+`"><section>`+tc.body+`</section><p>TAIL</p></body>`)
			prepared, session, err := content.Prepare(doc, backend)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			service, err := extension.NewLayoutService(prepared, session, FittingAdapter())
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
				t.Fatal("real-font prefix", first.Progress(), first.Rest().Empty(), err)
			}
			before := first.Fragment().Geometry()
			prefix, err := InspectFragment(first.Fragment())
			if err != nil {
				t.Fatal(err)
			}
			firstGroup, _ := prefix.Group(prefix.Groups()[0])
			if tc.policy == "manual" {
				replacements := 0
				for _, c := range firstGroup.Coverage {
					if c.Coverage.Kind == paragraph.ReplacementCoverage {
						replacements++
					}
				}
				if replacements == 0 {
					t.Fatal("fixture did not select a discretionary break")
				}
			}
			counts, discoveries := calls.counts(), recipe.discoveries
			items, err := first.Rest().Items()
			if err != nil || len(items) != 2 {
				t.Fatal("parent remainder", items, err)
			}
			item, _ := items[0].Info()
			if !item.Continued {
				t.Fatal("fixture did not leave a continued block")
			}
			child, err := items[0].Content()
			if err != nil {
				t.Fatal(err)
			}
			if tc.paragraph {
				paragraphs, err := child.Items()
				if err != nil || len(paragraphs) != 1 {
					t.Fatal("paragraph item", err)
				}
				child, err = paragraphs[0].Content()
				if err != nil {
					t.Fatal(err)
				}
				if leaves, err := child.Items(); err != nil || len(leaves) != 0 {
					t.Fatal("paragraph leaf", err)
				}
			}
			if err != nil || calls.counts() != counts || recipe.discoveries != discoveries {
				t.Fatal("extraction invoked preparation/shaping", err)
			}
			last, err := service.Fill(t.Context(), child, extension.FillRequest{Width: tc.nextWidth, Height: 300, Policy: extension.MostProgress})
			if err != nil || !last.Progress() || !last.Rest().Empty() {
				t.Fatal("child completion", last, err)
			}
			frozen, err := InspectFragment(last.Fragment())
			if err != nil {
				t.Fatal(err)
			}
			suffixGroup, _ := frozen.Group(frozen.Groups()[0])
			if tc.paragraph {
				if last.Fragment().Root() != suffixGroup.Input.Group || len(last.Fragment().Containers()) != 0 {
					t.Fatal("paragraph root/container output")
				}
				if _, ok := last.Fragment().Geometry()[suffixGroup.Input.Owner]; ok {
					t.Fatal("paragraph published source owner geometry")
				}
				if selected := last.Fragment().SelectedRoot(); !selected.Valid() || selected.Box() != suffixGroup.Input.Group {
					t.Fatal("paragraph selected root")
				}
			}
			if paragraphPoint(suffixGroup.Info.From) != paragraphPoint(firstGroup.Info.To) {
				t.Fatal("child lost exact paragraph carry")
			}
			if tc.policy == "none" {
				firstAtomic, secondAtomic := firstGroup.Input.Atomics[0], firstGroup.Input.Atomics[1]
				if before[firstAtomic].Content.W != 50 || last.Fragment().Geometry()[secondAtomic].Content.W != 40 {
					t.Fatal("atomic geometry did not preserve old/new receiving widths")
				}
				if _, ok := last.Fragment().Geometry()[firstAtomic]; ok {
					t.Fatal("consumed atomic was republished")
				}
			}
			if _, ok := last.Fragment().Geometry()[doc.Residual().Root]; ok {
				t.Fatal("child has parent geometry")
			}
			// Independently resume the original parent fitter. Its first groups
			// provide a source-coverage and rendering reference for this child;
			// the following TAIL group must be absent from the child result.
			native, err := content.NewFitter(prepared, session, doc.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			nativeFirst := fitted(t, prepared, session, native, fitRequest(tc.width, tc.height, content.FitContinuation{}))[0]
			nativeLast := fitted(t, prepared, session, native, fitRequest(tc.nextWidth, 300, nativeFirst.Continuation()))[0].Fragment()
			if len(nativeLast.Groups()) != len(frozen.Groups())+1 {
				t.Fatal("child boundary did not exclude following paragraph")
			}
			proofs := realFragmentProofs(t, frozen)
			referenceProofs := realFragmentProofs(t, nativeLast)
			for i, id := range frozen.Groups() {
				got, _ := frozen.Group(id)
				want, _ := nativeLast.Group(nativeLast.Groups()[i])
				if got.Input.Group != want.Input.Group || !reflect.DeepEqual(got.Coverage, want.Coverage) || !reflect.DeepEqual(got.Info, want.Info) || !reflect.DeepEqual(proofs[i], referenceProofs[i]) {
					t.Fatal("scoped carry differs from native parent resumption", i)
				}
			}
			if !reflect.DeepEqual(before, first.Fragment().Geometry()) {
				t.Fatal("old parent fragment changed")
			}
			if err := service.Close(); err != nil {
				t.Fatal(err)
			}
			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
			calls.sealed.Store(true)
			if !reflect.DeepEqual(proofs, realFragmentProofs(t, frozen)) {
				t.Fatal("frozen child rendering changed after closure")
			}
		})
	}
}
