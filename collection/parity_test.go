package collection_test

import (
	"cmp"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/collection"
)

// TestCakeCollectionParity compara valores observados no CakePHP fixado
// pelo composer.lock da referência. Sem fixture, os testes locais continuam.
func TestCakeCollectionParity(t *testing.T) {
	fixture := os.Getenv("VEREDA_CAKE_COLLECTION_FIXTURE")
	if fixture == "" {
		t.Skip("execute collection-fixture.php na instalação CakePHP de referência")
	}
	type row struct {
		Name string `json:"name"`
		Team string `json:"team"`
		Score int `json:"score"`
	}
	numbers := collection.FromSlice([]int{3, 1, 2, 1, 4, 5})
	rows := collection.FromSlice([]row{{"a", "red", 2}, {"b", "blue", 1}, {"c", "red", 2}})
	odd := func(v int) bool { return v%2 != 0 }
	positive := func(v int) bool { return v > 0 }
	key := func(v int) int { return v }
	team := func(v row) string { return v.Team }
	empty := collection.FromSlice([]int{})
	got := map[string]any{}
	set := func(name string, value any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(name, err)
		}
		got[name] = value
	}
	value, err := collection.Collect(collection.Filter(numbers, odd)); set("filter", value, err)
	value, err = collection.Collect(collection.Reject(numbers, odd)); set("reject", value, err)
	value, err = collection.Collect(collection.Unique(collection.Skip(numbers, 1))); set("unique", value, err)
	chunks, err := collection.Collect(collection.Chunk(numbers, 4)); set("chunk", chunks, err)
	value, err = collection.Collect(collection.Append(collection.Take(numbers, 1), collection.FromSlice([]int{7}))); set("append", value, err)
	value, err = collection.Collect(collection.FlatMap(collection.FromSlice([][]int{{1, 2}, {}, {3}}), collection.FromSlice[int])); set("flat", value, err)
	sorted, err := collection.Collect(collection.SortBy(rows, func(a, b row) int { return cmp.Compare(a.Score, b.Score) })); set("sorted", sorted, err)
	groups, err := collection.GroupBy(rows, team); set("group", groups, err)
	index, err := collection.IndexBy(rows, team); set("index", index, err)
	combined, err := collection.Combine(rows, team, func(v row) string { return v.Name }); set("combine", combined, err)
	counts, err := collection.CountBy(rows, team); set("countBy", counts, err)
	sum, err := collection.SumOf(numbers, key); set("sum", sum, err)
	optional := func(name string, v any, ok bool, err error) {
		if !ok { v = nil }
		set(name, v, err)
	}
	avg, ok, err := collection.AvgOf(numbers, key); optional("avg", avg, ok, err)
	median, ok, err := collection.MedianOf(numbers, key); optional("median", median, ok, err)
	avg, ok, err = collection.AvgOf(empty, key); optional("emptyAvg", avg, ok, err)
	median, ok, err = collection.MedianOf(empty, key); optional("emptyMedian", median, ok, err)
	first, ok, err := collection.First(numbers); optional("first", first, ok, err)
	last, ok, err := collection.Last(numbers); optional("last", last, ok, err)
	flag, err := collection.Every(numbers, positive); set("every", flag, err)
	flag, err = collection.Any(numbers, odd); set("any", flag, err)
	flag, err = collection.Every(empty, positive); set("emptyEvery", flag, err)
	flag, err = collection.Any(empty, positive); set("emptyAny", flag, err)
	flag, err = collection.Contains(numbers, 4); set("contains", flag, err)
	left, right := collection.FromSlice([]int{1, 2, 3}), collection.FromSlice([]int{10, 20})
	zipped, err := collection.Collect(collection.Zip(left, right)); set("zip", zipped, err)
	value, err = collection.Collect(collection.ZipWith(left, right, func(a, b int) (int, error) { return a+b, nil })); set("zipWith", value, err)
	data, err := os.ReadFile(fixture)
	if err != nil { t.Fatal(err) }
	actual, err := json.Marshal(got)
	if err != nil { t.Fatal(err) }
	var expected, result map[string]any
	if err := json.Unmarshal(data, &expected); err != nil { t.Fatal(err) }
	if err := json.Unmarshal(actual, &result); err != nil { t.Fatal(err) }
	for name, want := range expected {
		if !reflect.DeepEqual(result[name], want) {
			t.Errorf("%s: Go %#v; CakePHP %#v", name, result[name], want)
		}
	}
	if len(expected) != len(result) {
		t.Fatalf("quantidade de operações: %d != %d", len(expected), len(result))
	}
}
