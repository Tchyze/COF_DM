package fiches

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Ce qui manque à une feuille quand le pack importé demande une valeur qu'elle n'a jamais eue : elle
// reste à saisir. Rien n'est inventé à sa place, et ce qui la lit ne se calcule pas.

// absente : la feuille n'a pas cette ressource, que le pack fait saisir. La vie vaut au moins 1 : à 0,
// elle n'a jamais été saisie (un autre pack la calculait).
func (f *Feuille) absente(x pack.Ressource) bool {
	r, ok := f.Ressources[x.Cle]
	return x.Max == "" && (!ok || x.Role == pack.RoleVie && r.Max == 0)
}

// ASaisir : les caractéristiques (« carac.x ») et les ressources (« ressource.x ») du pack que la
// feuille n'a pas, dans l'ordre du pack.
func (f *Feuille) ASaisir(rg *Regles) []string {
	if !rg.Chiffree() {
		return nil
	}
	var out []string
	for _, x := range rg.Pack.Caracteristiques {
		if _, ok := f.Carac[x.Cle]; !ok {
			out = append(out, "carac."+x.Cle)
		}
	}
	for _, x := range rg.Pack.Ressources {
		if f.absente(x) {
			out = append(out, "ressource."+x.Cle)
		}
	}
	return out
}

// Incalculables : les valeurs qui dépendent de ce qui reste à saisir (« mod.x », « v.x »,
// « ressource.x.max », « attaque.x »…). La feuille est dérivée.
func (f *Feuille) Incalculables() []string {
	var out []string
	for k := range f.manque {
		if _, saisie := f.Carac[strings.TrimPrefix(k, "carac.")]; strings.HasPrefix(k, "carac.") && !saisie || strings.HasSuffix(k, ".actuel") {
			continue
		}
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Manques : tout ce qui n'est pas connu, faute de saisie : ce qui reste à saisir et ce qui en dépend.
func (f *Feuille) Manques() []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(f.manque)), func(k string) bool { return strings.HasSuffix(k, ".actuel") })
}

// Manque : cette valeur (sous son nom dans une formule) n'est pas connue, faute de saisie.
func (f *Feuille) Manque(nom string) bool { return f.manque[nom] }

// exigerSaisie refuse ce qui aurait besoin de ce qui reste à saisir, en le nommant.
func (f *Feuille) exigerSaisie(rg *Regles) error {
	l := f.ASaisir(rg)
	if len(l) == 0 { // rien ne manque
		return nil
	}
	noms := make([]string, len(l))
	for i, k := range l {
		noms[i] = rg.NomCible(k)
	}
	return invalide("À saisir d'abord sur la feuille : %s.", strings.Join(noms, ", "))
}

// reprendre complète une feuille reçue à la place de la feuille avant : une caractéristique ou une
// ressource du pack qu'elle ne dit pas garde sa valeur d'avant ; si avant ne l'avait pas non plus, elle
// reste à saisir. Une ressource calculée que le pack ajoute part comme sur une feuille neuve.
func (f *Feuille) reprendre(rg *Regles, avant *Feuille) {
	if !rg.Chiffree() {
		return
	}
	for _, x := range rg.Pack.Caracteristiques {
		if _, ok := f.Carac[x.Cle]; !ok {
			if v, ok := avant.Carac[x.Cle]; ok {
				f.Carac[x.Cle] = v
			}
		}
	}
	neuve := FeuilleNeuve(rg)
	for _, x := range rg.Pack.Ressources {
		if _, ok := f.Ressources[x.Cle]; ok {
			continue
		}
		if v, ok := avant.Ressources[x.Cle]; ok {
			f.Ressources[x.Cle] = v
		} else if x.Max != "" {
			f.Ressources[x.Cle] = neuve.Ressources[x.Cle]
		}
	}
}

// monteeBloquee : la montée de niveau lit ou augmente ce qui reste à saisir.
func (f *Feuille) monteeBloquee(c contexte, rg *Regles) bool {
	p := rg.progression()
	for i, g := range p.Gains {
		if cle, _ := ressourceDe(g.Cible); c.manque()["ressource."+cle+".max"] || c.depend(rg.prog.Formule(fmt.Sprintf("progression.gains.%d.formule", i))) {
			return true
		}
	}
	return len(p.Gains) == 0 && c.manque()["ressource."+rg.Vie()+".max"] ||
		c.depend(rg.prog.Formule("progression.cout_rang")) || c.depend(rg.prog.Formule("progression.rang_permis"))
}

// cleManque : dans un contexte, les noms des valeurs qui ne sont pas connues.
const cleManque = "manque"

func (c contexte) manque() map[string]bool {
	m, _ := c[cleManque].(map[string]bool)
	return m
}

// depend : la formule lit une valeur qui n'est pas connue.
func (c contexte) depend(f *formules.Formule) bool {
	m := c.manque()
	if f == nil || len(m) == 0 {
		return false
	}
	if slices.ContainsFunc(f.Noms(), func(n string) bool { return m[n] }) {
		return true
	}
	if !f.AppelleModDe() {
		return false
	}
	lue, ctx := false, c.evaluer()
	de := ctx.ModDe
	ctx.ModDe = func(cle string) (int, error) {
		lue = lue || m["mod."+cle]
		return de(cle)
	}
	if f.Type() == formules.Booleen {
		_, _ = f.Booleen(ctx)
	} else {
		_, _ = f.Entier(ctx)
	}
	return lue
}

// calculee : la valeur « nom » de la formule. Si elle lit ce qui n'est pas connu, elle ne l'est pas non
// plus, et son échec n'est pas une erreur du pack.
func (c contexte) calculee(f *formules.Formule, nom string, erreurs map[string]string) int {
	if c.depend(f) {
		c.manque()[nom] = true
		erreurs = nil
	}
	return c.entier(f, nom, erreurs)
}

// manques : ce qui n'est pas connu avant tout calcul ; inconnus : les cibles d'un bonus qui ne se
// calcule pas.
func (f *Feuille) manques(rg *Regles, inconnus map[string]bool) map[string]bool {
	m := maps.Clone(inconnus)
	if m == nil {
		m = map[string]bool{}
	}
	for _, x := range rg.Pack.Caracteristiques {
		if _, ok := f.Carac[x.Cle]; !ok {
			m["carac."+x.Cle] = true
		}
		if m["carac."+x.Cle] {
			m["mod."+x.Cle] = true
		}
	}
	for _, x := range rg.Pack.Ressources {
		k := "ressource." + x.Cle
		if f.absente(x) {
			m[k+".max"] = true
		}
	}
	return m
}

// MaxSaisi : le maximum de cette ressource se saisit sur la feuille (le pack ne le calcule pas).
func (rg *Regles) MaxSaisi(cle string) bool {
	i, ok := rg.place["ressource."+cle]
	return ok && rg.Pack.Ressources[i].Max == ""
}
