package httpapi

import (
	"crypto/subtle"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/grade"
)

// maxIntervaloGrade cobre uma noite com folga. Sem teto, um pedido devolveria a
// fila inteira, que tem mais de 10 mil faixas.
const maxIntervaloGrade = 24 * time.Hour

// RotasServico é a superfície para o website, servida em porta PRÓPRIA que o
// Traefik não publica. Não monte isto em Routes: o Traefik encaminha o domínio
// inteiro para a porta pública, e a chave passaria a ser a única barreira entre
// a internet e a programação.
func (s *Server) RotasServico() http.Handler {
	r := chi.NewRouter()
	r.Route("/servico", func(sv chi.Router) {
		sv.Use(exigirChave(s.cfg.ServicoChave))
		sv.Get("/trocas/grade", s.handleGradeDeTrocas)
		sv.Get("/trocas/acervo", s.handleAcervoDeTrocas)
		sv.Post("/trocas", s.handleTrocar)
		sv.Post("/trocas/conferir", s.handleConferirTroca)
		sv.Post("/trocas/acompanhar", s.handleAcompanharTrocas)
		sv.Post("/trocas/desfazer", s.handleDesfazerTroca)
	})
	return r
}

func exigirChave(chave string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			enviada := r.Header.Get("X-Servico-Key")
			if chave == "" || subtle.ConstantTimeCompare([]byte(enviada), []byte(chave)) != 1 {
				// Sem ecoar a chave enviada: ela não vai para o log.
				log.Printf("serviço: chave ausente ou inválida em %s", r.URL.Path)
				writeErr(w, http.StatusUnauthorized, "unauthorized", "Chave de serviço ausente ou inválida.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) handleGradeDeTrocas(w http.ResponseWriter, r *http.Request) {
	de, erroDe := time.Parse(time.RFC3339, r.URL.Query().Get("de"))
	ate, erroAte := time.Parse(time.RFC3339, r.URL.Query().Get("ate"))
	if erroDe != nil || erroAte != nil || !ate.After(de) || ate.Sub(de) > maxIntervaloGrade {
		writeErr(w, http.StatusBadRequest, "bad_request", "de e ate são obrigatórios (RFC 3339), com até 24 h entre eles")
		return
	}

	// update=false: o Node responde da memória, sem comando no MPD e sem ligar a
	// trava "busy" que atrapalha o operador. E não usa a fila em cache do
	// gateway, que não enxerga o que o cliente Windows muda.
	fila, err := s.node.GetPlaylist(r.Context(), false)
	if err != nil {
		writeNodeErr(w, err)
		return
	}
	// Aqui não serve o último status do poller: hora prevista com âncora velha
	// diria que dá para trocar o que já está no ar.
	st, err := s.node.GetStatus(r.Context())
	if err != nil {
		writeNodeErr(w, err)
		return
	}
	pastas := grade.PastasPadrao().ComMusica(s.cfg.PastasMusica)
	writeJSON(w, http.StatusOK, grade.Montar(fila, st, pastas, s.now(), de, ate))
}
