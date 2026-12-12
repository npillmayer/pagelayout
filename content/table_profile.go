package content

import (
	"fmt"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/style"
	"github.com/npillmayer/w3c-dom/style/css"
)

func tableKind(k layout.BoxKind) bool { return k >= layout.BoxTable && k <= layout.BoxTableCell }
func (a *projectionAdapter) tableStyle(id sourceID, s *layout.ComputedStyle) {
	r := &a.out.sources[id]
	d := r.display
	role, tag := map[string]layout.TableRole{"table": layout.TableRoleNone, "thead": layout.TableRoleHeaderGroup, "tbody": layout.TableRoleBodyGroup, "tr": layout.TableRoleRow, "th": layout.TableRoleCell, "td": layout.TableRoleCell}[r.name]
	participant := d.Kind == layout.DisplayInternal || d.Inner == layout.InnerTable
	fail := func(key string, err error) {
		a.fail(id, "profile", "profile.table", key, "outside the initial table profile", err)
	}
	if participant != tag || tag && (r.name == "table" && d.Inner != layout.InnerTable || r.name != "table" && d.Internal != role) {
		fail("display", layout.ErrUnsupportedTable)
		return
	}
	if !tag {
		insideCell := false
		for parent := r.parent; parent != 0; parent = a.out.sources[parent].parent {
			if a.out.sources[parent].display.Internal == layout.TableRoleCell {
				insideCell = true
				break
			}
		}
		if !insideCell {
			word, err := css.GetBoxKeyword(a.source.nodes[id], "text-align")
			if err != nil || word != "start" {
				fail("text-align", layout.ErrUnsupportedTable)
			}
		}
		word, err := css.GetBoxKeyword(a.source.nodes[id], "vertical-align")
		if err != nil || word != "baseline" {
			fail("vertical-align", layout.ErrUnsupportedTable)
		}
		return
	}
	for _, attr := range r.attributes {
		if attr.Namespace != "" {
			continue
		}
		switch attr.Key {
		case "align", "valign", "border", "cellpadding", "cellspacing", "width", "height":
			fail("", fmt.Errorf("%w: use CSS instead of %s", layout.ErrUnsupportedTable, attr.Key))
		case "colspan", "rowspan":
			if strings.TrimSpace(attr.Val) != "1" {
				fail("", layout.ErrUnsupportedTable)
			}
		}
	}
	n := a.source.nodes[id]
	for _, p := range []struct{ key, want string }{{"direction", "ltr"}, {"border-collapse", "separate"}, {"empty-cells", "show"}, {"table-layout", "auto"}} {
		word, err := css.GetBoxKeyword(n, p.key)
		if err != nil || word != p.want {
			fail(p.key, layout.ErrUnsupportedTable)
		}
	}
	if role == layout.TableRoleCell {
		word, err := css.GetBoxKeyword(n, "vertical-align")
		if err != nil || word != "top" {
			fail("vertical-align", layout.ErrUnsupportedTable)
		}
		align, err := css.GetBoxKeyword(n, "text-align")
		if align == "start" {
			align = "left"
		}
		if align == "end" {
			align = "right"
		}
		if err != nil || align != "left" && align != "right" && align != "center" {
			fail("text-align", layout.ErrUnsupportedTable)
		} else {
			r.cellAlignment = align
		}
	}
	if d.Kind == layout.DisplayInternal && role != layout.TableRoleCell && r.paint.background.A != 0 {
		fail("background-color", layout.ErrUnsupportedTable)
	}
	if r.name == "table" {
		spacing, err := css.GetBorderSpacing(n)
		if err != nil {
			fail("border-spacing", err)
			return
		}
		var values [2]layout.Length
		for i, l := range spacing {
			if l.Kind != style.AbsoluteLength {
				fail("border-spacing", layout.ErrUnsupportedTable)
				return
			}
			values[i] = layout.Length{Kind: layout.LenPx, Value: float32(l.Absolute.CSSPixels())}
		}
		s.Table = &layout.TableStyle{BorderSpacingX: values[0], BorderSpacingY: values[1]}
	}
}
