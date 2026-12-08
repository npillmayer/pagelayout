package typography

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func firstLineMinimum(m layout.FirstLineMinimum) (paragraph.FirstLineMinimum, error) {
	out := paragraph.FirstLineMinimum{Active: m.Active}
	if !m.Active && m != (layout.FirstLineMinimum{}) {
		return out, invalidMeasurement("inactive first-line minimum")
	}
	for _, v := range []struct {
		px   float32
		dest *dimen.DU
	}{{m.Above, &out.Above}, {m.Below, &out.Below}} {
		n, err := cssToDU(v.px, false, dimen.Ceil)
		if err != nil {
			return out, err
		}
		*v.dest = n
	}
	return out, nil
}

func firstLineAnchor(m layout.FirstLineMinimum, top, baseline, bottom float64) (layout.FirstLineAnchor, error) {
	if !m.Active {
		return layout.FirstLineAnchor{}, nil
	}
	a := layout.FirstLineAnchor{Present: true}
	for _, v := range []struct {
		bp   float64
		dest *float32
	}{{top, &a.Top}, {baseline, &a.Baseline}, {bottom, &a.Bottom}} {
		p, err := pointsToCSS(v.bp, false)
		if err != nil {
			return layout.FirstLineAnchor{}, err
		}
		*v.dest = p
	}
	if a.Baseline-a.Top < m.Above || a.Bottom-a.Baseline < m.Below {
		return layout.FirstLineAnchor{}, invalidMeasurement("first-line minimum lost in conversion")
	}
	return a, nil
}
