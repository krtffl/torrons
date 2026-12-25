package http

import (
	"html/template"
	"strings"
	"testing"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/domain"
)

// Like-for-like arenas ("arena-tou") come first and drop the "Duel de
// marques" prefix; the single-brand categories keep their own heading.
func TestClassesGroups(t *testing.T) {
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
	for _, want := range []string{"/classes/arena-tou/vote", "<strong>tou</strong>", "/classes/1/vote", "<strong>Àrbitres</strong>"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Index(out, "arena-tou") > strings.Index(out, "Clàssics") {
		t.Error("the like-for-like arenas must come before the single-brand categories")
	}
}
