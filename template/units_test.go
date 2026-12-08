package template

import "testing"

func TestTemplateFractionalCSSPixels(t *testing.T) {
	_, v, err := fc02Adapt(t, `<body><template id="fraction" data-type="page">
<div style="width:1in;height:72pt">
<div style="position:fixed;left:.1mm;top:.1px;width:1pt;height:2pt;padding:.1px;border:.1px solid;
min-width:.1mm;max-width:1pt;min-height:0;max-height:2pt;flow-from:main"></div>
</div></template></body>`)
	if err != nil {
		t.Fatal(err)
	}
	page := v.templates[0]
	if page.page.width != 96 || page.page.height != 96 {
		t.Fatalf("page CSS units: %+v", page.page)
	}
	f := page.frames[0]
	for _, tc := range []struct {
		name      string
		got, want float32
	}{
		{"width", f.constraints.Width.Value, 4.0 / 3},
		{"height", f.constraints.Fixed.Height.Value, 8.0 / 3},
		{"left", f.constraints.Fixed.Insets.Left.Value, 18577.0 / 49152},
		{"top", f.constraints.Fixed.Insets.Top.Value, 4915.0 / 49152},
		{"padding", f.constraints.Padding.Left.Value, 4915.0 / 49152},
		{"border", f.constraints.Border.Left.Value, 4915.0 / 49152},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %.9g, want %.9g CSS px", tc.name, tc.got, tc.want)
		}
	}
	want := frameSizing{
		minWidth:  optionalBound{18577.0 / 49152, true},
		maxWidth:  optionalBound{4.0 / 3, true},
		minHeight: optionalBound{0, true},
		maxHeight: optionalBound{8.0 / 3, true},
	}
	if f.sizing != want {
		t.Fatalf("bounds = %+v, want %+v", f.sizing, want)
	}
}
