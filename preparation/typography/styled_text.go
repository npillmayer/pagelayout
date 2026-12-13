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
// Every nonempty run must carry a concrete typography/style.Style value.
// Origin names the supplied text for inspection and error reporting.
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
// Whitespace processing spans the entire paragraph. Source ranges refer to the
// original UTF-8 bytes. Failure returns a zero input and a [content.PreparationError]
// with the offending run's byte range when available.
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
	// Read each bounded reader to EOF, reusing one buffer across runs.
	var buf [4096]byte
	for change, reader := range request.Text.StyleRanges() {
		start, end := change.Position, change.Position+change.Length
		runError := func(err error) error {
			e := fail(fmt.Errorf("style run [%d,%d): %w", start, end, err))
			e.Range, e.HasRange = boxtext.TextRange{Start: start, End: end}, true
			return e
		}
		s, ok := change.Style.(typestyle.Style)
		if !ok {
			return content.GroupInput{}, runError(fmt.Errorf("%w: expected a typography/style.Style value, got %T",
				content.ErrInvalidPreparation, change.Style))
		}
		style, err := generatedTextStyle(s)
		if err != nil {
			return content.GroupInput{}, runError(err)
		}
		n, err := io.CopyBuffer(&text, reader, buf[:])
		if err != nil {
			return content.GroupInput{}, runError(err)
		}
		if uint64(n) != change.Length {
			return content.GroupInput{}, runError(io.ErrUnexpectedEOF)
		}
		runs = append(runs, content.GeneratedRun{Start: start, End: end, Style: style})
	}
	if uint64(text.Len()) != request.Text.Raw().Len() {
		return content.GroupInput{}, fail(fmt.Errorf("%w: incomplete styled text coverage", content.ErrInvalidPreparation))
	}
	return content.NewGeneratedGroup(content.TextRequest{
		Text: text.String(), Style: owner, Origin: request.Origin,
	}, runs)
}
