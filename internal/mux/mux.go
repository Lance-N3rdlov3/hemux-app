// Package mux abstracts the terminal multiplexer. Panes are addressed by stable IDs, never by index.
package mux

type Multiplexer interface {
	HasSession(name string) bool
	NewSession(name, dir, cmd string) (paneID string, err error)
	NewWindow(session, name, dir, cmd string) (paneID string, err error)
	Split(target string, horizontal bool, percent int, dir, cmd string) (paneID string, err error)
	RenameWindow(target, name string) error
	SelectLayout(target, layout string) error
	SetOption(target, key, value string) error
	SelectPane(paneID string) error
	Attach(session string) error
	Detach(session string) error
	Kill(session string) error
}
