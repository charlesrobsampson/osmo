package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/state"
)

// ExplorerOptions is what the explorer screen needs from outside.
type ExplorerOptions struct {
	Root string // where the tree's files are on disk: what the reader and the state know them by
	// Tree is what is listed. Giving the same one again keeps what was open,
	// where the cursor was and the show state.
	Tree  *explorer.Tree
	Store *state.Store // where the reader left off in each file; nil means nowhere
	// Opener opens a file that is not text in the system viewer; nil means
	// there is none.
	Opener block.Opener
	// Done is asked what to do when a text file is picked (its path) or the
	// explorer is quit (""). Nil quits the program.
	Done func(path string) tea.Cmd
	// Back is asked what to do when the explorer was opened from a reader and
	// esc or the quit key is pressed: it goes back there instead of quitting.
	// Nil means the explorer was not opened from a reader.
	Back      func() tea.Cmd
	Color     bool
	AltScreen bool
}

// Explorer is the file tree shown when osmo gets no document: the files under
// a directory with their word counts and how far each has been read.
type Explorer struct {
	opts     ExplorerOptions
	tree     *explorer.Tree
	progress map[string]explorerProgressMsg // by path; a path is here once asked for
	message  string
	top      int
	width    int
	height   int
}

type explorerProgressMsg struct {
	path string
	explorer.Progress
	err   error
	ready bool // false while the count is being made
}

type explorerViewedMsg struct{ err error }

func NewExplorer(opts ExplorerOptions) Explorer {
	return Explorer{
		opts:     opts,
		tree:     opts.Tree,
		progress: map[string]explorerProgressMsg{},
	}
}

func (e Explorer) Init() tea.Cmd { return nil }

func (e Explorer) View() tea.View {
	v := tea.NewView(e.Render())
	v.AltScreen = e.opts.AltScreen
	return v
}

func (e Explorer) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		e.width, e.height = msg.Width, msg.Height
	case explorerProgressMsg:
		e.progress[msg.path] = msg
	case explorerViewedMsg:
		if msg.err != nil {
			e.message = "the viewer failed: " + msg.err.Error()
		}
	case tea.KeyPressMsg:
		e, cmd = e.press(msg.String())
	}
	e = e.reveal()
	return e, tea.Batch(cmd, e.measureVisible())
}

func (e Explorer) press(name string) (Explorer, tea.Cmd) {
	e.message = ""
	switch name {
	case "j", "down":
		e.tree.Move(1)
	case "k", "up":
		e.tree.Move(-1)
	case "g", "home":
		e.tree.Move(-len(e.tree.Rows()))
	case "G", "end":
		e.tree.Move(len(e.tree.Rows()))
	case "l", "right":
		e.tree.Expand()
	case "h", "left":
		e.tree.Collapse()
	case "a":
		e.tree.CycleShow()
	case "enter":
		return e.open()
	case "esc", "q", "ctrl+c":
		switch {
		case e.opts.Back != nil:
			return e, e.opts.Back()
		case name != "esc":
			return e, e.done("")
		}
	}
	return e, nil
}

func (e Explorer) onDisk(rel string) string {
	return filepath.Join(e.opts.Root, filepath.FromSlash(rel))
}

func (e Explorer) done(path string) tea.Cmd {
	if e.opts.Done == nil {
		return tea.Quit
	}
	return e.opts.Done(path)
}

// open acts on the row under the cursor: a directory opens or closes, text
// goes to the reader, and anything else to the system viewer.
func (e Explorer) open() (Explorer, tea.Cmd) {
	row, ok := e.tree.Selected()
	switch {
	case !ok:
		return e, nil
	case row.Dir && row.Expanded:
		e.tree.Collapse()
	case row.Dir:
		e.tree.Expand()
	case row.Kind.Readable():
		return e, e.done(e.onDisk(row.Path))
	case e.opts.Opener == nil:
		e.message = "no system viewer found to open " + row.Name
	default:
		return e, tea.ExecProcess(e.opts.Opener(e.onDisk(row.Path)), func(err error) tea.Msg { return explorerViewedMsg{err} })
	}
	return e, nil
}

// listRows is how many rows the list gets: the screen less the title and the
// footer, when there is room for them.
func (e Explorer) listRows() int {
	return max(e.height-e.chromeRows(), 0)
}

func (e Explorer) chromeRows() int {
	return min(max(e.height-1, 0), 2)
}

// reveal scrolls so the cursor row is in the window and the window has no
// blank rows while earlier rows are hidden. Before the screen size is known
// there is no window, so it leaves the scroll alone.
func (e Explorer) reveal() Explorer {
	rows := e.listRows()
	if rows == 0 {
		return e
	}
	c := e.tree.Cursor()
	e.top = max(0, min(e.top, c, len(e.tree.Rows())-rows))
	if c >= e.top+rows {
		e.top = c - rows + 1
	}
	return e
}

// measureVisible asks for the word count and progress of the files in the
// window that have none yet.
func (e Explorer) measureVisible() tea.Cmd {
	var cmds []tea.Cmd
	rows := e.tree.Rows()
	for i := e.top; i < min(e.top+e.listRows(), len(rows)); i++ {
		r := rows[i]
		if _, asked := e.progress[r.Path]; asked || r.Dir || !r.Kind.Readable() || r.Size == 0 {
			continue
		}
		e.progress[r.Path] = explorerProgressMsg{path: r.Path}
		cmds = append(cmds, func() tea.Msg {
			p, err := explorer.Measure(e.opts.Store, e.tree.FS(), r.Path, e.onDisk(r.Path))
			return explorerProgressMsg{r.Path, p, err, true}
		})
	}
	return tea.Batch(cmds...)
}

func (e Explorer) Render() string {
	if e.width <= 0 || e.height <= 0 {
		return ""
	}
	lines := make([]string, 0, e.height)
	if e.height >= 3 {
		lines = append(lines, padCells("osmo  show: "+e.tree.Show().String(), e.width))
	}
	rows := e.tree.Rows()
	for i := e.top; i < e.top+e.listRows(); i++ {
		switch {
		case i < len(rows):
			lines = append(lines, e.row(i, rows[i]))
		case i == 0:
			lines = append(lines, padCells("  nothing to show: press a to show more kinds of file", e.width))
		default:
			lines = append(lines, padCells("", e.width))
		}
	}
	if e.height >= 2 {
		footer := e.message
		switch {
		case footer != "":
		case e.opts.Back != nil:
			footer = "j/k move  enter open  h/l fold  a show  q back"
		default:
			footer = "j/k move  enter open  h/l fold  a show  q quit"
		}
		lines = append(lines, padCells(footer, e.width))
	}
	return strings.Join(lines, "\n")
}

// row is exactly the width of the screen. Styling comes after the padding: the
// cell counting would take the escape codes for text.
func (e Explorer) row(i int, r explorer.Row) string {
	name := strings.Repeat("  ", r.Depth) + r.Name
	if r.Dir {
		name += "/"
	}
	mark := "  "
	if i == e.tree.Cursor() {
		mark = "> "
	}
	info := e.info(r)
	left := padCells(mark+name, max(e.width-cellWidth(info)-1, 0))
	line := left + " " + info
	if !e.opts.Color {
		return padCells(line, e.width)
	}
	style := fg(244)
	switch {
	case i == e.tree.Cursor():
		style = style.Reverse(true)
	case r.Dir || r.Kind.Readable():
		style = style.UnsetForeground()
	}
	return style.Render(padCells(line, e.width))
}

// info is the right column of a row: what the reader can say about the file.
func (e Explorer) info(r explorer.Row) string {
	switch {
	case r.Err != "":
		return r.Err
	case r.Dir:
		return ""
	case r.Kind == explorer.TooLarge:
		return "too large"
	case !r.Kind.Readable():
		return "not text"
	case r.Kind == explorer.Empty:
		return words(0)
	}
	p, ok := e.progress[r.Path]
	switch {
	case !ok || !p.ready:
		return "…"
	case p.err != nil:
		return "unreadable"
	case p.Finished():
		return words(p.Words) + "  done"
	case p.Pos > 0:
		return fmt.Sprintf("%s  %d%%", words(p.Words), p.Percent())
	}
	return words(p.Words)
}

func words(n int) string {
	if n == 1 {
		return "1 word"
	}
	return fmt.Sprintf("%d words", n)
}
