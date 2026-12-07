package typography

import (
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

func TestInsideMarkerPaintingAfterClose(t *testing.T) {
	source := `<body style="font-size:20px;hyphens:none"><ul style="padding-left:24px;list-style-position:inside"><li>אב אב</li><li></li><li><span style="display:inline-block;width:90px"><ul style="padding-left:24px;list-style-position:inside"><li>אב</li></ul></span></li></ul></body>`
	_, pages, svc := fixture(t, source, "NotoSansHebrew-Regular.ttf", []int{180}, 150)
	before := *svc
	type markerRecord struct {
		marker content.PlacedMarker
		rect   layout.Rect
	}
	var want []markerRecord
	for run := 0; run < 2; run++ {
		var got []markerRecord
		var glyphs []submission
		for _, page := range pages {
			d := quiet()
			d.Marker = func(m content.PlacedMarker, r layout.Rect) error { got = append(got, markerRecord{m, r}); return nil }
			if err := WalkPage(t.Context(), page, renderot.New(), d, record(&glyphs)); err != nil {
				t.Fatal(err)
			}
		}
		if len(got) != 4 {
			t.Fatal("lost empty/atomic marker", got)
		}
		if run == 0 {
			want = got
		} else if !reflect.DeepEqual(got, want) {
			t.Fatal("unstable retained painting")
		}
	}
	if *svc != before {
		t.Fatal("export used preparation")
	}
	calls := 0
	d := quiet()
	d.Page = func(template.PageInfo) error { calls++; return nil }
	var glyphs []submission
	if err := WalkPage(t.Context(), pages[0], renderot.New(), d, record(&glyphs)); !errors.Is(err, paint.ErrInvalidRequest) || calls != 0 {
		t.Fatal("missing handler allowed partial painting", err, calls)
	}
	cause := errors.New("marker consumer")
	d.Marker = func(content.PlacedMarker, layout.Rect) error { return cause }
	if err := WalkPage(t.Context(), pages[0], renderot.New(), d, record(&glyphs)); !errors.Is(err, cause) {
		t.Fatal(err)
	}
}
