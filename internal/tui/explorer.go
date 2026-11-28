package tui

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/state"
)

// ExplorerOptions is what the explorer screen needs from outside.
type ExplorerOptions struct {
	Root string // where the tree's files are on disk: what the reader and the state know them by
	// Tree is what is listed. Giving the same one again keeps what was open,
	// where the cursor was and the show state.
	Tree *explorer.Tree
	// OpenDir lists a folder, for going up to the one above Root. Nil means
	// the explorer cannot go up.
	OpenDir func(dir string) (fs.FS, error)
	// RootChanged is told the folder the tree lists each time the explorer goes
	// up, so a host can come back to it. Nil is fine.
	RootChanged func(root string)
	Store       *state.Store // where the reader left off in each file; nil means nowhere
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
	progress map[string]explorerProgressMsg // by path on disk; a path is here once asked for
	message  string
	top      int
	width    int
	height   int

	mode      explorerMode
	input     string             // the filter or the query being typed
	query     int                // which find the answer is for: an older answer is dropped
	stop      context.CancelFunc // ends the find running for query; nil when none
	matches   []explorer.Match   // what find found
	truncated bool               // find had more matches than it lists
	recents   []string
	pick      int // the cursor in the matches or the recents
}

type explorerMode int

const (
	browsing explorerMode = iota
	filtering
	finding
	recent
)

type explorerFoundMsg struct {
	query int
	explorer.Result
}

type explorerProgressMsg struct {
	path string
	explorer.Progress
	err   error
	ready bool // false while the count is being made
}

type explorerViewedMsg struct{ err error }

func NewExplorer(opts ExplorerOptions) Explorer {
	opts.Tree.SetParentRow(opts.OpenDir != nil && filepath.Dir(opts.Root) != opts.Root)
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
	case explorerFoundMsg:
		if msg.query == e.query {
			e.matches, e.pick, e.truncated = msg.Matches, 0, msg.Truncated
		}
	case explorerViewedMsg:
		if msg.err != nil {
			e.message = "the viewer failed: " + msg.err.Error()
		}
	case tea.KeyPressMsg:
		if e.mode == filtering || e.mode == finding {
			e, cmd = e.typing(msg)
		} else {
			e, cmd = e.press(msg.String())
		}
	}
	e = e.reveal()
	return e, tea.Batch(cmd, e.measureVisible())
}

func (e Explorer) press(name string) (Explorer, tea.Cmd) {
	e.message = ""
	if e.mode == recent {
		return e.pressRecent(name)
	}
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
		if r, ok := e.tree.Selected(); !ok || (r.Depth == 0 && !r.Expanded) {
			return e.goUp(), nil
		}
		e.tree.Collapse()
	case "a":
		e.tree.CycleShow()
	case "/":
		e.mode, e.input = filtering, ""
		e.tree.SetFilter("")
	case "f":
		e.mode, e.input, e.matches, e.pick = finding, "", nil, 0
	case "r":
		e.mode, e.recents, e.pick = recent, e.opts.Store.Recents(), 0
	case "enter":
		return e.open()
	case "esc", "q", "ctrl+c":
		if name == "esc" && e.tree.Filter() != "" {
			e.tree.SetFilter("")
			return e, nil
		}
		return e.leave(name)
	}
	return e, nil
}

// goUp lists the folder above the one listed, with the folder just left open
// and under the cursor. When the folder above cannot be read it stays put.
func (e Explorer) goUp() Explorer {
	parent := filepath.Dir(e.opts.Root)
	if e.opts.OpenDir == nil || parent == e.opts.Root {
		return e
	}
	fsys, err := e.opts.OpenDir(parent)
	if err != nil {
		e.message = "cannot go up: " + err.Error()
		return e
	}
	e.tree.Reroot(fsys, filepath.Base(e.opts.Root))
	e.opts.Root = parent
	if e.opts.RootChanged != nil {
		e.opts.RootChanged(parent)
	}
	e.tree.SetParentRow(filepath.Dir(parent) != parent)
	return e
}

// leave goes back to the reader the explorer was opened from, or quits. Esc
// alone does not quit.
func (e Explorer) leave(name string) (Explorer, tea.Cmd) {
	switch {
	case e.opts.Back != nil:
		return e, e.opts.Back()
	case name != "esc":
		return e, e.done("")
	}
	return e, nil
}

func (e Explorer) pressRecent(name string) (Explorer, tea.Cmd) {
	switch name {
	case "j", "down":
		e.pick = min(e.pick+1, len(e.recents)-1)
	case "k", "up":
		e.pick = max(e.pick-1, 0)
	case "r", "esc":
		e.mode, e.top = browsing, 0
	case "enter":
		if e.pick < len(e.recents) {
			return e, e.done(e.recents[e.pick])
		}
	case "q", "ctrl+c":
		return e.leave(name)
	}
	return e, nil
}

// typing is a key while the filter or the find is asking for text. Letters are
// text, so only the arrows move the cursor.
func (e Explorer) typing(msg tea.KeyPressMsg) (Explorer, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return e.supersede().leave("ctrl+c")
	case "esc":
		if e.mode == filtering {
			e.tree.SetFilter("")
		}
		e.mode, e.matches, e.top = browsing, nil, 0
		e = e.supersede()
	case "enter":
		if e.mode == filtering {
			e.mode = browsing
			return e, nil
		}
		return e.openMatch()
	case "up", "ctrl+p":
		return e.move(-1), nil
	case "down", "ctrl+n":
		return e.move(1), nil
	case "backspace":
		if r := []rune(e.input); len(r) > 0 {
			e.input = string(r[:len(r)-1])
		}
		return e.retext()
	default:
		if msg.Text == "" {
			return e, nil
		}
		e.input += msg.Text
		return e.retext()
	}
	return e, nil
}

func (e Explorer) move(d int) Explorer {
	if e.mode == filtering {
		e.tree.Move(d)
	} else {
		e.pick = max(0, min(e.pick+d, len(e.matches)-1))
	}
	return e
}

// retext applies the text just typed: the filter at once, the find in the
// background so typing never waits on a big tree.
func (e Explorer) retext() (Explorer, tea.Cmd) {
	if e.mode == filtering {
		e.tree.SetFilter(e.input)
		return e, nil
	}
	e = e.supersede()
	e.matches, e.pick, e.truncated = nil, 0, false
	if e.input == "" {
		return e, nil
	}
	ctx, stop := context.WithCancel(context.Background())
	e.stop = stop
	query, text, fsys, show := e.query, e.input, e.tree.FS(), e.tree.Show()
	return e, func() tea.Msg { return explorerFoundMsg{query, explorer.Find(ctx, fsys, text, show)} }
}

// supersede ends the find that is running, if any, and drops its answer, which
// is for a query nobody is waiting on.
func (e Explorer) supersede() Explorer {
	if e.stop != nil {
		e.stop()
		e.stop = nil
	}
	e.query++
	return e
}

// openMatch acts on the match under the cursor: a folder is shown in the tree
// and a file is opened as it would be there.
func (e Explorer) openMatch() (Explorer, tea.Cmd) {
	if e.pick >= len(e.matches) {
		return e, nil
	}
	m := e.matches[e.pick].Entry
	e.mode, e.matches, e.top = browsing, nil, 0
	e = e.supersede()
	if m.Dir {
		e.tree.Reveal(m.Path, true)
		return e, nil
	}
	return e.openFile(m)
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

// open acts on the row under the cursor: a directory opens or closes, and a
// file is opened.
func (e Explorer) open() (Explorer, tea.Cmd) {
	row, ok := e.tree.Selected()
	switch {
	case !ok:
	case row.Path == explorer.ParentPath:
		return e.goUp(), nil
	case row.Dir && row.Expanded:
		e.tree.Collapse()
	case row.Dir:
		e.tree.Expand()
	default:
		return e.openFile(row.Entry)
	}
	return e, nil
}

// openFile sends text to the reader, and anything else to the system viewer.
func (e Explorer) openFile(f explorer.Entry) (Explorer, tea.Cmd) {
	switch {
	case f.Kind.Readable():
		return e, e.done(e.onDisk(f.Path))
	case e.opts.Opener == nil:
		e.message = "no system viewer found to open " + f.Name
		return e, nil
	}
	return e, tea.ExecProcess(e.opts.Opener(e.onDisk(f.Path)), func(err error) tea.Msg { return explorerViewedMsg{err} })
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
	c := e.cursor()
	e.top = max(0, min(e.top, c, e.count()-rows))
	if c >= e.top+rows {
		e.top = c - rows + 1
	}
	return e
}

// measureVisible asks for the word count and progress of the files in the
// window that have none yet.
func (e Explorer) measureVisible() tea.Cmd {
	var cmds []tea.Cmd
	rows := e.listed()
	fsys := e.tree.FS() // the tree may be re-rooted before the command runs
	for i := e.top; i < min(e.top+e.listRows(), len(rows)); i++ {
		r := rows[i]
		disk := e.onDisk(r.Path)
		if _, asked := e.progress[disk]; asked || r.Dir || !r.Kind.Readable() || r.Size == 0 {
			continue
		}
		e.progress[disk] = explorerProgressMsg{path: disk}
		cmds = append(cmds, func() tea.Msg {
			p, err := explorer.Measure(e.opts.Store, fsys, r.Path, disk)
			return explorerProgressMsg{disk, p, err, true}
		})
	}
	return tea.Batch(cmds...)
}

// listed is the rows of files and folders the screen lists, which the recents
// are not: they come from anywhere, so the tree knows nothing about them.
func (e Explorer) listed() []explorer.Row {
	if e.mode != finding {
		return e.tree.Rows()
	}
	rows := make([]explorer.Row, len(e.matches))
	for i, m := range e.matches {
		rows[i] = explorer.Row{Entry: m.Entry}
	}
	return rows
}

func (e Explorer) count() int {
	if e.mode == recent {
		return len(e.recents)
	}
	return len(e.listed())
}

func (e Explorer) cursor() int {
	if e.mode == browsing || e.mode == filtering {
		return e.tree.Cursor()
	}
	return e.pick
}

func (e Explorer) header() string {
	switch e.mode {
	case filtering:
		return "osmo  filter: " + e.input + "_"
	case finding:
		return "osmo  find: " + e.input + "_"
	case recent:
		return "osmo  recent documents"
	}
	head := "osmo  show: " + e.tree.Show().String()
	if f := e.tree.Filter(); f != "" {
		head += "  filter: " + f
	}
	return head + "  " + e.opts.Root
}

func (e Explorer) footer() string {
	switch e.mode {
	case filtering:
		return "type to filter  enter keep  esc clear"
	case finding:
		if e.truncated {
			return fmt.Sprintf("only the best %d are listed: type more to narrow  esc back", explorer.MaxFindResults)
		}
		return "type to find  up/down choose  enter open  esc back"
	case recent:
		return "j/k move  enter open  r back  q " + e.leaveWord()
	}
	return "j/k move  enter open  h/l fold/up  a show  q " + e.leaveWord() + "  / filter  f find  r recent"
}

func (e Explorer) leaveWord() string {
	if e.opts.Back != nil {
		return "back"
	}
	return "quit"
}

func (e Explorer) nothingListed() string {
	switch {
	case e.mode == recent:
		return "no recent documents"
	case e.mode == finding && e.input == "":
		return "type to find a file or folder"
	case e.mode == finding:
		return "no match"
	case e.tree.Filter() != "":
		return "nothing matches the filter"
	}
	return "nothing to show: press a to show more kinds of file"
}

func (e Explorer) Render() string {
	if e.width <= 0 || e.height <= 0 {
		return ""
	}
	lines := make([]string, 0, e.height)
	if e.height >= 3 {
		lines = append(lines, padCells(e.header(), e.width))
	}
	count := e.count()
	for i := e.top; i < e.top+e.listRows(); i++ {
		switch {
		case i < count:
			lines = append(lines, e.item(i))
		case i == 0:
			lines = append(lines, padCells("  "+e.nothingListed(), e.width))
		default:
			lines = append(lines, padCells("", e.width))
		}
	}
	if e.height >= 2 {
		footer := e.message
		if footer == "" {
			footer = e.footer()
		}
		lines = append(lines, padCells(footer, e.width))
	}
	return strings.Join(lines, "\n")
}

func (e Explorer) item(i int) string {
	selected := i == e.cursor()
	if e.mode == recent {
		label := e.recents[i]
		if rel, err := filepath.Rel(e.opts.Root, label); err == nil && !strings.HasPrefix(rel, "..") {
			label = filepath.ToSlash(rel)
		}
		return e.row(selected, label, "", true)
	}
	r := e.listed()[i]
	label := strings.Repeat("  ", r.Depth) + r.Name
	if e.mode == finding {
		label = r.Path
	}
	if r.Dir {
		label += "/"
	}
	return e.row(selected, label, e.info(r), r.Dir || r.Kind.Readable())
}

// row is exactly the width of the screen. Styling comes after the padding: the
// cell counting would take the escape codes for text.
func (e Explorer) row(selected bool, label, info string, bright bool) string {
	mark := "  "
	if selected {
		mark = "> "
	}
	left := padCells(mark+label, max(e.width-cellWidth(info)-1, 0))
	line := left + " " + info
	if !e.opts.Color {
		return padCells(line, e.width)
	}
	style := fg(244)
	switch {
	case selected:
		style = style.Reverse(true)
	case bright:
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
	case r.Kind == doc.TooLarge:
		return "too large"
	case !r.Kind.Readable():
		return "not text"
	case r.Kind == doc.Empty:
		return words(0)
	}
	p, ok := e.progress[e.onDisk(r.Path)]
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
