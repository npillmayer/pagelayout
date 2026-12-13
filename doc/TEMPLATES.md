# Authoring page-template collections

A collection describes available page designs, their receiving frames and channel
bindings. It is separate from the content document. Use the [template package](../template/README.md)
to load it or [pgtmpl](../pgtmpl/README.md) to inspect it before pagination.

The [complete two-template collection](SKETCH.md) shows a two-column page
and a chapter opener. For pagination with main text and an owned note, use
[the document examples](../testdata/pagination/README.md).

## Page definitions

Store each definition in a direct body child `<template data-type="page" id="…">`.
Inside it, one page DIV sets the page size; its direct empty DIV children define
fixed frames. Target page/frame classes in CSS, not the inert storage wrapper.
Only that definition participates when its active document is styled.

The catalog preserves definition order. Pagination uses this order to settle
otherwise equal template and sequence choices. Different IDs can describe a
narrow opening, a wider continuation or a page receiving only secondary material.
An explicit eligibility callback can constrain which definitions search tries.

## Receiving frames

A **channel** names a queue of material. A **frame** is a rectangle receiving
one channel. A **chain** is the ordered sequence of that channel's frames on
one page. This distinction follows the linked-region idea in
[CSS Regions](https://www.w3.org/TR/css-regions-1/). Here a cut carries an
exact continuation and oversize material can fail to fit. Clipping never
counts as consumption. Source identity and reading order survive placement.

Give each frame a `flow-from` name, `position: fixed` and positive receiving size.
The default content channel is `main`. Multiple frames with the same name form
a region chain in source order; their widths may differ. Do not reorder the DOM
merely to make its order follow screen coordinates unless that is the intended
flow sequence.

Frame HTML IDs are optional. If supplied, use one or more ASCII letters followed
only by optional digits, such as `main1` or `notes`. Template IDs, page-root IDs
and flow names are not subject to this spelling rule.

The page is the fixed-position viewport. A frame's border box must lie within it
and cannot overlap another frame. Padding and borders reduce its content area.
Use compiled `ContentBox` coordinates for fitting; their origins already include
the frame's position and edges.

Template frames do not restyle content. They supply dimensions and their own
paint; text, paragraph paint and box edges retain source-document styles. Put
`flow-into` rules in the content document and `flow-from` rules in the collection.

## Relationships between frames

Start with complete CSS rectangles and add one direct-head data block per
constrained template:

```html
<script type="application/x-pagelayout-constraints" data-template="article">
main1.bottom = notes.bottom = main2.top
</script>
```

This names frame HTML IDs, with one equality or chain per line. Mentioned top or
bottom edges are released from their CSS positions; a height mention releases
both. All other edges keep their CSS coordinates. Mark a secondary frame with
`data-frame-sizing="content-height"` to let a selected occupied height determine
the shared boundary. Its CSS height supplies the loading default when equations
do not already imply a height. The marker alone releases no edge.

Ordinary loaders and all three `pgtmpl` commands accept these blocks automatically.
See [constraint authoring](CONSTRAINT-AUTHORING.md) for grammar, units and errors,
and the [runnable examples](../examples/constraints/README.md) for stacked,
two-main/notes and larger preview layouts. Loading/preview accepts more receiver
arrangements than the bounded content-height pagination family.

## Overrides and validation

Additional author stylesheets can change paint, positions or sizes through the
normal cascade. Choose sufficient selector specificity or explicit importance
when needed. All definitions are revalidated after the combined cascade; an
override that creates an overlap or empty receiving area rejects the collection.

[Examples](../examples/README.md) range from a single frame to letterhead and
magazine designs and include an external override. The full
[HTML/CSS profile](TEMPLATE-LOADING.md#supported-html-and-css-profile) defines
admitted properties and units; loading deliberately rejects unsupported source
CSS even when the declaration would lose or not match.

## Choosing pages

Collection loading supplies reusable geometry, not content-dependent page choices.
Pagination tries eligible templates from immutable register states, measures local
page quality and selects sequences within synchronization spans. See
[SHIPOUT.md](SHIPOUT.md) for tie rules, secondary-channel activation and search
limits. A preview of empty frames alone cannot establish that a content document
will fit or drain successfully.
