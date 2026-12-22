package formules

import (
	"strings"
	"testing"
)

// Formules les plus coûteuses que les plafonds admettent, par genre.
var pires = map[string]string{
	// 100 nœuds, le plus d'opérations.
	"operations": "max(" + strings.Repeat("1,", 96) + "1)",
	// Le plus de lectures de noms.
	"noms": "niveau" + strings.Repeat("+niveau", 41),
	// Le plus de noms groupés (quatre nœuds par nom et son opérateur).
	"groupes": "carac.sel" + strings.Repeat("+carac.sel", 24),
	// Le plus de divisions.
	"divisions": "total" + strings.Repeat("/total", 49),
}

func BenchmarkCompiler2000(b *testing.B) {
	for nom, texte := range pires {
		// Complétée à la longueur maximale.
		texte += strings.Repeat(" ", LongueurMax-len(texte))
		b.Run(nom, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for range 2000 {
					if _, err := Compiler(texte, porteeEssai); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func BenchmarkEvaluerPire(b *testing.B) {
	for nom, texte := range pires {
		f, err := Compiler(texte, porteeEssai)
		if err != nil {
			b.Fatal(err)
		}
		ctx := contexteEssai()
		b.Run(nom, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := f.Decimal(ctx); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
