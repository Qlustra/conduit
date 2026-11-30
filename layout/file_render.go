package layout

// Renderable is implemented by values that render derived text through custom
// logic.
type Renderable interface {
	Render() (string, error)
	SetRendered(string)
}

// Templatable is implemented by values that render derived text from a
// template string.
type Templatable interface {
	Template() string
	RenderTemplate(string) (string, error)
	SetRendered(string)
}

// DeepRenderer is implemented by values that handle RenderDeep traversal
// themselves.
type DeepRenderer interface {
	RenderDeep() error
}
