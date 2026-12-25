// Package rating fits the published ranking from raw duel results.
//
// ELO (internal/http/elo.go) stays the instant, per-vote feedback: it moves
// a little after every duel and depends on the order votes arrive in. The
// public rankings instead use a Bradley-Terry fit over every result at once.
// It is order-independent, stable with sparse data, and gives each product a
// standard error, so pages can show an uncertainty band and honestly say
// "too close to call".
package rating

import (
	"math"
)

// Outcome is n duels that Winner won against Loser.
type Outcome struct {
	Winner string
	Loser  string
	N      int
}

// Estimate is one product's fitted strength on the familiar ELO scale
// (1500 = average, +400 = ten-to-one favourite), with a 95% interval.
type Estimate struct {
	Rating float64
	Low    float64
	High   float64
	// SE is the standard error on the ELO scale.
	SE    float64
	Games int
	Wins  int
}

// eloPerNat converts a natural-log strength to ELO points: 400/ln(10).
const eloPerNat = 400 / math.Ln10

// priorGames is how many virtual duels each product plays against a fixed
// 1500 reference (half won, half lost). It shrinks products with few votes
// toward the average, keeps undefeated or winless products finite, and ties
// disconnected parts of the duel graph to one scale.
const priorGames = 2.0

const (
	maxIter   = 1000
	tolerance = 1e-6 // nats; ~0.0002 ELO points
)

// Fit returns a Bradley-Terry estimate for every product in ids and every
// product that appears in outcomes. Products with no duels get the prior:
// 1500 with a wide interval.
func Fit(ids []string, outcomes []Outcome) map[string]Estimate {
	idx := map[string]int{}
	var names []string
	add := func(id string) int {
		if i, ok := idx[id]; ok {
			return i
		}
		idx[id] = len(names)
		names = append(names, id)
		return len(names) - 1
	}
	for _, id := range ids {
		add(id)
	}

	// Symmetric games-played matrix, stored sparsely per product.
	type edge struct {
		j int
		n float64
	}
	for _, o := range outcomes {
		if o.N <= 0 || o.Winner == o.Loser {
			continue
		}
		add(o.Winner)
		add(o.Loser)
	}
	n := len(names)
	wins := make([]float64, n)
	games := make([]int, n)
	pair := map[[2]int]float64{}
	for _, o := range outcomes {
		if o.N <= 0 || o.Winner == o.Loser {
			continue
		}
		w, l := idx[o.Winner], idx[o.Loser]
		wins[w] += float64(o.N)
		games[w] += o.N
		games[l] += o.N
		a, b := w, l
		if a > b {
			a, b = b, a
		}
		pair[[2]int{a, b}] += float64(o.N)
	}
	adj := make([][]edge, n)
	for k, c := range pair {
		adj[k[0]] = append(adj[k[0]], edge{k[1], c})
		adj[k[1]] = append(adj[k[1]], edge{k[0], c})
	}

	// Maximise the posterior over log-strengths theta with cyclic
	// coordinate Newton steps: each product's prior adds priorGames/2 wins
	// in priorGames games against a fixed reference at theta = 0. Plain MM
	// (Hunter 2004) converges too slowly when a product is near-undefeated.
	theta := make([]float64, n)
	sigmoid := func(x float64) float64 { return 1 / (1 + math.Exp(-x)) }
	for iter := 0; iter < maxIter; iter++ {
		maxStep := 0.0
		for i := 0; i < n; i++ {
			p0 := sigmoid(theta[i])
			grad := wins[i] + priorGames/2 - priorGames*p0
			hess := priorGames * p0 * (1 - p0)
			for _, e := range adj[i] {
				p := sigmoid(theta[i] - theta[e.j])
				grad -= e.n * p
				hess += e.n * p * (1 - p)
			}
			step := grad / hess
			// Damp huge first steps; the objective is concave so this only
			// slows, never breaks, convergence.
			step = math.Max(-2, math.Min(2, step))
			theta[i] += step
			if a := math.Abs(step); a > maxStep {
				maxStep = a
			}
		}
		// Real duels say nothing about a shift of every theta at once; only
		// the weak prior pins it, so coordinate steps crawl along that
		// direction. Solve for the shift directly with a few Newton steps.
		for k := 0; k < 3; k++ {
			grad, hess := 0.0, 0.0
			for i := 0; i < n; i++ {
				p0 := sigmoid(theta[i])
				grad += priorGames/2 - priorGames*p0
				hess += priorGames * p0 * (1 - p0)
			}
			if hess == 0 {
				break
			}
			shift := math.Max(-2, math.Min(2, grad/hess))
			for i := range theta {
				theta[i] += shift
			}
			if a := math.Abs(shift); a > maxStep {
				maxStep = a
			}
		}
		if maxStep < tolerance {
			break
		}
	}

	out := make(map[string]Estimate, n)
	for i, id := range names {
		// Diagonal of the observed Fisher information for log-strength.
		// Inverting only the diagonal ignores covariance between products,
		// so intervals are slightly narrow; good enough to flag ties.
		p0 := sigmoid(theta[i])
		info := priorGames * p0 * (1 - p0)
		for _, e := range adj[i] {
			p := sigmoid(theta[i] - theta[e.j])
			info += e.n * p * (1 - p)
		}
		se := eloPerNat / math.Sqrt(info)
		r := 1500 + eloPerNat*theta[i]
		out[id] = Estimate{
			Rating: r,
			Low:    r - 1.96*se,
			High:   r + 1.96*se,
			SE:     se,
			Games:  games[i],
			Wins:   int(wins[i]),
		}
	}
	return out
}

// TooCloseToCall reports whether two estimates are not distinguishable at
// roughly 95% confidence: their difference is within 1.96 combined standard
// errors.
func TooCloseToCall(a, b Estimate) bool {
	return math.Abs(a.Rating-b.Rating) < 1.96*math.Hypot(a.SE, b.SE)
}

// Average is the middle of the scale: the fixed reference every fit is tied
// to.
const Average = 1500.0

// WinsInTen is how many of ten duels a product rated r is expected to win
// against an opponent rated opponent.
func WinsInTen(r, opponent float64) float64 {
	return 10 / (1 + math.Exp((opponent-r)/eloPerNat))
}
