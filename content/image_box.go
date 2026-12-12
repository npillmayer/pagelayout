package content

import (
	"fmt"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
)

// ImageSpec supplies an already available image resource and explicit CSS-pixel
// allocation. Name identifies its generated origin in inspection/diagnostics.
// Output must be cloneable frozen image data, or an immutable borrowed resource
// kept valid through painting. No fetching, decoding or intrinsic sizing occurs.
type ImageSpec struct {
	Name          string
	Width, Height float32
	Output        layout.FitPayload
}

// ImageInfo is a copied image occurrence's native data. Source is a generated
// identity, separate from placement. Output is cloned on inspection.
type ImageInfo struct {
	ImageSpec
	Source layout.BoxSourceRef
}

// NewImageBox constructs the common finished Box from a supplied image. It is
// generated content without an HTML source, with one obligation even at zero size;
// it is not an ordinary spacer. Repeated placement requires later repetition
// authority. HTML image admission is independent of this resource constructor.
func NewImageBox(spec ImageSpec) (layout.Box, error) {
	if _, err := layout.EmptyBox(spec.Width, spec.Height); err != nil {
		return layout.Box{}, err
	}
	if strings.TrimSpace(spec.Name) == "" || nilInterface(spec.Output) {
		return layout.Box{}, fmt.Errorf("%w: named image output required", ErrInvalidPreparation)
	}
	output := spec.Output.Clone()
	if nilInterface(output) {
		return layout.Box{}, ErrPreparationProtocol
	}
	spec.Output = output
	ref := layout.NewBoxSourceScope().Ref(1)
	image := &ImageInfo{ImageSpec: spec, Source: ref}
	return layout.NewRetainedBox(layout.CompositionSpec{Width: spec.Width, Height: spec.Height}, layout.BoxAttachment{
		Allocations: []layout.RetainedAllocation{{Source: ref, Bounds: layout.Rect{W: spec.Width, H: spec.Height}}},
		Payload:     &finishedBoxPayload{image: image, claims: []boxClaim{{source: ref, kind: 5}}},
	})
}

// BoxImage returns copied native image data, or false for other supported Boxes.
func BoxImage(box layout.Box) (ImageInfo, bool, error) {
	a, err := box.Attachment()
	if err != nil {
		return ImageInfo{}, false, err
	}
	if a.Payload == nil {
		return ImageInfo{}, false, nil
	}
	p, ok := a.Payload.(*finishedBoxPayload)
	if !ok || p == nil {
		return ImageInfo{}, false, ErrUnsupportedBox
	}
	if p.image == nil {
		return ImageInfo{}, false, nil
	}
	copy := *p.image
	copy.Output = copy.Output.Clone()
	if nilInterface(copy.Output) {
		return ImageInfo{}, false, ErrPreparationProtocol
	}
	return copy, true, nil
}
