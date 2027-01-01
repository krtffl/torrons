package http

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	torrons "github.com/krtffl/torro"
)

// The Nadal 2026 edition closed with a plain mean per brand. Live tables and
// later editions weigh products by their duels, and only those may say so.
func TestEditionMethodMatchesItsScoring(t *testing.T) {
	tmpl, err := template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for lang, weighted := range map[string]string{"ca": "segons els duels de cadascun", "es": "según los duelos de cada uno"} {
		for _, tc := range []struct {
			ed         edition
			live, want bool
		}{
			{editions[0], true, true},
			{editions[0], false, false},
			{edition{Year: 2027, Cutoff: editions[0].Cutoff.AddDate(1, 0, 0)}, false, true},
		} {
			var buf bytes.Buffer
			if err := tmpl.ExecuteTemplate(&buf, "edition.html", buildEdition(tc.ed, lang, tc.live, &leagueSnapshot{})); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(buf.String(), weighted); got != tc.want {
				t.Errorf("%s %d live=%v: says scores are weighted by duels = %v", lang, tc.ed.Year, tc.live, got)
			}
		}
	}
}
