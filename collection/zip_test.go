package collection_test

import (
	"errors"
	"testing"

	"github.com/gabrielsouto/vereda/collection"
)

func TestZipWithStopsBothSources(t *testing.T) {
	leftClosed, rightClosed := 0, 0
	left := func(yield func(int, error) bool) {
		defer func() { leftClosed++ }()
		for _, x := range []int{1, 2, 3} {
			if !yield(x, nil) {
				return
			}
		}
	}
	right := func(yield func(int, error) bool) {
		defer func() { rightClosed++ }()
		for _, x := range []int{10, 20} {
			if !yield(x, nil) {
				return
			}
		}
	}
	assertCollected(t, collection.Zip(left, right), [][2]int{{1, 10}, {2, 20}})
	assertCollected(t, collection.Take(collection.Zip(left, right), 1), [][2]int{{1, 10}})
	if leftClosed != 2 || rightClosed != 2 {
		t.Fatalf("cursores não fechados: %d %d", leftClosed, rightClosed)
	}
	broken := errors.New("falha")
	failing := func(yield func(int, error) bool) {
		yield(0, broken)
	}
	for _, source := range []func(func([2]int, error) bool){
		collection.Zip(left, failing),
		collection.Zip(failing, right),
	} {
		if got, err := collection.Collect(source); got != nil || !errors.Is(err, broken) {
			t.Fatal(got, err)
		}
	}
	combined := collection.ZipWith(left, right, func(a, b int) (int, error) {
		return 0, broken
	})
	if got, err := collection.Collect(combined); got != nil || !errors.Is(err, broken) {
		t.Fatal(got, err)
	}
}
