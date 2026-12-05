package instance

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunPlainWorkflowProgress_PrintsLinesAndSucceeds(t *testing.T) {
	snapshots := []workflowProgressSnapshot{
		{
			WorkflowStatus: "RUNNING",
			OverallPercent: 40,
			Events:         []workflowProgressEvent{{Key: "a", ResourceName: "cnpg", Section: "Deploy", Action: "Creating pods"}},
		},
		{
			WorkflowStatus: "SUCCESS",
			OverallPercent: 100,
			Done:           true,
			Events: []workflowProgressEvent{
				{Key: "a", ResourceName: "cnpg", Section: "Deploy", Action: "Creating pods"},
				{Key: "b", ResourceName: "cnpg", Section: "Deploy", Action: "Pods ready"},
			},
		},
	}
	i := 0
	fetch := func(context.Context) (workflowProgressSnapshot, error) {
		s := snapshots[i]
		i++
		return s, nil
	}

	var out bytes.Buffer
	err := runPlainWorkflowProgress(context.Background(), &out, fetch, 0)
	require.NoError(t, err)

	text := out.String()
	require.Equal(t, 1, strings.Count(text, "Creating pods"), "events must be printed once")
	require.Contains(t, text, "Pods ready")
	require.Contains(t, text, "100%")
	require.NotContains(t, text, "\x1b[", "plain output must not contain escape codes")
}

func TestRunPlainWorkflowProgress_ReturnsFailure(t *testing.T) {
	fetch := func(context.Context) (workflowProgressSnapshot, error) {
		return workflowProgressSnapshot{WorkflowStatus: "FAILED", Done: true, Failed: true, FailureMessage: "boom"}, nil
	}
	var out bytes.Buffer
	err := runPlainWorkflowProgress(context.Background(), &out, fetch, 0)
	require.EqualError(t, err, "boom")
}

func TestRunPlainWorkflowProgress_ReturnsFetchError(t *testing.T) {
	fetch := func(context.Context) (workflowProgressSnapshot, error) {
		return workflowProgressSnapshot{}, errors.New("api down")
	}
	var out bytes.Buffer
	err := runPlainWorkflowProgress(context.Background(), &out, fetch, 0)
	require.EqualError(t, err, "api down")
}

func TestRunPlainWorkflowProgress_StopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	fetch := func(context.Context) (workflowProgressSnapshot, error) {
		cancel()
		return workflowProgressSnapshot{WorkflowStatus: "RUNNING"}, nil
	}
	var out bytes.Buffer
	err := runPlainWorkflowProgress(ctx, &out, fetch, 0)
	require.ErrorIs(t, err, context.Canceled)
}
