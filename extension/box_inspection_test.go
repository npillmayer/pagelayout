package extension_test

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
)

func selectedFragment(s extension.Selection) *content.FitFragment {
	if !s.Box().Valid() {
		return nil
	}
	f, err := content.BoxFragment(s.Box())
	if err != nil {
		panic(err)
	}
	return f
}

func sourceGeometry(f *content.FitFragment) map[layout.BoxSourceRef]layout.LayoutGeometry {
	out := make(map[layout.BoxSourceRef]layout.LayoutGeometry)
	for box, g := range f.Geometry() {
		out[box.SourceIdentity()] = g
	}
	return out
}

func sourceUsed(f *content.FitFragment) map[layout.BoxSourceRef]layout.UsedValues {
	out := make(map[layout.BoxSourceRef]layout.UsedValues)
	for box, u := range f.UsedValues() {
		out[box.SourceIdentity()] = u
	}
	return out
}
