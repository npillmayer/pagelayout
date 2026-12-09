package content_test

import (
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
)

func TestPRE4ExtensionFillAndDetachedParagraph(t *testing.T) {
	d, p, session, backend := content.PRE4Fixture(t)
	service, e := extension.NewLayoutService(p, session, backend)
	if e != nil {
		t.Fatal(e)
	}
	whole, e := extension.NewContent(p, d.Residual().Root)
	if e != nil {
		t.Fatal(e)
	}
	no, e := service.Fill(t.Context(), whole, extension.FillRequest{Width: 40, Height: 9, Policy: extension.MostProgress})
	if e != nil || no.Progress() {
		t.Fatal("no-room", e)
	}
	first, e := service.Fill(t.Context(), whole, extension.FillRequest{Width: 40, Height: 10, Policy: extension.MostProgress})
	if e != nil || !first.Progress() || first.Rest().Empty() {
		t.Fatal("first", e)
	}
	items, e := first.Rest().Items()
	if e != nil || len(items) != 1 {
		t.Fatal("continued children", e)
	}
	child, e := items[0].Content()
	if e != nil {
		t.Fatal(e)
	}
	last, e := service.Fill(t.Context(), child, extension.FillRequest{Width: 20, Height: 10, Policy: extension.MostProgress})
	if e != nil || !last.Progress() || !last.Rest().Empty() {
		t.Fatal("paragraph fill", e)
	}
	saved := first.Fragment().ContentBounds()
	for _, s := range []extension.Selection{first, last} {
		f := s.Fragment()
		if f.ContentBounds().X != -2 || f.ContentBounds().W != 122 || len(f.Paragraphs()) != 1 || !f.Paragraphs()[0].AllowTextOverflow {
			t.Fatal("lost policy/bounds", f)
		}
	}
	if len(last.Fragment().Geometry()) != 0 || last.Fragment().AllocationBounds().W != 20 {
		t.Fatal("detached scope")
	}
	if e = service.Close(); e != nil {
		t.Fatal(e)
	}
	if e = session.Close(); e != nil {
		t.Fatal(e)
	}
	if first.Fragment().ContentBounds() != saved || last.Fragment().Paragraphs()[0].From.Offset != 6 {
		t.Fatal("release changed output")
	}
}
