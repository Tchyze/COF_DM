package modele

import (
	"testing"
)

// La description d'un effet (valeurs inventées) : bornes, cibles, durée exigée, formules lues.
func TestNormaliserEffet(t *testing.T) {
	e, err := NormaliserEffet(map[string]any{
		"immediat":  []any{map[string]any{"cible": "pv", "formule": " 1d6 + 2 "}},
		"bonus":     []any{map[string]any{"cible": "carac.for", "valeur": 2}, map[string]any{"cible": "arme.degats", "valeur": 1}, map[string]any{"cible": "v.defense", "valeur": 0}},
		"recurrent": map[string]any{"cible": "pv", "formule": "1d4", "perte": true},
		"duree":     map[string]any{"genre": "rounds", "rounds": 3},
	})
	if err != nil || e.Immediat[0].Formule != "1d6+2" || len(e.Bonus) != 2 || !e.Recurrent.Perte || e.Duree.Rounds != 3 {
		t.Fatalf("effet complet : %v %+v", err, e)
	}
	// seulement immédiat : pas de durée gardée
	if e, err := NormaliserEffet(map[string]any{"immediat": []any{map[string]any{"cible": "pm", "formule": 3}}, "duree": map[string]any{"genre": "jour"}}); err != nil || e.Duree != nil || e.Immediat[0].Formule != "3" {
		t.Fatalf("effet immédiat : %v %+v", err, e)
	}
	// rien : aucun effet
	if e, err := NormaliserEffet(map[string]any{}); err != nil || e != nil {
		t.Fatalf("effet vide : %v %+v", err, e)
	}
	refuses := []map[string]any{
		{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 2}}},                                                               // sans durée
		{"bonus": []any{map[string]any{"cible": "vitesse", "valeur": 2}}, "duree": map[string]any{"genre": "jour"}},                       // cible inconnue
		{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 50}}, "duree": map[string]any{"genre": "jour"}},                    // trop fort
		{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 1}}, "duree": map[string]any{"genre": "semaine"}},                  // durée inconnue
		{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 1}}, "duree": map[string]any{"genre": "rounds"}},                   // rounds manquants
		{"immediat": []any{map[string]any{"cible": "pv", "formule": "beaucoup"}}},                                                         // formule illisible
		{"immediat": []any{map[string]any{"cible": "pv", "formule": "-3"}}},                                                               // négative : « perte »
		{"immediat": []any{map[string]any{"cible": "PV max", "formule": "1"}}},                                                            // cible immédiate
		{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 1, "carac": "Force !"}}, "duree": map[string]any{"genre": "main"}}, // carac
	}
	for i, x := range refuses {
		if _, err := NormaliserEffet(x); err == nil {
			t.Fatalf("effet %d accepté : %v", i, x)
		}
	}
}

// Utilisation d'un objet : consommation et charges structurées.
func TestNormaliserUtilisation(t *testing.T) {
	u, err := NormaliserUtilisation(map[string]any{"conso": "charges", "charges": map[string]any{"restantes": 2, "max": 5, "recharge": "repos:halte", "vide": true}})
	if err != nil || u.Charges.Restantes != 2 || u.Charges.Max != 5 || u.Charges.Recharge != "repos:halte" || !u.Charges.Vide {
		t.Fatalf("charges : %v %+v", err, u)
	}
	if u, err := NormaliserUtilisation(map[string]any{"conso": "exemplaire"}); err != nil || u != nil {
		t.Fatalf("utilisation sans effet ni charges : %v %+v", err, u)
	}
	for _, x := range []map[string]any{
		{"conso": "charges"},
		{"conso": "charges", "charges": map[string]any{"restantes": 6, "max": 5}},
		{"conso": "charges", "charges": map[string]any{"restantes": 1, "max": 5, "recharge": "lune"}},
		{"conso": "a volonte"},
	} {
		if _, err := NormaliserUtilisation(x); err == nil {
			t.Fatalf("utilisation acceptée : %v", x)
		}
	}
	// dans les chiffres d'un objet
	c, err := equipement(map[string]any{"utilisation": map[string]any{"conso": "illimite", "effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "2"}}}}})
	if err != nil || c.(ChiffresObjet).Utilisation.Conso != "illimite" {
		t.Fatalf("chiffres avec utilisation : %v %+v", err, c)
	}
}

// L'ancien texte des charges se relit quand il le peut.
func TestLireCharges(t *testing.T) {
	for texte, attendu := range map[string]Charges{"3 / 5": {3, 5, "", false}, "3/5": {3, 5, "", false}, " 2 sur 4 ": {2, 4, "", false}, "4": {4, 4, "", false}} {
		if c, ok := LireCharges(texte); !ok || c != attendu {
			t.Fatalf("%q : %v %+v", texte, ok, c)
		}
	}
	for _, texte := range []string{"une dose", "6/5", "0", "", "3 / 5 doses"} {
		if _, ok := LireCharges(texte); ok {
			t.Fatalf("%q lu", texte)
		}
	}
	for c, attendu := range map[string][2]bool{"v.defense": {true, true}, "ressource.pv.max": {true, true}, "groupe.attaques": {true, true}, "arme.degats": {false, true},
		"degats.contact": {false, true}, "degats": {false, true}, "ressource.pv": {}, "mod.for": {}, "arme.portee": {}, "v.Defense": {}, "": {}} {
		if CibleBonus(c) != attendu[0] || CibleEffet(c) != attendu[1] {
			t.Errorf("cible %q : bonus %v, effet %v", c, CibleBonus(c), CibleEffet(c))
		}
	}
}

// Un effet et une utilisation se lisent en clair.
func TestTexteEffet(t *testing.T) {
	u, _ := NormaliserUtilisation(map[string]any{"conso": "charges", "charges": map[string]any{"restantes": 2, "max": 5, "recharge": "jour"},
		"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1d8+3"}},
			"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 2}}, "duree": map[string]any{"genre": "rounds", "rounds": 3}}})
	if got := u.Texte(nil); got != "rend 1d8+3 PV ; FOR +2, 3 rounds (charges : 2 / 5, rechargées au Nouveau jour)" {
		t.Fatalf("texte : %q", got)
	}
}
