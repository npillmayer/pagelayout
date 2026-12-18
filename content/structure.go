package content

import (
	"fmt"
	"math"

	"github.com/npillmayer/css-box-layout/layout"
)

// StructuredParagraph supplies one literal paragraph with a resolved text style.
// SpaceBefore is its top margin in CSS pixels. It must be finite and nonnegative.
type StructuredParagraph struct {
	Text        TextRequest
	SpaceBefore float32
}

// ParagraphGroup declares consecutive paragraphs in reading order. KeepTogether
// forbids breaks both within and between them, while still allowing line wrapping.
// Use separate single-paragraph keeps to allow breaks between whole paragraphs.
type ParagraphGroup struct {
	Paragraphs   []StructuredParagraph
	KeepTogether bool
}

// Structure is an immutable declaration of generated paragraphs. It can be
// reused without sharing document identities, preparation or layout state.
// Construct it with [NewStructure] and return it from [LoadOptions.ResolveStructure].
// The zero value is invalid.
type Structure struct{ data *structureData }

type structureData struct {
	paragraphs []StructuredParagraph
	keeps      []layout.ParagraphKeep
}

// StructureError locates invalid input to [NewStructure]. Group and Paragraph
// are one-based, with Paragraph relative to its group. Zero means the error
// applies to the whole declaration or group.
type StructureError struct {
	Group, Paragraph int
	Err              error
}

// Error reports the input location and underlying cause.
func (e *StructureError) Error() string {
	if e.Group == 0 {
		return fmt.Sprintf("structure: %v", e.Err)
	}
	if e.Paragraph == 0 {
		return fmt.Sprintf("structure group %d: %v", e.Group, e.Err)
	}
	return fmt.Sprintf("structure group %d paragraph %d: %v", e.Group, e.Paragraph, e.Err)
}

// Unwrap preserves the cause, including generated text diagnostics.
func (e *StructureError) Unwrap() error { return e.Err }

// NewStructure copies one or more nonempty groups in order. Each paragraph
// must have surviving text under its whitespace policy. Preserved spaces
// count under "pre". The original strings are stored without transformation.
// Repeated text or origin names still declare separate occurrences.
// Construction requires no document, fonts or preparation session.
//
// Failure returns the zero value and a [StructureError] wrapping
// [ErrInvalidPreparation]. Paragraph failures also wrap a [PreparationError].
func NewStructure(groups ...ParagraphGroup) (Structure, error) {
	if len(groups) == 0 {
		return Structure{}, &StructureError{Err: invalidGroup("at least one paragraph group required")}
	}
	var data structureData
	for i, group := range groups {
		if len(group.Paragraphs) == 0 {
			return Structure{}, &StructureError{Group: i + 1, Err: invalidGroup("empty paragraph group")}
		}
		start := len(data.paragraphs)
		for j, p := range group.Paragraphs {
			if err := p.validate(); err != nil {
				return Structure{}, &StructureError{Group: i + 1, Paragraph: j + 1, Err: err}
			}
			data.paragraphs = append(data.paragraphs, p)
		}
		if group.KeepTogether {
			data.keeps = append(data.keeps, layout.ParagraphKeep{Start: start, End: len(data.paragraphs)})
		}
	}
	return Structure{&data}, nil
}

func (p StructuredParagraph) validate() error {
	if err := validateGeneratedRuns(p.Text, nil); err != nil {
		return err
	}
	var err error
	switch {
	case projectedWhitespace(p.Text.Style.WhiteSpace).CollapsesEntirely(p.Text.Text):
		err = invalidGroup("paragraph is empty after whitespace processing")
	case !(p.SpaceBefore >= 0 && p.SpaceBefore <= math.MaxFloat32):
		err = invalidGroup("space before must be finite and nonnegative")
	default:
		return nil
	}
	return &PreparationError{Stage: StagePreflight, Generated: p.Text.Origin, Err: err}
}

// Valid reports whether s contains paragraphs and ordered, disjoint keep
// ranges within them. Paragraph values are checked once by [NewStructure].
func (s Structure) Valid() bool {
	return s.data != nil && len(s.data.paragraphs) > 0 &&
		layout.ValidateParagraphKeeps(s.data.keeps, len(s.data.paragraphs)) == nil
}
