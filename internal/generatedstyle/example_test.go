package generatedstyle_test

import (
	"fmt"

	"github.com/npillmayer/pagelayout/internal/generatedstyle"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func ExampleResolve() {
	s := textstyle.Initial()
	s.Color = "#a52244"
	resolved, err := generatedstyle.Resolve(s)
	if err != nil {
		panic(err)
	}
	fmt.Println(resolved.Foreground)
	// Output:
	// {165 34 68 255}
}
