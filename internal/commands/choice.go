package commands

import (
	"bufio"
	"context"
	"errors"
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
	return flow.Choice{
		PickCopy: func(copies []string) (string, error) {
			row, err := d.pick(ctx, mapSlice(copies, copyRow), "")
			return row.Key, err
		},
		AskName: func() (string, error) { return askLine(bufio.NewReader(d.Stdin), d.Stderr, "Work copy name") },
	}
}

func copyRow(branch string) picker.Row {
	return picker.Row{Key: branch, Label: path.Base(branch)}
}

// askLine prompts for one line; EOF yields an empty answer, any other read error is returned.
func askLine(in *bufio.Reader, out io.Writer, prompt string) (string, error) {
	_, _ = fmt.Fprintf(out, "%s: ", prompt)
	line, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
