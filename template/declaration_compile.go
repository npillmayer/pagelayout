package template

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template/dsl"
	"github.com/npillmayer/w3c-dom/dimen"
)

type verticalExceptions struct{ top, bottom bool }

// declarationBindings contains one binding per syntactic term, in traversal
// order. It does not combine terms or represent an affine polynomial: polyn owns
// all expression arithmetic. The parsed document still supplies sums/operators.
type declarationBindings struct {
	released map[frameID]verticalExceptions
	terms    []declarationTerm
}

// A zero frame denotes a literal/page constant; otherwise value is a scalar
// coefficient of the selected frame quantity. No source/DOM handle is retained.
type declarationTerm struct {
	frame    frameID
	property string
	value    float64
}

// bindDeclaration accepts a successfully parsed private declaration and its
// associated, structurally validated definition with resolved CSS preferences.
// It collects every mention before any solver allocation or simplification.
// Failure returns no bindings and the first offending source term's diagnostic.
func bindDeclaration(d parsedDeclaration, definition *templateSource, geometry templateGeometry) (*declarationBindings, error) {
	names := make(map[string]frameID, len(definition.frames))
	for _, frame := range definition.frames {
		if name, present := attribute(frame.element, "id"); present {
			names[name] = frame.id
		}
	}
	bound := &declarationBindings{released: make(map[frameID]verticalExceptions)}
	for _, statement := range d.document.Statements {
		for _, sum := range statement.Sums {
			for _, term := range sum.Terms {
				b, err := bindDeclarationTerm(d.source, term, names, geometry.page)
				if err != nil {
					return nil, err
				}
				if b.frame != 0 {
					exceptions := bound.released[b.frame]
					exceptions.top = exceptions.top || b.property == "top" || b.property == "height"
					exceptions.bottom = exceptions.bottom || b.property == "bottom" || b.property == "height"
					bound.released[b.frame] = exceptions
				}
				bound.terms = append(bound.terms, b)
			}
		}
	}
	return bound, nil
}

func bindDeclarationTerm(source sourceRef, term dsl.Term, names map[string]frameID, page pageInput) (declarationTerm, error) {
	fail := func(code diagnosticCode, span dsl.Span, message string, cause error) (declarationTerm, error) {
		return declarationTerm{}, declarationError(source, code, span, message, cause)
	}
	switch term.Kind {
	case dsl.ZeroTerm:
		// The parser checks the spelling before tagging zero. Do not decide this
		// from floating-point underflow or rounded DU values.
		return declarationTerm{}, nil
	case dsl.LengthTerm:
		literal := term.Literal
		switch strings.ToLower(literal.Unit) {
		case "px", "pt", "pc", "in", "cm", "mm", "q":
		default:
			return fail(codeConstraintsDSLDimension, literal.Span, "unsupported absolute length unit "+literal.Unit, nil)
		}
		length, err := dimen.ParseAbsolute(literal.Number, literal.Unit)
		if err != nil {
			return fail(codeConstraintsDSLDimension, literal.Span, "cannot convert absolute length", err)
		}
		// Keep solver precision; narrowing to published float32 geometry belongs
		// to the existing checked geometry adapter.
		return declarationTerm{value: float64(length) / float64(dimen.PX)}, nil
	}
	coefficient := 1.0
	readCoefficient := func() error {
		if term.Coefficient == nil {
			return nil
		}
		var err error
		coefficient, err = strconv.ParseFloat(term.Coefficient.Number, 64)
		if err != nil || !finite64(coefficient) {
			if err == nil {
				err = polyn.ErrNonFinite
			}
			return declarationError(source, codeConstraintsNumeric, term.Coefficient.Span, "coefficient must be finite", err)
		}
		return nil
	}
	if term.CoefficientFirst {
		if err := readCoefficient(); err != nil {
			return declarationTerm{}, err
		}
	}
	q := term.Quantity
	b := declarationTerm{property: q.Property}
	if q.Name == "@page" {
		switch q.Property {
		case "left", "top":
		case "right", "width":
			b.value = float64(page.width)
		case "bottom", "height":
			b.value = float64(page.height)
		default:
			return fail(codeConstraintsDSLReference, q.Span, "unknown page property "+q.Property, nil)
		}
	} else {
		b.frame = names[q.Name]
		if b.frame == 0 {
			return fail(codeConstraintsDSLReference, q.Span, "unknown frame "+q.Name, nil)
		}
		switch q.Property {
		case "top", "bottom", "height":
		default:
			return fail(codeConstraintsDSLReference, q.Span, "frame references allow only top, bottom and height", nil)
		}
		b.value = 1
	}
	if !term.CoefficientFirst {
		if err := readCoefficient(); err != nil {
			return declarationTerm{}, err
		}
	}
	b.value *= coefficient
	if !finite64(b.value) {
		return fail(codeConstraintsNumeric, term.Span, "nonfinite scaled page constant", polyn.ErrNonFinite)
	}
	return b, nil
}

type declarationAnchor struct {
	frame    frameID
	property string
	value    float64
	source   sourceRef
}

// declarationAnchors uses resolved border coordinates, not CSS inset values or
// receiving-content rectangles. Heights are never independently pinned.
func declarationAnchors(geometry templateGeometry, released map[frameID]verticalExceptions) []declarationAnchor {
	var anchors []declarationAnchor
	for _, frame := range geometry.frames {
		r := rectangle64(frame.borderBox)
		exceptions := released[frame.id]
		for _, edge := range []struct {
			property string
			value    float64
			released bool
		}{{"left", r.x, false}, {"right", r.x + r.w, false}, {"top", r.y, exceptions.top}, {"bottom", r.y + r.h, exceptions.bottom}} {
			if !edge.released {
				anchors = append(anchors, declarationAnchor{frame.id, edge.property, edge.value, frame.source})
			}
		}
	}
	return anchors
}

// compileDeclaration constructs a complete contribution, without resolving
// defaults or publishing a catalog. Bind all terms and collect the whole mention
// set first, then allocate/anchor boxes and submit authored equalities. A failed
// submission discards the entire scratch system; no partial result escapes.
// Success retains no declaration, bindings, geometry or source objects.
func compileDeclaration(d parsedDeclaration, definition *templateSource, geometry templateGeometry) (*ConstraintSystem, error) {
	bound, err := bindDeclaration(d, definition, geometry)
	if err != nil {
		return nil, err
	}
	system := &ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: make(map[FrameID]*boxeq.Box, len(geometry.frames))}
	for _, frame := range geometry.frames {
		box, err := boxeq.NewBox(system.Solver)
		if err != nil {
			return nil, constraintError(frame.source, codeConstraintsSystem, "cannot allocate frame constraint box", err)
		}
		system.Boxes[FrameID(frame.id)] = box
	}
	for _, anchor := range declarationAnchors(geometry, bound.released) {
		err := system.Solver.AddEqualities([2]polyn.Expr{declarationQuantity(system.Boxes[FrameID(anchor.frame)], anchor.property), polyn.Const(anchor.value)})
		if err != nil {
			return nil, constraintError(anchor.source, declarationConstructionCode(err), "cannot fix CSS border "+anchor.property, err)
		}
	}
	index := 0
	for _, statement := range d.document.Statements {
		var previous polyn.Expr
		for i, sum := range statement.Sums {
			expression := polyn.Const(0)
			for _, term := range sum.Terms {
				binding := bound.terms[index]
				index++
				value := polyn.Const(binding.value)
				if binding.frame != 0 {
					value = declarationQuantity(system.Boxes[FrameID(binding.frame)], binding.property).Times(binding.value)
				}
				if term.Operator == dsl.Subtract {
					expression = expression.Subtract(value)
				} else {
					expression = expression.Add(value)
				}
			}
			if i != 0 {
				if err := submitDeclarationEquality(system, geometry.frames, previous, expression); err != nil {
					return nil, declarationError(d.source, declarationConstructionCode(err), statement.Span,
						"cannot add authored equality to the constraint system", err)
				}
			}
			previous = expression
		}
	}
	return system, nil
}

func submitDeclarationEquality(system *ConstraintSystem, frames []frameGeometry, left, right polyn.Expr) error {
	if err := system.Solver.AddEqualities([2]polyn.Expr{left, right}); err != nil {
		return err
	}
	// Submission checks expression arithmetic; Evaluate also checks arithmetic
	// after substituting the resulting dependencies/values. Unresolved quantities
	// are valid here: default completion is a separate phase.
	for _, expression := range []polyn.Expr{left, right} {
		if _, _, err := expression.Evaluate(); err != nil {
			return err
		}
	}
	// Solving this equality may also overflow an earlier dependency whose
	// variables do not occur on either side. Check every frame's coordinates
	// without demanding that they are already known or extracting rectangles.
	for _, frame := range frames {
		box := system.Boxes[FrameID(frame.id)]
		for i := 0; i < 4; i++ {
			point := box.Point(i)
			for _, expression := range []polyn.Expr{point.X, point.Y} {
				if _, _, err := expression.Evaluate(); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func declarationQuantity(box *boxeq.Box, property string) polyn.Expr {
	switch property {
	case "left":
		return box.Left()
	case "right":
		return box.Right()
	case "top":
		return box.Top()
	case "bottom":
		return box.Bottom()
	case "height":
		return box.Height()
	default:
		// Only validated bindings and generated anchors reach this helper.
		return polyn.InvalidExpr(fmt.Errorf("invalid bound property %q", property))
	}
}

func declarationConstructionCode(err error) diagnosticCode {
	if errors.Is(err, polyn.ErrNonFinite) {
		return codeConstraintsNumeric
	}
	return codeConstraintsSystem
}

func declarationError(source sourceRef, code diagnosticCode, span dsl.Span, message string, cause error) error {
	return newLoadError([]diagnostic{{stage: stageConstraints, code: code, source: source,
		dsl: DSLLocation{Start: span.Start, End: span.End, Line: span.Line, Column: span.Column}, message: message, cause: cause}})
}
