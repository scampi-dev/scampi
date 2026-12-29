// SPDX-License-Identifier: GPL-3.0-only

package dag

import (
	"slices"
	"testing"

	"scampi.dev/scampi/internal/diagnostic/result"
)

func stepIndices(layer []Step) []int {
	out := make([]int, len(layer))
	for i, s := range layer {
		out[i] = s.Index
	}
	return out
}

func opIndices(ops []result.PlannedOp) []int {
	out := make([]int, len(ops))
	for i, op := range ops {
		out[i] = op.Index
	}
	return out
}

func Test_Build_OrdersStepLayers(t *testing.T) {
	detail := result.PlanDetail{Steps: []result.PlannedStep{
		{Index: 2, Kind: "copy", DependsOn: []int{1}},
		{Index: 1, Kind: "dir"},
		{Index: 3, Kind: "copy", DependsOn: []int{2}},
	}}

	got := Build(detail)

	if len(got.StepLayers) != 3 {
		t.Fatalf("Build layers = %d, want 3: %+v", len(got.StepLayers), got.StepLayers)
	}
	for i, want := range []int{1, 2, 3} {
		if gotIdx := stepIndices(got.StepLayers[i]); !slices.Equal(gotIdx, []int{want}) {
			t.Errorf("layer %d = %v, want [%d]", i, gotIdx, want)
		}
	}
	if got.StepLayers[0][0].Kind != "dir" {
		t.Errorf("layer 0 kind = %q, want dir", got.StepLayers[0][0].Kind)
	}
}

func Test_Build_OrdersIndependentStepsTogether(t *testing.T) {
	// Input order is shuffled; independent roots share one layer, sorted
	// by index for stable rendering.
	detail := result.PlanDetail{Steps: []result.PlannedStep{
		{Index: 5, Kind: "copy"},
		{Index: 4, Kind: "dir"},
		{Index: 6, Kind: "copy", DependsOn: []int{4, 5}},
	}}

	got := Build(detail)

	if len(got.StepLayers) != 2 {
		t.Fatalf("Build layers = %d, want 2", len(got.StepLayers))
	}
	if idx := stepIndices(got.StepLayers[0]); !slices.Equal(idx, []int{4, 5}) {
		t.Errorf("layer 0 = %v, want [4 5]", idx)
	}
	if idx := stepIndices(got.StepLayers[1]); !slices.Equal(idx, []int{6}) {
		t.Errorf("layer 1 = %v, want [6]", idx)
	}
}

func Test_Build_OrdersOpsIntoLayers(t *testing.T) {
	detail := result.PlanDetail{Steps: []result.PlannedStep{
		{Index: 1, Kind: "copy", Ops: []result.PlannedOp{
			{Index: 11, DisplayID: "write", DependsOn: []int{10}},
			{Index: 10, DisplayID: "open"},
			{Index: 12, DisplayID: "close", DependsOn: []int{11}},
		}},
	}}

	got := Build(detail)

	if len(got.StepLayers) != 1 {
		t.Fatalf("step layers = %d, want 1", len(got.StepLayers))
	}
	step := got.StepLayers[0][0]
	if len(step.Layers) != 3 {
		t.Fatalf("op layers = %d, want 3: %+v", len(step.Layers), step.Layers)
	}
	for i, want := range []int{10, 11, 12} {
		if idx := opIndices(step.Layers[i]); !slices.Equal(idx, []int{want}) {
			t.Errorf("op layer %d = %v, want [%d]", i, idx, want)
		}
	}
}

func Test_Build_HandlesEmptyPlan(t *testing.T) {
	got := Build(result.PlanDetail{})
	if len(got.StepLayers) != 0 {
		t.Errorf("Build(empty).StepLayers = %v, want none", got.StepLayers)
	}
}

func Test_FlattenLayers_ReturnsAllOpsInLayerOrder(t *testing.T) {
	layers := [][]result.PlannedOp{
		{{Index: 2}, {Index: 1}},
		{{Index: 3}},
	}

	got := FlattenLayers(layers)

	if idx := opIndices(got); !slices.Equal(idx, []int{2, 1, 3}) {
		t.Errorf("FlattenLayers = %v, want [2 1 3]", idx)
	}
	if got := FlattenLayers(nil); len(got) != 0 {
		t.Errorf("FlattenLayers(nil) = %v, want empty", got)
	}
}

func Test_BuildDepTree_MapsChildren(t *testing.T) {
	ops := []result.PlannedOp{
		{Index: 1},
		{Index: 2, DependsOn: []int{1}},
		{Index: 3, DependsOn: []int{1}},
		{Index: 4, DependsOn: []int{2, 3}},
	}

	tree := BuildDepTree(ops)

	if got := opIndices(tree[1]); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("children of 1 = %v, want [2 3]", got)
	}
	if got := opIndices(tree[2]); !slices.Equal(got, []int{4}) {
		t.Errorf("children of 2 = %v, want [4]", got)
	}
	if _, ok := tree[4]; ok {
		t.Errorf("children of leaf 4 = %v, want absent", tree[4])
	}
}

func Test_FindRoots_ReturnsDependencyFreeOps(t *testing.T) {
	ops := []result.PlannedOp{
		{Index: 1},
		{Index: 2, DependsOn: []int{1}},
		{Index: 3},
	}

	got := FindRoots(ops)

	if idx := opIndices(got); !slices.Equal(idx, []int{1, 3}) {
		t.Errorf("FindRoots = %v, want [1 3]", idx)
	}
	if got := FindRoots(nil); len(got) != 0 {
		t.Errorf("FindRoots(nil) = %v, want empty", got)
	}
}
