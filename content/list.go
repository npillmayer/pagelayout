package content

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/style/css"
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
	position := layout.ListPositionOutside
	if values["list-style-position"] == "inside" {
		position = layout.ListPositionInside
	}
	return &layout.ListStyle{Type: kind, Position: position}
}
