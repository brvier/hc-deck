// hc-deck shows every herdr-core session and its status, and lets you use them.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/brvier/hc-deck/internal/hc"
	"github.com/brvier/hc-deck/internal/model"
	"github.com/brvier/hc-deck/internal/ui"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	list := flag.Bool("list", false, "print the list as text and exit")
	ver := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *ver {
		fmt.Printf("hc-deck %s (%s)\n", version, commit)
		return
	}
	c := &hc.Client{Socket: hc.SocketPath()}
	var err error
	if *list {
		err = printList(c)
	} else {
		err = ui.Run(c)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hc-deck:", err)
		os.Exit(1)
	}
}

func printList(c *hc.Client) error {
	snap, err := c.Snapshot(context.Background())
	if err != nil {
		return err
	}
	for _, m := range model.Build(snap, nil) {
		fmt.Println(strings.TrimSpace(m.Title + "  " + m.State))
		for _, sp := range m.Spaces {
			fmt.Println("  " + sp.Name)
			for _, s := range sp.Sessions {
				line := fmt.Sprintf("    %s%-4s %-24s %-8s %s", strings.Repeat("  ", s.Depth), s.Local, s.Program, s.State, s.Cwd)
				fmt.Println(strings.TrimRight(line, " "))
			}
		}
	}
	return nil
}
