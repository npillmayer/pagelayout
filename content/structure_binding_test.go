package content

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
)

// Only binding invariants and deliberately malformed projections need
// access to the private tree between partitioning and normalization.
func structurePartition(t *testing.T, source string) (*partitionProjection, []*layout.RenderNode) {
	t.Helper()
	p, err := loadPartition(strings.NewReader(source), LoadOptions{SourceName: "mixed.html"})
	if err != nil {
		t.Fatal(err)
	}
	var hosts []*layout.RenderNode
	var visit func(*layout.RenderNode)
	visit = func(n *layout.RenderNode) {
		if p.sources[n.ID].name == "section" {
			hosts = append(hosts, n)
		}
		for _, child := range n.ChildrenNodes {
			visit(child)
		}
	}
	visit(p.residual)
	if len(hosts) == 0 {
		t.Fatal("missing section")
	}
	return p, hosts
}

func TestStructureTextSourceReservation(t *testing.T) {
	const html = `<section></section><section></section><aside style="flow-into:notes">Note</aside><div style="display:none">Hidden</div>`
	p, hosts := structurePartition(t, html)
	warning := structuredWarning(t)
	for _, host := range hosts {
		if err := p.bindStructure(host, warning); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(host.Generated.Keeps, []layout.ParagraphKeep{{Start: 0, End: 2}}) {
			t.Fatal("missing heading keep")
		}
	}
	d, err := normalizePartition(p, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range p.sources {
		if source.text == "Hidden" || source.text == "Note" {
			raw, ok := d.TextSource(boxtext.TextSourceID(source.ref.nodeID))
			if !ok || raw.Source != publicSource(source.ref) || raw.Text != source.text {
				t.Fatal("overwritten original source", source.text)
			}
		}
	}
	groups := d.Groups(1)
	if len(groups) != 8 || len(d.Groups(2)) != 1 || d.Groups(2)[0].Generated.Valid() {
		t.Fatal("wrong tree ownership")
	}
	seen := map[boxtext.TextSourceID]bool{}
	for _, g := range groups {
		id := g.Group.node().Children[0].Text.Source
		if uint64(id) < uint64(len(p.sources)) || seen[id] {
			t.Fatal("unreserved or reused text ID", id)
		}
		seen[id] = true
	}
}

func TestStructureBindingsOwnKeepRanges(t *testing.T) {
	p, hosts := structurePartition(t, `<section></section><section></section>`)
	warning := structuredWarning(t)
	for _, host := range hosts {
		if err := p.bindStructure(host, warning); err != nil {
			t.Fatal(err)
		}
	}
	hosts[0].Generated.Keeps[0].End = 1
	if warning.data.keeps[0].End != 2 || hosts[1].Generated.Keeps[0].End != 2 {
		t.Fatal("host shares mutable keeps with its declaration or another binding")
	}
}

func TestStructureBindingFailureIsAtomic(t *testing.T) {
	p, hosts := structurePartition(t, `<section></section><section></section>`)
	if err := p.bindStructure(hosts[0], Structure{}); !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("accepted zero structure", err)
	}
	warning := structuredWarning(t)
	p.generatedCount = math.MaxUint32 - uint64(len(p.sources)) + 1 - uint64(len(warning.data.paragraphs))
	if err := p.bindStructure(hosts[0], warning); err != nil {
		t.Fatal(err)
	}
	if hosts[0].Generated.Paragraphs[3].Text.Source != math.MaxUint32 {
		t.Fatal("last representable text ID was not used")
	}
	if err := p.bindStructure(hosts[1], warning); !errors.Is(err, ErrInvalidPreparation) ||
		hosts[1].Generated != nil || len(p.structures) != 1 {
		t.Fatal("overflow wrapped or partially bound the second host", err)
	}
}

func TestStructureRejectsMismatchedProjection(t *testing.T) {
	for _, mutation := range []string{"missing", "extra", "foreign", "unbound", "font", "spacing", "whitespace", "range", "equal text"} {
		t.Run(mutation, func(t *testing.T) {
			p, hosts := structurePartition(t, `<section></section><section></section>`)
			warning := structuredWarning(t)
			for _, host := range hosts {
				if err := p.bindStructure(host, warning); err != nil {
					t.Fatal(err)
				}
			}
			host := hosts[1]
			input := host.Generated
			switch mutation {
			case "missing":
				host.Generated = nil
			case "extra":
				input.Paragraphs = append(input.Paragraphs, input.Paragraphs[0])
			case "foreign":
				p.structures[host.ID], p.structures[hosts[0].ID] = p.structures[hosts[0].ID], p.structures[host.ID]
			case "unbound":
				// Give the unbound input readable bytes to reach indexing.
				delete(p.structures, host.ID)
				host.Generated = hosts[0].Generated
			case "font":
				input.Paragraphs[1].FontSizePx++
			case "spacing":
				input.Paragraphs[1].SpaceBefore++
			case "whitespace":
				input.Paragraphs[1].WhiteSpace = boxtext.WhiteSpacePre
				input.Paragraphs[1].AllowTextOverflow = true
			case "range":
				input.Paragraphs[1].Text.Range.End--
			case "equal text":
				input.Paragraphs[1].Text = hosts[0].Generated.Paragraphs[1].Text
			}
			doc, err := normalizePartition(p, LoadOptions{})
			var e *LoadError
			if doc != nil || !errors.As(err, &e) || e.Diagnostics()[0].Code != "material.references" {
				t.Fatal("expected indexing failure without a document", err)
			}
		})
	}
}

func TestStructureRejectsForgedProvenance(t *testing.T) {
	p, hosts := structurePartition(t, `<section></section>`)
	if err := p.bindStructure(hosts[0], structuredWarning(t)); err != nil {
		t.Fatal(err)
	}
	doc, err := normalizePartition(p, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tree := doc.material.trees[1]
	for _, mutation := range []string{"short", "duplicate", "ordinal", "host", "host box", "owner", "group", "leaf"} {
		t.Run(mutation, func(t *testing.T) {
			records := tree.provenance.GeneratedParagraphs()
			host := tree.nodes[records[0].HostBox]
			switch mutation {
			case "short":
				records = records[:1]
			case "duplicate":
				records[1] = records[0]
			case "ordinal":
				records[1].Ordinal++
			case "host":
				records[1].Host++
			case "host box":
				records[1].HostBox++
			case "owner":
				records[1].Owner = records[0].Owner
			case "group":
				records[1].Group = records[0].Group
			case "leaf":
				records[1].Leaf = records[0].Leaf
			}
			var index materialTree
			if err := index.indexStructure(host, p.structures[host.NodeID], records); err == nil {
				t.Fatal("forged builder provenance accepted")
			}
		})
	}
}
