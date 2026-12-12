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
	return s.prepareParagraph(ctx, paragraphRequest{text: request}, nil)
}

// PrepareGroup prepares a complete content.GroupInput as a reusable paragraph
// on a NewTextService. It preserves the original group, mixed styles and source
// ranges. The owner must support paragraph extraction. Its decoration and width
// are omitted. Input may come from PreparedSnapshot.Input after session closure.
// Each call owns a fresh preparation under the same lifecycle as PrepareText.
func (s *LayoutService) PrepareGroup(ctx context.Context, input content.GroupInput) (Content, error) {
	return s.prepareParagraph(ctx, paragraphRequest{group: &input}, nil)
}

// A supplied group retains its source identity. A text request creates a new one.
type paragraphRequest struct {
	text  TextRequest
	group *content.GroupInput
}

func (q paragraphRequest) prepare(backend content.Preparer) (*content.PreparedSnapshot, *content.PreparationSession, error) {
	if q.group != nil {
		return content.PrepareGroup(*q.group, backend)
	}
	return content.PrepareText(q.text, backend)
}

func (s *LayoutService) prepareParagraph(ctx context.Context, q paragraphRequest, permit *executionIdentity) (Content, error) {
	op, root := "prepare text", content.Box{}
	if q.group != nil {
		op, root = "prepare group", q.group.Group
	}
	fail := func(err error) (Content, error) { return Content{}, failure(op, root, err) }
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
	p, session, err := q.prepare(st.textPreparer)
	if err != nil {
		return fail(err)
	}
	cleanup := func(err error) (Content, error) { return fail(errors.Join(err, session.Close())) }
	if err := ctx.Err(); err != nil {
		return cleanup(err)
	}
	groups := p.Groups()
	if len(groups) != 1 || q.group != nil && (groups[0].Group != q.group.Group || groups[0].Owner != q.group.Owner) {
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
	if len(items) != 1 || items[0].info.Kind != ParagraphItem || items[0].info.Box != groups[0].Group {
		return cleanup(content.ErrPreparationProtocol)
	}
	paragraph, err := items[0].Content()
	if err != nil {
		return cleanup(err)
	}
	if err := ctx.Err(); err != nil {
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
