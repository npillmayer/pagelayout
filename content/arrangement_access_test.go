package content

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

type accessTrial struct {
	p       *PreparedSnapshot
	s       *PreparationSession
	parent  *Fitter
	binding PreparedInterior
	key     layout.Capability
	args    []PreparedInput
	prep    *mockPreparer
}

func newAccessTrial(t *testing.T) accessTrial {
	t.Helper()
	d := loaded(t, `<style>body,p {margin:0;hyphens:none}</style><body><p>A</p>
		<article>
			<div style="padding:2px"><p>BC</p><p></p></div>
			<div style="width:72px"><p>DEF</p></div>
		</article><p>G</p></body>`, LoadOptions{SourceName: "columns.html"})
	m := &mockPreparer{}
	p, s := prepared(t, d, m)
	root := d.Residual().Root
	parent, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	host := interiorChildren(t, p, root)[1]
	key := arrangementKey(t)
	return accessTrial{p, s, parent, bindTestArrangement(t, host, key), key, interiorChildren(t, p, host.Root()), m}
}

// Count the actual prepared handles used by the child programs. Every
// paragraph, including the empty one, participates in complete layout.
type accessBackend struct {
	t                *testing.T
	measured, fitted []GroupHandle
}

func (b *accessBackend) MeasureGroup(ctx context.Context, h GroupHandle, q InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if h.(*mockGroupHandle).input.Group != q.Group || q.Checkpoint != nil || q.From != (layout.ParagraphPosition{}) {
		b.t.Fatal("measurement lost the original whole group")
	}
	b.measured = append(b.measured, h)
	return neutralFitter{}.MeasureGroup(ctx, h, q)
}

func (b *accessBackend) FitGroup(ctx context.Context, h GroupHandle, q GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	if !q.Complete || q.Height != 0 || q.Checkpoint != nil || q.From != (layout.ParagraphPosition{}) {
		b.t.Fatal("expected a whole child layout without a height cut")
	}
	b.fitted = append(b.fitted, h)
	return neutralFitter{}.FitGroup(ctx, h, q, yield)
}

func (x accessTrial) checkBusy(t *testing.T) {
	t.Helper()
	g := x.p.Groups()[0]
	if !errors.Is(x.s.Check(x.p), ErrSessionBusy) || !errors.Is(x.s.Close(), ErrSessionBusy) {
		t.Fatal("lost the parent reservation")
	}
	err := x.s.WithGroup(x.p, g.Group, g.Owner, func(GroupHandle) error {
		t.Fatal("borrowed a handle during child access")
		return nil
	})
	if !errors.Is(err, ErrSessionBusy) {
		t.Fatal(err)
	}
	if f, err := NewFitter(x.p, x.s, x.args[0].Root()); f != nil || !errors.Is(err, ErrSessionBusy) {
		t.Fatal("public fitter construction reentered the reservation", err)
	}
	if w, err := x.parent.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 100}, neutralFitter{}); w != (layout.IntrinsicWidths{}) || !errors.Is(err, ErrSessionBusy) {
		t.Fatal("public measurement reentered the reservation", w, err)
	}
	if got, err := Fit(t.Context(), x.p, x.s, x.parent, FitRequest{Width: 100, Complete: true}, neutralFitter{}); got != nil || !errors.Is(err, ErrSessionBusy) {
		t.Fatal("public fit reentered the reservation", err)
	}
}

type accessControl struct {
	ordinal int
	width   float32
	bounds  layout.IntrinsicWidths
	box     layout.Box
}

func (x accessTrial) direct(t *testing.T, ordinal int, width float32) accessControl {
	t.Helper()
	f, err := NewFitter(x.p, x.s, x.args[ordinal].Root())
	if err != nil {
		t.Fatal(err)
	}
	w, err := f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: width}, neutralFitter{})
	if err != nil {
		t.Fatal(err)
	}
	a := selectedFit(t, x.p, x.s, f, FitRequest{Width: width, Complete: true}, neutralFitter{})[0]
	box, err := a.Box()
	if err != nil || !a.Complete() || !box.Valid() {
		t.Fatal("expected complete direct layout", err)
	}
	return accessControl{ordinal, width, w, box}
}

func (c accessControl) compare(t *testing.T, got layout.Box) {
	t.Helper()
	want, _ := c.box.Info()
	info, ok := got.Info()
	if !ok || info != want || got == c.box {
		t.Fatalf("child %d at %g: expected an independent box %+v, got %+v", c.ordinal, c.width, want, info)
	}
	a, err := BoxFragment(got)
	b, _ := BoxFragment(c.box)
	if err != nil || a == nil || a.Root().SourceIdentity() != b.Root().SourceIdentity() || a.Root().node() != nil {
		t.Fatal("lost native subtree or retained the live source", err)
	}
	parts, controls := a.Paragraphs(), b.Paragraphs()
	if len(parts) != len(controls) || len(parts) == 0 {
		t.Fatalf("got %d paragraphs, want %d", len(parts), len(controls))
	}
	for i, p := range parts {
		q := controls[i]
		if !p.Complete || p.Group.SourceIdentity() != q.Group.SourceIdentity() || p.Owner.SourceIdentity() != q.Owner.SourceIdentity() ||
			p.From != q.From || p.To != q.To || p.Extent != q.Extent || p.X != q.X || p.Y != q.Y || !reflect.DeepEqual(p.Output, q.Output) {
			t.Fatalf("child %d: changed paragraph %d", c.ordinal, i)
		}
	}
}

func TestArrangementAccess(t *testing.T) {
	x := newAccessTrial(t)
	ctx := t.Context()
	controls := []accessControl{x.direct(t, 0, 100), x.direct(t, 1, 40), x.direct(t, 0, 60)}
	// Keep an exact parent checkpoint from before the child trials.
	first := selectedFit(t, x.p, x.s, x.parent, FitRequest{Width: 150, Height: 10}, neutralFitter{})[0]
	if !first.Progress() || first.Complete() || len(first.Fragment().Paragraphs()) != 1 {
		t.Fatal("expected only A on the first page")
	}
	backend := &accessBackend{t: t}
	var savedMeasure ChildMeasurements
	var savedLayout ChildLayouts
	var receipts [][]layout.Box
	var boxes []layout.Box
	err := x.s.withAccess(x.p, func(st *preparationState) error {
		// A standalone measurement backend need not implement FitGroup.
		m := struct{ GroupMeasurer }{backend}
		err := st.withChildMeasurements(ctx, x.binding, x.key, m, func(view ChildMeasurements) error {
			savedMeasure = view
			if _, ok := view.(ChildLayouts); ok {
				t.Fatal("measurement granted layout access")
			}
			if err := view.Check(x.key, x.args...); err != nil {
				t.Fatal(err)
			}
			for _, c := range controls {
				w, err := view.Measure(ctx, c.ordinal, c.width)
				if err != nil || w != c.bounds {
					t.Fatalf("child %d at %g: got %+v, %v, want %+v", c.ordinal, c.width, w, err, c.bounds)
				}
			}
			x.checkBusy(t)
			return nil
		})
		if err != nil || len(backend.fitted) != 0 {
			t.Fatal("measurement failed or fitted a child", err)
		}
		receipts, err = st.withChildLayouts(ctx, x.binding, x.key, backend, func(view ChildLayouts) error {
			savedLayout = view
			if err := savedMeasure.Check(x.key, x.args...); !errors.Is(err, ErrExpiredChildAccess) {
				t.Fatal("old measurement access revived", err)
			}
			if err := view.Check(x.key, x.args...); err != nil {
				t.Fatal(err)
			}
			for _, c := range controls {
				w, err := view.Measure(ctx, c.ordinal, c.width)
				if err != nil || w != c.bounds {
					t.Fatal("composition lost intrinsic access", w, err)
				}
				box, err := view.Layout(ctx, c.ordinal, c.width, 100)
				if err != nil {
					t.Fatal(err)
				}
				c.compare(t, box)
				boxes = append(boxes, box)
			}
			x.checkBusy(t)
			return nil
		})
		if err != nil {
			return err
		}
		// A new request in the same reservation cannot revive old views
		// or inherit the previous call's alternatives.
		again, err := st.withChildLayouts(ctx, x.binding, x.key, backend, func(view ChildLayouts) error {
			if box, err := savedLayout.Layout(ctx, 0, 100, 0); box.Valid() || !errors.Is(err, ErrExpiredChildAccess) {
				t.Fatal("old layout access revived", err)
			}
			return view.Check(x.key, x.args...)
		})
		if err != nil || len(again) != 2 || len(again[0])+len(again[1]) != 0 {
			t.Fatal("new request inherited receipts", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 2 || !slices.Equal(receipts[0], []layout.Box{boxes[0], boxes[2]}) || !slices.Equal(receipts[1], []layout.Box{boxes[1]}) {
		t.Fatal("lost the distinct complete trials for each original child")
	}
	if fits, err := layout.BoxFits(boxes[1], 40, 100); err != nil || fits {
		t.Fatal("the 72px child must retain its overflow in a 40px track", err)
	}
	handles := x.prep.handles
	// Each measurement pass visits L twice. R's definite CSS width
	// resolves without measuring its paragraph, which still needs a fit.
	left := []GroupHandle{handles[1], handles[2]}
	measured := slices.Concat(left, left, left, left)
	fitted := slices.Concat(left, []GroupHandle{handles[3]}, left)
	if !slices.Equal(backend.measured, measured) || !slices.Equal(backend.fitted, fitted) {
		t.Fatalf("wrong handle order or call counts: %d measurements and %d fits", len(backend.measured), len(backend.fitted))
	}
	if !reflect.DeepEqual(*savedMeasure.(childMeasurements).request, childRequest{}) ||
		!reflect.DeepEqual(*savedLayout.(childLayouts).request, childRequest{}) {
		t.Fatal("expired view kept borrowed state")
	}

	rest := selectedFit(t, x.p, x.s, x.parent, FitRequest{Width: 150, Complete: true, Continuation: first.Continuation()}, neutralFitter{})[0]
	if !rest.Complete() || len(rest.Fragment().Paragraphs()) != 4 || rest.Fragment().Paragraphs()[0].Group != x.p.Groups()[1].Group {
		t.Fatal("parent could not resume at the original child after A")
	}
	if err := x.s.Close(); err != nil || x.prep.preflights != 1 || len(x.prep.calls) != 5 {
		t.Fatal("unexpected preparation work or closure error", err)
	}
	for _, h := range handles {
		if h.releases != 1 {
			t.Fatalf("released handle %d times", h.releases)
		}
	}
	controls[0].compare(t, boxes[0])
}

// Ignore the service error inside each callback. Even a complete child
// issued before the failure must not survive as a successful request.
func TestArrangementAccessFailures(t *testing.T) {
	x := newAccessTrial(t)
	ctx := t.Context()
	other := arrangementKey(t)
	reprepared, _ := prepared(t, x.p.Document(), &mockPreparer{})
	foreign := interiorInput(t, reprepared, x.args[1].Root(), FitContinuation{})
	// Project an untouched child from a nonzero program checkpoint. It
	// has the same root and preparation, but it is not the bound input.
	before := selectedFit(t, x.p, x.s, x.parent, FitRequest{Width: 150, Height: 10}, neutralFitter{})[0]
	host, err := x.p.BlockChild(x.parent.Root(), before.Continuation(), x.binding.host)
	if err != nil {
		t.Fatal(err)
	}
	from, err := x.p.BlockChild(x.binding.host, host, x.args[1].Root())
	if err != nil || !from.Valid() {
		t.Fatal("expected projected right child", err)
	}
	projected := interiorInput(t, x.p, x.args[1].Root(), from)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for _, tc := range []struct {
		name  string
		cause error
		call  func(ChildLayouts) error
	}{
		{"wrong key", layout.ErrInvalidCapability, func(v ChildLayouts) error { return v.Check(other, x.args...) }},
		{"missing", ErrInvalidPreparation, func(v ChildLayouts) error { return v.Check(x.key, x.args[0]) }},
		{"extra", ErrInvalidPreparation, func(v ChildLayouts) error { return v.Check(x.key, x.args[0], x.args[1], x.args[0]) }},
		{"reordered", ErrInvalidPreparation, func(v ChildLayouts) error { return v.Check(x.key, x.args[1], x.args[0]) }},
		{"foreign", ErrInvalidPreparation, func(v ChildLayouts) error { return v.Check(x.key, x.args[0], foreign) }},
		{"projected", ErrInvalidPreparation, func(v ChildLayouts) error { return v.Check(x.key, x.args[0], projected) }},
		{"negative ordinal", ErrInvalidPreparation, func(v ChildLayouts) error {
			_, err := v.Measure(ctx, -1, 100)
			return err
		}},
		{"past last", ErrInvalidPreparation, func(v ChildLayouts) error {
			_, err := v.Layout(ctx, 2, 100, 0)
			return err
		}},
		{"invalid width", layout.ErrInvalidFit, func(v ChildLayouts) error {
			_, err := v.Measure(ctx, 0, float32(math.NaN()))
			return err
		}},
		{"negative width", layout.ErrInvalidFit, func(v ChildLayouts) error {
			_, err := v.Layout(ctx, 0, -1, 0)
			return err
		}},
		{"child cap", layout.ErrFitLimit, func(v ChildLayouts) error {
			_, err := v.Layout(ctx, 0, 100, 1)
			return err
		}},
		{"nested work", layout.ErrWorkLimit, func(v ChildLayouts) error {
			_, err := v.Layout(layout.WithWorkLimit(ctx, 1), 0, 100, 0)
			return err
		}},
		{"cancelled", context.Canceled, func(v ChildLayouts) error {
			_, err := v.Layout(cancelled, 0, 100, 0)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &accessBackend{t: t}
			var saved ChildLayouts
			err := x.s.withAccess(x.p, func(st *preparationState) error {
				issued, err := st.withChildLayouts(ctx, x.binding, x.key, b, func(v ChildLayouts) error {
					saved = v
					if box, err := v.Layout(ctx, 1, 100, 0); err != nil || !box.Valid() {
						t.Fatal("initial trial", err)
					}
					if err := tc.call(v); !errors.Is(err, tc.cause) {
						t.Fatalf("want %v, got %v", tc.cause, err)
					}
					if box, err := v.Layout(ctx, 0, 100, 0); box.Valid() || !errors.Is(err, tc.cause) {
						t.Fatal("operation after failure", err)
					}
					return nil
				})
				if issued != nil {
					t.Fatal("failed callback returned provisional receipts")
				}
				return err
			})
			if !errors.Is(err, tc.cause) || len(b.measured) != 0 || len(b.fitted) != 1 {
				t.Fatal("ignored failure or additional backend work", err)
			}
			if !errors.Is(saved.Check(x.key, x.args...), ErrExpiredChildAccess) || !reflect.DeepEqual(*saved.(childLayouts).request, childRequest{}) {
				t.Fatal("failed request did not expire")
			}
			if err := x.s.Check(x.p); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestArrangementAccessAdmission(t *testing.T) {
	x := newAccessTrial(t)
	ctx := t.Context()
	if w, err := (childMeasurements{}).Measure(ctx, 0, 100); w != (layout.IntrinsicWidths{}) || !errors.Is(err, ErrExpiredChildAccess) {
		t.Fatal("unissued measurement", w, err)
	}
	if box, err := (childLayouts{}).Layout(ctx, 0, 100, 0); box.Valid() || !errors.Is(err, ErrExpiredChildAccess) {
		t.Fatal("unissued layout", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	other, _ := prepared(t, x.p.Document(), &mockPreparer{})
	foreign := bindTestArrangement(t, interiorInput(t, other, x.binding.host, FitContinuation{}), x.key)
	never := func(ChildMeasurements) error {
		t.Fatal("invalid request reached the callback")
		return nil
	}
	if err := x.s.state.withChildMeasurements(ctx, x.binding, x.key, neutralFitter{}, never); !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("child access without a reservation", err)
	}
	err := x.s.withAccess(x.p, func(st *preparationState) error {
		for _, tc := range []struct {
			ctx   context.Context
			in    PreparedInterior
			key   layout.Capability
			m     GroupMeasurer
			cause error
		}{
			{ctx, PreparedInterior{}, x.key, neutralFitter{}, ErrInvalidPreparation},
			{ctx, foreign, x.key, neutralFitter{}, ErrInvalidPreparation},
			{ctx, x.binding, arrangementKey(t), neutralFitter{}, layout.ErrInvalidCapability},
			{ctx, x.binding, x.key, nil, ErrInvalidPreparation},
			{cancelled, x.binding, x.key, neutralFitter{}, context.Canceled},
		} {
			if err := st.withChildMeasurements(tc.ctx, tc.in, tc.key, tc.m, never); !errors.Is(err, tc.cause) {
				t.Fatalf("want %v, got %v", tc.cause, err)
			}
		}

		// Even a forged internal layout view has no fitting backend in a
		// measurement request, including with a dual-purpose provider.
		return st.withChildMeasurements(ctx, x.binding, x.key, neutralFitter{}, func(v ChildMeasurements) error {
			if _, ok := v.(ChildLayouts); ok {
				t.Fatal("measurement exposes Layout")
			}
			forged := childLayouts{v.(childMeasurements)}
			if box, err := forged.Layout(ctx, 0, 100, 0); box.Valid() || !errors.Is(err, layout.ErrUnsupportedCapability) {
				t.Fatal("wrong operation", err)
			}
			return nil
		})
	})
	if !errors.Is(err, layout.ErrUnsupportedCapability) {
		t.Fatal("ignored operation error", err)
	}
}

func TestArrangementAccessReentry(t *testing.T) {
	x := newAccessTrial(t)
	ctx := t.Context()
	err := x.s.withAccess(x.p, func(st *preparationState) error {
		var saved ChildLayouts
		calls := 0
		backend := neutralFitter{before: func(GroupFitRequest) error {
			calls++
			if w, err := saved.Measure(ctx, 0, 100); w != (layout.IntrinsicWidths{}) || !errors.Is(err, ErrSessionBusy) {
				t.Fatal("nested measurement during layout", w, err)
			}
			return nil // the backend also ignores the nested failure
		}}
		issued, err := st.withChildLayouts(ctx, x.binding, x.key, backend, func(v ChildLayouts) error {
			saved = v
			if box, err := v.Layout(ctx, 1, 100, 0); box.Valid() || !errors.Is(err, ErrSessionBusy) {
				t.Fatal("outer operation published a result after reentry", err)
			}
			return nil
		})
		if issued != nil || calls != 1 || !errors.Is(err, ErrSessionBusy) {
			t.Fatal("lost the reentrant call failure", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestArrangementAccessBackendErrors(t *testing.T) {
	x := newAccessTrial(t)
	ctx := t.Context()
	fault, callback := errors.New("backend failure"), errors.New("formatter failure")
	measurement := groupMeasureFunc(func(GroupHandle, InlineMeasureRequest) (layout.IntrinsicWidths, error) {
		return layout.IntrinsicWidths{MinContent: 50, MaxContent: 50}, fault
	})
	fitting := neutralFitter{before: func(GroupFitRequest) error { return fault }}
	check := func(err error, stage PreparationStage) {
		t.Helper()
		var detail *PreparationError
		g := x.p.Groups()[1]
		if !errors.Is(err, fault) || !errors.Is(err, callback) || !errors.As(err, &detail) ||
			detail.Stage != stage || detail.Group != g.Group || detail.Owner != g.Owner || detail.Source != g.Source {
			t.Fatal("lost the backend location or a failure cause", err)
		}
	}
	err := x.s.withAccess(x.p, func(st *preparationState) error {
		err := st.withChildMeasurements(ctx, x.binding, x.key, measurement, func(v ChildMeasurements) error {
			if w, err := v.Measure(ctx, 0, 100); w != (layout.IntrinsicWidths{}) || !errors.Is(err, fault) {
				t.Fatal("failed measurement", w, err)
			}
			return callback
		})
		check(err, StageMeasurement)
		issued, err := st.withChildLayouts(ctx, x.binding, x.key, fitting, func(v ChildLayouts) error {
			if box, err := v.Layout(ctx, 0, 100, 0); box.Valid() || !errors.Is(err, fault) {
				t.Fatal("failed layout", err)
			}
			return callback
		})
		if issued != nil {
			t.Fatal("retained a failed layout")
		}
		check(err, StageFitting)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestArrangementAccessCancellation(t *testing.T) {
	x := newAccessTrial(t)
	// Cancel after a successful trial, including the case in which the
	// callback makes no further call through the borrowed view.
	for _, again := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		var saved ChildLayouts
		err := x.s.withAccess(x.p, func(st *preparationState) error {
			issued, err := st.withChildLayouts(ctx, x.binding, x.key, neutralFitter{}, func(v ChildLayouts) error {
				saved = v
				if _, err := v.Layout(ctx, 0, 100, 0); err != nil {
					t.Fatal(err)
				}
				cancel()
				if again {
					if w, err := v.Measure(context.WithoutCancel(ctx), 1, 100); w != (layout.IntrinsicWidths{}) || !errors.Is(err, context.Canceled) {
						t.Fatal("lost parent cancellation", w, err)
					}
				}
				return nil
			})
			if issued != nil {
				t.Fatal("cancelled request published output")
			}
			return err
		})
		cancel()
		if !errors.Is(err, context.Canceled) || !errors.Is(saved.Check(x.key, x.args...), ErrExpiredChildAccess) {
			t.Fatal("expected cancellation and expired access", err)
		}
	}
	x.direct(t, 0, 100)
}

func TestArrangementAccessUnwind(t *testing.T) {
	x := newAccessTrial(t)
	ctx := t.Context()
	var saved ChildLayouts
	stop := errors.New("stop inside the formatter")
	func() {
		defer func() {
			if got := recover(); got != stop {
				t.Fatalf("unexpected panic: %v", got)
			}
		}()
		_ = x.s.withAccess(x.p, func(st *preparationState) error {
			_, err := st.withChildLayouts(ctx, x.binding, x.key, neutralFitter{}, func(v ChildLayouts) error {
				saved = v
				if _, err := v.Layout(ctx, 1, 100, 0); err != nil {
					t.Fatal(err)
				}
				panic(stop)
			})
			return err
		})
	}()
	if !errors.Is(saved.Check(x.key, x.args...), ErrExpiredChildAccess) || !reflect.DeepEqual(*saved.(childLayouts).request, childRequest{}) {
		t.Fatal("unwinding retained the child request")
	}
	x.direct(t, 0, 100)
}
