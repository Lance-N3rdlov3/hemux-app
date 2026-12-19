// Package legacy embeds the hermes-tmux v0.1.0 zsh plugin so hemux can keep hw/hssh/hd/hk/hsync working.
package legacy

import _ "embed"

const Version = "0.1.0"

//go:embed hermes-tmux/hermes-tmux.plugin.zsh
var plugin []byte

//go:embed hermes-tmux/man/man1/hermes-tmux.1
var manpage []byte

func Plugin() []byte  { return plugin }
func Manpage() []byte { return manpage }
