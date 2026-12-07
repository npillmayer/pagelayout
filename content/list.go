package content

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/style/css"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// listStyle is called only for actual items, while original DOM ancestry is
// available. Containers carry inherited declarations but no typed item role.
// Visible markers use retained geometric drawings in either position.
func (a *projectionAdapter) listStyle(id sourceID) *layout.ListStyle {
	values := make(map[string]string, 3)
	for _, key := range []string{"list-style-type", "list-style-position", "list-style-image"} {
		v, err := css.GetProperty(a.source.nodes[id], key)
		if err == nil {
			err = checkProfileValue(key, v)
		}
		if err != nil {
			a.fail(id, "profile", "profile.value", key, "unsupported effective list style", err)
			return nil
		}
		values[key] = string(v)
	}
	kind := layout.ListMarkerNone
	switch values["list-style-type"] {
	case "disc":
		kind = layout.ListMarkerDisc
	case "circle":
		kind = layout.ListMarkerCircle
	case "square":
		kind = layout.ListMarkerSquare
	}
	// The source snapshot already resolves CSS, HTML dir (including auto), and
	// inheritance in original ancestry. Paragraph bidi remains supported, but
	// core's marker placement contract currently assumes an LTR source item.
	if kind != layout.ListMarkerNone && a.out.sources[id].typography.Direction == textstyle.RightToLeft {
		a.fail(id, "profile", "profile.list-marker", "direction", "visible list markers require an LTR source item", layout.ErrUnsupportedList)
		// HTML direction hints need not be represented by the raw CSS property.
		a.diagnostics[len(a.diagnostics)-1].css.value = "rtl"
		return nil
	}
	position := layout.ListPositionOutside
	if values["list-style-position"] == "inside" {
		position = layout.ListPositionInside
	}
	return &layout.ListStyle{Type: kind, Position: position}
}
