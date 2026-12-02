package extension_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
)

func ExampleLayoutService_Fill() {
	// The host supplies explicit preparation and fitting services. This example
	// uses the test's ASCII backend: ten-pixel cells in ten-pixel lines.
	backend := &cellBackend{}
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">ABCDEFG</body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	service, err := extension.NewLayoutService(prepared, session, backend)
	if err != nil {
		panic(err)
	}
	defer service.Close()
	article, err := extension.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		panic(err)
	}

	remaining := article
	for _, receiver := range []extension.FillRequest{
		{Width: 30, Height: 10, Policy: extension.MostProgress},
		{Width: 20, Height: 20, Policy: extension.MostProgress},
	} {
		selection, err := service.Fill(context.Background(), remaining, receiver)
		if err != nil {
			panic(err)
		}
		if !selection.Progress() {
			break // No fit: the caller chooses another receiver or stops.
		}
		fmt.Println(fragmentText(selection))
		remaining = selection.Rest()
		if remaining.Empty() {
			break
		}
	}
	fmt.Println("exhausted:", remaining.Empty())
	fmt.Println("original exhausted:", article.Empty())
	// Output:
	// ABC
	// DEFG
	// exhausted: true
	// original exhausted: false
}
