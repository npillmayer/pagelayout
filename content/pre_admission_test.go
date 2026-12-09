package content

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	boxtext "github.com/npillmayer/css-box-layout/text"
)

func TestPreAdmissionMixedScopesAndOwnerPermission(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		text         []string
		permission   []bool
	}{
		{"hint", "<pre>\n\t A  \n\nB \n</pre>", []string{"     A  \n\nB \n"}, []bool{true}},
		{"explicit-inherited", "<div style='white-space:pre'> A<span>\tB  </span>\n</div>", []string{" A    B  \n"}, []bool{true}},
		{"inline-pre-normal-owner", "<div>A<span style='white-space:pre'> \tB  </span>C</div>", []string{"A     B  C"}, []bool{false}},
		{"inline-normal-pre-owner", "<pre> A<span style='white-space:normal'> \tB  </span>C </pre>", []string{" A B C "}, []bool{true}},
		{"normal-block-override", "<div style='white-space:pre'>before<p style='white-space:normal'> A\n B </p>after</div>", []string{"before", "A B", "after"}, []bool{true, false, true}},
		{"normal-hint-override", "<pre style='white-space:normal'>\n A\t B \n</pre>", []string{"A B"}, []bool{false}},
		{"nested-atomic-override", "<pre>x<span style='display:inline-block;white-space:normal'> A\n B </span>z</pre>", []string{"x\uFFFCz", "A B"}, []bool{true, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, tc.source, LoadOptions{})
			p, s, err := Prepare(d, &mockPreparer{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			var texts []string
			var permissions []bool
			for _, info := range p.Groups() {
				g, _ := p.Input(info.Group)
				checkExtractedRanges(t, &g)
				texts = append(texts, g.Text)
				permissions = append(permissions, g.AllowTextOverflow)
			}
			if !reflect.DeepEqual(texts, tc.text) || !reflect.DeepEqual(permissions, tc.permission) {
				t.Fatalf("texts=%q permissions=%v", texts, permissions)
			}
		})
	}
}

func TestPreRejectsAuthoredOverflowAndDeferredPolicies(t *testing.T) {
	for _, declaration := range []string{"overflow:hidden", "overflow:visible", "overflow:clip", "overflow:auto", "overflow:scroll", "overflow-x:hidden", "overflow-y:visible", "tab-size:8", "white-space:pre-wrap", "white-space:break-spaces", "white-space:nowrap", "white-space:pre-line"} {
		for _, source := range []string{`<pre style="` + declaration + `">x</pre>`, `<style>#absent{` + declaration + `}</style><pre>x</pre>`, `<div style="display:none"><pre style="` + declaration + `">x</pre></div>`} {
			d, err := Load(strings.NewReader(source), LoadOptions{SourceName: "rejected.html"})
			var detail *LoadError
			if d != nil || !errors.As(err, &detail) {
				t.Fatalf("accepted %s: %v", declaration, err)
			}
			ds := detail.diagnostics()
			if len(ds) == 0 || ds[0].stage != "profile" || ds[0].css.property != strings.SplitN(declaration, ":", 2)[0] || ds[0].css.line == 0 || ds[0].source.name != "rejected.html" {
				t.Fatal(ds)
			}
		}
	}
}

func TestPreInvalidPreservedSeparatorIsLocated(t *testing.T) {
	d := loaded(t, `<pre style="hyphens:none">ok<span>&#13;</span></pre>`, LoadOptions{})
	p, s, err := Prepare(d, &mockPreparer{})
	var located *PreparationError
	if p != nil || s != nil || !errors.Is(err, boxtext.ErrPreservedSeparator) || !errors.As(err, &located) || !located.HasRange || located.Range != (boxtext.TextRange{End: 1}) || !strings.Contains(located.Source.Path, "span") {
		t.Fatal("unlocated preserved source failure", err)
	}
}
