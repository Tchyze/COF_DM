package combat

// Compléments des chiffres de référence (reference_chiffres_test.go), figés au début du lot 3 de
// l'ADR 0001, sur le code d'avant internal/jets. Ils figent ce que l'application FAIT, y compris ce qui
// paraît discutable (voir « Comportements figés » dans SUIVI.md).

import (
	"testing"
)

// libre : un combattant saisi à la main dans l'écran du combat.
func libre(camp string, qte int, fiche table) table {
	return a("ajouter", table{"camp": camp, "qte": qte, "fiche": fiche})
}

func TestReferenceEgalites(t *testing.T) {
	x := func(nom string, init, sag int) table {
		return table{"nom": nom, "init": init, "sag": sag, "pv": 5, "defense": 10}
	}
	jouer(t, "egalites", reglesReference(), false, troupe("Zora", "Aldo", "Brute"), []pas{
		{nom: "pj_tout_egal_avant_par_le_nom", action: libre("pj", 1, x("Bela", 14, 15))},
		{nom: "pj_tout_egal_apres_par_le_nom", action: libre("pj", 1, x("zoulou", 14, 15))},
		{nom: "allie_a_egalite", action: libre("allie", 1, x("Cid", 14, 0))},
		{nom: "ennemi_a_egalite_avant_par_le_nom", action: libre("ennemi", 1, x("Ane", 14, 0))},
		{nom: "ennemi_departage_ignore", action: libre("ennemi", 1, x("Yak", 14, 30))},
		{nom: "groupe_a_egalite", action: libre("ennemi", 2, x("Loup", 14, 0))},
		{nom: "pj_departage_faible", action: libre("pj", 1, x("Abel", 14, 1))},
		{nom: "suivant", action: a("suivant", nil)},
		{nom: "arrivee_avant_le_courant", action: libre("ennemi", 1, x("Hibou", 20, 0))},
		{nom: "egalite_par_un_etat", action: etat("Hibou", "Ébloui", 0)},
		{nom: "trier", action: a("trier", nil)},
	})
}

func TestReferenceAttaquesMultiples(t *testing.T) {
	coup := func(cible string, idx, nat int, act string) table {
		return frappe("Brute", cible, idx, "manuel", nat, table{"act": act})
	}
	suivant := a("suivant", nil)
	jouer(t, "attaques_multiples", reglesReference(), false, troupe("Brute", "Zora", "Aldo"), []pas{
		{nom: "vers_aldo", action: suivant},
		{nom: "vers_brute", action: suivant},
		{nom: "contact", action: coup("Zora", 0, 9, "A"), des: []int{4}},
		{nom: "applique_contact", action: a("appliquer_dm", table{"valeur": 7})},
		{nom: "seconde_refusee", action: coup("Zora", 1, 12, "A")},
		{nom: "distance_gratuite", action: coup("Zora", 1, 12, "G"), des: []int{6}},
		{nom: "applique_distance", action: a("appliquer_dm", table{"valeur": 6})},
		{nom: "magie_gratuite_ratee", action: coup("Aldo", 2, 13, "G")},
		{nom: "magie_gratuite", action: coup("Aldo", 2, 14, "G"), des: []int{4, 4, 6}},
		{nom: "mouvement", action: a("action_utilisee", table{"cle": "M", "valeur": true})},
		{nom: "vers_zora_2", action: suivant},
		{nom: "vers_aldo_2", action: suivant},
		{nom: "vers_brute_2", action: suivant},
		{nom: "limitee_premiere", action: coup("Aldo", 0, 12, "L"), des: []int{1}},
		{nom: "applique_premiere", action: a("appliquer_dm", table{"valeur": 4})},
		{nom: "limitee_seconde", action: coup("Zora", 0, 20, "LS"), des: []int{2}},
		{nom: "applique_seconde", action: a("appliquer_dm", table{"valeur": 15})},
		{nom: "limitee_troisieme", action: coup("Aldo", 1, 3, "LS")},
		{nom: "attaque_apres_limitee", action: coup("Aldo", 0, 12, "A")},
		{nom: "sans_ligne_d_attaque", action: coup("Aldo", -1, 16, "G")},
		{nom: "sans_ligne_avec_dm", action: frappe("Brute", "Aldo", -1, "manuel", 16, table{"dm": "1d4"}), des: []int{3}},
		{nom: "ligne_absente", action: coup("Aldo", 9, 16, "G")},
		{nom: "dm_illisibles", action: frappe("Brute", "Aldo", 0, "manuel", 16, table{"dm": "beaucoup"})},
		{nom: "terminer", action: a("terminer", nil)},
	})
}

func TestReferenceVraisDes(t *testing.T) {
	saisie := func(v int) table { return a("appliquer_dm", table{"cle": "des", "valeur": v}) }
	test := func(id, c string, diff int, reste table) table {
		x := a("test", table{"id": id, "carac": c, "difficulte": diff})
		for k, v := range reste {
			x[k] = v
		}
		return x
	}
	jouer(t, "vrais_des", reglesReference(), false, troupe("Aldo", "Zora", "Brute", "Rat"), []pas{
		{nom: "de_absent", action: frappe("Aldo", "Brute", 0, "reel", 0)},
		{nom: "de_absent_manuel", action: frappe("Aldo", "Brute", 0, "manuel", 0)},
		{nom: "au_dela_du_de", action: frappe("Aldo", "Brute", 0, "reel", 21)},
		{nom: "un_naturel", action: frappe("Aldo", "Brute", 0, "reel", 1, table{"divers": 40})},
		{nom: "critique_etendu", action: frappe("Zora", "Rat", 0, "reel", 18)},
		{nom: "critique_etendu_dm", action: saisie(4)},
		{nom: "touche", action: frappe("Aldo", "Brute", 0, "reel", 12)},
		{nom: "dm_negatifs", action: saisie(-1)},
		{nom: "dm_sous_la_rd", action: saisie(1)},
		{nom: "dm_deja_appliques", action: saisie(5)},
		{nom: "touche_corrige", action: frappe("Aldo", "Brute", 0, "reel", 12)},
		{nom: "dm_nets_sans_rd", action: a("appliquer_dm", table{"valeur": 5})},
		{nom: "sans_formule", action: frappe("Aldo", "Brute", 3, "reel", 15)},
		{nom: "sans_formule_dm", action: saisie(6)},
		{nom: "fourbu", action: etat("Aldo", "Fourbu", 0)},
		{nom: "de_reduit_trop", action: frappe("Aldo", "Brute", 0, "reel", 13)},
		{nom: "de_reduit_maximum", action: frappe("Aldo", "Brute", 0, "reel", 12)},
		{nom: "de_reduit_dm", action: saisie(8)},
		{nom: "de_reduit_un_naturel", action: frappe("Aldo", "Brute", 0, "reel", 1)},
		{nom: "etendu_et_reduit", action: etat("Zora", "Vaseux", 0)},
		{nom: "etendu_et_reduit_maximum", action: frappe("Zora", "Brute", 0, "reel", 8)},
		{nom: "petrifie", action: etat("Brute", "Pétrifié", 0)},
		{nom: "critique_d_office", action: frappe("Aldo", "Brute", 0, "reel", 3)},
		{nom: "critique_d_office_dm", action: saisie(3)},
		{nom: "critique_d_office_sur_un", action: frappe("Aldo", "Brute", 0, "reel", 1)},
		{nom: "critique_d_office_sur_un_dm", action: saisie(3)},
		{nom: "attaquant_petrifie", action: frappe("Brute", "Aldo", 0, "reel", 15)},
		{nom: "test_oppose", action: test("Rat", "for", 0, table{"opposant": "Brute", "nat": 15, "nat_opp": 8})},
		{nom: "test_oppose_egalite", action: test("Rat", "for", 0, table{"opposant": "Brute", "nat": 15, "nat_opp": 8, "divers": 0})},
		{nom: "test_oppose_divers", action: test("Rat", "for", 0, table{"opposant": "Brute", "nat": 15, "nat_opp": 8, "divers": 1})},
		{nom: "test_oppose_hors_du_de", action: test("Rat", "for", 0, table{"opposant": "Brute", "nat": 15, "nat_opp": 0})},
		{nom: "test_oppose_un_seul_saisi", action: test("Rat", "for", 0, table{"opposant": "Brute", "nat": 15}), des: []int{6, 9}},
		{nom: "test_reduit_hors_du_de", action: test("Aldo", "for", 10, table{"nat": 13})},
		{nom: "test_reduit_maximum", action: test("Aldo", "for", 16, table{"nat": 12})},
		{nom: "test_reduit_un_naturel", action: test("Aldo", "for", 2, table{"nat": 1})},
	})
}

func TestReferenceChance(t *testing.T) {
	chance := a("chance", nil)
	remplir := a("modifier", table{"id": "Aldo", "champs": table{"pc": 9}})
	jouer(t, "chance", reglesReference(), false, troupe("Aldo", "Zora", "Brute", "Rat"), []pas{
		{nom: "remplir", action: remplir},
		{nom: "deja_touche", action: frappe("Aldo", "Brute", 0, "manuel", 12), des: []int{2}},
		{nom: "chance_sur_une_touche", action: chance, des: []int{7}},
		{nom: "critique", action: frappe("Aldo", "Brute", 0, "manuel", 20), des: []int{2}},
		{nom: "chance_sur_un_critique", action: chance, des: []int{5}},
		{nom: "dix_neuf", action: frappe("Aldo", "Brute", 0, "manuel", 19), des: []int{2}},
		{nom: "chance_ne_fait_pas_un_critique", action: chance, des: []int{3}},
		{nom: "applique", action: frappe("Aldo", "Brute", 0, "manuel", 12), des: []int{2}},
		{nom: "applique_dm", action: a("appliquer_dm", table{"valeur": 3})},
		{nom: "chance_apres_les_dm", action: chance},
		{nom: "petrifie", action: etat("Brute", "Pétrifié", 0)},
		{nom: "critique_d_office_sur_un", action: frappe("Aldo", "Brute", 0, "manuel", 1), des: []int{4}},
		{nom: "chance_sur_critique_d_office", action: chance, des: []int{6}},
		{nom: "fin_petrifie", action: sansEtat("Brute", "Pétrifié")},
		{nom: "fourbu", action: etat("Aldo", "Fourbu", 0)},
		{nom: "de_reduit_rate", action: frappe("Aldo", "Brute", 0, "manuel", 4)},
		{nom: "de_reduit_chance", action: chance, des: []int{1}},
		{nom: "de_reduit_un", action: frappe("Aldo", "Brute", 0, "manuel", 1)},
		{nom: "de_reduit_un_chance", action: chance},
		{nom: "reel_touche", action: frappe("Aldo", "Brute", 0, "reel", 11)},
		{nom: "reel_chance", action: chance},
		{nom: "ignorer", action: a("ignorer_dm", nil)},
		{nom: "sans_attaque", action: chance},
		{nom: "chance_a_terre", action: frappe("Zora", "Brute", 0, "manuel", 5)},
		{nom: "zora_tombe", action: a("pv", table{"id": "Zora", "sens": "degats", "valeur": 99})},
		{nom: "chance_d_un_pj_a_terre", action: chance, des: []int{2}},
	})
}

func TestReferenceOpposition(t *testing.T) {
	opp := func(id, contre, c, co string, nat, natOpp int, reste ...table) table {
		x := a("test", table{"id": id, "opposant": contre, "carac": c, "carac_opp": co, "nat": nat, "nat_opp": natOpp})
		for _, r := range reste {
			for k, v := range r {
				x[k] = v
			}
		}
		return x
	}
	chance := a("chance", table{"cle": "test"})
	jouer(t, "opposition", reglesReference(), false, troupe("Aldo", "Zora", "Brute", "Rat"), []pas{
		{nom: "opposant_un_naturel_total_superieur", action: opp("Rat", "Brute", "for", "for", 4, 1)},
		{nom: "opposant_un_naturel_egalite", action: opp("Rat", "Brute", "for", "for", 8, 1)},
		{nom: "opposant_un_naturel_total_inferieur", action: opp("Rat", "Brute", "for", "for", 9, 1)},
		{nom: "deux_un_naturels", action: opp("Brute", "Rat", "for", "for", 1, 1)},
		{nom: "vingt_contre_un", action: opp("Brute", "Rat", "for", "for", 20, 1)},
		{nom: "un_contre_vingt", action: opp("Brute", "Rat", "for", "for", 1, 20)},
		{nom: "deux_vingt_egalite", action: opp("Aldo", "Zora", "for", "dex", 20, 20)},
		{nom: "deux_vingt_gagne", action: opp("Zora", "Aldo", "dex", "sag", 20, 20)},
		{nom: "perdue", action: opp("Aldo", "Brute", "for", "for", 8, 12, table{"etat_echec": "Sonné", "duree": 1})},
		{nom: "chance_qui_gagne", action: chance},
		{nom: "perdue_de_loin", action: opp("Aldo", "Brute", "for", "for", 5, 12, table{"etat_echec": "Sonné", "duree": 1})},
		{nom: "chance_egalite_perd", action: chance},
		{nom: "perdue_contre_vingt", action: opp("Aldo", "Brute", "for", "int", 18, 20)},
		{nom: "chance_contre_vingt", action: chance},
		{nom: "plus_de_chance", action: opp("Aldo", "Brute", "for", "for", 5, 12)},
		{nom: "chance_refusee", action: chance},
		{nom: "zora_un_naturel", action: opp("Zora", "Brute", "for", "for", 1, 12)},
		{nom: "chance_sur_un", action: chance},
		{nom: "opposant_reduit", action: etat("Brute", "Fourbu", 0)},
		{nom: "opposant_reduit_maximum", action: opp("Rat", "Brute", "dex", "int", 8, 12)},
		{nom: "opposant_reduit_hors_du_de", action: opp("Rat", "Brute", "dex", "int", 8, 13)},
		{nom: "carac_opp_inconnue", action: opp("Rat", "Brute", "dex", "xxx", 8, 3)},
	})
}

func TestReferenceEtats(t *testing.T) {
	suivant := a("suivant", nil)
	capacite := func(etat string, duree int) table {
		return a("capacite", table{"id": "Aldo", "cible": "Brute", "capacite": "cri", "etat": etat, "duree": duree})
	}
	jouer(t, "etats", reglesReference(), false, troupe("Aldo", "Brute"), []pas{
		{nom: "ebloui", action: etat("Brute", "Ébloui", 2)},
		{nom: "sonne", action: etat("Brute", "Sonné", 1)},
		{nom: "def_cumulee_touche", action: frappe("Aldo", "Brute", 0, "manuel", 4), des: []int{1}},
		{nom: "def_cumulee_rate", action: frappe("Aldo", "Brute", 0, "manuel", 3)},
		{nom: "riposte_bloquee", action: frappe("Brute", "Aldo", 0, "manuel", 15)},
		{nom: "vers_brute", action: suivant},
		{nom: "brute_bloquee", action: frappe("Brute", "Aldo", 0, "manuel", 15, table{"act": "A"})},
		{nom: "sonne_fini", action: suivant},
		{nom: "ebloui_reste", action: frappe("Brute", "Aldo", 0, "manuel", 16), des: []int{2}},
		{nom: "duree_reprise", action: etat("Brute", "Ébloui", 3)},
		{nom: "vaseux_par_capacite", action: capacite("Vaseux", 1)},
		{nom: "ebloui_et_vaseux", action: frappe("Brute", "Aldo", 1, "manuel", 8)},
		{nom: "vers_brute_2", action: suivant},
		{nom: "vaseux_fini", action: suivant},
		{nom: "etat_libre", action: etat("Brute", "  Trempé   jusqu'aux os ", 1)},
		{nom: "etat_libre_sans_effet", action: frappe("Aldo", "Brute", 0, "manuel", 6)},
		{nom: "etat_sans_nom", action: etat("Brute", "   ", 1)},
		{nom: "duree_negative", action: etat("Aldo", "Ébloui", -4)},
		{nom: "posture_par_etat", action: etat("Aldo", "En garde", 0)},
		{nom: "posture_hors_du_tour", action: etat("Brute", "En garde", 0)},
		{nom: "def_ebloui_en_garde", action: frappe("Brute", "Aldo", 0, "manuel", 15), des: []int{3}},
		{nom: "effet_sur_un_ebloui", action: pose("Brute", "Écaille", "rounds", "", 1, nil, "def", 5, "init", 2, "att", 3)},
		{nom: "effet_et_etat", action: frappe("Aldo", "Brute", 0, "manuel", 11)},
		{nom: "effet_et_etat_touche", action: frappe("Aldo", "Brute", 0, "manuel", 16), des: []int{3}},
		{nom: "vers_brute_3", action: suivant},
		{nom: "effet_fini", action: suivant},
		{nom: "tout_retirer", action: sansEtat("Brute", "Ébloui")},
	})
}

// Sans règles, le reste du combat : égalités, opposition, chance, mana, états, effets et fin.
func TestReferenceSansReglesComplet(t *testing.T) {
	suivant := a("suivant", nil)
	opp := func(nat, natOpp int) table {
		return a("test", table{"id": "Aldo", "opposant": "Brute", "carac": "for", "nat": nat, "nat_opp": natOpp})
	}
	jouer(t, "sans_regles_complet", nil, false, troupe("Brute", "Zora", "Aldo", "Rat"), []pas{
		{nom: "chance_a_vide", action: a("chance", nil)},
		{nom: "vingt_sans_critique", action: frappe("Zora", "Brute", 0, "manuel", 20), des: []int{3}},
		{nom: "applique", action: a("appliquer_dm", table{"valeur": 4})},
		{nom: "hors_du_de", action: frappe("Zora", "Brute", 0, "manuel", 21)},
		{nom: "reel", action: frappe("Aldo", "Brute", 1, "reel", 20)},
		{nom: "reel_dm", action: a("appliquer_dm", table{"cle": "des", "valeur": 6})},
		{nom: "deux_attaques_au_tour", action: frappe("Zora", "Rat", 0, "manuel", 7, table{"act": "A"}), des: []int{8}},
		{nom: "limitee_puis", action: frappe("Zora", "Rat", 0, "manuel", 2, table{"act": "L"})},
		{nom: "suite", action: frappe("Zora", "Rat", 0, "manuel", 2, table{"act": "LS"})},
		{nom: "mouvement", action: a("action_utilisee", table{"cle": "M", "valeur": true})},
		{nom: "posture_inconnue", action: a("defense", table{"etat": "En garde"})},
		{nom: "opposition_vingt", action: opp(20, 19)},
		{nom: "opposition_un", action: opp(1, 1)},
		{nom: "opposition_egalite", action: opp(11, 10)},
		{nom: "un_qui_reussit", action: a("test", table{"id": "Aldo", "carac": "for", "difficulte": 4, "nat": 1})},
		{nom: "deux_des_quand_superieure", action: a("test", table{"id": "Zora", "carac": "dex", "difficulte": 10}), des: []int{3, 9}},
		{nom: "carac_absente", action: a("test", table{"id": "Zora", "carac": "ruse", "difficulte": 10}), des: []int{10}},
		{nom: "chance_test", action: a("chance", table{"cle": "test"})},
		{nom: "sort", action: frappe("Aldo", "Brute", 2, "manuel", 15, table{"cout_pm": 2}), des: []int{1, 1, 1}},
		{nom: "mana", action: a("pm", table{"id": "Aldo", "valeur": 1})},
		{nom: "effet", action: pose("Brute", "Carapace", "rounds", "", 1, nil, "def", 4, "rd", 3, "pv", 10, "init", -5, "att", 2, "dm_c", 3)},
		{nom: "effet_def", action: frappe("Aldo", "Brute", 0, "manuel", 13)},
		{nom: "effet_def_touche", action: frappe("Aldo", "Brute", 0, "manuel", 14), des: []int{8}},
		{nom: "effet_attaque", action: frappe("Brute", "Aldo", 0, "manuel", 10), des: []int{2}},
		{nom: "etat_en_rounds", action: etat("Aldo", "Fourbu", 1)},
		{nom: "vers_aldo", action: suivant},
		{nom: "vers_brute", action: suivant},
		{nom: "vers_rat", action: suivant},
		{nom: "round_2", action: suivant},
		{nom: "brute_tombe", action: a("pv", table{"id": "Brute", "sens": "degats", "valeur": 99})},
		{nom: "rat_tombe", action: a("pv", table{"id": "Rat", "sens": "degats", "valeur": 99})},
		{nom: "terminer", action: a("terminer", nil)},
	})
}
