// Package hc talks to herdr-core (hc) through its local socket.
package hc

import "encoding/json"

// Status is the last state reported by the program itself (OSC 7501).
type Status struct {
	App   string `json:"app"`
	State string `json:"state"`
	Msg   string `json:"msg"`
	Title string `json:"title"`
}

// Foreground is the program in the foreground of a terminal.
type Foreground struct {
	Name string `json:"name"`
	Cwd  string `json:"cwd"`
}

// Terminal only has the fields in use; the others are ignored.
type Terminal struct {
	Address    string            `json:"address"`
	Name       string            `json:"name"`
	Argv       []string          `json:"argv"`
	Cwd        string            `json:"cwd"`
	State      string            `json:"state"`
	Title      string            `json:"title"`
	Turn       uint64            `json:"turn"`
	Cols       int               `json:"cols"`
	Rows       int               `json:"rows"`
	Parent     string            `json:"parent"`
	Labels     map[string]string `json:"labels"`
	Status     *Status           `json:"status"`
	Foreground *Foreground       `json:"foreground"`
}

// Machine is another machine linked to this core.
type Machine struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Why   string `json:"why"`
}

// Hello is the answer to the first call.
type Hello struct {
	Version string `json:"version"`
	Core    struct {
		Name string `json:"name"`
	} `json:"core"`
	Methods []string `json:"methods"`
}

// AppDoc is the "herdr-app" document: the spaces of the desktop app.
// hc-deck reads it and never writes it.
type AppDoc struct {
	Spaces []Space `json:"spaces"`
}

type Space struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Folder string `json:"folder"`
	Tabs   []Tab  `json:"tabs"`
}

type Tab struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Root Node   `json:"root"`
}

// Node is a layout element: a block or a container.
type Node struct {
	Children []Node          `json:"children"`
	Content  json.RawMessage `json:"content"`
}

// Terminals returns the terminals of the node, in display order.
func (n Node) Terminals() []string {
	var out []string
	var c struct {
		Terminal string `json:"terminal"`
	}
	// Content of another shape (a mod, for instance) is not a terminal.
	if json.Unmarshal(n.Content, &c) == nil && c.Terminal != "" {
		out = append(out, c.Terminal)
	}
	for _, k := range n.Children {
		out = append(out, k.Terminals()...)
	}
	return out
}

// Snapshot is all it takes to draw the list.
type Snapshot struct {
	Core      string
	Version   string
	Terminals []Terminal
	Machines  []Machine
	// Docs is indexed by machine; "" is this core.
	Docs map[string]AppDoc
}
