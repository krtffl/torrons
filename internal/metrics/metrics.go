// Package metrics holds the app's Prometheus instruments. They live on a
// private registry served by a separate listener (see api.Run), so /metrics
// is never reachable through the public router.
package metrics

import (
	"database/sql"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/krtffl/torro/version"
)

var (
	// Registry is the app's private registry.
	Registry = prometheus.NewRegistry()

	// HTTPRequests counts requests by chi route pattern (not raw path, so
	// cardinality stays bounded), method and status code.
	HTTPRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "torro_http_requests_total",
		Help: "HTTP requests by route pattern, method and status code.",
	}, []string{"route", "method", "code"})

	// HTTPDuration is request latency by route pattern and method.
	HTTPDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "torro_http_request_duration_seconds",
		Help:    "HTTP request latency by route pattern and method.",
		Buckets: []float64{.005, .01, .025, .05, .1, .2, .3, .5, 1, 2.5, 5},
	}, []string{"route", "method"})

	// Votes counts accepted votes; arena is "true" for cross-brand arenas.
	Votes = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "torro_votes_total",
		Help: "Accepted duel votes, split by brand arena vs line class.",
	}, []string{"arena"})

	// GameRounds counts closed 2.0 rounds by mode and how they ended.
	GameRounds = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "torro_game_rounds_total",
		Help: "2.0 game rounds by mode and result (picked, passed, undone).",
	}, []string{"mode", "result"})

	// Skips counts "No l'he provat" answers.
	Skips = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "torro_skips_total",
		Help: "Duel products marked as not tried.",
	})

	// UsersCreated counts anonymous users minted by UserMiddleware: an
	// honest "new visitors" signal now that probes and bots are excluded.
	UsersCreated = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "torro_users_created_total",
		Help: "New anonymous users created for cookie-less browser requests.",
	})

	// UsersSkipped counts cookie-less requests served without minting a
	// user, by reason (probe = uptime probe or scripted client user agent,
	// or none; method = HEAD/OPTIONS/etc.).
	UsersSkipped = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "torro_user_creation_skipped_total",
		Help: "Cookie-less requests served anonymously instead of creating a user.",
	}, []string{"reason"})

	// Arrivals counts visits from outside the site by channel. A person
	// counts once per day and source; bots count per request.
	Arrivals = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "torro_arrivals_total",
		Help: "Visits from outside the site by channel and kind of visitor (person, unconfirmed, bot).",
	}, []string{"channel", "visitor"})

	// Panics counts recovered handler panics.
	Panics = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "torro_http_panics_total",
		Help: "Recovered panics in HTTP handlers.",
	})

	buildInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "torro_build_info",
		Help: "Build metadata of the running binary (value is always 1).",
	}, []string{"version", "revision"})
)

func init() {
	Registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		HTTPRequests, HTTPDuration, Votes, Skips, Panics, buildInfo,
		UsersCreated, UsersSkipped, GameRounds, Arrivals,
	)
	buildInfo.WithLabelValues(version.Version, version.Revision).Set(1)
	// Export both vote series at 0 from start-up. A CounterVec series only
	// appears on its first Inc, so after every deploy "no votes" looked like
	// "no data", and increase() over a restart missed the first vote.
	for _, arena := range []string{"false", "true"} {
		Votes.WithLabelValues(arena)
	}
	for _, mode := range []string{"marques", "sabor", "marca", "tots"} {
		for _, result := range []string{"picked", "passed", "undone"} {
			GameRounds.WithLabelValues(mode, result)
		}
	}
	for _, channel := range []string{"search", "ai", "social", "shared", "email", "link", "campaign", "direct"} {
		for _, visitor := range []string{"person", "unconfirmed", "bot"} {
			Arrivals.WithLabelValues(channel, visitor)
		}
	}
	for _, reason := range []string{"probe", "method"} {
		UsersSkipped.WithLabelValues(reason)
	}
}

// RegisterDB exposes the database/sql pool stats (open, in-use, wait count
// and duration), the first thing to check when latency climbs.
func RegisterDB(db *sql.DB) {
	Registry.MustRegister(collectors.NewDBStatsCollector(db, "torrons"))
}

// Handler serves the registry in the Prometheus exposition format.
func Handler() http.Handler {
	return promhttp.HandlerFor(Registry, promhttp.HandlerOpts{Registry: Registry})
}
