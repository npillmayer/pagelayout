package typography

import (
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
)

func TestRealFontMarkerlessListRetainedOutput(t *testing.T) {
	const source = `<style>
body {font-size:20px;hyphens:none} .list {list-style:none;padding-left:24px}
.item {margin-bottom:4px} .paint {color:#b02030}
</style><ul class="list"><li class="item">office <span class="paint">café</span> alpha beta gamma delta epsilon</li><li class="item" style="list-style-position:inside"></li><li class="item">Third item<ul class="list"><li class="item" style="list-style-position:inside">nested words</li></ul></li></ul>`
	type evidence struct {
		widths   layout.IntrinsicWidths
		geometry map[layout.BoxID]layout.LayoutGeometry
		proofs   []*render.ParagraphProof
		texts    []string
	}
	run := func(html string) evidence {
		d, err := content.Load(strings.NewReader(html), content.LoadOptions{SourceName: "list.html"})
		if err != nil {
			t.Fatal(err)
		}
		b, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
		p, s, err := content.Prepare(d, b)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		base := calls.counts()
		var ev evidence
		ev.widths, err = MeasureIntrinsic(p, s, d.Residual().Root, layout.ResolveContext{})
		if err != nil {
			t.Fatal(err)
		}
		r, err := Layout(p, s, d.Residual().Root, LayoutRequest{160, paragraph.FirstFit})
		if err != nil {
			t.Fatal(err)
		}
		ev.proofs = realProofs(t, r)
		ev.geometry = map[layout.BoxID]layout.LayoutGeometry{}
		for b, geom := range r.Geometry() {
			info, _ := b.Info()
			ev.geometry[info.ID] = geom
			if info.Constraints.List != nil {
				info.Constraints.List.Type = layout.ListMarkerSquare
			}
		}
		for _, g := range r.Groups() {
			v, _ := r.Group(g.Group)
			ev.texts = append(ev.texts, v.Input.Text)
			if len(v.Input.Occurrences) != 0 || len(v.Paragraph.VList.AtomicPlacements()) != 0 {
				t.Fatal("list inserted atomic/source markers")
			}
			if v.Input.Text == "" && len(v.Paragraph.VList.Lines()) != 0 {
				t.Fatal("empty markerless item forced a line")
			}
			for i := range v.Input.Paint {
				v.Input.Paint[i].Color.R ^= 255
			}
		}
		if failed, err := Layout(p, s, d.Residual().Root, LayoutRequest{-1, paragraph.FirstFit}); err == nil || failed != nil {
			t.Fatal("failed trial published output")
		}
		if _, err := Layout(p, s, d.Residual().Root, LayoutRequest{280, paragraph.FirstFit}); err != nil {
			t.Fatal(err)
		}
		repeated, err := Layout(p, s, d.Residual().Root, LayoutRequest{160, paragraph.FirstFit})
		if err != nil || !reflect.DeepEqual(ev.proofs, realProofs(t, repeated)) {
			t.Fatal("later trials or inspection changed retained layout", err)
		}
		if calls.counts() != base {
			t.Fatal("markerless layout repeated shaping/coverage")
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		calls.sealed.Store(true)
		if !reflect.DeepEqual(ev.proofs, realProofs(t, r)) || calls.counts() != base {
			t.Fatal("export after close used preparation services or changed paint")
		}
		return ev
	}
	list := run(source)
	blocks := run(strings.NewReplacer("<ul", "<div", "</ul>", "</div>", "<li", "<div", "</li>", "</div>").Replace(source))
	if !reflect.DeepEqual(list, blocks) || !reflect.DeepEqual(list.texts, []string{"office café alpha beta gamma delta epsilon", "", "Third item", "nested words"}) {
		t.Fatal("markerless list changed typography, source text, paint, geometry or intrinsics")
	}
}
