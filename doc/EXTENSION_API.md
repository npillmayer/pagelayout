# Extension API: first-class content

Status: exploratory design discussion. The proposed API and language examples
below are sketches, not implemented interfaces or settled decisions.

## Starting point

The extension interface and language discussion takes inspiration from
[Typst's language and extensibility model](typst-language-and-extensibility.md),
particularly first-class content, document introspection, and measurement.
The immediate subject is first-class content; the broader introspection and
measurement interfaces remain open.

The proposed starting point is prepared flow material: structured boxes with
reusable paragraph preparation (khipus in the typography backend), before
receiving widths, line breaks, and page positions are selected. Layout and
measurement connect this value to the services in the `pagelayout` module.
Within that module, `content` provides neutral preparation and layout access,
`preparation/typography` supplies the typography adapter, and the root package
coordinates pagination.

There is a distinction from Typst's content model as described in the reference.
Typst content values exist before typography is prepared and can still undergo
semantic transformations. Our prepared material already commits to source
styling and selected fonts. It is a more specific kind of content value, with
a useful promise: it can be laid out repeatedly at different widths while
reusing its base preparation. This does not promise that later operations make
no shaping calls; manual alternatives can require lazy shaping.

## Proposed value semantics

A content value identifies an immutable prepared subtree. It can be stored in a
variable, passed to a function, returned from a function, and inspected. Using
it for layout leaves the value unchanged.

The existing implementation already supplies most of the underlying concepts:

| Existing object | Role |
| --- | --- |
| `content.Box` | Qualified identity of an immutable source box |
| `content.PreparedSnapshot` | Preparation identity, coverage, and inspectable paragraph inputs |
| `content.PreparationSession` | Owned execution handles needed to measure and lay out |
| `content.FitFragment` and layout results | Frozen output from a particular layout operation |

See the [content guide](../content/README.md) and
[typography preparation guide](../preparation/typography/README.md) for the
implemented APIs and their contracts.

The proposed convenience is a single value that binds a subtree to its
preparation. It retains source identity and prepared metadata, without acquiring
receiving geometry or a consumption cursor.

## Initial Go API sketch

These declarations illustrate a possible API in package `content`; they are not
an executable example or an implementation commitment.

```go
// Material identifies an immutable, prepared block subtree.
// It contains no receiving geometry or consumption cursor.
type Material struct {
    prepared *PreparedSnapshot
    root     Box
}

func (p *PreparedSnapshot) Material(root Box) (Material, error)

func (m Material) Root() Box
func (m Material) PreparationID() PreparationID
func (m Material) Groups() []GroupInfo
```

Construction validates that the root is a supported block container covered by
the preparation. `Groups` describes the groups within that subtree, including
atomic interiors, in normalized structural order. Inspection returns copies and
preserves the existing qualified source identities. Box details remain available
through `Root().Info()`.

The sketch does not establish that every material value is eligible for every
pagination mode. Existing fitting and constrained-pagination profile checks
still apply.

## Execution and lifetime

The execution session remains separate from the material value. In the current
implementation, khipus belong to session-owned backend handles;
`PreparedSnapshot` deliberately retains no execution handles or session.
The phrase "boxes with khipus" describes their association for execution,
rather than direct ownership by an immutable content value.

A language binding could hide the plumbing behind an explicitly supplied layout
service. This example illustrates the relationship; it does not select a
language, service API, or unit syntax:

```python
# Illustrative extension-language syntax; widths denote CSS pixels here.
article = prepared.material(article_root)

def compare_widths(material, layout):
    narrow = layout.layout(material, width=180)
    wide = layout.layout(material, width=260)
    return (narrow, wide)
```

`article` remains reusable. Each result owns its particular geometry. The
service supplies the matching live session and explicit backend configuration,
and observes the existing serialization requirements.

Closing the execution session prevents further measurement, layout, and fitting
through that session. Material metadata remains inspectable, and existing frozen
output remains usable while its borrowed font resources remain valid. A material
value does not implicitly reopen or recreate preparation.

## Material and continuations

Material and remaining material need distinct representations. A fit operation
returns alternatives containing frozen fragments and exact continuations. It
does not advance an invisible cursor inside the original material value.

A continuation retains its existing fitter and preparation qualifications.
Logical positions are inspection coordinates, not substitutes for continuations.
Keeping this distinction allows speculative layout and alternative selection
without changing the input value.

## Composition: the first open design question

First-class values can be passed and returned, but that alone does not define
what concatenation means. For prepared material, these are different operations:

- Sequence two existing block subtrees, preserving their paragraph boundaries.
- Join text into one paragraph, potentially requiring new whitespace processing
  and shaping.
- Insert the same material twice, requiring distinct occurrence identities for
  locations and a defined treatment of owning events.

Source styling remains resolved in the original ancestry. Composing prepared
material does not by itself imply DOM reparenting, restyling, or preparation
under a new font selection.

The suggested next discussion is block composition as the first operation that
tests the immutable prepared-subtree abstraction. Its ordering, boundary,
identity, and ownership semantics need agreement before adding a concatenation
operator or composition constructor. Text joining and repeated insertion remain
separate questions; this sketch does not imply support for them.
