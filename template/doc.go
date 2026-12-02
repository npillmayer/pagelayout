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
// No resource fetching or script execution occurs. CSS locations use the supplied stylesheet label;
// HTML diagnostics preserve original node identity and wrapped causes.
//
// # Frame constraints
//
// A direct-head script with type="application/x-pagelayout-constraints" and
// data-template="name" supplies inert linear equations for that definition.
// Frame references allow top, bottom and height; @page supplies viewport constants.
// Mentioning top/bottom releases that CSS border anchor; height releases both.
// All horizontal and unmentioned vertical edges keep their resolved CSS values.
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
// height only when its height is not already implied. Equations determine all
// other vertical geometry. Min/max dimensions are checked content bounds, not
// resizing instructions. Missing, incomplete or invalid systems fail loading.
// [Template.Frames] describes validated defaults; [Template.Sizing] describes
// independent CSS preferences and bounds. [Template.ResolveHeights] resolves
// explicit occupied heights on independent clones, with detached numeric results,
// structured rejections and errors. The root pagelayout package uses this
// operation for bounded content-height pagination: one or two main receivers
// and one receiver for each of up to two secondary channels. Its content profile
// is narrower than the geometry API; it requires flat ASCII paragraphs and
// excludes atomics. Content-height sizing is opt-in per secondary frame.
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
