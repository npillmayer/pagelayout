package template

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

type fc02Loader struct {
	begin func(ConstraintInput) (ConstraintSession, error)
}

func (l *fc02Loader) BeginTemplate(in ConstraintInput) (ConstraintSession, error) {
	return l.begin(in)
}

type fc02Session struct {
	frame  func(FrameID) error
	finish func() (*ConstraintSystem, error)
}

func (s *fc02Session) LoadFrame(id FrameID) error {
	if s.frame == nil {
		return nil
	}
	return s.frame(id)
}

func (s *fc02Session) Finish() (*ConstraintSystem, error) { return s.finish() }

func fc02System(t *testing.T, in ConstraintInput) *ConstraintSystem {
	t.Helper()
	s := &ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: make(map[FrameID]*boxeq.Box)}
	for _, frame := range in.Frames() {
		s.Boxes[frame.ID] = fc00Box(t, s.Solver)
	}
	return s
}

func fc02Return(system *ConstraintSystem) *fc02Loader {
	return &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) {
		return &fc02Session{finish: func() (*ConstraintSystem, error) { return system, nil }}, nil
	}}
}

func TestFC02AbsenceAndCallbackOrder(t *testing.T) {
	for _, file := range []string{"fixed.html", "stacked.html"} {
		for _, stop := range []string{"loader", "session", "result"} {
			t.Run(file+"/nil-"+stop, func(t *testing.T) {
				in := fc02Input(t, fc02Source(t, file))
				var calls []string
				var loader ConstraintLoader
				if stop != "loader" {
					loader = &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) {
						calls = append(calls, "begin")
						if stop == "session" {
							return nil, nil
						}
						return &fc02Session{
							frame:  func(id FrameID) error { calls = append(calls, fmt.Sprintf("frame:%d", id)); return nil },
							finish: func() (*ConstraintSystem, error) { calls = append(calls, "finish"); return nil, nil },
						}, nil
					}}
				}
				base, err := loadConstraints(loader, in, nil)
				if base != nil || (err != nil) != (file == "stacked.html") {
					t.Fatal("absence/missing system result", base, err)
				}
				if err != nil {
					ds := errorDiagnostics(t, err)
					if len(ds) != 1 || ds[0].code != codeConstraintsMissing || ds[0].source != in.data.geometry.frames[1].source {
						t.Fatal(err)
					}
				}
				want := map[string][]string{"loader": nil, "session": {"begin"}, "result": {"begin", "frame:1", "frame:2", "finish"}}[stop]
				if !slices.Equal(calls, want) {
					t.Fatal("callback order", calls, want)
				}
			})
		}
	}
	in := fc02Input(t, fc02Source(t, "fixed.html"))
	cause := errors.New("begin failed")
	called := false
	loader := &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) {
		return &fc02Session{frame: func(FrameID) error { called = true; return nil }, finish: func() (*ConstraintSystem, error) { called = true; return nil, nil }}, cause
	}}
	if base, err := loadConstraints(loader, in, nil); base != nil || !errors.Is(err, cause) || called {
		t.Fatal("begin error lost precedence or invoked hooks", err)
	}
}

func TestFC02ProtocolFixtures(t *testing.T) {
	var table struct {
		Status string
		Cases  []struct {
			ID, File, Sheet, Gate, Action, Outcome, Code string
			Calls                                        []string
			SourceFrame                                  int  `json:"source_frame"`
			CausePreserved                               bool `json:"cause_preserved"`
		}
	}
	fc00Read(t, "protocol.json", &table)
	for _, tc := range table.Cases {
		if tc.Gate != "FC-02" {
			continue
		}
		t.Run(tc.ID, func(t *testing.T) {
			in := fc02Input(t, fc02Source(t, tc.File))
			system := fc02System(t, in)
			sentinel := errors.New("callback failed")
			var calls []string
			var cause error
			session := &fc02Session{
				frame:  func(id FrameID) error { calls = append(calls, fmt.Sprintf("frame:%d", id)); return nil },
				finish: func() (*ConstraintSystem, error) { calls = append(calls, "finish"); return system, nil },
			}
			switch tc.ID {
			case "frame-error":
				cause = sentinel
				session.frame = func(id FrameID) error { calls = append(calls, fmt.Sprintf("frame:%d", id)); return sentinel }
			case "finish-error-wins":
				cause = sentinel
				session.finish = func() (*ConstraintSystem, error) { calls = append(calls, "finish"); return system, sentinel }
			case "wrong-solver":
				cause = polyn.ErrDifferentSolvers
				system.Boxes[2] = fc00Box(t, polyn.NewLinEqSolver())
			case "missing-association":
				delete(system.Boxes, 2)
			case "nil-solver":
				cause = polyn.ErrNilSolver
				system.Solver = nil
			default:
				t.Fatalf("FC-02 fixture lacks an adapter assertion: %s", tc.ID)
			}
			loader := &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) { calls = append(calls, "begin"); return session, nil }}
			base, err := loadConstraints(loader, in, nil)
			if base != nil || err == nil || cause != nil && !errors.Is(err, cause) {
				t.Fatal("partial result or lost cause", err)
			}
			ds := errorDiagnostics(t, err)
			source := in.data.source.sources[in.data.definition.element]
			if tc.SourceFrame != 0 {
				source = in.data.geometry.frames[tc.SourceFrame-1].source
			}
			if len(ds) != 1 || ds[0].stage != stageConstraints || string(ds[0].code) != tc.Code || ds[0].source != source || tc.CausePreserved && ds[0].cause == nil {
				t.Fatal(err)
			}
			if tc.Calls != nil && !slices.Equal(calls, tc.Calls) {
				t.Fatal("callback order", calls, tc.Calls)
			}
		})
	}
}

func TestFC02SubmissionErrorStopsLoading(t *testing.T) {
	in := fc02Input(t, fc02Source(t, "stacked.html"))
	system := fc02System(t, in)
	finished := false
	loader := &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) {
		return &fc02Session{
			frame: func(id FrameID) error {
				// Frame 2 contributes a contradictory relationship. Propagate
				// the chain's actual solver error, not a fabricated callback error.
				return system.Boxes[1].Constrain().Width(float64(99 + id)).Err()
			},
			finish: func() (*ConstraintSystem, error) { finished = true; return system, nil },
		}, nil
	}}
	base, err := loadConstraints(loader, in, nil)
	if base != nil || finished || !errors.Is(err, polyn.ErrInconsistentEquation) {
		t.Fatal("failed submission was discarded or loading continued", err)
	}
	ds := errorDiagnostics(t, err)
	if len(ds) != 1 || ds[0].code != codeConstraintsLoader || ds[0].source != in.data.geometry.frames[1].source {
		t.Fatal(err)
	}
}

func TestFC02ExplicitSystems(t *testing.T) {
	for _, input := range []string{
		fc02Source(t, "fixed.html"),
		`<body><template id="blank" data-type="page"><div style="width:100px;height:100px"></div></template>`,
	} {
		in := fc02Input(t, input)
		system := fc02System(t, in)
		if len(in.Frames()) == 0 {
			system.Boxes = nil // Empty coverage is valid for an empty template.
		}
		base, err := loadConstraints(fc02Return(system), in, nil)
		if err != nil || base == nil || len(base.boxes) != len(in.Frames()) {
			t.Fatal("non-nil alignment-only/empty system treated as absence", err)
		}
	}
}

func TestFC02InvalidAssociations(t *testing.T) {
	in := fc02Input(t, fc02Source(t, "stacked.html"))
	for _, tc := range []struct {
		name  string
		edit  func(*ConstraintSystem)
		cause error
	}{
		{"zero solver", func(s *ConstraintSystem) { s.Solver = new(polyn.LinEqSolver) }, polyn.ErrInvalidSolver},
		{"nil box", func(s *ConstraintSystem) { s.Boxes[2] = nil }, boxeq.ErrInvalidBox},
		{"zero box", func(s *ConstraintSystem) { s.Boxes[2] = new(boxeq.Box) }, boxeq.ErrInvalidBox},
		{"missing map", func(s *ConstraintSystem) { s.Boxes = nil }, nil},
		{"extra frame", func(s *ConstraintSystem) { s.Boxes[99] = fc00Box(t, s.Solver) }, nil},
		{"zero frame ID", func(s *ConstraintSystem) { s.Boxes[0] = fc00Box(t, s.Solver) }, nil},
		{"same box", func(s *ConstraintSystem) { s.Boxes[2] = s.Boxes[1] }, nil},
		{"aliased handle", func(s *ConstraintSystem) {
			var err error
			s.Boxes[2], err = s.Boxes[1].Rebind(s.Solver)
			if err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"ancestor boxes", func(s *ConstraintSystem) {
			var err error
			s.Solver, err = s.Solver.Clone()
			if err != nil {
				t.Fatal(err)
			}
		}, polyn.ErrDifferentSolvers},
	} {
		t.Run(tc.name, func(t *testing.T) {
			system := fc02System(t, in)
			tc.edit(system)
			base, err := loadConstraints(fc02Return(system), in, nil)
			if base != nil || err == nil || tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Fatal("invalid system accepted or cause lost", err)
			}
			for _, d := range errorDiagnostics(t, err) {
				if d.stage != stageConstraints || d.code != codeConstraintsSystem {
					t.Fatal(err)
				}
			}
		})
	}
	// Error order does not depend on the loader's association-map iteration.
	var previous string
	for range 4 {
		system := fc02System(t, in)
		system.Boxes[99], system.Boxes[9] = nil, nil
		delete(system.Boxes, 1)
		system.Boxes[2] = nil
		_, err := loadConstraints(fc02Return(system), in, nil)
		ds := errorDiagnostics(t, err)
		if len(ds) != 4 || ds[0].message != "unexpected box association for frame 9" || ds[1].message != "unexpected box association for frame 99" || ds[2].source != in.data.geometry.frames[0].source || ds[3].source != in.data.geometry.frames[1].source || previous != "" && err.Error() != previous {
			t.Fatal("unstable association diagnostics", err)
		}
		previous = err.Error()
	}
}

type fc02Resolver struct {
	calls int
	// Keep the weak-reference target out of Go's shared tiny-allocation blocks.
	_ [16]byte
}

func (r *fc02Resolver) GetVariableName(int) string     { r.calls++; return "coordinate" }
func (r *fc02Resolver) SetVariableSolved(int, float64) { r.calls++ }
func (r *fc02Resolver) IsCapsule(int) bool             { r.calls++; return false }

func TestFC02ForwardReferencesAndCloneIsolation(t *testing.T) {
	in := fc02Input(t, fc02Source(t, "anchored.html"))
	before := in.Frames()
	var original *ConstraintSystem
	var calls []string
	resolver := &fc02Resolver{}
	loader := &fc02Loader{begin: func(input ConstraintInput) (ConstraintSession, error) {
		calls = append(calls, "begin")
		original = fc02System(t, input) // Both boxes exist before frame 1's hook.
		original.Solver.SetVariableResolver(resolver)
		return &fc02Session{
			frame: func(id FrameID) error {
				calls = append(calls, fmt.Sprintf("frame:%d", id))
				main, notes := original.Boxes[1], original.Boxes[2]
				if id == 1 {
					if err := main.Constrain().At(10, 40).Width(100).Err(); err != nil {
						return err
					}
					return notes.Constrain().Top(main.Bottom().Plus(5)).Err()
				}
				return notes.Constrain().Left(main.Left()).Right(main.Right()).Bottom(boxeq.Const(640)).Err()
			},
			finish: func() (*ConstraintSystem, error) { calls = append(calls, "finish"); return original, nil },
		}, nil
	}}
	base, err := loadConstraints(loader, in, nil)
	if err != nil || base == nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"begin", "frame:1", "frame:2", "finish"}) || !reflect.DeepEqual(in.Frames(), before) {
		t.Fatal("callback order or preferred geometry changed", calls)
	}
	if _, err := base.boxes[1].Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatal("loading supplied an implicit main height", err)
	}
	fc00Chain(t, original.Boxes[2].Constrain().Height(200))
	delete(original.Boxes, 1)
	original.Boxes[2] = nil
	original.Solver = nil
	callbackCount := resolver.calls
	for _, height := range []float64{85, 145} {
		trial, err := base.clone(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if trial.Solver.NextVariableID() != base.solver.NextVariableID() {
			t.Fatal("clone/rebind allocated new frame variables")
		}
		fc00Chain(t, trial.Boxes[2].Constrain().Height(height))
		if fc00Rect(t, trial.Boxes[1]) != ([4]float64{10, 40, 100, 595 - height}) || fc00Rect(t, trial.Boxes[2]) != ([4]float64{10, 640 - height, 100, height}) {
			t.Fatal("trial did not preserve the coupled equations")
		}
		if err := trial.Boxes[2].Constrain().Height(height + 1).Err(); !errors.Is(err, polyn.ErrInconsistentEquation) {
			t.Fatal("conflicting trial height unexpectedly succeeded", err)
		}
		delete(trial.Boxes, 1)
	}
	if resolver.calls != callbackCount {
		t.Fatal("private solver retained the loader's resolver")
	}
	if _, err := base.boxes[2].Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatal("trial/source mutation changed the base", err)
	}
	errs := make(chan error, 8)
	for i := range 8 {
		go func(height float64) {
			trial, err := base.clone(t.Context())
			if err == nil {
				err = trial.Boxes[2].Constrain().Height(height).Err()
			}
			if err == nil {
				var got boxeq.SolvedBox
				got, err = trial.Boxes[2].Geometry()
				if err == nil && (got.Corners[0].Y() != 640-height || got.Corners[2].Y() != 640) {
					err = fmt.Errorf("independent clone got another clone's height")
				}
			}
			errs <- err
		}(float64(30 + i))
	}
	for range 8 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func fc02RetainedBase(t *testing.T) (*constraintBase, map[string]func() bool) {
	t.Helper()
	in := fc02Input(t, fc02Source(t, "stacked.html"))
	system := fc02System(t, in)
	resolver := &fc02Resolver{}
	system.Solver.SetVariableResolver(resolver)
	session := &fc02Session{finish: func() (*ConstraintSystem, error) { return system, nil }}
	loader := &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) { return session, nil }}
	base, err := loadConstraints(loader, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Weak references prove the retained base contains no source, callback or
	// construction-solver lifetime. They do not keep the objects alive themselves.
	source, document, view := weak.Make(in.data.source), weak.Make(in.data.source.document), weak.Make(in.data)
	l, s, r := weak.Make(loader), weak.Make(session), weak.Make(resolver)
	construction, solver, box := weak.Make(system), weak.Make(system.Solver), weak.Make(system.Boxes[1])
	return base, map[string]func() bool{
		"source":              func() bool { return source.Value() == nil },
		"document":            func() bool { return document.Value() == nil },
		"input view":          func() bool { return view.Value() == nil },
		"loader":              func() bool { return l.Value() == nil },
		"session":             func() bool { return s.Value() == nil },
		"resolver":            func() bool { return r.Value() == nil },
		"construction system": func() bool { return construction.Value() == nil },
		"construction solver": func() bool { return solver.Value() == nil },
		"construction box":    func() bool { return box.Value() == nil },
	}
}

func TestFC02BaseReleasesLoadingState(t *testing.T) {
	base, collected := fc02RetainedBase(t)
	for range 5 {
		runtime.GC()
	}
	for name, check := range collected {
		if !check() {
			t.Errorf("base retains %s", name)
		}
	}
	trial, err := base.clone(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	fc00Chain(t, trial.Boxes[1].Constrain().At(0, 0).Size(100, 60))
	if fc00Rect(t, trial.Boxes[1]) != ([4]float64{0, 0, 100, 60}) {
		t.Fatal("retained base lost equations after source collection")
	}
	runtime.KeepAlive(base)
}
