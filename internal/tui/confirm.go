package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	ghterm "github.com/charmbracelet/x/term"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/text"
)

// ConfirmLaunch asks whether to launch p, naming its full path and Unity
// version. It writes straight to w (no bubbletea or colour probe) so it shows
// without delay. Only y confirms; Enter, n, Esc and Ctrl+C decline, matching
// the capital N in [y/N]. Escape sequences (arrow keys, terminal focus reports)
// are ignored. After it returns it clears its lines.
func ConfirmLaunch(ctx context.Context, r io.Reader, w io.Writer, p core.Project) (bool, error) {
	title, version := text.Sanitize(p.DisplayTitle()), text.Sanitize(p.Version)
	heading := "Launch " + title
	if version != "" {
		heading += " (" + version + ")"
	}
	// Raw mode belongs on stdin (the input console handle), never on stderr.
	stdinFile, isStdinFile := r.(*os.File)
	raw := isStdinFile && ghterm.IsTerminal(stdinFile.Fd())
	var old *ghterm.State
	if raw {
		var err error
		if old, err = ghterm.MakeRaw(stdinFile.Fd()); err != nil {
			return false, err
		}
	}
	defer func() {
		if raw {
			ghterm.Restore(stdinFile.Fd(), old) //nolint:errcheck
		}
	}()

	fmt.Fprintf(w, "%s\r\n  %s\r\n[y/N] ", heading, text.Sanitize(p.Path))

	chunks := make(chan []byte, 16)
	go func() {
		buf := make([]byte, 64)
		for {
			n, err := r.Read(buf[:])
			if n > 0 {
				b := make([]byte, n)
				copy(b, buf[:n])
				chunks <- b
			}
			if err != nil {
				close(chunks)
				return
			}
		}
	}()

	answer, ok := waitConfirmKey(ctx, chunks)
	if raw {
		ghterm.Restore(stdinFile.Fd(), old) //nolint:errcheck
	}
	// Clear the prompt so only the outcome stays in the scrollback.
	fmt.Fprint(w, "\x1b[2A\r\x1b[J")
	return answer && ok, nil
}

// waitConfirmKey reads from chunks until a y/n key is decided or input ends.
func waitConfirmKey(ctx context.Context, chunks <-chan []byte) (bool, bool) {
	var pending []byte
	var timer *time.Timer
	var tick <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return false, false
		case <-tick:
			if string(pending) == "\x1b" {
				return false, true // a lone Esc press
			}
			pending = nil
			tick = nil
		case b, open := <-chunks:
			if !open {
				// EOF after a lone Esc is still an Esc press (e.g. piped input).
				if string(pending) == "\x1b" {
					return false, true
				}
				return false, false
			}
			pending = append(pending, b...)
			for len(pending) > 0 {
				// CSI sequence: ESC [ ... final byte in 0x40..0x7E
				if pending[0] == 0x1b && len(pending) > 1 && pending[1] == '[' {
					end := -1
					for i := 2; i < len(pending); i++ {
						if pending[i] >= 0x40 && pending[i] <= 0x7e {
							end = i
							break
						}
					}
					if end < 0 {
						if len(pending) >= 32 {
							pending = pending[:0]
						}
						break // need more bytes (or drop runaway sequence)
					}
					pending = pending[end+1:]
					continue
				}
				// SS3 sequence: ESC O <key>
				if pending[0] == 0x1b && len(pending) > 1 && pending[1] == 'O' {
					if len(pending) < 3 {
						break
					}
					pending = pending[3:]
					continue
				}
				if pending[0] == 0x1b && len(pending) == 1 {
					// Might be a bare Esc or the start of a sequence; give it 30 ms.
					if timer == nil {
						timer = time.NewTimer(30 * time.Millisecond)
					} else {
						timer.Reset(30 * time.Millisecond)
					}
					tick = timer.C
					break
				}
				if tick != nil {
					tick = nil
				}
				c := pending[0]
				pending = pending[1:]
				switch c {
				case 'y', 'Y':
					return true, true
				case '\r', '\n', 'n', 'N', 0x03, 0x1b: // Enter, n, Ctrl+C or lone Esc
					return false, true
				}
				// any other key outside an escape burst: ignore
			}
		}
	}
}
