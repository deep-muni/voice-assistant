package voice

import (
	"slices"
	"testing"
)

func TestOnlyTheLastPartOfASoundIsKept(t *testing.T) {
	recent := Recent{Keeps: 3}
	if got := recent.Between(0, 0); len(got) != 0 {
		t.Errorf("before anything was heard: %v", got)
	}
	recent.Add([]float32{0, 1})
	recent.Add([]float32{2, 3, 4})
	for _, example := range []struct {
		start, end int
		want       []float32
	}{{2, 5, []float32{2, 3, 4}}, {3, 4, []float32{3}}, {-1, 3, []float32{2}}, {0, 2, nil}} {
		if got := recent.Between(example.start, example.end); !slices.Equal(got, example.want) {
			t.Errorf("from %d to %d: %v, want %v", example.start, example.end, got, example.want)
		}
	}
	recent.Forget()
	recent.Add([]float32{9})
	if got := recent.Between(0, 1); !slices.Equal(got, []float32{9}) {
		t.Errorf("after forgetting: %v", got)
	}
}
