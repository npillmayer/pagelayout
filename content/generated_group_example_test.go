package content_test

import (
	"fmt"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func ExampleNewGeneratedGroup() {
	regular := textstyle.Initial()
	regular.Hyphens = "none"
	bold := regular
	bold.Weight = 700

	// Run boundaries count UTF-8 bytes in the original string.
	const first, second = "Café ", " noir"
	input, err := content.NewGeneratedGroup(content.TextRequest{
		Text: first + second, Style: regular,
		Origin: content.GeneratedOrigin{Name: "menu"},
	}, []content.GeneratedRun{
		{Start: 0, End: uint64(len(first)), Style: regular},
		{Start: uint64(len(first)), End: uint64(len(first + second)), Style: bold},
	})
	if err != nil {
		panic(err)
	}
	for _, span := range input.Styles {
		fmt.Printf("%q weight %d\n", input.Text[span.Start:span.End], span.Style.Weight)
	}
	// One processed space still has two original source ranges.
	for _, src := range input.TextSources {
		if src.Kind == "collapsed" {
			fmt.Printf("source [%d,%d) -> [%d,%d)\n", src.Range.Start, src.Range.End, src.Start, src.End)
		}
	}
	// Output:
	// "Café " weight 400
	// "noir" weight 700
	// source [5,6) -> [5,6)
	// source [6,7) -> [5,6)
}

func ExamplePrepareGroup() {
	style := textstyle.Initial()
	style.Hyphens = "none"
	input, err := content.NewGeneratedGroup(content.TextRequest{
		Text: "  Page 7 ", Style: style,
		Origin: content.GeneratedOrigin{Name: "folio"},
	}, nil)
	if err != nil {
		panic(err)
	}

	// The recording backend in ExamplePrepare needs no fonts.
	prepared, session, err := content.PrepareGroup(input, recordingPreparer{})
	if err != nil {
		panic(err)
	}
	if err := session.Close(); err != nil {
		panic(err)
	}

	// Closing the session leaves the original identities and text inspectable.
	view, ok := prepared.Input(input.Group)
	fmt.Println(ok, view.Owner == input.Owner, view.Generated.Name, view.Text)
	// Output:
	// true true folio Page 7
}
