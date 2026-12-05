package platform

type OpenOptions struct {
	Title      string
	Message    string
	Prompt     string
	Directory  string
	Extensions []string
	Multiple   bool
	Folders    bool
}

type SaveOptions struct {
	Title      string
	Message    string
	Prompt     string
	Directory  string
	Name       string
	Extensions []string
}

type AlertStyle uint8

const (
	AlertInfo AlertStyle = iota
	AlertWarning
	AlertCritical
)

type AlertOptions struct {
	Style   AlertStyle
	Message string
	Detail  string
	Buttons []string
}
