package combat

// Ce que l'écran reçoit d'une attaque ordinaire, figé avant le lot « combat du pack » (étape D de
// l'ADR 0001, bêta 3) sur le code d'alors : la réponse entière, clé par clé, et le journal. Une clé de
// plus ou de moins, c'est un écran ou un clic qui change pour qui n'emploie aucune nouveauté. Y sont
// aussi les effets de zone sous des règles sans type de dégâts ni sauvegarde. Règles et fiches inventées.

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// aPlat range un objet JSON en « chemin → valeur ».
func aPlat(t table, chemin string, v any) {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			t[chemin] = "{}"
		}
		for k, y := range x {
			aPlat(t, chemin+"."+k, y)
		}
	case []any:
		if len(x) == 0 {
			t[chemin] = "[]"
		}
		for i, y := range x {
			aPlat(t, fmt.Sprintf("%s.%d", chemin, i), y)
		}
	default:
		t[chemin] = x
	}
}

func brutJSON(v any) (x any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, &x); err != nil {
		panic(err)
	}
	return x
}

// projeterEcran : tout ce que l'écran lit du dernier jet, les PV et le journal.
func projeterEcran(st *Etat) table {
	t := table{"round": st.Round, "tour": st.Tour}
	aPlat(t, "resultat", brutJSON(st.Resultat))
	aPlat(t, "zone", brutJSON(st.Zone))
	for _, c := range st.Cbts {
		t["pv."+c.Nom], t["pc."+c.Nom], t["pm."+c.Nom] = c.Pv, c.res("pc").Actuel, c.res("pm").Actuel
		for e, d := range c.Etats {
			t["etat."+c.Nom+"."+e] = int(d)
		}
	}
	for i, l := range st.Log {
		t[fmt.Sprintf("journal.%03d", i)] = l.K + " | " + l.T
	}
	return t
}

func TestReferenceEcranAttaque(t *testing.T) {
	dm := func(v int) table { return a("appliquer_dm", table{"valeur": v}) }
	jouerAvec(t, "ecran_attaque", reglesReference(), false, troupe("Aldo", "Zora", "Brute", "Rat"), []pas{
		{nom: "touche", action: frappe("Aldo", "Brute", 0, "manuel", 12), des: []int{6}},
		{nom: "applique", action: dm(7)},
		{nom: "rate", action: frappe("Aldo", "Brute", 0, "manuel", 6)},
		{nom: "rate_rattrapable", action: a("chance", nil), des: []int{2}},
		{nom: "applique_apres_chance", action: dm(3)},
		{nom: "critique", action: frappe("Zora", "Brute", 0, "manuel", 19), des: []int{5}},
		{nom: "ignore", action: a("ignorer_dm", nil)},
		{nom: "un_naturel", action: frappe("Aldo", "Brute", 0, "manuel", 1)},
		{nom: "reduit_a_rien", action: frappe("Aldo", "Rat", 1, "manuel", 15), des: []int{3}},
		{nom: "applique_rien", action: dm(0)},
		{nom: "corrige", action: frappe("Brute", "Aldo", 0, "manuel", 15), des: []int{4}},
		{nom: "applique_corrige", action: dm(2)},
		{nom: "sans_formule", action: frappe("Brute", "Aldo", 3, "manuel", 18)},
		{nom: "vrais_des", action: frappe("Brute", "Aldo", 0, "reel", 18)},
		{nom: "vrais_des_dm", action: a("appliquer_dm", table{"cle": "des", "valeur": 5})},
		{nom: "vrais_des_critique", action: frappe("Aldo", "Brute", 0, "reel", 20)},
		{nom: "vrais_des_critique_dm", action: a("appliquer_dm", table{"cle": "des", "valeur": 9})},
		{nom: "automatique", action: frappe("Aldo", "Brute", 0, "", 0, table{"divers": 2}), des: []int{13, 8}},
		{nom: "sort_paye", action: frappe("Aldo", "Brute", 2, "manuel", 15, table{"cout_pm": 2}), des: []int{1, 2, 3}},
		{nom: "met_a_terre", action: frappe("Zora", "Rat", 0, "manuel", 17, table{"dm": "20"})},
		{nom: "applique_a_terre", action: dm(11)},
	}, projeterEcran)
}

func TestReferenceEcranZone(t *testing.T) {
	un := 1
	zone := func(jet, degats string, reste table) table {
		m := table{"type": "attaque", "att": "Brute", "attaque": 0, "act": "G", "cibles": []string{"Aldo", "Zora", "Guide"}}
		if jet != "" {
			m["zone"] = modele.Zone{Jet: jet, Degats: degats}
		}
		for k, v := range reste {
			m[k] = v
		}
		return m
	}
	appliquer := a("appliquer_dm", nil)
	l := troupe("Aldo", "Zora", "Brute", "Guide", "Rat")
	for _, c := range l {
		if c.Nom == "Brute" {
			c.Attaques[0].Zone = &modele.Zone{Jet: "commun"}
			c.Attaques[1].Zone = &modele.Zone{Jet: "chaque", Degats: "chaque"}
			c.Attaques[2].Zone = &modele.Zone{Jet: "commun", CiblesMax: &un}
		}
		for i := range c.Actives {
			if c.Actives[i].Cle == "cri" {
				c.Actives[i].Action = &pack.Action{Degats: "1d6+2", Zone: &modele.Zone{Degats: "commun"}}
			}
		}
	}
	jouerAvec(t, "ecran_zone", reglesReference(), false, l, []pas{
		{nom: "commun", action: zone("", "", nil), des: []int{10, 6}},
		{nom: "commun_applique", action: appliquer},
		{nom: "commun_maximum", action: zone("", "", nil), des: []int{20, 3}},
		{nom: "commun_ignore", action: a("ignorer_dm", nil)},
		{nom: "commun_saisi", action: zone("", "", table{"mode": "manuel", "nat": 11}), des: []int{5}},
		{nom: "commun_montants", action: a("appliquer_dm", table{"par_cible": table{"Zora": table{"montant": 3}, "Guide": table{"montant": 0}}})},
		{nom: "chacune", action: zone("", "", table{"attaque": 1}), des: []int{16, 4, 20, 5, 6}},
		{nom: "chacune_appliquee", action: appliquer},
		{nom: "trop_de_cibles", action: zone("", "", table{"attaque": 2})},
		{nom: "reel", action: zone("", "", table{"mode": "reel", "nat": 14})},
		{nom: "reel_dm", action: a("appliquer_dm", table{"cle": "des", "valeurs": []int{6}})},
		{nom: "capacite", action: table{"type": "capacite", "id": "Aldo", "capacite": "cri", "dm": "1d6+2", "cibles": []string{"Brute", "Rat"}}, des: []int{4}},
		{nom: "capacite_appliquee", action: appliquer},
	}, projeterEcran)
}

// Ce que les écrans savent des règles : une section de plus est une case de plus à l'écran.
func TestReferenceEcranRegles(t *testing.T) {
	var l []table
	for _, x := range []struct {
		nom string
		rg  *Regles
	}{{"pack", reglesReference()}, {"sans_pack", minimales()}} {
		v := table{}
		aPlat(v, "combat", brutJSON(x.rg.Vue()))
		l = append(l, table{"pas": x.nom, "change": v})
	}
	comparerReference(t, "ecran_regles", l)
}
