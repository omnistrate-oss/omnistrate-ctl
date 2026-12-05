package instance

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"
)

// workflowProgressInteractive reports whether the interactive progress display can be used.
// The bubbletea display opens /dev/tty, which fails for scripts and CI.
func workflowProgressInteractive() bool {
	return fileDescriptorIsTerminal(os.Stdin) && fileDescriptorIsTerminal(os.Stdout)
}

func fileDescriptorIsTerminal(file *os.File) bool {
	if file == nil {
		return false
	}
	fd := file.Fd()
	if fd > uintptr(^uint(0)>>1) {
		return false
	}
	return term.IsTerminal(int(fd))
}

// runPlainWorkflowProgress polls the workflow and prints one plain line per new event and per
// status change until the workflow is done. It needs no terminal.
func runPlainWorkflowProgress(
	ctx context.Context,
	out io.Writer,
	fetch func(context.Context) (workflowProgressSnapshot, error),
	pollInterval time.Duration,
) error {
	seenEvents := make(map[string]bool)
	lastStatus := ""

	for {
		snapshot, err := fetch(ctx)
		if err != nil {
			return err
		}

		for _, event := range snapshot.Events {
			if seenEvents[event.Key] {
				continue
			}
			seenEvents[event.Key] = true
			name := event.ResourceName
			if name == "" {
				name = event.ResourceKey
			}
			if text := event.plainString(); text != "" {
				fmt.Fprintf(out, "[%s] %s: %s\n", time.Now().UTC().Format(time.RFC3339), name, text)
			}
		}

		status := fmt.Sprintf("%s %d%%", snapshot.WorkflowStatus, snapshot.OverallPercent)
		if status != lastStatus {
			lastStatus = status
			fmt.Fprintf(out, "[%s] workflow status: %s\n", time.Now().UTC().Format(time.RFC3339), status)
		}

		if snapshot.Done {
			if snapshot.Failed {
				if snapshot.FailureMessage != "" {
					return fmt.Errorf("%s", snapshot.FailureMessage)
				}
				return fmt.Errorf("with status: %s", snapshot.WorkflowStatus)
			}
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}
