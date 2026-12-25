package http

import (
	"strings"
	"testing"

	"github.com/krtffl/torro/internal/domain"
)

func TestCatalanForms(t *testing.T) {
	for n, want := range map[int]string{1: "1r", 2: "2n", 3: "3r", 4: "4t", 5: "5è", 11: "11è", 21: "21è"} {
		if got := ordinal(n); got != want {
			t.Errorf("ordinal(%d) = %q, want %q", n, got, want)
		}
	}
	for name, want := range map[string]string{
		"Hacendado": "d'Hacendado", "El Corte Inglés": "d'El Corte Inglés", "Àngel": "d'Àngel",
		"Bonpreu": "de Bonpreu", "": "de ",
	} {
		if got := de(name); got != want {
			t.Errorf("de(%q) = %q, want %q", name, got, want)
		}
	}
	if got := tenth(8.06); got != "8,1" {
		t.Errorf("tenth(8.06) = %q", got)
	}
}

func TestTypeOfFallsBackToTheCatalogueName(t *testing.T) {
	if got := typeOf("tou", "ignored").Plural; got != "Torrons tous" {
		t.Errorf("known type: %q", got)
	}
	unknown := typeOf("gelat", "Gelat (de torró)")
	if unknown.Label != "Gelat" || unknown.slab == "" {
		t.Errorf("unknown type must keep its name and get a drawing: %+v", unknown)
	}
	if got := typeOf("", "").Singular; got != "Torró" {
		t.Errorf("no type: %q", got)
	}
}

// Every arena type needs its own name and drawing, or two different torrons
// would look alike.
func TestTypesAreDistinct(t *testing.T) {
	seen := map[string]string{}
	for id := range torroTypes {
		svg := string(slab(id))
		if other, dup := seen[svg]; dup {
			t.Errorf("%s and %s share a drawing", id, other)
		}
		seen[svg] = id
		if !strings.Contains(svg, `aria-hidden="true"`) {
			t.Errorf("%s: a decorative drawing must be hidden from screen readers", id)
		}
	}
	if _, ok := torroTypes[domain.ProductTypeSpecialty]; !ok {
		t.Error("the author's specials need a name too")
	}
}
