# Documentation

## Package usage

| Guide | Contents |
| --- | --- |
| [pagelayout](../README.md) | Plans, page attempts, search, document pagination and selected-page delivery. |
| [template](../template/README.md) | Loading, selection, compiled geometry, CSS overrides and diagnostics. |
| [constraint DSL](../template/dsl/README.md) | Parsing equation text, inspecting flat terms and spans, handling diagnostics and setting work limits. |
| [content](../content/README.md) | Source styles, routing, registers, inspection and neutral preparation/fitting. |
| [extension](../extension/README.md) | Prepared Content, exact remainders, child extraction, shared finished Boxes and checked composition. |
| [typography preparation](../preparation/typography/README.md) | Explicit services, preparation reuse, measurement, layout and exact fitting. |
| [paint traversal](../paint/README.md) | Neutral page/frame/box ordering, continued decorations and call-scoped atomic interiors. |
| [typography paint bridge](../paint/typography/README.md) | Frozen paragraph results, glyph-range submission and existing atomic-anchor joins. |
| [pgtmpl](../pgtmpl/README.md) | Command-line validation, browser previews, lookup and stylesheet options. |

## Authoring and API references

- [Authoring template collections](TEMPLATES.md) and [complete collection](SKETCH.md).
- [Flow channels and regions](REGIONS.md).
- [Template HTML/CSS profile and geometry](TEMPLATE-LOADING.md).
- [Frame constraints](FRAME-CONSTRAINTS.md): intent, loader and geometry contracts,
  bounded page exploration, numeric validation and ownership.
- [Constraint authoring](CONSTRAINT-AUTHORING.md): supported HTML data-block and
  equation-language contracts, with [measurements](CONSTRAINT-AUTHORING-MEASUREMENTS.md)
  and a [completed implementation checklist](CONSTRAINT-AUTHORING-PLAN.md).
- [Content profile, routing and source identities](CONTENT-LOADING.md).
- [Preparation, measurement and fitting](PREPARATION.md).
- [Whitespace implementation plan](WHITESPACE.md): proposed preserved-whitespace
  processing, sibling responsibilities, delivery gates and remaining decisions.
- [Pagination, loss, outcomes and delivery](SHIPOUT.md).
- [Extension API discussion](EXTENSION_API.md): implemented content/filling,
  child inspection and block/paragraph extraction; the
  [BOX-EXT-00 contract](EXTENSION_API.md#box-ext-00-contract) freezes shared
  Content/Box ownership and acceptance expectations. Native Box adaptation,
  manual composition and retained painting are implemented; supplied-text
  preparation, parent-selection composition and bindings remain unimplemented.

## Examples and expected output

- [Template collections](../examples/README.md): simple and multi-frame designs,
  CSS overrides and invalid inputs.
- [Frame relationships](../examples/constraints/README.md): embedded equations,
  CSS overrides, an editorial preview and authoring errors; a separate Go-loader
  example includes content, explicit fonts and selected-page painting.
- [Constrained pagination proofs](../testdata/frame-constraints/README.md): independent
  arrangement references, real-font/lifetime checks and search-quality observations.
- [Content documents](../content/testdata/README.md): ownership, source styles,
  decoded text ranges and diagnostics.
- [Preparation inputs](../content/testdata/preparation/README.md): processed text,
  atomic boundaries and hyphenation policy.
- [Two-width preview](../preparation/typography/testdata/README.md): nested
  inline-block content rendered with glyph outlines.
- [Pagination samples](../testdata/pagination/README.md): multi-page output,
  changing frame widths, manual hyphenation and secondary channels.
