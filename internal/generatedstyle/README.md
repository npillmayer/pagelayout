# generatedstyle

Use `generatedstyle.Resolve` inside pagelayout when adapting authored text
to `w3c-dom/style/textstyle.Style`. Applications can supply resolved runs to
[`content.NewGeneratedGroup`](../../content/README.md#author-a-paragraph-with-multiple-styles)
or use [`GroupFromStyledText`](../../preparation/typography/README.md#author-a-paragraph-with-styledtext).

Start with a complete style. Set `Color` to a concrete CSS color and use the
returned style to get the matching `Foreground`.

```go
s := textstyle.Initial()
s.Color = "#a52244"
resolved, err := generatedstyle.Resolve(s)
if err != nil {
    return err
}
fmt.Println(resolved.Foreground) // {165 34 68 255}
```

When the input already supplies both fields, compare `resolved.Foreground`
with `s.Foreground` and reject a mismatch. Resolve inheritance and
`currentColor` before calling this function.

Run the [example](example_test.go) from the module directory with
`go test ./internal/generatedstyle -run ExampleResolve`.
