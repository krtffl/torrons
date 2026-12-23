package repository

import "testing"

func TestSugarFree(t *testing.T) {
	for name, want := range map[string]bool{
		"Turrón blando sin azúcares añadidos":               true,
		"Torta imperial sin azúcar":                         true,
		"Torró de crema cremada sense sucre afegit":         true,
		"Turrón de choco c/ leche crujiente s/ azúcar":      true,
		"Turrón Crema de Almendras 0% Azúcares All-Natural": true,
		"TURRÓN CREMA DE ALMENDRAS SIN AZÚCARES AÑADIDOS":   true,
		"Turrón de Jijona Fuente de Proteína -30% azúcares": false,
		"Turrón blando sin gluten":                          false,
		"Torró de xocolata 70% cacau amb nous":              false,
		"Turrón de yema sin gluten y sin azúcar añadido":    true,
	} {
		if got := sugarFree.MatchString(name); got != want {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
}
