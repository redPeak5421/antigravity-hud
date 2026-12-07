package dashboard

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

// DumpTab renders a single deterministic snapshot of tab (1..4) without opening a TTY.
func DumpTab(opts Options, tab int, width, height int) (core.RenderOutput, error) {
	if tab < 1 || tab > 4 {
		return core.RenderOutput{}, fmt.Errorf("dashboard: invalid --dump-tab %d (expected 1..4)", tab)
	}
	opts.DumpTab = tab
	if width <= 0 {
		width = opts.Width
	}
	if width <= 0 {
		width = 120
	}
	if height <= 0 {
		height = opts.Height
	}
	if height <= 0 {
		height = 30
	}
	st := NewState(opts)
	return RenderFrame(st, width, height), nil
}

// Run launches the fullscreen mouse + keyboard 4-Tab Command Center (or prints a
// deterministic snapshot when opts.DumpTab is 1..4).
func Run(ctx context.Context, opts Options) error {
	if opts.DumpTab >= 1 && opts.DumpTab <= 4 {
		out, err := DumpTab(opts, opts.DumpTab, opts.Width, opts.Height)
		if err != nil {
			return err
		}
		w := opts.Out
		if w == nil {
			w = os.Stdout
		}
		_, err = fmt.Fprintln(w, out.Text)
		return err
	}

	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Register termination signals BEFORE enabling raw mode or alternate screen!
	sigCh := term.WatchTerminationSignals(ctx)

	if f, ok := in.(*os.File); ok {
		inFD := int(f.Fd())
		if term.IsTerminal(inFD) {
			if raw, err := term.EnableRawMode(inFD); err == nil {
				defer func() { _ = raw.Restore() }()
			}
		}
	}

	outFD := -1
	if f, ok := out.(*os.File); ok {
		outFD = int(f.Fd())
	}

	scr := term.NewScreen(out)
	if err := scr.Enter(true, true, true); err != nil {
		return err
	}
	defer func() { _ = scr.Cleanup() }()

	st := NewState(opts)

	getViewport := func() (int, int) {
		if opts.Width > 0 && opts.Height > 0 {
			return opts.Width, opts.Height
		}
		if outFD >= 0 {
			ws := term.GetTerminalSize(outFD)
			w, h := ws.Cols, ws.Rows
			if opts.Width > 0 {
				w = opts.Width
			}
			if opts.Height > 0 {
				h = opts.Height
			}
			return w, h
		}
		return max(100, opts.Width), max(28, opts.Height)
	}

	redraw := func() {
		cols, rows := getViewport()
		frame := RenderFrame(st, cols, rows)
		_ = scr.RenderLinesSync(frame.Lines, cols, rows)
	}
	redraw()

	inputCh := term.StartInputReader(ctx, in)
	resizeCh := term.WatchResize(ctx)
	watchPaths := []string{
		core.SessionStateDir(),
		core.StagedMediaDir(st.SessionID),
		core.PrimaryUserConfigPath(),
	}
	watchCh, _ := term.WatchPaths(ctx, watchPaths...)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-sigCh:
			return nil
		case <-resizeCh:
			redraw()
		case _, ok := <-watchCh:
			if !ok {
				watchCh = nil
				continue
			}
			if opts.Snapshot == nil {
				st.Reload()
				redraw()
			}
		case ev, ok := <-inputCh:
			if !ok {
				return nil
			}
			dirty := st.StepEvent(ev)
			if st.QuitRequested {
				return nil
			}
			if dirty {
				redraw()
			}
		}
	}
}

// RunCLI parses `antigravity-hud dashboard` flags (`--dump-tab <1..4>`, `--tab <1..4>`,
// `--session <id>`, `--width <cols>`, `--height <rows>`) and executes Run.
func RunCLI(ctx context.Context, args []string, base Options) error {
	fs := flag.NewFlagSet("dashboard", flag.ContinueOnError)
	dumpTab := fs.Int("dump-tab", base.DumpTab, "Render tab 1..4 to stdout and exit")
	tab := fs.Int("tab", base.InitialTab, "Initial tab 1..4")
	session := fs.String("session", base.SessionID, "Conversation/session ID")
	width := fs.Int("width", base.Width, "Viewport width override")
	height := fs.Int("height", base.Height, "Viewport height override")
	if err := fs.Parse(args); err != nil {
		return err
	}

	base.DumpTab = *dumpTab
	base.InitialTab = *tab
	base.SessionID = *session
	base.Width = *width
	base.Height = *height
	return Run(ctx, base)
}
