package extension_test

import (
	"context"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/extension"
)

func ExampleExecution() {
	ctx := context.Background()
	backend := &cellBackend{} // Example-only fixed-cell preparation/fitting backend.
	textService, err := extension.NewTextService(backend, backend)
	if err != nil {
		panic(err)
	}
	defer textService.Close()
	producer, err := extension.NewProducer("label", nil, map[string]string{"text": "AB"})
	if err != nil {
		panic(err)
	}
	generation, err := extension.NewExecution(extension.ExecutionConfig{
		TextService: textService,
		Producers: []extension.ProducerBinding{{Producer: producer, Callback: extension.ProducerFunc(func(r extension.ProduceRequest) (extension.Content, error) {
			return r.Services.PrepareText(labelRequest(r.Parameters["text"]))
		})}},
	})
	if err != nil {
		panic(err)
	}
	defer generation.Close()
	label, err := generation.Produce(ctx, producer)
	if err != nil {
		panic(err)
	}
	container, err := extension.NewContainer("panel", label)
	if err != nil {
		panic(err)
	}
	execution, err := extension.NewExecution(extension.ExecutionConfig{
		Services: []*extension.LayoutService{textService},
		Formatters: []extension.FormatterBinding{{Container: container, Callback: extension.FormatterFunc(func(r extension.ComposeRequest) (extension.Box, error) {
			return r.Services.Layout(r.Items[0], extension.LayoutRequest{Width: r.ContentWidth})
		})}},
	})
	if err != nil {
		panic(err)
	}
	defer execution.Close()
	box, err := execution.Compose(ctx, container, layout.ContainerRequest{Width: 20})
	if err != nil {
		panic(err)
	}
	info, _ := box.Info()
	fmt.Println(info.Width, info.Height)
	// Output: 20 10
}
