// Command pairingsim compares ways of choosing duels when votes are scarce.
//
// It invents a true strength for every product, lets simulated voters answer
// the duels each policy picks, fits the site's own ranking
// (internal/rating) on the answers and measures how much of the truth comes
// back. Nothing here reads or writes real votes. See docs/PAIRING.md.
//
//	go run ./tools/pairingsim < products.csv   # id,brand,type
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/krtffl/torro/internal/rating"
)

type product struct {
	id, brand string
	core      bool // the brand's one entry in the short list of its type
}

// arenaWeights mirrors quickVoteArenas: where /vota sends people.
var arenaWeights = map[string]int{"tou": 4, "dur": 3, "xocolata-crocant": 2, "rovell-cremat": 1}

var checkpoints = []int{150, 300, 1000, 3000}

type world struct {
	ps     []product
	brands map[string]int
	arenas map[string][]int
	pairs  map[string][][2]int // cross-brand, as the site seeds them
}

type state struct {
	w      *world
	games  []int
	rating []float64 // latest fit, nats
	se     []float64
}

// policy returns the weight of the pair (i, j); 0 means never.
type policy struct {
	name   string
	arenas map[string]int
	weight func(s *state, i, j int) float64
	open   float64 // share of duels drawn from the whole arena instead
	refit  bool    // needs fresh ratings after every visit
	fixed  bool    // weights never change, so they are added up once
}

func both(s *state, i, j int) bool { return s.w.ps[i].core && s.w.ps[j].core }

// leastSeen favours products with few duels so far.
func leastSeen(s *state, i, j int) float64 {
	return 1 / float64((s.games[i]+1)*(s.games[j]+1))
}

// info is the variance a duel can remove: uncertain and evenly matched.
func info(s *state, i, j int) float64 {
	p := 1 / (1 + math.Exp(s.rating[j]-s.rating[i]))
	v := s.se[i]*s.se[i] + s.se[j]*s.se[j]
	return math.Pow(v, 4) * p * (1 - p)
}

// leaders favours products that could still be the best of their type.
func leaders(s *state, i, j int) float64 {
	return math.Exp(1.5*(s.rating[i]+s.se[i]+s.rating[j]+s.se[j])) * info(s, i, j)
}

func gate(ok func(*state, int, int) bool, f func(*state, int, int) float64) func(*state, int, int) float64 {
	return func(s *state, i, j int) float64 {
		if !ok(s, i, j) {
			return 0
		}
		return f(s, i, j)
	}
}

func uniform(*state, int, int) float64 { return 1 }

func policies() []policy {
	tou := map[string]int{"tou": 1}
	short := gate(both, uniform)
	return []policy{
		{name: "today: any pair", arenas: arenaWeights, weight: uniform, fixed: true},
		{name: "all, least seen first", arenas: arenaWeights, weight: leastSeen},
		{name: "all, most informative", arenas: arenaWeights, weight: info, refit: true},
		{name: "all, chase the leaders", arenas: arenaWeights, weight: leaders, refit: true},
		{name: "short list, any pair", arenas: arenaWeights, weight: short, fixed: true},
		{name: "short list, least seen", arenas: arenaWeights, weight: gate(both, leastSeen)},
		{name: "short list, informative", arenas: arenaWeights, weight: gate(both, info), refit: true},
		{name: "3/4 short list, 1/4 all", arenas: arenaWeights, weight: short, fixed: true, open: 0.25},
		{name: "short list, tou only", arenas: tou, weight: short, fixed: true},
	}
}

type params struct {
	brandSD, productSD, tasteSD, randomClicks float64
	perVoter                                  int
	old                                       int // votes already cast under today's draw
}

type metrics struct {
	rhoAll, rhoShort, brand float64 // rank correlation with the truth
	n10, n20                float64 // products with at least 10 / 20 duels
	brands20                float64 // brands with at least 20, the site's bar for naming a winner
	sep, wrong              float64 // pairs called different; of those, called backwards
	best                    float64 // true percentile of each type's published number 1
	touBest                 float64 // tou's published short-list number 1 is truly in its top 3
	bigEst, bigTrue         float64 // big brands among the top 5, published and true
	brandVoted, bigVoted    float64 // brand and bigEst when unvoted products are left out
	brandDuels, bigDuels    float64 // the same, each product weighing as much as its duels, up to 10
}

func (m metrics) list() []float64 {
	return []float64{m.rhoAll, m.rhoShort, m.brand, m.n10, m.n20, m.brands20, 100 * m.sep, 100 * m.wrong, m.best, m.touBest, m.bigEst, m.bigTrue, m.brandVoted, m.bigVoted, m.brandDuels, m.bigDuels}
}

var columns = []string{"rhoAll", "rhoSL", "brand", "n>=10", "n>=20", "br>=20", "sep%", "wrong%", "best", "touTop", "bigPub", "bigTru", "brndV", "bigV", "brndD", "bigD"}

func sigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

func run(w *world, pol policy, pr params, seed uint64) [4]metrics {
	// The truth depends only on the seed, so every policy faces the same one.
	tr := rand.New(rand.NewPCG(seed, 1))
	rng := rand.New(rand.NewPCG(seed, 2))
	n := len(w.ps)
	truth := make([]float64, n)
	brandFx := map[string]float64{}
	for i, p := range w.ps {
		if _, ok := brandFx[p.brand]; !ok {
			brandFx[p.brand] = tr.NormFloat64() * pr.brandSD
		}
		truth[i] = brandFx[p.brand] + tr.NormFloat64()*pr.productSD
	}
	s := &state{w: w, games: make([]int, n), rating: make([]float64, n), se: make([]float64, n)}
	ids := make([]string, n)
	for i, p := range w.ps {
		ids[i] = p.id
	}
	count := map[[2]int]int{}
	var est map[string]rating.Estimate
	fit := func() {
		var out []rating.Outcome
		for k, c := range count {
			out = append(out, rating.Outcome{Winner: ids[k[0]], Loser: ids[k[1]], N: c})
		}
		est = rating.Fit(ids, out)
		for i, id := range ids {
			s.rating[i] = (est[id].Rating - 1500) * math.Ln10 / 400
			s.se[i] = est[id].SE * math.Ln10 / 400
		}
	}
	fit()

	total := 0
	for _, a := range pol.arenas {
		total += a
	}
	names := make([]string, 0, len(pol.arenas))
	for a := range pol.arenas {
		names = append(names, a)
	}
	sort.Strings(names)

	cum := map[string][]float64{}
	var res [4]metrics
	next := 0
	for votes := 0; next < len(checkpoints); {
		// One visit: one voter, one arena, perVoter duels.
		r := rng.IntN(total)
		arena := ""
		for _, a := range names {
			if r < pol.arenas[a] {
				arena = a
				break
			}
			r -= pol.arenas[a]
		}
		taste := map[int]float64{}
		for range pr.perVoter {
			var i, j int
			if votes < pr.old || pol.open > 0 && rng.Float64() < pol.open {
				p := w.pairs[arena][rng.IntN(len(w.pairs[arena]))]
				i, j = p[0], p[1]
			} else {
				if cum[arena] == nil || !pol.fixed {
					cum[arena] = weigh(w, s, arena, pol.weight, cum[arena])
				}
				i, j = pick(w, arena, cum[arena], rng)
			}
			for _, k := range []int{i, j} {
				if _, ok := taste[k]; !ok {
					taste[k] = rng.NormFloat64() * pr.tasteSD
				}
			}
			p := sigmoid(truth[i] + taste[i] - truth[j] - taste[j])
			p = pr.randomClicks/2 + (1-pr.randomClicks)*p
			if rng.Float64() >= p {
				i, j = j, i
			}
			count[[2]int{i, j}]++
			s.games[i]++
			s.games[j]++
			votes++
			if votes == checkpoints[next] {
				fit()
				res[next] = measure(w, s, truth)
				next++
				if next == len(checkpoints) {
					return res
				}
			}
		}
		if pol.refit {
			fit()
		}
	}
	return res
}

// weigh returns the running total of the weights of the arena's pairs.
func weigh(w *world, s *state, arena string, weight func(*state, int, int) float64, buf []float64) []float64 {
	buf = buf[:0]
	sum := 0.0
	for _, p := range w.pairs[arena] {
		sum += weight(s, p[0], p[1])
		buf = append(buf, sum)
	}
	return buf
}

// pick draws one pair in proportion to its weight.
func pick(w *world, arena string, cum []float64, rng *rand.Rand) (int, int) {
	at := rng.Float64() * cum[len(cum)-1]
	p := w.pairs[arena][sort.Search(len(cum), func(k int) bool { return cum[k] > at })]
	return p[0], p[1]
}

func measure(w *world, s *state, truth []float64) metrics {
	m := metrics{}
	for _, g := range s.games {
		if g >= 10 {
			m.n10++
		}
		if g >= 20 {
			m.n20++
		}
	}
	byBrand := make([]int, len(w.brands))
	for i, p := range w.ps {
		byBrand[w.brands[p.brand]] += s.games[i]
	}
	for _, g := range byBrand {
		if g >= 20 {
			m.brands20++
		}
	}
	na := float64(len(w.arenas))
	pairs, sep, wrong := 0.0, 0.0, 0.0
	for typ, idx := range w.arenas {
		var core []int
		for _, i := range idx {
			if w.ps[i].core {
				core = append(core, i)
			}
		}
		m.rhoAll += spearman(sub(s.rating, idx), sub(truth, idx)) / na
		m.rhoShort += spearman(sub(s.rating, core), sub(truth, core)) / na
		for a, i := range idx {
			for _, j := range idx[a+1:] {
				pairs++
				d := s.rating[i] - s.rating[j]
				if math.Abs(d) >= 1.96*math.Hypot(s.se[i], s.se[j]) {
					sep++
					if d*(truth[i]-truth[j]) < 0 {
						wrong++
					}
				}
			}
		}
		est, tru := byValue(s.rating, idx), byValue(truth, idx)
		pos := map[int]int{}
		for k, i := range tru {
			pos[i] = k
		}
		m.best += (1 - float64(pos[est[0]])/float64(len(idx)-1)) / na
		if typ == "tou" {
			first := byValue(s.rating, core)[0]
			if slices.Contains(byValue(truth, core)[:3], first) {
				m.touBest = 1
			}
		}
	}
	m.sep = sep / pairs
	if sep > 0 {
		m.wrong = wrong / sep
	}
	any := func(int) float64 { return 1 }
	voted := func(i int) float64 { return float64(min(1, s.games[i])) }
	duels := func(i int) float64 { return float64(min(s.games[i], 10)) } // maxScoreWeight
	est, tru, size := brandScores(w, s.rating, any), brandScores(w, truth, any), brandSizes(w)
	estVoted, estDuels := brandScores(w, s.rating, voted), brandScores(w, s.rating, duels)
	m.brand, m.brandVoted, m.brandDuels = spearman(est, tru), spearman(estVoted, tru), spearman(estDuels, tru)
	all := make([]int, len(est))
	for i := range all {
		all[i] = i
	}
	for k := range 5 {
		if size[byValue(est, all)[k]] >= bigBrand {
			m.bigEst++
		}
		if size[byValue(estVoted, all)[k]] >= bigBrand {
			m.bigVoted++
		}
		if size[byValue(estDuels, all)[k]] >= bigBrand {
			m.bigDuels++
		}
		if size[byValue(tru, all)[k]] >= bigBrand {
			m.bigTrue++
		}
	}
	return m
}

// bigBrand is how many products in these arenas make a brand "big".
const bigBrand = 15

// brandScores is the league's score: the weighted mean of the brand's
// products (0, the average, if none weighs anything).
func brandScores(w *world, v []float64, weight func(i int) float64) []float64 {
	sum, n := make([]float64, len(w.brands)), make([]float64, len(w.brands))
	for i, p := range w.ps {
		sum[w.brands[p.brand]] += v[i] * weight(i)
		n[w.brands[p.brand]] += weight(i)
	}
	for b := range sum {
		if n[b] > 0 {
			sum[b] /= n[b]
		}
	}
	return sum
}

func brandSizes(w *world) []float64 {
	out := make([]float64, len(w.brands))
	for _, p := range w.ps {
		out[w.brands[p.brand]]++
	}
	return out
}

func byValue(v []float64, idx []int) []int {
	out := append([]int(nil), idx...)
	sort.SliceStable(out, func(a, b int) bool { return v[out[a]] > v[out[b]] })
	return out
}

func sub(v []float64, idx []int) []float64 {
	out := make([]float64, len(idx))
	for k, i := range idx {
		out[k] = v[i]
	}
	return out
}

// spearman is the rank correlation, with ties sharing their mean rank.
func spearman(a, b []float64) float64 {
	ra, rb := ranks(a), ranks(b)
	n := float64(len(a))
	mean := (n + 1) / 2
	var ab, aa, bb float64
	for i := range ra {
		x, y := ra[i]-mean, rb[i]-mean
		ab += x * y
		aa += x * x
		bb += y * y
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return ab / math.Sqrt(aa*bb)
}

func ranks(v []float64) []float64 {
	idx := make([]int, len(v))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return v[idx[a]] < v[idx[b]] })
	out := make([]float64, len(v))
	for i := 0; i < len(idx); {
		j := i
		for j < len(idx) && math.Abs(v[idx[j]]-v[idx[i]]) < 1e-9 {
			j++
		}
		for k := i; k < j; k++ {
			out[idx[k]] = float64(i+j+1) / 2
		}
		i = j
	}
	return out
}

func main() {
	reps := flag.Int("reps", 200, "simulated seasons per policy")
	spread := flag.Float64("spread", 1, "scale of the true differences")
	perVoter := flag.Int("per-voter", 20, "votes per visit")
	old := flag.Int("old", 200, "votes already cast under today's draw, part of the total")
	only := flag.String("only", "", "run only policies whose name contains this, plus today's")
	flag.Parse()

	w := &world{arenas: map[string][]int{}, brands: map[string]int{}}
	seen := map[string]bool{}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		f := strings.Split(sc.Text(), ",")
		if len(f) < 3 {
			continue
		}
		if _, ok := w.brands[f[1]]; !ok {
			w.brands[f[1]] = len(w.brands)
		}
		key := f[1] + "|" + f[2]
		w.arenas[f[2]] = append(w.arenas[f[2]], len(w.ps))
		w.ps = append(w.ps, product{id: f[0], brand: f[1], core: !seen[key]})
		seen[key] = true
	}
	w.pairs = map[string][][2]int{}
	for t, idx := range w.arenas {
		for a, i := range idx {
			for _, j := range idx[a+1:] {
				if w.ps[i].brand != w.ps[j].brand {
					w.pairs[t] = append(w.pairs[t], [2]int{i, j})
				}
			}
		}
	}
	pr := params{brandSD: 0.3 * *spread, productSD: 0.5 * *spread, tasteSD: 0.7, randomClicks: 0.1, perVoter: *perVoter, old: *old}
	fmt.Printf("products %d, short list %d, reps %d, %+v\n", len(w.ps), len(seen), *reps, pr)

	var pols []policy
	for i, p := range policies() {
		if i == 0 || strings.Contains(p.name, *only) {
			pols = append(pols, p)
		}
	}
	// [policy][season]: every policy meets the same seasons, so they pair up.
	all := make([][][4]metrics, len(pols))
	for p := range all {
		all[p] = make([][4]metrics, *reps)
	}
	var wg sync.WaitGroup
	jobs := make(chan [2]int)
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for jb := range jobs {
				all[jb[0]][jb[1]] = run(w, pols[jb[0]], pr, uint64(jb[1]))
			}
		}()
	}
	for r := range *reps {
		for p := range pols {
			jobs <- [2]int{p, r}
		}
	}
	close(jobs)
	wg.Wait()

	for c, votes := range checkpoints {
		fmt.Printf("\n%d votes\n%-25s", votes, "policy")
		for _, h := range columns {
			fmt.Printf(" %6s", h)
		}
		fmt.Println("   difference from today (95%): rhoAll, rhoSL, brand")
		for p, pol := range pols {
			fmt.Printf("%-25s", pol.name)
			for k := range columns {
				mean, _ := stats(*reps, func(r int) float64 { return all[p][r][c].list()[k] })
				fmt.Printf(" %6.2f", mean)
			}
			for k := range 3 {
				mean, se := stats(*reps, func(r int) float64 { return all[p][r][c].list()[k] - all[0][r][c].list()[k] })
				fmt.Printf("  %+.2f±%.2f", mean, 1.96*se)
			}
			fmt.Println()
		}
	}
}

func stats(n int, at func(int) float64) (mean, se float64) {
	var sum, sq float64
	for i := range n {
		v := at(i)
		sum += v
		sq += v * v
	}
	mean = sum / float64(n)
	return mean, math.Sqrt(math.Max(0, sq/float64(n)-mean*mean) / float64(n))
}
