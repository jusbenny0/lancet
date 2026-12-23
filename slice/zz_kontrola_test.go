package slice

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

type zzRec struct {
	ID   int
	Name string
}

func zzTry[T any](f func() []T) (out []T, p any) {
	defer func() { p = recover() }()
	return f(), nil
}

var zzThreads = []int{-5, 0, 1, 2, 3, 4, 7, 8, 100000}

func zzCompare[T comparable](t *testing.T, name string, strict bool, gen func(*rand.Rand, int) []T, cmp func(a, b T) bool) {
	r := rand.New(rand.NewSource(1))
	st := map[string]int{}
	for i := 0; i < 400; i++ {
		in := gen(r, i%40)
		cp := append([]T(nil), in...)
		want := UniqueByComparator(in, cmp)
		for _, n := range zzThreads {
			st["runs"]++
			for impl, f := range map[string]func([]T, func(T, T) bool, int) []T{"base": ubcBase[T], "fix": UniqueByConcurrent[T], "par": ubcPar[T], "prev": ubcPrev[T]} {
				got, p := zzTry(func() []T { return f(in, cmp, n) })
				if p != nil {
					st[impl+" panic"]++
				} else if len(got) != len(want) || (len(want) > 0 && fmt.Sprint(got) != fmt.Sprint(want)) {
					st[impl+" differs"]++
					if impl == "fix" && strict {
						t.Errorf("%s n=%d in=%v got=%v want=%v", name, n, in, got, want)
					}
				}
				if p == nil && got == nil {
					st[impl+" nil"]++
				}
				if fmt.Sprint(in) != fmt.Sprint(cp) {
					t.Errorf("%s %s changed input", name, impl)
				}
			}
		}
	}
	t.Logf("MATRIX %-14s %v", name, st)
}

func TestZZMatrix(t *testing.T) {
	t.Logf("MATRIX NumCPU=%d %s", runtime.NumCPU(), runtime.Version())
	ints := func(m int) func(*rand.Rand, int) []int {
		return func(r *rand.Rand, n int) []int {
			o := make([]int, n)
			for i := range o {
				o[i] = r.Intn(m)
			}
			return o
		}
	}
	zzCompare(t, "eq-few", true, ints(5), func(a, b int) bool { return a == b })
	zzCompare(t, "eq-many", true, ints(1000), func(a, b int) bool { return a == b })
	zzCompare(t, "mod7", true, ints(1000), func(a, b int) bool { return a%7 == b%7 })
	zzCompare(t, "EqualFold", true, func(r *rand.Rand, n int) []string {
		o := make([]string, n)
		for i := range o {
			o[i] = string("abcdeABCDE"[r.Intn(10)])
		}
		return o
	}, strings.EqualFold)
	zzCompare(t, "struct-ID", true, func(r *rand.Rand, n int) []zzRec {
		o := make([]zzRec, n)
		for i := range o {
			o[i] = zzRec{r.Intn(9), fmt.Sprint("n", i)}
		}
		return o
	}, func(a, b zzRec) bool { return a.ID == b.ID })
	zzCompare(t, "never-equal", true, ints(5), func(a, b int) bool { return false })
	zzCompare(t, "always-equal", true, ints(5), func(a, b int) bool { return true })
	zzCompare(t, "NaN-equal", true, func(r *rand.Rand, n int) []float64 {
		o := make([]float64, n)
		for i := range o {
			o[i] = []float64{math.NaN(), 1, 2}[r.Intn(3)]
		}
		return o
	}, func(a, b float64) bool { return a == b || (a != a && b != b) })
	zzCompare(t, "intransitive", false, ints(30), func(a, b int) bool { return a-b <= 1 && b-a <= 1 })
	zzCompare(t, "asymmetric", false, ints(30), func(a, b int) bool { return a > b })
}

func TestZZEmpty(t *testing.T) {
	eq := func(a, b int) bool { return a == b }
	for _, in := range [][]int{nil, {}, {1}} {
		t.Logf("EMPTY in=%#v sequential=%#v", in, UniqueByComparator(in, eq))
		for _, n := range []int{-1, 0, 1, 2, 8} {
			b, bp := zzTry(func() []int { return ubcBase(in, eq, n) })
			f, fp := zzTry(func() []int { return UniqueByConcurrent(in, eq, n) })
			t.Logf("EMPTY n=%d base=%#v panic=%v fix=%#v panic=%v", n, b, bp, f, fp)
			if fp != nil || f == nil || (bp == nil && !reflect.DeepEqual(b, f)) {
				t.Error("regression")
			}
		}
	}
}

func zzBench[T comparable](b *testing.B, label string, in []T, cmp func(a, b T) bool) {
	b.Run(label+"/seq", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			UniqueByComparator(in, cmp)
		}
	})
	for _, n := range []int{2, 4} {
		for _, v := range []struct {
			name string
			f    func([]T, func(T, T) bool, int) []T
		}{{"base", ubcBase[T]}, {"fix", UniqueByConcurrent[T]}, {"par", ubcPar[T]}, {"prev", ubcPrev[T]}} {
			b.Run(fmt.Sprintf("%s/%s-t%d", label, v.name, n), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					v.f(in, cmp, n)
				}
			})
		}
	}
}

func BenchmarkZZ(b *testing.B) {
	for _, n := range []int{20, 100, 1000, 10000, 50000} {
		for _, u := range []int{n / 10, n} {
			r := rand.New(rand.NewSource(7))
			in := make([]int, n)
			for i := range in {
				in[i] = i % u
			}
			r.Shuffle(n, func(i, j int) { in[i], in[j] = in[j], in[i] })
			zzBench(b, fmt.Sprintf("int-n%d-u%d", n, u), in, func(a, b int) bool { return a == b })
		}
	}
	many := make([]int, 50000)
	for i := range many {
		many[i] = i * 7919 % 100
	}
	zzBench(b, "int-n50000-u100", many, func(a, b int) bool { return a == b })
	for _, u := range []int{100, 10000} {
		in := make([]string, 10000)
		for i := range in {
			in[i] = fmt.Sprintf("name-%05d", i%u)
		}
		zzBench(b, fmt.Sprintf("fold-n10000-u%d", u), in, strings.EqualFold)
	}
}

func TestZZText(t *testing.T) {
	words := []string{"a", "b", "A", "B", "c", "C", "B", "d"}
	for _, n := range []int{1, 2, 3, 4} {
		t.Logf("MATRIX text n=%d base=%v fix=%v", n, ubcBase(words, strings.EqualFold, n), UniqueByConcurrent(words, strings.EqualFold, n))
	}
}
