package workspace

import "github.com/Lance-N3rdlov3/hemux-app/internal/mux"

// Apply builds the layout. If the session already exists it does nothing, so open can just attach.
func Apply(m mux.Multiplexer, l Layout) error {
	if m.HasSession(l.Session) {
		return nil
	}
	var first string
	for i, w := range l.Windows {
		var ids []string
		for j, p := range w.Panes {
			if p.Cmd != "" {
				// When a tool quits (or fails to start) the pane drops to a shell instead of vanishing.
				// The trap keeps this sh alive through a Ctrl-C meant for the tool; the tool still gets the default.
				p.Cmd = "trap : INT; " + p.Cmd + `; exec "${SHELL:-sh}"`
			}
			var id string
			var err error
			switch {
			case i == 0 && j == 0:
				id, err = m.NewSession(l.Session, p.Dir, p.Cmd)
			case j == 0:
				id, err = m.NewWindow(l.Session, w.Name, p.Dir, p.Cmd)
			default:
				id, err = m.Split(ids[p.SplitFrom], p.Horizontal, p.Percent, p.Dir, p.Cmd)
			}
			if err != nil {
				m.Kill(l.Session) // don't leave a half-built session that the next open would just attach to
				return err
			}
			ids = append(ids, id)
		}
		if i == 0 {
			first = ids[0]
			if err := m.RenameWindow(first, w.Name); err != nil {
				m.Kill(l.Session)
				return err
			}
			// Best effort, like hermes-tmux: a user's tmux.conf may forbid these.
			_ = m.SetOption(first, "mouse", "on")
			_ = m.SetOption(first, "main-pane-width", l.MainWidth)
		}
		if w.Layout != "" {
			_ = m.SelectLayout(ids[0], w.Layout)
		}
	}
	return m.SelectPane(first)
}
