package http

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	torrons "github.com/krtffl/torro"
)

// The Nadal 2026 edition closed with a plain mean per brand; only live tables
// weigh products by their duels, so only live pages may say so.
func TestEditionMethodMatchesItsScoring(t *testing.T) {
	tmpl, err := template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for lang, weighted := range map[string]string{"ca": "segons els duels de cadascun", "es": "según los duelos de cada uno"} {
		for _, live := range []bool{true, false} {
			var buf bytes.Buffer
			if err := tmpl.ExecuteTemplate(&buf, "edition.html", buildEdition(editions[0], lang, live, &leagueSnapshot{})); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(buf.String(), weighted); got != live {
				t.Errorf("%s live=%v: says scores are weighted by duels = %v", lang, live, got)
			}
		}
	}
}
