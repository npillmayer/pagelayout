// Package dsl parses flat linear equations for frame geometry.
//
// Each physical line contains an equality or equality chain. Its sides are
// sums of quantities, absolute-length spellings and literal-scaled quantities.
// Parse preserves spelling and byte locations without resolving names, checking
// the allowed units/properties, converting numbers or constructing equations.
// Callers perform those semantic checks before using a parsed document.
// HTML collection clients use the parent template package's ordinary loaders;
// Parse accepts only the equation text and has no HTML, CSS or solver dependencies.
//
// Results are exclusively owned values. Errors return no partial document and
// expose copied diagnostics through Error.Diagnostics. All locations refer to
// the exact supplied string, not an enclosing HTML file.
// Options bounds each parse independently. Zero limit fields select DefaultLimits;
// work-limit failures do not imply that a geometric system is infeasible.
package dsl
