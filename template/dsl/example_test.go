package dsl_test

import (
	"errors"
	"fmt"

	"github.com/npillmayer/pagelayout/template/dsl"
)

func ExampleParse() {
	doc, err := dsl.Parse("main1.bottom = notes.bottom = main2.top\n", dsl.Options{})
	if err != nil {
		panic(err)
	}
	for _, statement := range doc.Statements {
		fmt.Printf("line %d: %d equalities\n", statement.Span.Line, len(statement.Equals))
		for _, sum := range statement.Sums {
			quantity := sum.Terms[0].Quantity
			fmt.Println(quantity.Name, quantity.Property)
		}
	}
	// Output:
	// line 1: 2 equalities
	// main1 bottom
	// notes bottom
	// main2 top
}

func ExampleError_Diagnostics() {
	doc, err := dsl.Parse("frameA.top = -10px\n", dsl.Options{})
	var failure *dsl.Error
	if errors.As(err, &failure) {
		for _, d := range failure.Diagnostics() {
			fmt.Printf("%s at %d:%d\n", d.Kind, d.Span.Line, d.Span.Column)
		}
	}
	fmt.Println("no partial document:", doc == nil)
	fmt.Println("syntax error:", errors.Is(err, dsl.ErrSyntax))
	// Output:
	// syntax at 1:14
	// no partial document: true
	// syntax error: true
}
