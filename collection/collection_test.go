package collection_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/gabrielsouto/vereda/collection"
)

func TestTakeAndMapReadOnlyWhatIsUsed(t *testing.T) {
	broken := errors.New("falha da origem")
	var reads, transforms int
	source := func(yield func(int, error) bool) {
		for _, item := range []int{3, 1} {
			reads++
			if !yield(item, nil) {
				return
			}
		}
		reads++
		yield(0, broken)
	}
	mapped := collection.Map(source, func(n int) (int, error) {
		transforms++
		return n * 10, nil
	})
	empty, err := collection.Collect(collection.Take(mapped, 0))
	if err != nil || empty == nil || len(empty) != 0 || reads != 0 {
		t.Fatalf("take(0) = %v, %v, leituras = %d", empty, err, reads)
	}
	limited := collection.Take(mapped, 2)
	for run := 1; run <= 2; run++ {
		items, err := collection.Collect(limited)
		if err != nil || !slices.Equal(items, []int{30, 10}) || reads != 2*run || transforms != 2*run {
			t.Fatalf("percurso %d = %v, %v, leituras = %d, transformações = %d", run, items, err, reads, transforms)
		}
	}
	if items, err := collection.Collect(mapped); items != nil || !errors.Is(err, broken) || reads != 7 || transforms != 6 {
		t.Fatalf("erro da origem = %v, %v, leituras = %d, transformações = %d", items, err, reads, transforms)
	}

	badTransform := errors.New("falha da transformação")
	transforms = 0
	mapped = collection.Map(collection.FromSlice([]int{1, 2}), func(n int) (int, error) {
		transforms++
		return n, badTransform
	})
	if items, err := collection.Collect(mapped); items != nil || !errors.Is(err, badTransform) || transforms != 1 {
		t.Fatalf("erro da transformação = %v, %v, transformações = %d", items, err, transforms)
	}
}
