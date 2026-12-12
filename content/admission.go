package content

import (
	"fmt"
	"slices"
)

// AdmittedGroup holds one checked, immutable paragraph input. It retains the
// source snapshot through its Box handles and has no backend or session.
// The zero value is invalid.
type AdmittedGroup struct{ input *GroupInput }

// Valid reports whether admission succeeded.
func (g AdmittedGroup) Valid() bool { return g.input != nil }

// Input returns an independent copy, or zero GroupInput for an invalid group.
func (g AdmittedGroup) Input() GroupInput {
	if !g.Valid() {
		return GroupInput{}
	}
	return cloneGroupInput(*g.input)
}

// AdmitGroup checks one complete supplied paragraph against its original
// normalized group. It accepts mixed text styles, including empty paragraphs.
// Atomic content and interiors, list markers and owning events require their
// surrounding structure and are excluded. Admission invokes no backend.
//
// The input may come from PreparedSnapshot.Input after session closure. Changes
// to source identity, text or extracted spans require new source material.
// Failure returns a zero result and a PreparationError.
func AdmitGroup(input GroupInput) (AdmittedGroup, error) {
	group := input.Group
	if group.node() == nil {
		return AdmittedGroup{}, preparationFailure(StagePreflight, GroupInfo{Group: group},
			fmt.Errorf("%w: original paragraph group required", ErrInvalidPreparation))
	}
	source := group.owner
	groups := source.trees[group.tree].groups
	index := slices.IndexFunc(groups, func(g GroupInfo) bool { return g.Group == group })
	if index < 0 {
		return AdmittedGroup{}, preparationFailure(StagePreflight, GroupInfo{Group: group},
			fmt.Errorf("%w: unknown paragraph group", ErrInvalidPreparation))
	}
	info := groups[index]
	reject := func(reason string) (AdmittedGroup, error) {
		return AdmittedGroup{}, preparationFailure(StagePreflight, info,
			fmt.Errorf("%w: %s", ErrInvalidPreparation, reason))
	}
	switch {
	case input.Owner != info.Owner || input.CellAlignment != info.CellAlignment:
		return reject("paragraph owner or alignment differs from source")
	case info.ParentAtomic.Valid() || input.ParentAtomic != (Box{}) ||
		len(info.Atomics) != 0 || len(input.Atomics) != 0 || len(input.Occurrences) != 0:
		return reject("single paragraph cannot contain or belong to an inline object")
	case info.Owner.node().Marker != nil || len(info.Markers) != 0 || len(input.Markers) != 0:
		return reject("single paragraph cannot carry a list marker")
	case len(input.Events) != 0:
		return reject("single paragraph cannot carry owning events")
	}
	if err := validateGroupInput(input); err != nil {
		return AdmittedGroup{}, preparationFailure(StagePreflight, info, err)
	}

	// Complete coverage alone cannot detect an edited paint value, an omitted
	// contributor to a collapsed space, or a swapped equal-looking text box.
	// Fresh extraction also gives the result independent storage.
	original, err := source.admissionInput(group.tree, index)
	if err != nil {
		return AdmittedGroup{}, extractionFailure(err)
	}
	switch {
	case len(original.Events) != 0:
		return reject("single paragraph cannot carry owning events")
	case input.Text != original.Text || !slices.Equal(input.TextSources, original.TextSources):
		return reject("paragraph text or source mapping differs from source")
	case !slices.Equal(input.Styles, original.Styles) || !slices.Equal(input.Paint, original.Paint):
		return reject("paragraph style or paint differs from source")
	case !slices.Equal(input.Whitespace.Scopes, original.Whitespace.Scopes) ||
		!slices.Equal(input.Whitespace.Runs, original.Whitespace.Runs) ||
		!slices.Equal(input.Whitespace.Boundaries, original.Whitespace.Boundaries):
		return reject("paragraph whitespace differs from source")
	case !slices.Equal(input.Hyphens, original.Hyphens) || !slices.Equal(input.Isolates, original.Isolates):
		return reject("paragraph hyphenation or direction differs from source")
	}
	return AdmittedGroup{original}, nil
}

// An empty anchor can attach to nearby text. Reconstruct the original affinity
// even if the caller stripped Events. Anchors only access their own tree.
func (s *snapshot) admissionInput(tree TreeID, index int) (*GroupInput, error) {
	if !slices.ContainsFunc(s.events, func(e SourceEvent) bool {
		return e.Active && e.Tree == tree && e.Kind == SourceFlowAnchor
	}) {
		return s.extractGroup(tree, index)
	}
	inputs := make([]GroupInput, len(s.trees[tree].groups))
	for i := range inputs {
		g, err := s.extractGroup(tree, i)
		if err != nil {
			return nil, err
		}
		inputs[i] = *g
	}
	attachGroupEvents(inputs[index:index+1], s.positionEvents(inputs))
	// Do not keep sibling inputs alive in the admission result.
	g := inputs[index]
	return &g, nil
}
