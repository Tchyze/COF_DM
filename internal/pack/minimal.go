package pack

import (
	_ "embed"
	"sync"
)

// Le combat d'un univers sans pack : un pack comme les autres, lu et validé de la même façon. Aucune
// de ses clés n'est écrite dans le code.
//
//go:embed minimal.json
var minimalJSON []byte

// Minimal : le pack du combat quand l'univers n'en a pas. Partagé : à ne pas modifier.
var Minimal = sync.OnceValue(func() *Pack {
	p, err := Lire(minimalJSON)
	if err != nil {
		panic("pack minimal : " + err.Error()) // fichier embarqué : TestMinimal le vérifie
	}
	return p
})
