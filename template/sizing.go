package template

import (
	"strings"

	"github.com/npillmayer/w3c-dom/style"
	"github.com/npillmayer/w3c-dom/style/css"
	"golang.org/x/net/html"
)

// Bounds apply to receiving content dimensions in CSS pixels. A present zero
// maximum differs from no maximum. Sizing contains no DOM or styling handles.
type optionalBound struct {
	value   float32
	present bool
}

type frameSizing struct {
	contentHeight        bool
	minWidth, maxWidth   optionalBound
	minHeight, maxHeight optionalBound
}

func isBoundProperty(key string) bool {
	switch key {
	case "min-width", "max-width", "min-height", "max-height":
		return true
	}
	return false
}

func boundDefault(key string) string {
	if strings.HasPrefix(key, "min-") {
		return "auto"
	}
	return "none"
}

func (v *boxAdapter) sizing(n *html.Node, frame bool, flow string) frameSizing {
	var result frameSizing
	if value, present := attribute(n, "data-frame-sizing"); present {
		if !frame || flow == "main" || strings.Trim(value, htmlWhitespace) != "content-height" {
			v.fail(n, codeProfileFrameSizing, "", "data-frame-sizing requires content-height on a secondary frame", nil)
		} else {
			result.contentHeight = true
		}
	}
	for _, axis := range []struct {
		name     string
		min, max *optionalBound
	}{{"width", &result.minWidth, &result.maxWidth}, {"height", &result.minHeight, &result.maxHeight}} {
		*axis.min = v.bound(n, "min-"+axis.name, frame)
		*axis.max = v.bound(n, "max-"+axis.name, frame)
		if axis.min.present && axis.max.present && axis.min.value > axis.max.value {
			v.fail(n, codeProfileSizeBounds, "min-"+axis.name, "minimum content size exceeds maximum", nil)
		}
	}
	return result
}

func (v *boxAdapter) bound(n *html.Node, key string, frame bool) optionalBound {
	l, err := css.GetBoxLength(v.template.nodes[n], key)
	if err == nil {
		if l.Kind == style.KeywordLength && l.Keyword == boundDefault(key) {
			return optionalBound{}
		}
		if l.Kind == style.AbsoluteLength && l.Absolute >= 0 {
			if !frame {
				v.fail(n, codeProfileSizeBounds, key, "page and context bounds must retain auto/none defaults", nil)
				return optionalBound{}
			}
			px, conversionErr := cssPixels(l.Absolute)
			if conversionErr == nil {
				return optionalBound{value: px, present: true}
			}
			err = conversionErr
		}
	}
	v.fail(n, codeProfileValue, key, "a nonnegative absolute bound or "+boundDefault(key)+" is required", err)
	return optionalBound{}
}
