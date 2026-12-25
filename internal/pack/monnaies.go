package pack

// LesMonnaies : les monnaies en vigueur, celles du pack, sinon celles du pack minimal (p peut être
// nil). Seule source des clés de monnaie ; à ne pas modifier.
func (p *Pack) LesMonnaies() []Monnaie {
	if p == nil || len(p.Monnaies) == 0 {
		return Minimal().Monnaies
	}
	return p.Monnaies
}

// ClesMonnaies : leurs clés, dans l'ordre.
func ClesMonnaies(m []Monnaie) []string {
	l := make([]string, len(m))
	for i, x := range m {
		l[i] = x.Cle
	}
	return l
}

// monnaiesParDefaut : celles de LesMonnaies sans pack. Le validateur, dont dépend Minimal, ne peut pas l'appeler.
var monnaiesParDefaut []Monnaie

func init() { monnaiesParDefaut = Minimal().Monnaies }
