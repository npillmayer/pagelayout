package content

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

const nativeTableCSS = `<style>table{border-collapse:separate;border-spacing:0;table-layout:auto;empty-cells:show}th,td{vertical-align:top}</style>`

func nativeTableFixture(t *testing.T, head string, rows []string, css string) layout.Box {
	t.Helper()
	var html strings.Builder
	html.WriteString(nativeTableCSS + css + `<table><thead><tr><th>` + head + `</th></tr></thead><tbody>`)
	for _, r := range rows {
		html.WriteString(`<tr><td>` + r + `</td></tr>`)
	}
	html.WriteString(`</tbody></table>`)
	d := loaded(t, html.String(), LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	defer s.Close()
	var root Box
	for id, n := range d.material.trees[1].nodes {
		if n.Box == layout.BoxTable {
			root = Box{d.material, 1, id}
			break
		}
	}
	f, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 100, Complete: true}, neutralFitter{})
	if err != nil || len(choices) != 1 {
		t.Fatal(len(choices), err)
	}
	b, err := choices[0].Box()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type tableFragmenter struct {
	calls int
	fail  error
}

func (e *tableFragmenter) EnumerateFragments(ctx context.Context, k layout.Capability, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
	e.calls++
	if e.fail != nil {
		return layout.FitFailed, e.fail
	}
	return layout.EnumerateSplits(ctx, q, y)
}
func TestNativeTableRepeatedHeaderRetentionAndExactCoverage(t *testing.T) {
	b := nativeTableFixture(t, "H", []string{"AA", "BB", "CC", "DD", "EE"}, "")
	table, err := BoxTable(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows()) != 5 || len(table.Geometry().Columns()) != 1 {
		t.Fatal("table facts")
	}
	cap, _ := layout.NewCapability("repeated header")
	block, err := NewTableBlock(b, TableBreakSpec{Capability: cap})
	if err != nil {
		t.Fatal(err)
	}
	provider := &tableFragmenter{}
	rest := []Block{block}
	var output []layout.Box
	var heights []float32
	for _, budget := range []float32{70, 30, 30} {
		selected, err := FitBlocks(t.Context(), rest, BlockRequest{Width: 100, Height: budget, Fragments: provider}, nil)
		if err != nil || !selected.Progress() {
			t.Fatal("split", err)
		}
		i, _ := selected.Box().Info()
		heights = append(heights, i.Height)
		output = append(output, selected.Box())
		rest = selected.Rest()
	}
	if len(rest) != 0 || !reflect.DeepEqual(heights, []float32{70, 30, 30}) {
		t.Fatal(heights, len(rest))
	}
	for _, out := range output {
		seq := out.Children()[0].Box.Children()[0].Box.Sequence()
		if !seq.Valid() || seq.Prefix().Children()[0].Box != table.Header() {
			t.Fatal("header copied")
		}
	}
	whole, err := layout.VBox(output...)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBox(whole); err != nil {
		t.Fatal("authorized repetition rejected", err)
	}
	duplicate, _ := layout.VBox(output[1], output[1])
	if err := ValidateBox(duplicate); !errors.Is(err, ErrOverlappingContent) {
		t.Fatal("data rows repeated", err)
	}
	headerTwice, _ := layout.VBox(table.Header(), table.Header())
	if err := ValidateBox(headerTwice); !errors.Is(err, ErrOverlappingContent) {
		t.Fatal("ordinary duplication authorized", err)
	}
	prefix := output[1].Children()[0].Box.Children()[0].Box.Sequence().Prefix()
	if err := ValidateBox(prefix); !errors.Is(err, ErrUnsupportedRepetition) {
		t.Fatal("permission escaped its sequence", err)
	}
	foreign, _ := layout.NewFragmentSequence(layout.FragmentSequenceSpec{Capability: cap, Prefix: prefix, Units: table.Rows(), Width: table.Geometry().Width()})
	if err := ValidateBox(foreign); !errors.Is(err, ErrUnsupportedRepetition) {
		t.Fatal("foreign sequence reused permit", err)
	}
}
func TestNativeTableGroupsBudgetAndOwningHeaderRejection(t *testing.T) {
	cap, _ := layout.NewCapability("groups")
	provider := &tableFragmenter{}
	b := nativeTableFixture(t, "H", []string{"AA", "BB", "CC", "DD", "EE"}, "")
	grouped, err := NewTableBlock(b, TableBreakSpec{Capability: cap, Groups: []int{2, 1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	var heights []float32
	status, err := EnumerateBlocks(t.Context(), []Block{grouped}, BlockRequest{Width: 100, Height: 90, Fragments: provider}, nil, func(a BlockSelection) bool { i, _ := a.Box().Info(); heights = append(heights, i.Height); return true })
	if err != nil || status != layout.FitExhausted || !reflect.DeepEqual(heights, []float32{70, 50}) {
		t.Fatal(heights, status, err)
	}
	for _, height := range []float32{29, 49} {
		no, err := FitBlocks(t.Context(), []Block{grouped}, BlockRequest{Width: 100, Height: height, Fragments: provider}, nil)
		if err != nil || no.Progress() || no.Rest()[0] != grouped {
			t.Fatal("group no-fit", err)
		}
	}
	event := nativeTableFixture(t, `<a data-flow-anchor href="#note"></a>H`, []string{"AA"}, "")
	if _, err := NewTableBlock(event, TableBreakSpec{Capability: cap}); !errors.Is(err, ErrUnsupportedRepetition) {
		t.Fatal("header owning effect repeated", err)
	}
	zero := nativeTableFixture(t, "H", []string{"", "AA"}, "")
	z, err := NewTableBlock(zero, TableBreakSpec{Capability: cap})
	if err != nil {
		t.Fatal(err)
	}
	choice, err := FitBlocks(t.Context(), []Block{z}, BlockRequest{Width: 100, Height: 10, Fragments: provider}, nil)
	if err != nil || !choice.Progress() || choice.Count() != 0 || len(choice.Rest()) != 1 {
		t.Fatal("zero row progress", err)
	}
}
func TestNativeTableProfileRejectsUnsupportedModes(t *testing.T) {
	valid := nativeTableCSS + `<table><thead><tr><th>H</th></tr></thead><tbody><tr><td>B</td></tr></tbody></table>`
	for _, source := range []string{
		strings.Replace(valid, "border-collapse:separate", "border-collapse:collapse", 1), strings.Replace(valid, "table-layout:auto", "table-layout:fixed", 1), strings.Replace(valid, "vertical-align:top", "vertical-align:middle", 1),
		strings.Replace(valid, "<td>", `<td colspan="2">`, 1), strings.Replace(valid, "<td>B", "<td><p>B</p>", 1), strings.Replace(valid, "<td>B", "<td><table></table>", 1), strings.Replace(valid, "<table>", `<table style="width:100px">`, 1), strings.Replace(valid, "<tbody>", `<tbody style="background:red">`, 1),
		strings.Replace(valid, "border-spacing:0", "border-spacing:10%", 1),
		strings.Replace(valid, "<td>B", `<td><div data-flow="notes">B</div>`, 1),
	} {
		if d, err := Load(strings.NewReader(source), LoadOptions{}); err == nil || d != nil {
			t.Fatal("unsupported table accepted", source)
		}
	}
}

func TestNativeTableFractionalSpacingAndWidthRetry(t *testing.T) {
	cap, _ := layout.NewCapability("fractional table")
	provider := &tableFragmenter{}
	for _, spacing := range []string{"0.1", "0.3", "1.125", "3.0934759"} {
		t.Run(spacing, func(t *testing.T) {
			b := nativeTableFixture(t, "H", []string{"AA", "BB", "CC"}, fmt.Sprintf(`<style>table{border-spacing:%spx;padding:0.3px;border:0.1px solid black}td,th{padding:0.3px;border:0.1px solid black}</style>`, spacing))
			table, err := BoxTable(b)
			if err != nil {
				t.Fatal(err)
			}
			block, err := NewTableBlock(b, TableBreakSpec{Capability: cap})
			if err != nil {
				t.Fatal(err)
			}
			narrow, err := FitBlocks(t.Context(), []Block{block}, BlockRequest{Width: 1, Height: 100, Fragments: provider}, nil)
			if err != nil || narrow.Progress() || narrow.Rest()[0] != block {
				t.Fatal("width retry", err)
			}
			whole, err := FitBlocks(t.Context(), narrow.Rest(), BlockRequest{Width: 100, Height: 100, Fragments: provider}, nil)
			if err != nil || len(whole.Rest()) != 0 {
				t.Fatal("completion", err)
			}
			seq := whole.Box().Children()[0].Box.Children()[0].Box.Sequence()
			columns := seq.Tracks()
			columns[0] = 0
			if !reflect.DeepEqual(seq.Tracks(), table.Geometry().Columns()) {
				t.Fatal("mutable or changed tracks")
			}
			rows := table.Geometry().Rows()
			rows[0].Cells[0] = 0
			if table.Geometry().Rows()[0].Cells[0] == 0 {
				t.Fatal("mutable cell identities")
			}
		})
	}
}
