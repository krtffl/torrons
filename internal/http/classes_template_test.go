package http

import (
	"html/template"
	"strings"
	"testing"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/domain"
)

// Brand arenas have ids like "arena-tou"; the eyebrow used to render them as
// "ARENA 0arena-tou". Style guide v2 writes labels in sentence case.
func TestClassesEyebrow(t *testing.T) {
	tmpls, err := template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html")
	if err != nil {
		t.Fatalf("failed to parse templates: %v", err)
	}
	var sb strings.Builder
	err = tmpls.ExecuteTemplate(&sb, "classes.html", Content{Classes: []*domain.Class{
		{Id: "1", Name: "Clàssics"}, {Id: "5", Name: "Àrbitres"}, {Id: "arena-tou", Name: "Duel de marques: tou"},
	}})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	out := sb.String()
	for _, want := range []string{"Arena 1<", "Arena 5, final", "Duel de marques<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "0arena-") {
		t.Error(`still renders "0arena-..."`)
	}
}
