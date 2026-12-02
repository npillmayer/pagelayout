// Package template loads HTML/CSS page-template collections into immutable catalogs.
//
// # Collections
//
// Store definitions as direct body children of the form
// <template data-type="page" id="name">. Each holds one page DIV whose direct,
// empty DIV children are receiving frames. The page has an absolute positive
// size; frames use position:fixed and flow-from. Source order determines template
// order and each channel's receiver chain. The storage template is absent from
// the instantiated page's selector ancestry; html/body attributes are preserved.
// Frame HTML IDs are optional; when present they match [A-Za-z]+[0-9]*.
// This spelling rule does not apply to template IDs, page IDs or flow names.
//
// [Load] reads caller-owned HTML, validates the repaired tree and all retained CSS
// declarations, then compiles every definition atomically. Losing and nonmatching
// declarations are checked too. Each definition has an isolated styling context.
// Frames must have positive content rectangles, lie within their page and have
// nonoverlapping border boxes. Touching edges are allowed. Unsupported input or
// invalid geometry returns a [LoadError] and no partial catalog.
//
// # Input and stylesheets
//
// [LoadFS] opens and closes an exact filesystem path. [LoadFile] uses injectable
// [IO] to search the user configuration templates directory before the working
// directory. Absolute paths are opened directly; relative paths escaping through
// .. use only the working directory. Only missing files permit fallback.
// [LoadFSWithOptions] and [LoadFileWithOptions] also accept [LoadOptions].
//
// The Stylesheets field of [LoadOptions] appends caller-supplied sheets after
// head CSS, retaining normal specificity, inline-style and importance precedence.
// No resource fetching or script execution occurs. CSS locations use the supplied
// stylesheet label; HTML diagnostics preserve original node identity and causes.
//
// # Frame constraints
//
// A direct-head script with type="application/x-pagelayout-constraints" and
// data-template="name" supplies inert linear equations for that definition.
// At most one nonempty block is accepted per template. The association and frame
// IDs match exactly, including case. Each line contains a complete equality or
// chain, such as main1.bottom = notes.bottom = main2.top. Flat sums, absolute
// lengths, literal scaling and # comments are supported; inequalities, preferences,
// parentheses and division are not.
//
// Frame references allow top, bottom and height, measured at border edges in the
// page viewport; bottom is a coordinate, not a CSS inset. @page supplies constant
// top/left (zero), right/width and bottom/height values. Mentioning a frame's top
// or bottom on either side releases that CSS anchor; height releases both. Even
// zero or cancelling terms count. All horizontal and unmentioned vertical edges
// keep their resolved CSS values. Equations are simultaneous, not assignments;
// constants fix new positions and conflicting equations fail. No separate CSS
// height or restored edge anchor repairs an underdetermined system.
//
// Declarations are preflighted before any Go loader callback. ConstraintLimits
// in [LoadOptions] bounds each block independently; zero fields select defaults.
// Equality chains count once per adjacent pair; generated CSS anchors and internal
// box alignment do not consume that budget. Limits are configurable work guards,
// and exhaustion is a loading error rather than geometric infeasibility.
// The standalone template/dsl package handles syntax; this package binds HTML
// identities, converts checked lengths and constructs the linear system.
//
// [LoadOptions.Constraints] accepts a [ConstraintLoader]. It receives borrowed
// original source handles and copied CSS preferences, and returns a per-template
// system of border-box equations in CSS pixels. Loading snapshots that system;
// callers may change their construction state after loading returns.
// Nil sessions/results abstain; a nonnil Go system conflicts with a declaration
// for the same template. Without either contribution, fixed CSS geometry applies.
// Go systems receive no implicit CSS anchors.
//
// Horizontal coordinates must be fixed by the contributed equations. A secondary
// frame marked data-frame-sizing="content-height" receives its preferred CSS
// content height for loading defaults only when its height is not already implied.
// The marker does not itself release CSS edges. Runtime occupied heights also
// refer to receiving content; padding and borders are added once. A selected
// height conflicting with pinned edges rejects that choice. Equations determine
// all other vertical geometry. Min/max dimensions are checked content bounds, not
// resizing instructions. Missing, incomplete or invalid systems fail loading.
// [Template.Frames] describes validated defaults; [Template.Sizing] describes
// independent CSS preferences and bounds. [Template.ResolveHeights] resolves
// explicit occupied heights on independent clones, with detached numeric results,
// structured rejections and errors. The root pagelayout package uses this
// operation for bounded content-height pagination: one or two main receivers
// and one receiver for each of up to two secondary channels. Its content profile
// is narrower than the geometry API; it requires flat ASCII paragraphs and
// excludes atomics. Content-height sizing is opt-in per secondary frame.
// A valid collection may use the geometry API without belonging to that narrower
// pagination family. Constraint diagnostics expose block-relative [DSLLocation]
// values alongside HTML source identities; locations are not whole-file offsets.
// These loading diagnostics unwrap through [ConstraintAuthoringError], which
// provides bounded copied excerpts, explanations of released anchors and
// suggested author actions. Original codes and causes remain available. Combined
// geometry failures use related excerpts without assigning an equation location
// or claiming a minimal conflict set. Runtime height rejections and unrelated
// Go callback failures retain their separate outcomes.
//
// # Catalog lifetime and coordinates
//
// [Catalog.Lookup] returns an independent template handle without parsing,
// recascading or geometry work. Catalogs retain compiled values, not DOM/CSSOM
// state, loaders or callbacks. Contributed equations are retained in an immutable
// private snapshot, separate from default completion. Accessors return copied
// descriptions and slices; inspection is safe after input closure and across
// concurrent readers. Parsed blocks, exception maps and compiler workspaces are
// released; selected-height resolution does not evaluate DSL text again.
//
// Page dimensions and frame border/content rectangles use page-local CSS pixels.
// A frame's content origin already includes its position and edges. [Paint]
// contains resolved solid backgrounds and borders. Flowing content is loaded and
// styled separately; a frame's flow-from selects a channel without restyling it.
// This package does not use Go's html/template or text/template engines.
package template
