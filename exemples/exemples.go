// Package exemples porte le guide qu'on donne à une IA pour écrire un pack : l'application le rend tel
// qu'il est pour sa version.
package exemples

import _ "embed"

//go:embed GUIDE-IA.md
var GuideIA string
