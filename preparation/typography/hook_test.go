package typography

import (
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
	"github.com/npillmayer/typography/render"
)

type realHookColumns struct{ layouts, measures int }

func (f *realHookColumns) Compose(r extension.ComposeRequest) (extension.Box, error) {
	f.layouts++
	a, err := r.Services.Layout(r.Items[0], extension.LayoutRequest{Width: r.ContentWidth / 3})
	if err != nil {
		return extension.Box{}, err
	}
	b, err := r.Services.Layout(r.Items[1], extension.LayoutRequest{Width: r.ContentWidth - r.ContentWidth/3 - 8})
	if err != nil {
		return extension.Box{}, err
	}
	gap, err := extension.HSpace(8)
	if err != nil {
		return extension.Box{}, err
	}
	return extension.HBox(a, gap, b)
}
func (f *realHookColumns) Intrinsic(r extension.MeasureRequest) (layout.IntrinsicWidths, error) {
	f.measures++
	a, err := r.Services.Intrinsic(r.Items[0], extension.IntrinsicRequest{Width: r.Width})
	if err != nil {
		return a, err
	}
	b, err := r.Services.Intrinsic(r.Items[1], extension.IntrinsicRequest{Width: r.Width})
	if err != nil {
		return b, err
	}
	return layout.IntrinsicWidths{MinContent: a.MinContent + b.MinContent + 8, MaxContent: a.MaxContent + b.MaxContent + 8}, nil
}

func TestRealFontExtensionHooksRetainSourceAndGeneratedOutput(t *testing.T) {
	backend, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
	doc := load(t, `<body style="font-size:20px;hyphens:none;color:#234567"><section style="width:80px">Fixed source text.</section><p>TAIL</p></body>`)
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	sourceService, err := extension.NewLayoutService(p, session, FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer sourceService.Close()
	whole, err := extension.NewContent(p, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	css := extensionChild(t, whole, 0)
	textService, err := extension.NewTextService(backend, FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer textService.Close()
	producer, err := extension.NewProducer("caption", nil, map[string]string{"text": "A supplied caption with several words."})
	if err != nil {
		t.Fatal(err)
	}
	productions := 0
	callback := extension.ProducerFunc(func(r extension.ProduceRequest) (extension.Content, error) {
		productions++
		return r.Services.PrepareText(extension.TextRequest{Text: r.Parameters["text"], Style: p.Groups()[0].TextStyle, Origin: extension.GeneratedOrigin{Name: "caption", Template: cssSource(css)}})
	})
	generator, err := extension.NewExecution(extension.ExecutionConfig{TextService: textService, Producers: []extension.ProducerBinding{{Producer: producer, Callback: callback}}})
	if err != nil {
		t.Fatal(err)
	}
	generated, err := generator.Produce(t.Context(), producer)
	if err != nil {
		t.Fatal(err)
	}
	if err := generator.Close(); err != nil {
		t.Fatal(err)
	}
	container, err := extension.NewContainer("columns", css, generated)
	if err != nil {
		t.Fatal(err)
	}
	formatter := &realHookColumns{}
	executor, err := extension.NewExecution(extension.ExecutionConfig{Services: []*extension.LayoutService{sourceService, textService}, Formatters: []extension.FormatterBinding{{Container: container, Callback: formatter}}})
	if err != nil {
		t.Fatal(err)
	}
	defer executor.Close()
	base := calls.counts()
	calls.sealed.Store(true)
	measured, err := executor.Intrinsic(t.Context(), container, layout.ContainerRequest{Width: 200})
	if err != nil || measured.MinContent < 88 || formatter.layouts != 0 {
		t.Fatal("intrinsic contract", measured, err)
	}
	a, err := executor.Compose(t.Context(), container, layout.ContainerRequest{Width: 120})
	if err != nil {
		t.Fatal(err)
	}
	z, err := executor.Compose(t.Context(), container, layout.ContainerRequest{Width: 270})
	if err != nil {
		t.Fatal(err)
	}
	ai, _ := a.Info()
	zi, _ := z.Info()
	left, _ := a.Children()[0].Box.Info()
	if left.Width != 80 || ai.Width <= 120 || ai.Height <= zi.Height || productions != 1 || calls.counts() != base {
		t.Fatal("source sizing/reuse", left, ai, zi, calls.counts())
	}
	proof := func(box layout.Box) [][]*render.ParagraphProof {
		var proofs [][]*render.ParagraphProof
		err := layout.WalkBox(box, func(v layout.BoxVisit) error {
			attachment, err := v.Box.Attachment()
			if err != nil {
				return err
			}
			if attachment.Payload == nil {
				return nil
			}
			f, err := content.BoxFragment(v.Box)
			if err != nil {
				return err
			}
			frozen, err := InspectFragment(f)
			if err != nil {
				return err
			}
			proofs = append(proofs, realFragmentProofs(t, frozen))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return proofs
	}
	before := proof(a)
	if len(before) != 2 {
		t.Fatal("missing CSS/generated retained output")
	}
	if err := executor.Close(); err != nil {
		t.Fatal(err)
	}
	sourceService.Close()
	textService.Close()
	session.Close()
	if !reflect.DeepEqual(before, proof(a)) || calls.counts() != base {
		t.Fatal("closed hook output reopened services")
	}
}

func cssSource(c extension.Content) layout.BoxSourceRef {
	info, _ := c.Info()
	return info.Root.SourceIdentity()
}
