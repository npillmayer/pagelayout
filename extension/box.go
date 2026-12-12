package extension

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// These aliases expose the one canonical finished value. Engines depend on
// layout/content, never this facade or its provisional containing module.
type Box = layout.Box
type BoxInfo = layout.BoxInfo
type OptionalBaseline = layout.OptionalBaseline
type Placement = layout.Placement
type CompositionSpec = layout.CompositionSpec
type BoxError = layout.BoxError

var ErrInvalidBox = layout.ErrInvalidBox
var ErrOverlappingContent = content.ErrOverlappingContent

func checkedBox(op string, box Box, err error) (Box, error) {
	if err == nil {
		err = content.ValidateBox(box)
	}
	if err != nil {
		return Box{}, failure(op, content.Box{}, err)
	}
	return box, nil
}

// Compose assembles a complete Box and checks native logical coverage, including
// descendants assembled with lower-level core functions. It consumes no Content.
func Compose(spec CompositionSpec) (Box, error) {
	b, err := layout.Compose(spec)
	return checkedBox("compose", b, err)
}

// EmptyBox makes a source-less ordinary spacer allocation.
func EmptyBox(width, height float32) (Box, error) { return layout.EmptyBox(width, height) }
func HSpace(width float32) (Box, error)           { return layout.HSpace(width) }
func VSpace(height float32) (Box, error)          { return layout.VSpace(height) }

// HBox packs fixed allocations with top alignment and rejects duplicate native
// coverage. Existing source margins are already part of each child's allocation.
func HBox(boxes ...Box) (Box, error) {
	b, err := layout.HBox(boxes...)
	return checkedBox("hbox", b, err)
}

// VBox packs fixed allocations with left alignment, preserving nested groups.
// It applies no CSS margin collapse and rejects duplicate native coverage.
func VBox(boxes ...Box) (Box, error) {
	b, err := layout.VBox(boxes...)
	return checkedBox("vbox", b, err)
}

// WithVerticalBreaks declares shallow cuts between immediate non-spacer children.
// Nesting remains keep-together intent; native coverage is checked on admission.
func WithVerticalBreaks(box Box) (Box, error) {
	b, err := layout.WithVerticalBreaks(box)
	return checkedBox("vertical breaks", b, err)
}
