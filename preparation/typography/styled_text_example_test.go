package typography_test

import (
	"fmt"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	typestyle "github.com/npillmayer/typography/style"
)

func ExampleGroupFromStyledText() {
	regular := typestyle.Initial()
	bold := regular
	bold.Weight = 700

	b := styled.NewTextBuilder()
	if err := b.AppendString("Hello ", regular); err != nil {
		panic(err)
	}
	if err := b.AppendString(" world", bold); err != nil {
		panic(err)
	}
	input, err := prep.GroupFromStyledText(prep.StyledTextRequest{
		Text: b.Text(), Owner: regular,
		Origin: content.GeneratedOrigin{Name: "greeting"},
	})
	if err != nil {
		panic(err)
	}
	// The first space supplies the style of the single processed space.
	for _, span := range input.Styles {
		fmt.Printf("%q weight %d\n", input.Text[span.Start:span.End], span.Style.Weight)
	}
	// Output:
	// "Hello " weight 400
	// "world" weight 700
}
