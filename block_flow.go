package pagelayout

import (
	"context"
	"errors"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
)

var ErrBlockFlowSelection = errors.New("invalid or foreign block-flow selection")

// BlockFlow is a persistent FIFO of explicitly admitted, indivisible entries.
// It is the bounded custom-flow bridge, independent of source-document spans,
// ownership activation, page search and dynamic template constraints.
type BlockFlow struct{ data *blockFlowData }
type blockFlowData struct {
	queue registers.Register[content.Block]
}

// NewBlockFlow snapshots a persistent register version without invoking layout.
// Register storage remains generic; admission and fitting policy live here.
func NewBlockFlow(queue registers.Register[content.Block]) (BlockFlow, error) {
	seen := map[content.Block]bool{}
	for b, rest, ok := queue.Take(); ok; b, rest, ok = rest.Take() {
		if !b.Valid() || seen[b] {
			return BlockFlow{}, ErrBlockFlowSelection
		}
		seen[b] = true
	}
	return BlockFlow{&blockFlowData{queue}}, nil
}
func (s BlockFlow) Valid() bool { return s.data != nil }
func (s BlockFlow) Register() registers.Register[content.Block] {
	if !s.Valid() {
		return registers.Register[content.Block]{}
	}
	return s.data.queue
}

// BlockFlowSelection associates frozen output with precisely one input version.
// Inspection or rejection does not advance it. The Box alone retains no queue,
// formatter, preparation service or resumption authority.
type BlockFlowSelection struct {
	from, to *blockFlowData
	output   layout.Box
	count    int
}

func (s BlockFlowSelection) Valid() bool     { return s.from != nil }
func (s BlockFlowSelection) Box() layout.Box { return s.output }
func (s BlockFlowSelection) Count() int      { return s.count }

// Accept returns the selected suffix only for the exact input version. Applying
// it to the advanced state fails, including for zero-height consumed entries.
// As with other persistent values, accepting against the original version again
// returns the same suffix; no mutable global commit or one-use ticket is implied.
func (s BlockFlowSelection) Accept(from BlockFlow) (BlockFlow, error) {
	if !s.Valid() || !from.Valid() || s.from != from.data {
		return BlockFlow{}, ErrBlockFlowSelection
	}
	return BlockFlow{s.to}, nil
}

// FillBlockFlow trials the longest complete prefix within a region. The caller
// supplies the remaining region dimensions. Core accounts for earlier entries,
// adjoining margins and each wrapper's edges inside that budget. Errors and
// interrupted enumeration publish no selection. MaxSteps is also a shared work
// budget across this trial's nested formatter and layout calls.
func FillBlockFlow(ctx context.Context, from BlockFlow, req content.BlockRequest, executor layout.ContainerExecutor) (BlockFlowSelection, error) {
	if ctx == nil || !from.Valid() || req.Complete {
		return BlockFlowSelection{}, ErrBlockFlowSelection
	}
	ctx = layout.WithWorkLimit(ctx, req.MaxSteps)
	var inputs []content.Block
	for b, rest, ok := from.data.queue.Take(); ok; b, rest, ok = rest.Take() {
		inputs = append(inputs, b)
	}
	selected, err := content.FitBlocks(ctx, inputs, req, executor)
	if err != nil {
		return BlockFlowSelection{}, err
	}
	to := from.data
	if selected.Count() > 0 {
		queue := from.data.queue
		for i := 0; i < selected.Count(); i++ {
			_, queue, _ = queue.Take()
		}
		to = &blockFlowData{queue}
	}
	return BlockFlowSelection{from: from.data, to: to, output: selected.Box(), count: selected.Count()}, nil
}
