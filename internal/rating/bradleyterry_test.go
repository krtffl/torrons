package rating

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"
)

func TestFitNoGamesIsPrior(t *testing.T) {
	est := Fit([]string{"a"}, nil)
	a := est["a"]
	if math.Abs(a.Rating-1500) > 1e-6 || a.Games != 0 {
		t.Fatalf("want 1500 with no games, got %+v", a)
	}
	if a.High-a.Low < 300 {
		t.Fatalf("want a wide interval with no data, got %.0f", a.High-a.Low)
	}
}

func TestFitUndefeatedIsFinite(t *testing.T) {
	est := Fit(nil, []Outcome{{"a", "b", 50}})
	a, b := est["a"], est["b"]
	if math.IsInf(a.Rating, 0) || math.IsNaN(a.Rating) || a.Rating <= b.Rating {
		t.Fatalf("bad fit: a=%+v b=%+v", a, b)
	}
	if math.Abs((a.Rating-1500)+(b.Rating-1500)) > 0.01 {
		t.Fatalf("want symmetric around 1500: a=%.1f b=%.1f", a.Rating, b.Rating)
	}
	if a.Games != 50 || b.Games != 50 || a.Wins != 50 || b.Wins != 0 {
		t.Fatalf("bad counts: a=%+v b=%+v", a, b)
	}
}

func TestFitIgnoresBadRows(t *testing.T) {
	est := Fit(nil, []Outcome{{"a", "a", 5}, {"a", "b", 0}, {"a", "b", -3}})
	if est["a"].Games != 0 {
		t.Fatalf("self-duels and empty rows must not count: %+v", est["a"])
	}
}

// Simulate duels from known strengths and check the fit recovers them.
func TestFitRecoversStrengths(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	const products = 30
	truth := map[string]float64{}
	var ids []string
	for i := 0; i < products; i++ {
		id := fmt.Sprintf("p%02d", i)
		ids = append(ids, id)
		truth[id] = 1500 + float64(i-products/2)*20
	}
	counts := map[[2]string]int{}
	for k := 0; k < 20000; k++ {
		a, b := ids[rng.Intn(products)], ids[rng.Intn(products)]
		if a == b {
			continue
		}
		pa := 1 / (1 + math.Pow(10, (truth[b]-truth[a])/400))
		if rng.Float64() < pa {
			counts[[2]string{a, b}]++
		} else {
			counts[[2]string{b, a}]++
		}
	}
	var out []Outcome
	for k, n := range counts {
		out = append(out, Outcome{k[0], k[1], n})
	}
	est := Fit(ids, out)

	covered := 0
	for _, id := range ids {
		e := est[id]
		if e.Low <= truth[id] && truth[id] <= e.High {
			covered++
		}
	}
	// 95% intervals (slightly narrow by construction): most should cover.
	if covered < products*80/100 {
		t.Fatalf("only %d/%d intervals cover the truth", covered, products)
	}
	sorted := append([]string(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return est[sorted[i]].Rating > est[sorted[j]].Rating })
	if sorted[0] != "p29" && sorted[1] != "p29" {
		t.Fatalf("strongest product not near the top: %v", sorted[:3])
	}
}

func TestFitOrderIndependent(t *testing.T) {
	a := Fit(nil, []Outcome{{"x", "y", 3}, {"y", "z", 2}, {"z", "x", 1}})
	b := Fit(nil, []Outcome{{"z", "x", 1}, {"y", "z", 2}, {"x", "y", 3}})
	for _, id := range []string{"x", "y", "z"} {
		if math.Abs(a[id].Rating-b[id].Rating) > 0.01 {
			t.Fatalf("%s differs: %.3f vs %.3f", id, a[id].Rating, b[id].Rating)
		}
	}
}

func TestTooCloseToCall(t *testing.T) {
	close := Fit(nil, []Outcome{{"a", "b", 6}, {"b", "a", 5}})
	if !TooCloseToCall(close["a"], close["b"]) {
		t.Fatal("6-5 should be too close to call")
	}
	clear := Fit(nil, []Outcome{{"a", "b", 300}, {"b", "a", 100}})
	if TooCloseToCall(clear["a"], clear["b"]) {
		t.Fatal("300-100 should be a clear winner")
	}
}

func BenchmarkFit(b *testing.B) {
	rng := rand.New(rand.NewSource(1))
	var out []Outcome
	for i := 0; i < 300; i++ {
		for j := 0; j < 30; j++ {
			out = append(out, Outcome{fmt.Sprint(i), fmt.Sprint(rng.Intn(300)), 1 + rng.Intn(50)})
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Fit(nil, out)
	}
}
