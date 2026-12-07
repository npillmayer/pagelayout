package content

import (
	"image/color"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestInsideExtractionSourceAndOwnership(t *testing.T) {
	const src = `<body style="font-size:20px;hyphens:none;color:red"><ul style="list-style:disc inside"><li id="item" style="flow-into:notes"> A <span style="font-size:8px;color:blue">B</span> <bdi dir="rtl">אב</bdi></li></ul></body>`
	d := loaded(t, src, LoadOptions{})
	control := loaded(t, strings.Replace(src, "disc inside", "none inside", 1), LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	defer s.Close()
	q, qs := prepared(t, control, &mockPreparer{})
	defer qs.Close()
	item := listItemBox(t, d, "item")
	g := d.Groups(item.tree)[0]
	in, _ := p.Input(g.Group)
	plain, _ := q.Input(q.Groups()[len(q.Groups())-1].Group)
	if in.Text != "A B אב" || in.Text != plain.Text || !reflect.DeepEqual(in.Styles, plain.Styles) || !reflect.DeepEqual(in.Paint, plain.Paint) || !reflect.DeepEqual(in.Isolates, plain.Isolates) || len(in.Markers) != 1 || len(in.Occurrences) != 0 {
		t.Fatal(in, plain)
	}
	m := in.Markers[0]
	if m.Item != item || m.Group != g.Group || m.FontSize != 20 || m.Color != (color.NRGBA{R: 255, A: 255}) || m.Metrics != (layout.MarkerMetrics{Width: 7, Height: 10, Baseline: 10, Gap: 10}) {
		t.Fatal(m)
	}
	if len(d.material.trees[item.tree].markerOrder) != 1 {
		t.Fatal("double principal/leaf registration")
	}
	for _, n := range d.material.trees[item.tree].nodes {
		if n.Box == layout.BoxMarker {
			if n.NodeID != 0 || n.Style != nil || n.Text.Source != 0 || len(n.Children) != 0 {
				t.Fatal("synthetic source")
			}
			if _, ok := (Box{d.material, item.tree, n.BoxID}).Info(); !ok {
				t.Fatal("cannot inspect marker leaf")
			}
		}
	}
	in.Markers[0].Metrics.Width = 999
	g.Markers[0].Color.R = 0
	again, _ := p.Input(g.Group)
	if again.Markers[0] != m {
		t.Fatal("aliased marker metadata")
	}
	bad := again
	bad.Markers = nil
	if err := validateGroupInput(bad); err == nil {
		t.Fatal("missing occurrence accepted")
	}
	bad = again
	bad.Markers = append([]MarkerInfo(nil), again.Markers...)
	bad.Markers[0].Group = item
	if err := validateGroupInput(bad); err == nil {
		t.Fatal("foreign group accepted")
	}
}
