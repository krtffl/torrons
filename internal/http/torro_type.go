package http

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/krtffl/torro/internal/domain"
)

// torroType is how the site names and draws one product type. The database
// holds the catalogue name; these are the forms the interface needs in a
// sentence ("el millor torró tou", "de 89 torrons tous").
type torroType struct {
	Label    string // tile or select option: "tou"
	Singular string // "torró tou"
	Plural   string // "torrons tous"
	// slab, crust and bits colour the drawing of a cut bar.
	slab, crust, bits string
}

var torroTypes = map[string]torroType{
	"tou":                       {"Tou", "Torró tou", "Torrons tous", "#DDB27A", "#EACB9E", "#B98548"},
	"dur":                       {"Dur", "Torró dur", "Torrons durs", "#F3E6CB", "#FBF4E4", "#D29A58"},
	"agramunt":                  {"Agramunt", "Torró d'Agramunt", "Torrons d'Agramunt", "#E9C083", "#F6E3BC", "#B9762F"},
	"guirlatxe":                 {"Guirlatxe", "Guirlatxe", "Guirlatxes", "#B0632A", "#CB8546", "#F0D3A0"},
	"rovell-cremat":             {"Crema cremada", "Torró de crema cremada", "Torrons de crema cremada", "#F0B53C", "#7D4317", "#DB9422"},
	"nata-nous":                 {"Nata i nous", "Torró de nata i nous", "Torrons de nata i nous", "#F6E7CC", "#FCF5E7", "#8A5A33"},
	"coco":                      {"Coco", "Torró de coco", "Torrons de coco", "#F7F2E6", "#FFFFFF", "#DCCFB4"},
	"festuc":                    {"Festuc", "Torró de festuc", "Torrons de festuc", "#A9B65A", "#C3CE7C", "#6F7F2C"},
	"xocolata-crocant":          {"Xocolata cruixent", "Torró de xocolata cruixent", "Torrons de xocolata cruixent", "#5A3320", "#7A4A30", "#D9B27C"},
	"xocolata-fruits-secs":      {"Xocolata i fruits secs", "Torró de xocolata i fruits secs", "Torrons de xocolata i fruits secs", "#4E2B1B", "#6C402A", "#E7C08C"},
	"trufa":                     {"Trufa", "Torró de trufa", "Torrons de trufa", "#3E2418", "#573525", "#6E4733"},
	"praline":                   {"Praliné", "Torró de praliné", "Torrons de praliné", "#9A6338", "#B98153", "#6E4122"},
	"massapa":                   {"Massapà", "Massapà", "Massapans", "#F0D7A0", "#F8E8C4", "#DDB973"},
	"fruita":                    {"Fruites", "Torró de fruites", "Torrons de fruites", "#F3DFB4", "#FAEFD5", "#B8402F"},
	domain.ProductTypeSpecialty: {"Sabors d'autor", "Torró d'autor", "Torrons d'autor", "#D99A9A", "#E9BABA", "#5A3320"},
}

// typeOf returns how to name and draw a product type. A type added to the
// catalogue before this table falls back to its database name and the tou
// drawing.
func typeOf(id, dbName string) torroType {
	if t, ok := torroTypes[id]; ok {
		return t
	}
	t := torroTypes["tou"]
	name := shortName(dbName)
	if name == "" {
		name = "Torró"
	}
	t.Label, t.Singular, t.Plural = name, name, name
	return t
}

// slab draws a cut bar of the given type. It is decorative (the name is
// always next to it), and sized by CSS.
func slab(typeId string) template.HTML {
	t := typeOf(typeId, "")
	// Every value comes from the table above, so the markup is trusted.
	return template.HTML(fmt.Sprintf(`<svg class="slab" aria-hidden="true" focusable="false" viewBox="0 0 310 150"><g transform="translate(34 8) skewX(-12)"><rect x="12" y="18" width="260" height="110" rx="10" fill="#6B4A2A" opacity=".18"/><rect width="260" height="110" rx="10" fill="%s"/><rect width="260" height="24" rx="10" fill="%s"/><g fill="%s"><ellipse cx="45" cy="58" rx="16" ry="9"/><ellipse cx="105" cy="78" rx="16" ry="9"/><ellipse cx="160" cy="52" rx="16" ry="9"/><ellipse cx="215" cy="82" rx="16" ry="9"/><ellipse cx="80" cy="96" rx="12" ry="7"/><ellipse cx="190" cy="98" rx="12" ry="7"/><ellipse cx="232" cy="48" rx="12" ry="7"/></g></g></svg>`,
		t.slab, t.crust, t.bits))
}

// tenth formats a figure with one decimal and a decimal comma ("8,1").
func tenth(v float64) string {
	return strings.Replace(fmt.Sprintf("%.1f", v), ".", ",", 1)
}

// ordinal writes a Catalan masculine ordinal: 1r, 2n, 3r, 4t, 5è...
func ordinal(n int) string {
	switch n {
	case 1, 3:
		return fmt.Sprintf("%dr", n)
	case 2:
		return "2n"
	case 4:
		return "4t"
	}
	return fmt.Sprintf("%dè", n)
}

// de joins the preposition to a name, with the elision Catalan needs before
// a vowel or a silent h ("d'Hacendado", "de Bonpreu").
func de(name string) string {
	if name != "" && strings.ContainsRune("aeiouhàèéíòóúAEIOUHÀÈÉÍÒÓÚ", []rune(name)[0]) {
		return "d'" + name
	}
	return "de " + name
}

// upperFirst capitalises the first letter, for a sentence that starts with a
// name. The page is set in lowercase by CSS; the DOM keeps natural case.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
