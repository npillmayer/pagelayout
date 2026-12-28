// Package content loads styled HTML, prepares immutable flow material and fits
// fragments through explicit backend contracts.
//
// # Loading and inspection
//
// [Load] styles the complete source in its original ancestry, validates the
// supported profile, partitions nonnested block branches by flow-into, and
// normalizes each tree. Residual material belongs to main; a valid explicit
// flow-into:main is redundant. Nested routes remain errors. Publication is atomic.
// Readers remain caller-owned; no resources or fonts are fetched and no scripts
// are executed. [LoadError] preserves ordered source/CSS diagnostics and causes.
//
// An empty static main-flow block can host an indivisible interior. Set
// [LoadOptions.ResolveBox] for fixed geometry or [LoadOptions.ResolveContainer]
// for generated paragraphs that reflow at each trial width. The loader keeps
// the host's source and CSS style. Put forced breaks on an enclosing ordinary
// block. [SelectedBox.Interior] exposes the chosen result after fitting.
// The page walker visits it automatically at the wrapper's content origin.
//
// [Document.Bank] holds whole branch-root [Box] values in source order. Derived
// banks do not mutate the document. Box identity includes snapshot and tree;
// inspection returns copied source, style and structural descriptions. Boxes keep
// source values unsized until receiving constraints are supplied.
//
// [Document.SourceEvents] retains IDs, owning annotations and forced breaks.
// [Document.EventPositions] maps them through normalization and processed text
// without fonts. Logical positions support inspection/comparison, not resumption.
// The root pagelayout package owns ownership validation, activation and span planning.
//
// # Preparation and execution
//
// [Prepare] extracts [GroupInput], preflights the entire document, then prepares
// every group, including empty groups and inline-block interiors. It publishes
// immutable [PreparedSnapshot] metadata and a separate [PreparationSession]
// owning executable handles. Source boxes and banks are unchanged. Failure
// releases acquired handles in reverse order and publishes neither result.
//
// [BindSequence] binds a prepared section to its original paragraph blocks.
// Use [BindSequenceWithKeeps] to keep ranges of those blocks together or
// to bind a [ParagraphPrefix] prepared by [PrepareWithPrefixes] with them.
// [BindArrangement] lets an [ArrangementExecutor] lay out the original
// child blocks as one unit at each trial width. Use [BindSequenceChild]
// to give a direct child paragraph keeps or a prepared heading. The same
// child can fit independently with [NewFitterForInput]. For an arrangement
// the parent fitter lends scoped child access while it holds the session.
//
// [NewFitterWithInteriors] installs the complete batch on a private
// tree rooted at the residual main block. Each step to a host must
// match an authored static block under the same source parent in one
// normalized slot. Hosts can share ancestors, but each binding owns
// its entire subtree. Install only the panel for a sequence in a panel.
// [ParagraphPrefix.Parent] names that panel. Leave it zero for a
// standalone sequence, even under several ordinary blocks.
//
// # Supplied paragraphs
//
// [NewStructure] validates an ordered declaration of [ParagraphGroup] values
// with optional keeps. Return it from [LoadOptions.ResolveStructure] to fill
// an empty static block after the fixed and responsive resolvers decline.
// The host remains an ordinary CSS block. Each match adds distinct paragraph
// groups to [Document.Groups] and uses the document's preparation session.
// Paragraphs wrap at the receiving width. Keeps forbid breaks within a range.
//
// [NewGeneratedGroup] constructs a [GroupInput] from plain UTF-8 and resolved
// style runs. [PrepareText] uses the same constructor for single-style text.
// [AdmitGroup] checks and snapshots one supplied text paragraph without any
// backend work. [AdmittedGroup.Input] returns an independent inspection copy.
// [PrepareGroup] performs that check and prepares only the selected paragraph.
// Its snapshot covers the group and its owner, with a separate session even
// when the input came from a previously prepared document.
//
// # Measurement and fitting
//
// Use the matching source/snapshot/session for [MeasureIntrinsic], [Layout] and
// [Fit]. These operations reserve the session, borrow backend handles only for
// synchronous callbacks, and publish complete results atomically. The optional
// preparation/typography package supplies font-backed implementations and typed
// frozen paragraph inspection. Custom backends implement the neutral interfaces.
//
// # Fragments and lifetime
//
// [NewFitter] creates a reusable structural fitter. [Fit] takes finite CSS-pixel
// constraints and returns alternatives pairing frozen output with exact opaque
// continuations. Reuse the same fitter for changed-width continuation. Failed or
// interrupted enumeration returns no partial candidate set. [ComposeFragments]
// places branch fragments in one receiver with normal margin collapse.
//
// For responsive hosts, supply the same executor in [FitRequest.Containers]
// for every trial and in [IntrinsicRequest.Containers] for [Fitter.MeasureIntrinsic].
// Use separate sessions for generated inputs. The document session is already
// in use during each callback.
//
// [FitFragment.SelectedRoot] and [FitFragment.Selected] expose read-only selected
// box subtrees. [SelectedBox.Children] follows normalized structural order,
// keeping ordinary inline/text material within its existing paragraph output.
// This inspection view does not define paint order or a display list.
//
// [FitAlternative.Box] returns a finished layout.Box for composition or
// painting. Use [BoxFragment] to inspect detached source facts. Keep the
// original continuation separately for resumption. For a completed table,
// [BoxTable] exposes rows and header geometry. [NewTableBlock] explicitly
// enables row-group breaks and header repetition for [FitBlocks].
//
// Serialize all execution and [PreparationSession.Close], including shared
// borrowed services. Close releases owned handles, never borrowed font resources.
// Copied metadata and frozen output survive closure while their rendering resources
// remain valid. Page selection, channel advancement and output delivery belong to
// the root pagelayout package.
package content
