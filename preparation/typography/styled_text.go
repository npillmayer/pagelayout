package typography

import (
	"fmt"
	"io"
	"strings"

	"github.com/npillmayer/cords/styled"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/pagelayout/content"
	typestyle "github.com/npillmayer/typography/style"
)

// StyledTextRequest describes one generated paragraph. Owner supplies the
// paragraph defaults even when Text is empty or starts in another style.
// Set Origin.Name even for empty text. Each run must carry a concrete
// typography/style.Style value, including spaces that collapse or disappear.
// Start with typography/style.Initial for both the owner and the runs.
type StyledTextRequest struct {
	Text   styled.Text
	Owner  typestyle.Style
	Origin content.GeneratedOrigin
}

// GroupFromStyledText constructs a fresh input for [content.PrepareGroup] without
// a backend, font or session. All runs must agree with Owner on direction and
// whitespace (normal or pre). The paragraph uses normal bidi and line height
// with hyphenation disabled. Text is literal, including markup and U+FFFC.
//
// Whitespace processing spans the entire paragraph. The returned style and
// paint spans address the processed text. [content.TextSourceSpan] preserves
// the original UTF-8 byte ranges, including all contributors to a single space.
// Each call creates a new source identity. Pass the input unchanged to
// [content.PrepareGroup] or the text service's PrepareGroup method.
//
// Failure returns a zero input and a [content.PreparationError] with the
// offending run's original byte range when available.
func GroupFromStyledText(request StyledTextRequest) (content.GroupInput, error) {
	fail := func(err error) *content.PreparationError {
		return &content.PreparationError{Stage: content.StagePreflight, Generated: request.Origin, Err: err}
	}
	owner, err := generatedTextStyle(request.Owner)
	if err != nil {
		return content.GroupInput{}, fail(fmt.Errorf("paragraph owner: %w", err))
	}
	var text strings.Builder
	var runs []content.GeneratedRun
	// Reuse the copy buffer across runs. Style boundaries are in the raw
	// string, so defer whitespace processing until all bytes are assembled.
	var buf [4096]byte
	for change, reader := range request.Text.StyleRanges() {
		run, err := readStyledRun(&text, change, reader, buf[:])
		if err != nil {
			start, end := change.Position, change.Position+change.Length
			e := fail(fmt.Errorf("style run [%d,%d): %w", start, end, err))
			e.Range, e.HasRange = boxtext.TextRange{Start: start, End: end}, true
			return content.GroupInput{}, e
		}
		runs = append(runs, run)
	}
	if uint64(text.Len()) != request.Text.Raw().Len() {
		return content.GroupInput{}, fail(fmt.Errorf("%w: incomplete styled text coverage", content.ErrInvalidPreparation))
	}
	return content.NewGeneratedGroup(content.TextRequest{
		Text: text.String(), Style: owner, Origin: request.Origin,
	}, runs)
}

// Each reader is bounded to one style run. A short read would shift every
// following source range, even if the resulting string were valid UTF-8.
func readStyledRun(dst *strings.Builder, change styled.StyleChange, reader io.Reader, buf []byte) (content.GeneratedRun, error) {
	s, ok := change.Style.(typestyle.Style)
	if !ok {
		return content.GeneratedRun{}, fmt.Errorf("%w: expected a typography/style.Style value, got %T",
			content.ErrInvalidPreparation, change.Style)
	}
	style, err := generatedTextStyle(s)
	if err != nil {
		return content.GeneratedRun{}, err
	}
	n, err := io.CopyBuffer(dst, reader, buf)
	if err != nil {
		return content.GeneratedRun{}, err
	}
	if uint64(n) != change.Length {
		return content.GeneratedRun{}, io.ErrUnexpectedEOF
	}
	return content.GeneratedRun{Start: change.Position, End: change.Position + change.Length, Style: style}, nil
}
