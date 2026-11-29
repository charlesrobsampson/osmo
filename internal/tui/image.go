package tui

import (
	"cmp"
	"errors"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

type imageStage int

const (
	imageIdle    imageStage = iota
	imageLoading            // reading the file
	imageShown              // drawn in the reader
	imageViewed             // handed to the system viewer
	imageText               // nothing can draw it: alt text and path
	imageFailed
)

// imageState is the image of the open block. at is the index of its block, so
// a late answer for a block the reader has left is dropped.
type imageState struct {
	stage      imageStage
	at         int
	text       string // the error, or what to say instead of the image
	id         int
	w, h       int    // pixels
	transmit   string // the image, until the terminal has it
	sent       bool   // the terminal holds the image, so it has to be deleted
	cols, rows int    // cells the image is placed over
}

// imageLoadedMsg is the answer to loadImage.
type imageLoadedMsg struct {
	owner  *timing.Engine
	at     int
	mode   block.Mode
	img    block.Loaded
	viewer *exec.Cmd
	text   string
	err    error
}

// imageViewedMsg says the viewer has exited.
type imageViewedMsg struct {
	owner *timing.Engine
	at    int
	err   error
}

// loadImage finds and reads the image off the update loop, and for the viewer
// makes the command to run.
func (m Model) loadImage(b doc.Block, at int) tea.Cmd {
	c, opener, dir, owner, resolve := m.opts.Caps, m.opts.ImageOpener, m.opts.ImageDir, m.engine, m.opts.ImageResolver
	return func() tea.Msg {
		img, err := block.ParseImage(b.Raw)
		if err != nil {
			return imageLoadedMsg{owner: owner, at: at, err: err}
		}
		msg := imageLoadedMsg{owner: owner, at: at, mode: block.Choose(c, img.Src, opener != nil)}
		fromBook := strings.HasPrefix(img.Src, doc.EPUBImageSource)
		if msg.mode == block.Text || (fromBook && resolve == nil) {
			msg.mode = block.Text
			msg.text = strings.TrimSpace(img.Alt + "  " + img.Src)
			if fromBook {
				msg.text = cmp.Or(img.Alt, "image")
			}
			return msg
		}
		var path string
		if fromBook {
			path, err = resolve(img.Src)
		} else {
			path, err = block.Resolve(dir, img.Src)
		}
		if err == nil && msg.mode == block.Inline {
			msg.img, err = block.Load(path)
			// The extension said a picture and the content says otherwise:
			// the viewer may know the format.
			if errors.Is(err, block.ErrFormat) && opener != nil {
				msg.mode, err = block.Viewer, nil
			}
		}
		if err != nil {
			msg.err = err
		} else if msg.mode == block.Viewer {
			msg.viewer, msg.text = opener(path), img.Alt
		}
		return msg
	}
}

func (m Model) imageLoaded(msg imageLoadedMsg) (Model, tea.Cmd) {
	st := ext[blockState](m, blockExt)
	im := &st.image
	if !st.open || im.stage != imageLoading || im.at != msg.at {
		return m, nil
	}
	var cmd tea.Cmd
	switch {
	case msg.err != nil:
		im.stage, im.text = imageFailed, msg.err.Error()
	case msg.mode == block.Text:
		im.stage, im.text = imageText, msg.text
	case msg.mode == block.Viewer:
		im.stage, im.text = imageViewed, msg.text
		cmd = tea.ExecProcess(msg.viewer, func(err error) tea.Msg { return imageViewedMsg{msg.owner, msg.at, err} })
	default:
		im.stage, im.w, im.h = imageShown, msg.img.W, msg.img.H
		im.id = msg.at%block.MaxImageID + 1
		im.transmit = block.Transmit(im.id, msg.img.PNG)
	}
	setExt(&m, blockExt, st)
	return m, cmd
}

func (m Model) imageViewed(msg imageViewedMsg) Model {
	st := ext[blockState](m, blockExt)
	if st.open && st.image.stage == imageViewed && st.image.at == msg.at && msg.err != nil {
		st.image.stage, st.image.text = imageFailed, "the viewer failed: "+msg.err.Error()
		setExt(&m, blockExt, st)
	}
	return m
}

// readerArea is the size of the reader pane.
func (m Model) readerArea() (rows, width int) {
	for _, p := range m.place(m.paused()) {
		if p.Slot == layout.SlotReader {
			return p.Rect.H, p.Rect.W
		}
	}
	return 0, 0
}

// syncImage keeps the terminal in step with the state: the image is sent and
// placed once there is room for it, placed again when the room changes, and
// deleted when its block is no longer open. It is the only place that writes
// to the terminal for images, as one string, so the order is kept.
func (m Model) syncImage() (Model, tea.Cmd) {
	st := ext[blockState](m, blockExt)
	im := st.image
	if im.stage == imageIdle {
		return m, nil
	}
	var raw string
	if !st.open || st.openAt != im.at {
		if im.sent {
			raw = block.Delete(im.id)
		}
		st.image = imageState{}
	} else if im.stage == imageShown {
		rows, width := m.readerArea()
		cols, r := block.Fit(im.w, im.h, width, rows-1)
		if cols == im.cols && r == im.rows {
			return m, nil
		}
		if cols > 0 {
			raw = im.transmit + block.Place(im.id, cols, r)
			im.transmit, im.sent = "", true
		}
		im.cols, im.rows = cols, r
		st.image = im
	} else {
		return m, nil
	}
	setExt(&m, blockExt, st)
	if raw == "" {
		return m, nil
	}
	return m, tea.Raw(raw)
}

// imageRows fills the area below the header of an open image block.
func (m Model) imageRows(out []string, width int) []string {
	im := ext[blockState](m, blockExt).image
	rows := len(out)
	middle := wordRow(rows)
	switch im.stage {
	case imageShown:
		if im.cols == 0 {
			out[middle] = centered("too small for the image", width)
			break
		}
		top := 1 + (rows-1-im.rows)/2
		for i, line := range block.Placeholders(im.id, im.cols, im.rows) {
			if top+i >= rows {
				break
			}
			out[top+i] = strings.Repeat(" ", (width-im.cols)/2) + line
		}
	case imageViewed:
		out[middle] = centered("opened in the viewer", width)
		if im.text != "" {
			out[middle] = centered("opened in the viewer"+sep+im.text, width)
		}
	case imageText:
		out[middle] = centered(im.text, width)
		if middle+2 < rows {
			out[middle+2] = centered("this terminal cannot draw images", width)
		}
	case imageFailed:
		for i, line := range wordWrap("cannot show the image: "+im.text, width) {
			if middle+i < rows {
				out[middle+i] = centered(line, width)
			}
		}
	}
	return out
}

// wordWrap breaks s into lines of at most width cells; a word wider than that
// is left for centered to cut.
func wordWrap(s string, width int) []string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && cellWidth(line)+1+cellWidth(w) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return append(lines, line)
}
