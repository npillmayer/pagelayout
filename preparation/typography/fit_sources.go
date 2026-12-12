package typography

import (
	"slices"

	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	typolayout "github.com/npillmayer/typography/layout"
)

// FragmentSource joins one indivisible rendered coverage record to original
// decoded source bytes. Start/End are its intersection with this source span in
// processed group bytes. Coverage keeps the whole cluster/replacement partition;
// never infer replacement-local or per-character glyph coordinates from Range.
type FragmentSource struct {
	Generated  content.GeneratedOrigin // Range addresses supplied bytes, never HTML.
	Coverage   paragraph.SourceCoverage
	Box        content.Box
	Source     content.SourceRef
	Start, End uint64
	Range      boxtext.TextRange
}

// FragmentEvent associates a source annotation with rendered coverage, without
// inserting marker material or activating a flow. Line is fragment-local; -1
// and HasCoverage=false denote structural empty-group affinity; a nonnegative
// Line with HasCoverage=false identifies a consumed LF control. The page layer
// deduplicates an event spanning several groups by source identity and kind.
type FragmentEvent struct {
	Event       content.GroupEvent
	Coverage    paragraph.SourceCoverage
	HasCoverage bool
	Line        int
}

func mapFragmentSources(g content.GroupInput, coverage []paragraph.SourceCoverage) ([]FragmentSource, error) {
	var out []FragmentSource
	for _, c := range coverage {
		if c.Source.Start >= c.Source.End || c.Source.End > uint64(len(g.Text)) || c.Line < 0 {
			return nil, content.ErrPreparationProtocol
		}
		found := false
		if c.Kind == paragraph.AtomicCoverage {
			for _, a := range g.Occurrences {
				if uint64(c.Atomic) == a.ID && c.Source.Start == a.Start && c.Source.End == a.End {
					out = append(out, FragmentSource{Coverage: c, Box: a.Box, Source: a.Source, Start: a.Start, End: a.End})
					found = true
					break
				}
			}
		} else {
			for _, s := range g.TextSources {
				start, end := max(c.Source.Start, s.Start), min(c.Source.End, s.End)
				if start >= end {
					continue
				}
				rangeInSource := s.Range
				if s.Kind == "" {
					rangeInSource.Start += start - s.Start
					rangeInSource.End -= s.End - end
				}
				out = append(out, FragmentSource{Coverage: c, Box: s.Box, Source: s.Source, Start: start, End: end, Range: rangeInSource, Generated: g.Generated})
				found = true
			}
		}
		if !found {
			return nil, content.ErrPreparationProtocol
		}
	}
	return out, nil
}

type eventKey struct {
	source content.SourceRef
	kind   content.SourceEventKind
}

func mapFragmentEvents(g content.GroupInput, info paragraph.PrefixInfo, coverage []paragraph.SourceCoverage, seen []eventKey, fragment *typolayout.Fragment) []FragmentEvent {
	var out []FragmentEvent
	keys := slices.Clone(seen)
	for _, e := range g.Events {
		key := eventKey{e.Source, e.Kind}
		if slices.Contains(keys, key) {
			continue
		}
		var chosen paragraph.SourceCoverage
		found := false
		for _, c := range coverage {
			matches := false
			switch e.Affinity {
			case content.AffinityVisible:
				matches = c.Source.Start < e.End && e.Start < c.Source.End
			case content.AffinityFollowing:
				matches = c.Source.End > e.Start
			case content.AffinityPreceding:
				matches = info.To.Offset >= e.Start && c.Source.Start < e.Start
			}
			if matches {
				chosen, found = c, true
				if e.Affinity != content.AffinityPreceding {
					break
				}
			}
		}
		{
			// LF is source-consuming control material, not glyph coverage. Its
			// terminating line owns the event, including leading/consecutive blanks.
			controlLine := -1
			for i, l := range fragment.Lines() {
				r := l.Horizontal.HardBreak.Bytes
				if r.Start == r.End {
					continue
				}
				match := false
				switch e.Affinity {
				case content.AffinityVisible:
					match = r.Start < e.End && e.Start < r.End
				case content.AffinityFollowing:
					match = r.End > e.Start
				case content.AffinityPreceding:
					match = info.To.Offset >= e.Start && r.Start < e.Start
				}
				if match {
					controlLine = i
					if e.Affinity != content.AffinityPreceding {
						break
					}
				}
			}
			if controlLine >= 0 && (!found || e.Affinity != content.AffinityPreceding && controlLine < chosen.Line || e.Affinity == content.AffinityPreceding && controlLine > chosen.Line) {
				out = append(out, FragmentEvent{Event: e, Line: controlLine})
				keys = append(keys, key)
				continue
			}
		}
		if found {
			out = append(out, FragmentEvent{e, chosen, true, chosen.Line})
			keys = append(keys, key)
		} else if e.Affinity == content.AffinityStructural && g.Text == "" && info.Status == paragraph.FitComplete {
			out = append(out, FragmentEvent{Event: e, Line: -1})
			keys = append(keys, key)
		}
	}
	return out
}
