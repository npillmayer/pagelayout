// Package dsl parses flat linear equations for frame geometry.
//
// # Syntax
//
// Each nonblank, noncomment physical line contains one complete equality or
// equality chain. Its sides are flat sums of quantities, length literals and
// literal-scaled quantities. For example:
//
//	main1.bottom = notes.bottom = main2.top
//	main2.bottom = @page.bottom - 10px
//	main1.height = 2 * notes.height
//
// These lines illustrate syntax, not a complete geometry system. A chain forms
// one equality per adjacent pair of sums. Addition and subtraction are binary;
// multiplication permits one quantity and one unitless numeric literal, in either
// order. Parentheses, division, unary signs and products of quantities or literals
// are not accepted. A standalone nonzero length requires an adjacent unit.
// Numbers allow decimals and exponents, including signs inside exponents.
//
// Frame names follow [ValidFrameID]; @page is a separate reserved namespace.
// Spaces and tabs separate tokens. A # starts a full-line or trailing comment.
// LF, CR and CRLF end a line; EOF may end the last equation. There are no
// semicolons or line continuations. Empty and comment-only input is invalid.
//
// # Parsing and template loading
//
// [Parse] accepts equation text only and has no HTML, CSS or solver dependencies.
// It preserves spelling and locations without resolving names, checking allowed
// properties or units, converting numeric values or constructing equations.
// For example, notes.width = 10em parses but is not accepted by HTML loading.
// Callers must perform semantic checks before using a parsed [Document].
//
// HTML collection clients use the parent template package's ordinary loaders.
// They accept an inert head script of type application/x-pagelayout-constraints
// associated through data-template. CSS supplies complete preferred rectangles;
// the equations replace selected vertical CSS anchors. Frame references allow
// top, bottom and height. A top or bottom mention on either side releases that
// edge's CSS coordinate; height releases both, even in zero or cancelling terms.
// Horizontal and unmentioned edges stay fixed. Equations must determine released
// coordinates; marked secondary frames may supply preferred heights for loading
// defaults. Loading does not restore missing CSS anchors. These are loader
// semantics, not effects of calling Parse.
//
// # Ownership, locations and failures
//
// Results are exclusively owned values. Errors return no partial document and
// expose copied diagnostics through [Error.Diagnostics]. [Span] locations refer
// to the exact supplied string, not an enclosing HTML file. Retained spellings
// do not keep the complete input string alive.
// [Options] bounds each parse independently. Zero limit fields select
// [DefaultLimits]; work-limit failures do not imply geometric infeasibility.
package dsl
