package platform

// OpenOptions configure [Window.OpenFile].
type OpenOptions struct {
	// Title is the panel title.
	Title string
	// Message is shown above the file browser.
	Message string
	// Prompt is the label of the default button, such as "Import".
	Prompt string
	// Directory is the folder the panel starts in.
	Directory string
	// Extensions limits the choice to files with these extensions, written
	// without the dot. Empty allows any file.
	Extensions []string
	// Multiple allows choosing more than one item.
	Multiple bool
	// Folders chooses folders instead of files.
	Folders bool
}

// SaveOptions configure [Window.SaveFile].
type SaveOptions struct {
	// Title is the panel title.
	Title string
	// Message is shown above the file browser.
	Message string
	// Prompt is the label of the default button, such as "Export".
	Prompt string
	// Directory is the folder the panel starts in.
	Directory string
	// Name is the suggested file name.
	Name string
	// Extensions limits the file types the user can save as, written
	// without the dot. Empty allows any name.
	Extensions []string
}

// AlertStyle sets an alert's icon and urgency.
type AlertStyle uint8

const (
	// AlertInfo is an informational alert.
	AlertInfo AlertStyle = iota
	// AlertWarning asks the user to confirm something.
	AlertWarning
	// AlertCritical warns of data loss or another serious consequence.
	AlertCritical
)

// AlertOptions configure [Window.Alert].
type AlertOptions struct {
	// Style sets the alert's icon and urgency.
	Style AlertStyle
	// Message is the alert's bold headline.
	Message string
	// Detail is optional explanatory text under the message.
	Detail string
	// Buttons are the button titles from the right, the first being the default.
	// Empty gives a single OK button.
	Buttons []string
}
