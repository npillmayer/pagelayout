// Package dsl parses flat linear equations for frame geometry.
//
// Each physical line contains an equality or equality chain. Its sides are
// sums of quantities, absolute-length spellings and literal-scaled quantities.
// Parse preserves spelling and byte locations without resolving names, checking
// the allowed units/properties, converting numbers or constructing equations.
// Callers perform those semantic checks before using a parsed document.
//
// Results are exclusively owned values. Errors return no partial document and
// expose copied diagnostics through Error.Diagnostics. All locations refer to
// the exact supplied string, not an enclosing HTML file.
package dsl
