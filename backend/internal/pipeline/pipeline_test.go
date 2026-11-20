package pipeline

import (
	"slices"
	"testing"
)

func stepLabels(steps []Step) []string {
	labels := make([]string, len(steps))
	for i, step := range steps {
		labels[i] = step.label
	}
	return labels
}

func TestSteps(t *testing.T) {
	tests := []struct {
		name  string
		steps []Step
		want  []string
	}{
		{"import -dry-run", Import(nil, Options{DryRun: true}), []string{"read companies", "load map", "place companies"}},
		{"import", Import(nil, Options{}), []string{"read companies", "load map", "place companies", "store companies", "store filters"}},
		{"import -dry-run -anaf", Import(nil, Options{WithANAF: true, DryRun: true}), []string{"read companies", "read taxpayer status", "load map", "place companies"}},
		{"anaf", Taxpayers(Options{}), []string{"read companies", "queue for ANAF"}},
		{"snapshot", Snapshot(nil, Options{}), []string{"publish snapshots"}},
	}
	for _, tt := range tests {
		if got := stepLabels(tt.steps); !slices.Equal(got, tt.want) {
			t.Errorf("%s: steps %q, want %q", tt.name, got, tt.want)
		}
	}
}
