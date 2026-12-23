package slice

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
			for impl, f := range map[string]func([]T, func(T, T) bool, int) []T{"base": ubcBase[T], "fix": UniqueByConcurrent[T], "par": ubcPar[T], "sieve": ubcSieve[T]} {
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
	for _, n := range []int{1, 2, 4} {
		for _, v := range []struct {
			name string
			f    func([]T, func(T, T) bool, int) []T
		}{{"base", ubcBase[T]}, {"fix", UniqueByConcurrent[T]}} {
			b.Run(fmt.Sprintf("%s/%s-t%d", label, v.name, n), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					v.f(in, cmp, n)
				}
			})
		}
	}
}

func BenchmarkZZ(b *testing.B) {
	for _, c := range [][2]int{{20, 20}, {200, 200}, {1000, 1000}, {1000, 100}, {10000, 10000}, {10000, 1000}, {50000, 50000}, {50000, 5000}, {50000, 100}} {
		in := make([]int, c[0])
		for i := range in {
			in[i] = i % c[1]
		}
		rand.New(rand.NewSource(7)).Shuffle(len(in), func(i, j int) { in[i], in[j] = in[j], in[i] })
		zzBench(b, fmt.Sprintf("int-n%d-u%d", c[0], c[1]), in, func(a, b int) bool { return a == b })
	}
	in := make([]string, 10000)
	for i := range in {
		in[i] = fmt.Sprintf("name-%05d", i)
	}
	zzBench(b, "fold-n10000-u10000", in, strings.EqualFold)
}

func TestZZConcurrency(t *testing.T) {
	before := runtime.NumGoroutine()
	for _, size := range []int{1, 3, 5, 9, 64} {
		in := make([]int, size)
		for i := range in {
			in[i] = i
		}
		for _, n := range []int{-1, 0, 1, 2, 3, 4, 8, 100} {
			peak := map[string]int32{}
			for impl, f := range map[string]func([]int, func(int, int) bool, int) []int{"base": ubcBase[int], "fix": UniqueByConcurrent[int]} {
				var cur, max int32
				for k := 0; k < 5; k++ {
					f(in, func(a, b int) bool {
						c := atomic.AddInt32(&cur, 1)
						for m := atomic.LoadInt32(&max); c > m && !atomic.CompareAndSwapInt32(&max, m, c); m = atomic.LoadInt32(&max) {
						}
						time.Sleep(20 * time.Microsecond)
						atomic.AddInt32(&cur, -1)
						return a == b
					}, n)
				}
				peak[impl] = max
			}
			limit := n
			if limit < 1 {
				limit = 1
			}
			if limit > runtime.NumCPU() {
				limit = runtime.NumCPU()
			}
			t.Logf("PEAK size=%d n=%d cpu=%d limit=%d base=%d fix=%d", size, n, runtime.NumCPU(), limit, peak["base"], peak["fix"])
			if int(peak["fix"]) > limit {
				t.Errorf("FAIL over limit")
			}
		}
	}
	time.Sleep(200 * time.Millisecond)
	t.Logf("MATRIX goroutines before=%d after=%d", before, runtime.NumGoroutine())
	if runtime.NumGoroutine() > before {
		t.Error("leak")
	}
}

func TestZZText(t *testing.T) {
	words := []string{"a", "b", "A", "B", "c", "C", "B", "d"}
	for _, n := range []int{1, 2, 3, 4} {
		t.Logf("MATRIX text n=%d base=%v fix=%v", n, ubcBase(words, strings.EqualFold, n), UniqueByConcurrent(words, strings.EqualFold, n))
	}
}
