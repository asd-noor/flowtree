package commands

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"path"
	"strings"

	"flowtree/internal/flow"
	"flowtree/internal/picker"
)

// choice is what `task checkout` and `switch` may ask the user: nothing without a terminal.
func (d Deps) choice(ctx context.Context) flow.Choice {
	if !d.IsTTY() {
		return flow.Choice{}
	}
	in := bufio.NewReader(d.Stdin) // one reader, so buffered input is not lost between prompts
	return flow.Choice{
		PickCopy: func(copies []string) (string, error) {
			row, err := d.pick(ctx, mapSlice(copies, copyRow), "")
			return row.Key, err
		},
		AskName: func() (string, error) { return askLine(in, d.Stderr, "Work copy name"), nil },
	}
}

func copyRow(branch string) picker.Row {
	return picker.Row{Key: branch, Label: path.Base(branch)}
}

// askLine prompts for one line; EOF yields an empty answer.
func askLine(in *bufio.Reader, out io.Writer, prompt string) string {
	_, _ = fmt.Fprintf(out, "%s: ", prompt)
	line, _ := in.ReadString('\n')
	return strings.TrimSpace(line)
}
