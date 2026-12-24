package store

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// MetaReserves : les réserves communes de la table ({"clé": valeur}), réglage de l'univers qui voyage
// avec la synchronisation. Une clé absente vaut 0.
const MetaReserves = "reserves"

// lireReserves valide un réglage reçu : des clés, des nombres de 0 à 1000. Le pack d'ici peut ne pas
// connaître une clé : elle se garde.
func lireReserves(brut []byte) (map[string]int, error) {
	var m map[string]int
	if json.Unmarshal(brut, &m) != nil || len(m) > 50 {
		return nil, invalide("réserves : un objet {\"clé\": nombre} est attendu")
	}
	for k, n := range m {
		if !modele.CleValide(k) || n < 0 || n > 1000 {
			return nil, invalide("réserve « %.40s » : une clé et un nombre de 0 à 1000", k)
		}
	}
	maps.DeleteFunc(m, func(_ string, n int) bool { return n == 0 })
	return m, nil
}

// Reserves : la valeur de chaque réserve de l'univers (0 : absente).
func (s *Store) Reserves() map[string]int {
	v, _ := s.Meta(MetaReserves)
	return reservesDe(v)
}

func reservesDe(brut string) map[string]int {
	if m, err := lireReserves([]byte(brut)); err == nil && m != nil {
		return m
	}
	return map[string]int{}
}

// ChangerReserves ajoute ces écarts aux réserves que déclare le pack, de 0 à leur maximum, et rend ce qui
// a vraiment changé. detail : pour le journal (vide : le nom et les valeurs seuls).
func (s *Store) ChangerReserves(ecarts map[string]int, detail, auteur string) (map[string]int, error) {
	return s.reserves(func(r pack.Reserve, avant int) int { return avant + ecarts[r.Cle] }, detail, auteur)
}

// FixerReserve donne cette valeur à une réserve, AjouterReserve la change de cet écart ; ViderReserves les
// remet toutes à zéro.
func (s *Store) FixerReserve(cle string, n int, auteur string) error {
	return s.uneReserve(cle, func(int) int { return n }, auteur)
}

func (s *Store) AjouterReserve(cle string, ecart int, auteur string) error {
	return s.uneReserve(cle, func(avant int) int { return avant + ecart }, auteur)
}

func (s *Store) uneReserve(cle string, nouvelle func(avant int) int, auteur string) error {
	if p := s.Pack().Pack; p == nil || p.Combat == nil || !slices.ContainsFunc(p.Combat.Reserves, func(r pack.Reserve) bool { return r.Cle == cle }) {
		return invalide("le pack système n'a pas de réserve « %.40s »", cle)
	}
	_, err := s.reserves(func(r pack.Reserve, avant int) int {
		if r.Cle == cle {
			return nouvelle(avant)
		}
		return avant
	}, "", auteur)
	return err
}

func (s *Store) ViderReserves(auteur string) error {
	_, err := s.reserves(func(pack.Reserve, int) int { return 0 }, "remise à zéro", auteur)
	return err
}

func (s *Store) reserves(nouvelle func(r pack.Reserve, avant int) int, detail, auteur string) (map[string]int, error) {
	p := s.Pack().Pack
	if p == nil || p.Combat == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var brut string
	_ = s.db.QueryRow(`SELECT valeur FROM meta WHERE cle=?`, MetaReserves).Scan(&brut)
	m, change := reservesDe(brut), map[string]int{}
	texte := ""
	for _, r := range p.Combat.Reserves {
		avant := m[r.Cle]
		n := max(0, min(r.Max, nouvelle(r, avant)))
		if n == avant {
			continue
		}
		change[r.Cle], m[r.Cle] = n-avant, n
		if texte != "" {
			texte += ", "
		}
		texte += fmt.Sprintf("%s : %d → %d", r.Nom, avant, n)
	}
	if len(change) == 0 {
		return change, nil
	}
	maps.DeleteFunc(m, func(_ string, n int) bool { return n == 0 })
	v := ""
	if len(m) > 0 {
		v = canonique(m)
	}
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES (?,?)`, MetaReserves, v); err != nil {
		return nil, err
	}
	if detail != "" {
		texte += " (" + detail + ")"
	}
	noter(s.db, "réserves", 0, "", texte, auteur)
	return change, nil
}
