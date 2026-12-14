package content

import (
	"errors"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func warningDeclaration(t *testing.T) layout.CustomBlock {
	t.Helper()
	key, err := layout.NewCapability("warning")
	if err != nil {
		t.Fatal(err)
	}
	scope := layout.NewBoxSourceScope()
	b, err := layout.FormattedBlock(key, scope.Ref(1), scope.Ref(2))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestResolveContainerMainTree(t *testing.T) {
	const input = `<body><p>A</p><aside style="flow-into:notes">Note</aside><div style="display:none"></div>` +
		`<section></section><div id="warning" style="padding:6px;background-color:#fff6df"></div><p>B</p></body>`
	ordinary := loaded(t, input, LoadOptions{})
	panel, err := layout.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	warning := warningDeclaration(t)
	var visits []string
	doc := loaded(t, input, LoadOptions{
		ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
			visits = append(visits, "fixed "+src.Name)
			clear(src.Attributes)
			clear(src.Children)
			return panel, src.Name == "section", nil
		},
		ResolveContainer: func(src SourceInfo) (layout.CustomBlock, bool, error) {
			visits = append(visits, "responsive "+src.Name)
			want, ok := ordinary.NodeSource(src.Source.NodeID)
			if !ok || !reflect.DeepEqual(src, want) {
				t.Fatalf("changed source %+v", src)
			}
			clear(src.Attributes)
			clear(src.Children)
			return warning, src.Name == "div", nil
		},
	})
	want := []string{"fixed body", "responsive body", "fixed p", "responsive p", "fixed section", "fixed div", "responsive div", "fixed p", "responsive p"}
	if !slices.Equal(visits, want) {
		t.Fatal(visits)
	}
	tree := doc.Residual()
	children := tree.Root.node().Children
	if len(children) != 4 || children[1].Custom.Fixed() != panel || children[2].Custom != warning || doc.Bank().Len() != 2 {
		t.Fatal("unexpected bindings or branches")
	}
	host := Box{doc.material, tree.Tree, children[2].BoxID}
	info, ok := host.Info()
	src := materialSource(t, ordinary, "warning")
	if !ok || info.Kind != layout.BoxCustom || !info.EstablishesBFC || info.Source != src.Source ||
		info.Constraints.Padding.Left.Value != 6 || info.Paint.Background != (color.NRGBA{R: 255, G: 246, B: 223, A: 255}) ||
		!reflect.DeepEqual(materialSource(t, doc, "warning"), src) {
		t.Fatalf("host lost style or identity: %+v", info)
	}
}

func TestResolveContainerIdentity(t *testing.T) {
	const input = `<body><div></div><section></section></body>`
	a, b := warningDeclaration(t), warningDeclaration(t)
	opts := LoadOptions{ResolveContainer: func(src SourceInfo) (layout.CustomBlock, bool, error) {
		switch src.Name {
		case "div":
			return a, true, nil
		case "section":
			return b, true, nil
		}
		return layout.CustomBlock{}, false, nil
	}}
	// Equal names are independent. Reservations belong to a single load.
	for range 2 {
		children := loaded(t, input, opts).Residual().Root.node().Children
		if len(children) != 2 || children[0].Custom != a || children[1].Custom != b {
			t.Fatal("lost capability identity")
		}
	}
}

func TestResolveContainerFailure(t *testing.T) {
	first := warningDeclaration(t)
	box, err := layout.EmptyBox(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := layout.FixedBlock(box)
	if err != nil {
		t.Fatal(err)
	}
	again, err := layout.FormattedBlock(first.Capability())
	if err != nil {
		t.Fatal(err)
	}
	fault := errors.New("missing warning")
	for _, tc := range []struct {
		name    string
		block   layout.CustomBlock
		bind    bool
		failure error
	}{
		{"invalid", layout.CustomBlock{}, true, nil},
		{"fixed", fixed, true, nil},
		{"duplicate capability", again, true, nil},
		{"error on decline", first, false, fault},
		{"error on bind", layout.CustomBlock{}, true, fault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var host SourceRef
			doc, err := Load(strings.NewReader(`<body><div></div><section></section><footer></footer></body>`), LoadOptions{
				SourceName: "report.html",
				ResolveContainer: func(src SourceInfo) (layout.CustomBlock, bool, error) {
					switch src.Name {
					case "div":
						return first, true, nil
					case "section":
						host = src.Source
						return tc.block, tc.bind, tc.failure
					case "footer":
						t.Fatal("continued after failed binding")
					}
					return layout.CustomBlock{}, false, nil
				},
			})
			if tc.failure != nil {
				checkBoxLoadFailure(t, doc, err, host, "box.resolve", fault)
			} else {
				checkBoxLoadFailure(t, doc, err, host, "box.interior", layout.ErrInvalidCapability)
			}
		})
	}
}
