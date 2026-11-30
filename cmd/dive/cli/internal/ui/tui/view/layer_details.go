package view

import (
	"fmt"
	"github.com/anchore/go-logger"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/filetree"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/format"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/key"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/viewmodel"
	"github.com/wagoodman/dive/internal/log"
	"strings"

	"github.com/awesome-gocui/gocui"
	"github.com/dustin/go-humanize"
)

// crlf turns CRLF and a bare CR into plain newlines, a CR would send the terminal cursor back to column 0 and the
// rest of the line would overwrite the text before it
var crlf = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// escapeLines escapes the control characters of image controlled text (ESC, BEL, BS...) so the image can't drive
// the terminal or recolor the pane, but keeps its line breaks so a multi-line command still reads as multiple lines.
func escapeLines(s string) string {
	lines := strings.Split(crlf.Replace(s), "\n")
	for i, l := range lines {
		// tabs are safe (gocui expands them) and indent heredoc commands, so they stay
		parts := strings.Split(l, "\t")
		for j := range parts {
			parts[j] = filetree.EscapeControl(parts[j])
		}
		lines[i] = strings.Join(parts, "\t")
	}
	return strings.Join(lines, "\n")
}

type LayerDetails struct {
	gui          *gocui.Gui
	header       *gocui.View
	body         *gocui.View
	CurrentLayer *viewmodel.Layer
	kb           key.Bindings
	logger       logger.Logger
}

func (v *LayerDetails) Name() string {
	return "layerDetails"
}

func (v *LayerDetails) Setup(body, header *gocui.View) error {
	v.logger = log.Nested("ui", "layerDetails")
	v.logger.Trace("setup()")

	v.body = body
	v.body.Editable = false
	v.body.Wrap = true
	v.body.Highlight = true
	v.body.Frame = false

	v.header = header
	v.header.Editable = false
	v.header.Wrap = true
	v.header.Highlight = false
	v.header.Frame = false

	var infos = []key.BindingInfo{
		{
			Config:   v.kb.Navigation.Down,
			Modifier: gocui.ModNone,
			OnAction: v.CursorDown,
		},
		{
			Config:   v.kb.Navigation.Up,
			Modifier: gocui.ModNone,
			OnAction: v.CursorUp,
		},
	}

	_, err := key.GenerateBindings(v.gui, v.Name(), infos)
	if err != nil {
		return err
	}
	return nil
}

// Render flushes the state objects to the screen.
// The details pane reports the currently selected layer's:
// 1. tags
// 2. ID
// 3. digest
// 4. command
func (v *LayerDetails) Render() error {
	// nothing to draw into until the layout has created the view
	if v.body == nil {
		return nil
	}

	v.header.Clear()
	width, _ := v.body.Size()

	layerHeaderStr := format.RenderHeader("Layer Details", width, v.gui.CurrentView() == v.body)

	_, err := fmt.Fprintln(v.header, layerHeaderStr)
	if err != nil {
		return err
	}

	// this is for layer details
	var lines = make([]string, 0)

	tags := "(none)"
	if len(v.CurrentLayer.Names) > 0 {
		tags = filetree.EscapeControl(strings.Join(v.CurrentLayer.Names, ", "))
	}

	lines = append(lines, []string{
		format.Header("Tags:   ") + tags,
		format.Header("Size:   ") + humanize.Bytes(v.CurrentLayer.Size),
		format.Header("Digest: ") + v.CurrentLayer.Digest,
		format.Header("Command:"),
		escapeLines(v.CurrentLayer.Command),
	}...)

	v.body.Clear()
	if _, err = fmt.Fprintln(v.body, strings.Join(lines, "\n")); err != nil {
		log.WithFields("layer", v.CurrentLayer.Id, "error", err).Debug("unable to write to buffer")
	}
	return nil
}

func (v *LayerDetails) OnLayoutChange() error {
	if err := v.Update(); err != nil {
		return err
	}
	return v.Render()
}

// IsVisible indicates if the details view pane is currently initialized.
func (v *LayerDetails) IsVisible() bool {
	return v.body != nil
}

// CursorUp moves the cursor up in the details pane
func (v *LayerDetails) CursorUp() error {
	if err := CursorUp(v.gui, v.body); err != nil {
		v.logger.WithFields("error", err).Debug("couldn't move the cursor up")
	}
	return nil
}

// CursorDown moves the cursor up in the details pane
func (v *LayerDetails) CursorDown() error {
	if err := CursorDown(v.gui, v.body); err != nil {
		v.logger.WithFields("error", err).Debug("couldn't move the cursor down")
	}
	return nil
}

// KeyHelp indicates all the possible actions a user can take while the current pane is selected (currently does nothing).
func (v *LayerDetails) KeyHelp() string {
	return ""
}

// Update refreshes the state objects for future rendering.
func (v *LayerDetails) Update() error {
	return nil
}

func (v *LayerDetails) SetCursor(x, y int) error {
	return v.body.SetCursor(x, y)
}
