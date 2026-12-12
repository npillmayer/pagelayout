package extension

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

var (
	ErrExpiredInvocation      = errors.New("extension invocation has expired")
	ErrUnadmittedContent      = errors.New("content is outside this extension invocation")
	ErrInvalidExtensionOutput = errors.New("invalid extension output")
)

// Producer and Container are immutable declarations. They retain copied input
// associations and identity, never callbacks or services. Copies retain identity.
type Producer struct{ data *producerData }
type producerData struct {
	capability layout.Capability
	inputs     []Content
	parameters map[string]string
}
type Container struct{ data *containerData }
type containerData struct {
	capability layout.Capability
	items      []Content
}

// NewProducer snapshots admitted inputs and explicit application parameters.
// Parameters are uninterpreted strings, not placeholder syntax or page context.
// Inputs must be valid and unexhausted; a prepared empty paragraph is permitted.
func NewProducer(name string, inputs []Content, parameters map[string]string) (Producer, error) {
	c, err := layout.NewCapability(name)
	if err != nil {
		return Producer{}, err
	}
	if err := validInputs(inputs); err != nil {
		return Producer{}, err
	}
	return Producer{&producerData{c, slices.Clone(inputs), maps.Clone(parameters)}}, nil
}

// NewContainer snapshots ordered required inputs without layout or callbacks.
// Every input must be valid and unexhausted, including prepared empty paragraphs.
// A container with no items may produce ordinary source-less geometry.
func NewContainer(name string, items ...Content) (Container, error) {
	c, err := layout.NewCapability(name)
	if err != nil {
		return Container{}, err
	}
	if err := validInputs(items); err != nil {
		return Container{}, err
	}
	return Container{&containerData{c, slices.Clone(items)}}, nil
}
func validInputs(inputs []Content) error {
	for _, c := range inputs {
		if !c.Valid() || c.Empty() {
			return ErrInvalidContent
		}
	}
	return nil
}
func (p Producer) Valid() bool { return p.data != nil }
func (p Producer) Capability() layout.Capability {
	if !p.Valid() {
		return layout.Capability{}
	}
	return p.data.capability
}
func (c Container) Valid() bool { return c.data != nil }
func (c Container) Capability() layout.Capability {
	if !c.Valid() {
		return layout.Capability{}
	}
	return c.data.capability
}

// Requests own their inspection slices/maps. Services are synchronous,
// invocation-scoped capabilities; retaining one never extends its lifetime.
type ProduceRequest struct {
	Context    context.Context
	Inputs     []Content
	Parameters map[string]string
	Services   PreparationServices
}
type ComposeRequest struct {
	Context      context.Context
	Items        []Content
	ContentWidth float32
	Services     LayoutServices
}
type MeasureRequest struct {
	Context  context.Context
	Items    []Content
	Width    float32
	Services MeasurementServices
}

// ContentProducer returns an admitted or newly prepared Content value. Successful
// values are stable input for later layout, not recipes rerun during measurement.
type ContentProducer interface {
	Produce(ProduceRequest) (Content, error)
}
type ProducerFunc func(ProduceRequest) (Content, error)

func (f ProducerFunc) Produce(r ProduceRequest) (Content, error) { return f(r) }

// ContainerFormatter assembles complete issued child trials without consuming
// input. It may retain finite overflow; physical flow admission is separate.
type ContainerFormatter interface {
	Compose(ComposeRequest) (Box, error)
}
type FormatterFunc func(ComposeRequest) (Box, error)

func (f FormatterFunc) Compose(r ComposeRequest) (Box, error) { return f(r) }

// IntrinsicFormatter is optional. Its callback may measure but not lay out or
// prepare content. Missing capability is an error when measurement is requested.
type IntrinsicFormatter interface {
	Intrinsic(MeasureRequest) (layout.IntrinsicWidths, error)
}

// PreparationServices prepares strings and supplied paragraphs using the
// configured TextService and the producer's context. Each call charges work
// and checks cancellation. All methods expire when the callback returns.
type PreparationServices interface {
	Check() error
	PrepareText(TextRequest) (Content, error)
	PrepareGroup(content.GroupInput) (Content, error)
	Produce(Producer) (Content, error)
}

// MeasurementServices operates on exact admitted inputs and extracted scopes.
// Nested container measurements share the invocation's work/cycle checks.
type MeasurementServices interface {
	Check() error
	Intrinsic(Content, IntrinsicRequest) (layout.IntrinsicWidths, error)
	MeasureContainer(Container, layout.ContainerRequest) (layout.IntrinsicWidths, error)
}

// LayoutServices completes admitted Content into issued Boxes. It exposes no
// Fill or source advancement; finite CSS/flow integration belongs to its host.
type LayoutServices interface {
	MeasurementServices
	Layout(Content, LayoutRequest) (Box, error)
	Compose(Container, layout.ContainerRequest) (Box, error)
}

type ProducerBinding struct {
	Producer Producer
	Callback ContentProducer
}
type FormatterBinding struct {
	Container Container
	Callback  ContainerFormatter
}

// ExecutionConfig is per-run application wiring. Services are borrowed and
// serialized, including outside this executor. MaxWork zero is unlimited; one
// budget spans each top-level invocation and all its nested calls/fitting steps.
// TextService explicitly enables preparation inside producers; formatters receive
// already prepared Content. It is included among Services automatically.
type ExecutionConfig struct {
	Fragmenters []FragmenterBinding
	Services    []*LayoutService
	TextService *LayoutService
	Producers   []ProducerBinding
	Formatters  []FormatterBinding
	MaxWork     uint64
}

type executionIdentity struct{ marker byte }
type executionState struct {
	id           *executionIdentity
	services     []*LayoutService
	text         *LayoutService
	producers    map[layout.Capability]ProducerBinding
	formatters   map[layout.Capability]FormatterBinding
	fragmenters  map[layout.Capability]FragmenterBinding
	limit        uint64
	busy, closed bool
}

// Execution binds descriptors to callbacks without a global registry. Copies
// share closure. Close drops bindings and borrowed references, never closing
// host services. Completed values retain no executor. All use is serialized.
type Execution struct{ state *executionState }

// NewExecution copies bindings and service wrappers without backend work.
// Repeated identities, nil callbacks and closed services fail construction.
// Content/resource compatibility is revalidated for each invocation.
func NewExecution(c ExecutionConfig) (*Execution, error) {
	st := &executionState{id: &executionIdentity{}, limit: c.MaxWork, producers: make(map[layout.Capability]ProducerBinding), formatters: make(map[layout.Capability]FormatterBinding), fragmenters: make(map[layout.Capability]FragmenterBinding)}
	seen := make(map[*layoutServiceState]bool)
	services := slices.Clone(c.Services)
	if c.TextService != nil {
		services = append(services, c.TextService)
	}
	for _, s := range services {
		if s == nil || s.state == nil || s.state.closed {
			return nil, ErrClosedService
		}
		if !seen[s.state] {
			copy := *s
			st.services = append(st.services, &copy)
			seen[s.state] = true
		}
	}
	if c.TextService != nil {
		if nilBackend(c.TextService.state.textPreparer) {
			return nil, ErrInvalidRequest
		}
		copy := *c.TextService
		st.text = &copy
	}
	for _, b := range c.Producers {
		key := b.Producer.Capability()
		if !key.Valid() || nilBackend(b.Callback) || st.producers[key].Producer.Valid() {
			return nil, layout.ErrInvalidCapability
		}
		st.producers[key] = b
	}
	for _, b := range c.Fragmenters {
		if !b.Capability.Valid() || nilBackend(b.Callback) || st.fragmenters[b.Capability].Capability.Valid() {
			return nil, layout.ErrInvalidCapability
		}
		st.fragmenters[b.Capability] = b
	}
	for _, b := range c.Formatters {
		key := b.Container.Capability()
		if !key.Valid() || nilBackend(b.Callback) || st.formatters[key].Container.Valid() {
			return nil, layout.ErrInvalidCapability
		}
		st.formatters[key] = b
	}
	return &Execution{st}, nil
}

// Close drops bindings and borrowed references without closing host services.
// It is idempotent, including on nil/zero receivers, and rejects active execution.
func (e *Execution) Close() error {
	if e == nil || e.state == nil || e.state.closed {
		return nil
	}
	st := e.state
	if st.busy {
		return ErrServiceBusy
	}
	st.closed = true
	st.services, st.text, st.producers, st.formatters, st.fragmenters = nil, nil, nil, nil, nil
	return nil
}

// Produce invokes a producer explicitly. Subsequent Content operations do not
// regenerate it. Failure rolls back preparations created by this invocation,
// preserving earlier values and borrowed sessions. Callback cancellation is
// cooperative; errors from scoped services cannot be swallowed into success.
func (e *Execution) Produce(ctx context.Context, p Producer) (Content, error) {
	var out Content
	err := e.invoke(ctx, func(r *hookRun) error { var err error; out, err = r.produce(p.Capability()); return err })
	if err != nil {
		return Content{}, err
	}
	return out, nil
}

// Compose returns a complete Box, without consuming flow or choosing a page.
func (e *Execution) Compose(ctx context.Context, c Container, q layout.ContainerRequest) (Box, error) {
	return e.ComposeContainer(ctx, c.Capability(), q)
}

// Intrinsic invokes only the optional measurement capability. Width supplies a
// definite containing context for source constraints, not final container layout.
func (e *Execution) Intrinsic(ctx context.Context, c Container, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	return e.MeasureContainer(ctx, c.Capability(), q)
}

// These methods implement native engine contracts. No engine signature mentions
// facade Content, Selection or formatter declarations.
func (e *Execution) ComposeContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (Box, error) {
	var out Box
	err := e.invoke(ctx, func(r *hookRun) error { var err error; out, err = r.compose(key, q); return err })
	if err != nil {
		return Box{}, err
	}
	return out, nil
}
func (e *Execution) MeasureContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	var out layout.IntrinsicWidths
	err := e.invoke(ctx, func(r *hookRun) error { var err error; out, err = r.measure(key, q); return err })
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return out, nil
}
func (e *Execution) ProduceContent(ctx context.Context, key layout.Capability) (content.PreparedInput, error) {
	var out content.PreparedInput
	err := e.invoke(ctx, func(r *hookRun) error {
		c, err := r.produce(key)
		if err != nil {
			return err
		}
		out, err = content.NewPreparedInput(&c.data.prepared, c.data.root, c.data.continuation)
		return err
	})
	if err != nil {
		return content.PreparedInput{}, err
	}
	return out, nil
}

var _ layout.ContainerExecutor = (*Execution)(nil)
var _ content.ProducerExecutor = (*Execution)(nil)
