package collection

import (
	"cmp"
	"iter"
	"slices"
)

// First e Last distinguem uma coleção vazia de um elemento de valor zero.
func First[T any](source iter.Seq2[T,error]) (T,bool,error) {
	for item,err := range source {
		if err != nil { var zero T; return zero,false,err }
		return item,true,nil
	}
	var zero T
	return zero,false,nil
}

func Last[T any](source iter.Seq2[T,error]) (T,bool,error) {
	var result T
	found := false
	for item,err := range source {
		if err != nil { var zero T; return zero,false,err }
		result,found = item,true
	}
	return result,found,nil
}

func Any[T any](source iter.Seq2[T,error], predicate func(T) bool) (bool,error) {
	_,found,err := First(Filter(source,predicate))
	return found,err
}

func Every[T any](source iter.Seq2[T,error], predicate func(T) bool) (bool,error) {
	found,err := Any(Reject(source,predicate),func(T) bool { return true })
	if err != nil { return false,err }
	return !found,nil
}

func Contains[T comparable](source iter.Seq2[T,error], value T) (bool,error) {
	return Any(source,func(item T) bool { return item==value })
}

func Count[T any](source iter.Seq2[T,error]) (int,error) {
	return Reduce(source,0,func(n int,_ T) int { return n+1 })
}

func CountBy[T any,K comparable](source iter.Seq2[T,error], key func(T) K) (map[K]int,error) {
	return Reduce(source,make(map[K]int),func(counts map[K]int,item T) map[K]int {
		counts[key(item)]++
		return counts
	})
}

type Number interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr | ~float32 | ~float64
}

// SumOf usa o tipo numérico do chamador e suas regras de overflow.
func SumOf[T any,N Number](source iter.Seq2[T,error], value func(T) N) (N,error) {
	var zero N
	return Reduce(source,zero,func(sum N,item T) N { return sum+value(item) })
}

// AvgOf e MedianOf retornam found=false em uma coleção vazia. O cálculo
// é float64, não um tipo decimal exato para operações monetárias.
func AvgOf[T any,N Number](source iter.Seq2[T,error], value func(T) N) (float64,bool,error) {
	var sum float64
	var count int
	for item,err := range source {
		if err != nil { return 0,false,err }
		sum += float64(value(item))
		count++
	}
	if count==0 { return 0,false,nil }
	return sum/float64(count),true,nil
}

func MedianOf[T any,N Number](source iter.Seq2[T,error], value func(T) N) (float64,bool,error) {
	var values []N
	for item,err := range source {
		if err != nil { return 0,false,err }
		values = append(values,value(item))
	}
	if len(values)==0 { return 0,false,nil }
	slices.Sort(values)
	mid := len(values)/2
	if len(values)%2 != 0 { return float64(values[mid]),true,nil }
	return float64(values[mid-1])/2+float64(values[mid])/2,true,nil
}

// MinBy e MaxBy retornam o elemento original, conservando o primeiro empate.
func MinBy[T any,K cmp.Ordered](source iter.Seq2[T,error], key func(T) K) (T,bool,error) {
	return extreme(source,key,false)
}
func MaxBy[T any,K cmp.Ordered](source iter.Seq2[T,error], key func(T) K) (T,bool,error) {
	return extreme(source,key,true)
}
func extreme[T any,K cmp.Ordered](source iter.Seq2[T,error], key func(T) K, maximum bool) (T,bool,error) {
	var result T
	var best K
	found := false
	for item,err := range source {
		if err != nil { var zero T; return zero,false,err }
		k := key(item)
		order := cmp.Compare(k,best)
		if !found || maximum && order>0 || !maximum && order<0 {
			result,best,found = item,k,true
		}
	}
	return result,found,nil
}
