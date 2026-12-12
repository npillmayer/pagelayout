// Package extension exposes immutable prepared content, intrinsic measurement,
// complete layout and finite filling for client-defined layout algorithms. Whole material and exact remainders share
// the Content abstraction; Selection couples frozen output with its exact rest.
// Content.Items exposes immutable inspection handles for the immediate normalized
// children still available, preserving source ordinals and continuation facts.
// Item.Content extracts whole or continued block and paragraph items for
// independent measurement, layout or filling.
//
// The host supplies a matching preparation/session pair and an explicit fitting
// backend to NewLayoutService. The service borrows these resources and owns its
// fitter cache. NewTextService borrows preparation and fitting backends and
// owns sessions for [LayoutService.PrepareText] and [LayoutService.PrepareGroup].
// The former takes a string and one resolved style. The latter preserves a
// supplied paragraph's original source identity, styles and paint spans.
// Serialize all use of the service and of shared preparation or
// backend services, including Close. Copies of a service share its lifecycle.
// Content, Item and Selection retain no service, session, or backend. Finished Boxes
// remain usable after execution closes while borrowed rendering resources remain
// valid. Remainders require their originating live service to resume.
//
// Dimensions are CSS pixels. Width supplies containing space; source sizing and
// margins remain authoritative. Layout completes the available scope and retains
// finite overflow; Fill accepts only physically fitting prefixes.
// Selection.Box returns the canonical layout.Box. Compose, HBox and VBox pack
// finished values and check native logical coverage; spacers are ordinary boxes.
// NewBoxContent and NewContainerContent explicitly admit indivisible custom
// entries. Execution.Layout/Fill preserve the same Content/Selection contract;
// FlowBlock exports an engine-owned entry for pagelayout's bounded FIFO bridge.
// This does not change source-document span planning or enable placeholders.
// The facade's module location is provisional. Engines do not import this package.
// Source styling, preparation, geometry and fitting remain in their owning
// packages. Execution binds scoped producers and complete formatters through
// engine-owned contracts; no layout language, placeholder binding, automatic
// CSS/flow embedding or page-selection policy is supplied.
package extension
