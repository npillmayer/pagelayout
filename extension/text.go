package extension

import (
	"context"
	"errors"

	"github.com/npillmayer/pagelayout/content"
)

// TextRequest supplies concrete UTF-8, one resolved style and generated origin.
type TextRequest = content.TextRequest

// GeneratedOrigin names supplied content without claiming HTML source bytes.
type GeneratedOrigin = content.GeneratedOrigin

type textPreparation struct {
	prepared content.PreparedSnapshot
	session  content.PreparationSession
}

// NewTextService creates a LayoutService that prepares supplied paragraphs and
// owns their preparation sessions. The injected preparer/fitter and configured
// fonts remain borrowed; they must be compatible and all shared use serialized.
// This needs no HTML document, extension registration or implicit font discovery.
func NewTextService(preparer content.Preparer, fitter content.GroupFitter) (*LayoutService, error) {
	if nilBackend(preparer) || nilBackend(fitter) {
		return nil, failure("new text service", content.Box{}, content.ErrInvalidPreparation)
	}
	return &LayoutService{state: &layoutServiceState{id: &serviceIdentity{}, backend: fitter, fitters: make(map[fitterKey]*content.Fitter), textPreparer: preparer, texts: make(map[content.PreparationID]*textPreparation)}}, nil
}

// PrepareText prepares a concrete string and one resolved style as reusable leaf
// Content. It is available on NewTextService services. It never interprets markup
// or placeholders. Context is checked around the synchronous preparation call;
// the existing Preparer protocol itself has no cancellation parameter.
// Failure publishes no Content and releases that request's preparation. Earlier
// values remain usable. Close releases all successful text preparations.
func (s *LayoutService) PrepareText(ctx context.Context, request TextRequest) (Content, error) {
	return s.prepareTextBound(ctx, request, nil)
}

func (s *LayoutService) prepareTextBound(ctx context.Context, request TextRequest, permit *executionIdentity) (Content, error) {
	fail := func(err error) (Content, error) { return Content{}, failure("prepare text", content.Box{}, err) }
	if s == nil || s.state == nil || s.state.closed {
		return fail(ErrClosedService)
	}
	st := s.state
	if st.busy || st.reserved != nil && st.reserved != permit {
		return fail(ErrServiceBusy)
	}
	st.busy = true
	defer func() { st.busy = false }()
	if ctx == nil || nilBackend(st.textPreparer) {
		return fail(ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	p, session, err := content.PrepareText(request, st.textPreparer)
	if err != nil {
		return fail(err)
	}
	cleanup := func(err error) (Content, error) { return fail(errors.Join(err, session.Close())) }
	if err := ctx.Err(); err != nil {
		return cleanup(err)
	}
	groups := p.Groups()
	if len(groups) != 1 {
		return cleanup(content.ErrPreparationProtocol)
	}
	whole, err := NewContent(p, groups[0].Owner)
	if err != nil {
		return cleanup(err)
	}
	items, err := whole.Items()
	if err != nil {
		return cleanup(err)
	}
	if len(items) != 1 {
		return cleanup(content.ErrPreparationProtocol)
	}
	paragraph, err := items[0].Content()
	if err != nil {
		return cleanup(err)
	}
	owned := &textPreparation{prepared: *p, session: *session}
	st.texts[p.ID()] = owned
	st.textOrder = append(st.textOrder, owned)
	return paragraph, nil
}

func (st *layoutServiceState) preparation(input Content) (*content.PreparedSnapshot, *content.PreparationSession) {
	if !input.Valid() {
		return nil, nil
	}
	id := input.data.prepared.ID()
	if id == st.prepared.ID() {
		return &st.prepared, &st.session
	}
	if pair := st.texts[id]; pair != nil {
		return &pair.prepared, &pair.session
	}
	return nil, nil
}
