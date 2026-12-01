package template

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestPreferredGeometryDefersArrangementChecks(t *testing.T) {
	// Both CSS preferences resolve independently, but overlap by 20px. The
	// fixed loader must still reject them; only the internal numeric stage may
	// inspect and validate a different arrangement without restyling.
	v := validatedHTML(t, `<html><head><style>
.page { width:100px; height:100px }
.frame { position:fixed; left:0; width:100px }
#main { top:0; height:80px; flow-from:main }
#notes { top:60px; height:40px; flow-from:notes }
</style></head><body><template id="stacked" data-type="page"><div class="page">
<div id="main" class="frame"></div><div id="notes" class="frame"></div>
</div></template></body></html>`)
	page := v.templates[0]
	viewport := Rect{W: 100, H: 100}
	preferred, ds := resolvePreferredFrames(page.frames, viewport)
	if len(ds) != 0 || len(preferred) != 2 {
		t.Fatalf("preferences rejected before arrangement validation: %+v", ds)
	}
	for i, want := range []Rect{{W: 100, H: 80}, {Y: 60, W: 100, H: 40}} {
		if preferred[i].borderBox != want || preferred[i].contentBox != want || preferred[i].id != frameID(i+1) || preferred[i].source != page.frames[i].source {
			t.Fatalf("preferred frame %d: %+v", i, preferred[i])
		}
	}
	before := slices.Clone(preferred)
	ds = validateArrangement(viewport, preferred)
	if len(ds) != 1 || ds[0].code != codeGeometryOverlap || ds[0].source != page.frames[1].source {
		t.Fatalf("overlapping preferences accepted: %+v", ds)
	}
	if c, err := compileTemplates(v, nil, nil, nil); c != nil || err == nil || !reflect.DeepEqual(errorDiagnostics(t, err), ds) {
		t.Fatalf("fixed compilation changed its overlap rejection: %v", err)
	}

	arranged := slices.Clone(preferred)
	arranged[0].borderBox.H, arranged[0].contentBox.H = 60, 60
	if ds := validateArrangement(viewport, arranged); len(ds) != 0 {
		t.Fatalf("touching frames rejected: %+v", ds)
	}
	if !reflect.DeepEqual(preferred, before) {
		t.Fatal("arrangement validation or editing changed preferred geometry")
	}
}

func TestCompileMixedGeometryFailures(t *testing.T) {
	input := `<html><head><style>
.page { width:300px; height:200px }
.frame { position:fixed; left:320px; top:0; width:80px; height:30px; flow-from:main }
</style></head><body><template id="a" data-type="page"><div class="page">
<div class="frame"></div><div class="frame"></div>
<div class="frame" style="left:320px;right:-30px;width:auto;padding:3px;border:2px solid"></div>
<div class="frame" style="left:321px"></div><div class="frame" style="left:322px"></div>
</div></template><template id="b" data-type="page"><div class="page">
<div class="frame"></div></div></template></body></html>`
	v := validatedHTML(t, input)
	page := v.templates[0]
	page.frames[1].constraints.Width = layout.Length{Kind: layout.LenAuto}
	// An invalid page suppresses its frame resolution, but does not suppress
	// independent failures in other definitions.
	v.templates[1].page.width = 0
	v.templates[1].frames[0].constraints.Width = layout.Length{Kind: layout.LenAuto}

	preferred, ds := resolvePreferredFrames(page.frames, Rect{W: 300, H: 200})
	if len(preferred) != 4 || len(ds) != 1 || ds[0].code != codeGeometryContent || !errors.Is(ds[0].cause, layout.ErrFixedContentDependency) {
		t.Fatalf("preferred resolution mixed input and arrangement failures: %+v %+v", preferred, ds)
	}
	for i, id := range []frameID{1, 3, 4, 5} {
		if preferred[i].id != id {
			t.Fatalf("frame identity changed after a resolution failure: %+v", preferred)
		}
	}
	if preferred[1].contentBox.W != 0 || preferred[1].borderBox.W != 10 {
		t.Fatalf("zero receiver preference was discarded or altered: %+v", preferred[1])
	}

	c, err := compileTemplates(v, nil, nil, nil)
	if c != nil || !errors.Is(err, layout.ErrFixedContentDependency) {
		t.Fatalf("partial publication or lost cause: %v", err)
	}
	ds = errorDiagnostics(t, err)
	want := []struct {
		frame   int // One-based; zero identifies the second template's page.
		code    diagnosticCode
		earlier int
	}{
		{1, codeGeometryBounds, 0},
		{2, codeGeometryContent, 0},
		{3, codeGeometryReceiving, 0},
		{4, codeGeometryBounds, 0},
		{4, codeGeometryOverlap, 1},
		{5, codeGeometryBounds, 0},
		{5, codeGeometryOverlap, 1},
		{5, codeGeometryOverlap, 4},
		{0, codeGeometryInvalid, 0},
	}
	if len(ds) != len(want) {
		t.Fatalf("diagnostics = %v", err)
	}
	for i, w := range want {
		source := v.templates[1].page.source
		if w.frame != 0 {
			source = page.frames[w.frame-1].source
		}
		if ds[i].code != w.code || ds[i].source != source || ds[i].stage != stageGeometry {
			t.Errorf("diagnostic %d = %+v; want %s at %+v", i, ds[i], w.code, source)
		}
		if w.earlier != 0 {
			message := fmt.Sprintf("frame %d overlaps frame %d at %s", w.frame, w.earlier, page.frames[w.earlier-1].source.path)
			if ds[i].message != message {
				t.Errorf("overlap comparison/order changed: %q; want %q", ds[i].message, message)
			}
		}
	}
}

func TestGeometryStagesOwnValues(t *testing.T) {
	v := validatedHTML(t, profileHTML("", "", `padding:3px;border:2px solid`))
	page := v.templates[0]
	frames, ds := resolvePreferredFrames(page.frames, Rect{W: page.page.width, H: page.page.height})
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	geometries := []templateGeometry{{id: page.id, page: page.page, frames: frames}}
	before := slices.Clone(frames)
	page.frames[0].flow = "changed"
	page.frames[0].constraints.Fixed.Insets.Left.Value = 999
	page.frames[0].paint.borders[0].style = "changed"
	page.frames[0].source.path = "changed"
	page.page.width = 999
	page.page.source.path = "changed"
	page.frames = nil
	if !reflect.DeepEqual(frames, before) || geometries[0].page.width != 300 || geometries[0].page.source.path == "changed" {
		t.Fatal("numeric geometry retained mutable CSS inputs")
	}
	if ds := validateArrangement(Rect{W: 300, H: 200}, frames); len(ds) != 0 {
		t.Fatal(ds)
	}
	c := buildCatalog([]catalogInput{{geometry: geometries[0], preferred: frames}})
	a, _ := c.Lookup("a")
	compiled, p := a.Frames(), a.Page()
	geometries[0].id = "changed"
	geometries[0].page.width = 999
	geometries[0].page.source.path = "changed"
	frames[0].flow = "changed"
	frames[0].borderBox.X = 999
	frames[0].contentBox.W = 999
	frames[0].padding.Left = 999
	frames[0].paint.borders[0].style = "changed"
	frames[0].source.path = "changed"
	geometries[0].frames = nil
	if !reflect.DeepEqual(a.Frames(), compiled) || a.Page() != p || a.ID() != "a" || !reflect.DeepEqual(a.FramesForFlow("Main"), compiled) {
		t.Fatal("catalog retained mutable arrangement storage")
	}
}

func TestCompilePreservesGeometryCauses(t *testing.T) {
	for _, tc := range []struct {
		code  diagnosticCode
		cause error
		edit  func(*frameInput)
	}{
		{codeGeometryContent, layout.ErrFixedContentDependency, func(f *frameInput) { f.constraints.Width = layout.Length{Kind: layout.LenAuto} }},
		{codeGeometryPosition, layout.ErrUnsupportedPosition, func(f *frameInput) { f.constraints.Fixed.Insets.Left = layout.Length{Kind: layout.LenAuto} }},
		{codeGeometryResolve, layout.ErrInvalidFixedGeometry, func(f *frameInput) { f.constraints.Width.Value = float32(math.NaN()) }},
	} {
		// Exercise the compiler's upstream failure mapping without changing the
		// stricter template authoring profile or injecting a public geometry engine.
		v := validatedHTML(t, profileHTML("", "", ""))
		tc.edit(&v.templates[0].frames[0])
		c, err := compileTemplates(v, nil, nil, nil)
		if c != nil || !errors.Is(err, tc.cause) {
			t.Fatalf("partial result/lost cause: %v", err)
		}
		ds := errorDiagnostics(t, err)
		if len(ds) != 1 || ds[0].stage != stageGeometry || ds[0].code != tc.code || ds[0].source != v.templates[0].frames[0].source {
			t.Fatalf("bad geometry diagnostic: %v", err)
		}
	}
}

func TestCompiledDataDetachedFromInputs(t *testing.T) {
	v := validatedHTML(t, profileHTML("", "", `padding:3px;border:2px solid`))
	c, err := compileTemplates(v, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := c.Lookup("a")
	before, p := a.Frames(), a.Page()
	v.templates[0].id = "changed"
	v.templates[0].page.width = 999
	v.templates[0].page.source.path = "changed"
	f := &v.templates[0].frames[0]
	f.flow = "changed"
	f.constraints.Fixed.Insets.Left.Value = 999
	f.paint.borders[0].style = "changed"
	f.source.path = "changed"
	v.templates = nil
	v.byID = nil
	if !reflect.DeepEqual(a.Frames(), before) || a.Page() != p || a.ID() != "a" || len(a.FramesForFlow("Main")) != 1 {
		t.Fatal("catalog retained mutable compilation input")
	}
}

func TestGeometryPrecisionPolicy(t *testing.T) {
	for _, size := range []float32{.3, 100, 40000} {
		page := Rect{W: size, H: size}
		tol := geometryTolerance(page)
		if !containsRect(rectangle64(page), rectangle64(Rect{X: float32(-tol / 2), W: size / 2, H: size / 2}), tol) || containsRect(rectangle64(page), rectangle64(Rect{X: float32(-2 * tol), W: size / 2, H: size / 2}), tol) {
			t.Fatalf("bounds tolerance at %g: %g", size, tol)
		}
		a := Rect{W: size / 2, H: size / 2}
		if overlaps(rectangle64(a), rectangle64(Rect{X: float32(float64(size/2) - tol/2), W: size / 2, H: size / 2}), tol) || !overlaps(rectangle64(a), rectangle64(Rect{X: float32(float64(size/2) - 2*tol), W: size / 2, H: size / 2}), tol) {
			t.Fatalf("overlap tolerance at %g: %g", size, tol)
		}
	}
	for _, size := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
		v := validatedHTML(t, profileHTML("", "", ""))
		v.templates[0].page.width = size
		if c, err := compileTemplates(v, nil, nil, nil); c != nil || err == nil || errorDiagnostics(t, err)[0].code != codeGeometryInvalid {
			t.Fatal("invalid viewport published")
		}
	}
}
