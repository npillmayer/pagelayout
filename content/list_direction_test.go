package content

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestVisibleListMarkersRequireLTRSourceItem(t *testing.T) {
	for _, position := range []string{"inside", "outside"} {
		for _, kind := range []string{"disc", "circle", "square"} {
			for _, tc := range []struct{ name, html string }{
				{"html", `<ul><li dir="rtl">אב</li></ul>`},
				{"inherited html", `<ul dir="rtl"><li>אב</li></ul>`},
				{"css", `<ul><li style="direction:rtl">אב</li></ul>`},
				{"inherited css", `<ul style="direction:rtl"><li>אב</li></ul>`},
				{"auto", `<ul><li dir="auto">אב</li></ul>`},
				{"css wins", `<ul><li dir="ltr" style="direction:rtl">text</li></ul>`},
				{"routed", `<ul dir="rtl"><li style="flow-into:notes">אב</li></ul>`},
				{"ordinary element", `<div dir="rtl" style="display:list-item">אב</div>`},
			} {
				t.Run(position+"/"+kind+"/"+tc.name, func(t *testing.T) {
					d, err := Load(strings.NewReader(`<style>*{list-style:`+kind+` `+position+`}</style>`+tc.html), LoadOptions{SourceName: "rtl-list.html"})
					var detail *LoadError
					if d != nil || !errors.As(err, &detail) || !errors.Is(err, layout.ErrUnsupportedList) {
						t.Fatalf("unsupported RTL marker published: %v, %v", d, err)
					}
					ds := detail.Diagnostics()
					if len(ds) != 1 || ds[0].Stage != "profile" || ds[0].Code != "profile.list-marker" || ds[0].CSS.Property != "direction" || ds[0].CSS.Value != "rtl" || ds[0].Source.Name != "rtl-list.html" || ds[0].Source.NodeID == 0 || ds[0].Source.Path == "" {
						t.Fatalf("missing effective source diagnostic: %+v", ds)
					}
				})
			}
		}
	}
}

func TestListDirectionAdmissionPreservesSupportedContent(t *testing.T) {
	for _, position := range []string{"inside", "outside"} {
		for _, source := range []string{
			`<ul><li dir="ltr">ab <bdi dir="rtl">אב</bdi></li></ul>`,
			`<ul dir="rtl"><li style="direction:ltr">אב</li></ul>`,
			`<ul><li dir="rtl" style="direction:ltr">אב</li></ul>`,
			`<ul><li dir="auto"><bdi dir="rtl">אב</bdi> latin</li></ul>`,
			`<ul dir="rtl"><li style="list-style:none">אב</li></ul>`,
			`<ul dir="rtl"><li style="display:block">אב</li></ul>`,
			`<ul dir="rtl" style="display:none"><li>אב</li></ul><p>visible</p>`,
		} {
			loaded(t, `<style>ul{list-style:disc `+position+`}</style>`+source, LoadOptions{})
		}
		d := loaded(t, `<ul dir="rtl" style="list-style:none `+position+`"><li id="item">אב</li></ul>`, LoadOptions{})
		info, _ := listItemBox(t, d, "item").Info()
		if info.TextStyle.Direction != textstyle.RightToLeft || info.Constraints.List.Type != layout.ListMarkerNone {
			t.Fatal("markerless direction changed", info)
		}
	}
}
