package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/auth"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/catalogo"
)

// cadastroProgramas é a parte do catálogo do site que guarda os programas.
type cadastroProgramas interface {
	Programas(ctx context.Context) (json.RawMessage, error)
	SalvarPrograma(ctx context.Context, id int, p catalogo.Programa, editadoPor string) (json.RawMessage, error)
	DetectarProgramas(ctx context.Context, editadoPor string) (json.RawMessage, error)
}

func (s *Server) responderProgramas(w http.ResponseWriter, f func(cadastroProgramas) (json.RawMessage, error)) {
	cadastro, _ := s.catalogo.(cadastroProgramas)
	err := catalogo.ErrDesligado
	var corpo json.RawMessage
	if cadastro != nil {
		corpo, err = f(cadastro)
	}
	var recusa *catalogo.ErroSite
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, corpo)
	case errors.As(err, &recusa):
		writeErr(w, recusa.Status, "programa_recusado", recusa.Mensagem)
	case errors.Is(err, catalogo.ErrDesligado):
		writeErr(w, http.StatusServiceUnavailable, "catalogo_indisponivel", "O catálogo do site não está configurado neste gateway.")
	default:
		log.Printf("programas: %v", err)
		writeErr(w, http.StatusBadGateway, "catalogo_erro", "O site não respondeu. Tente de novo em instantes.")
	}
}

func (s *Server) handleListarProgramas(w http.ResponseWriter, r *http.Request) {
	s.responderProgramas(w, func(c cadastroProgramas) (json.RawMessage, error) { return c.Programas(r.Context()) })
}

func (s *Server) handleDetectarProgramas(w http.ResponseWriter, r *http.Request) {
	s.responderProgramas(w, func(c cadastroProgramas) (json.RawMessage, error) {
		return c.DetectarProgramas(r.Context(), auth.EmailFromContext(r.Context()))
	})
}

// handleSalvarPrograma cria (sem id na rota) ou altera. O autor vem da sessão.
func (s *Server) handleSalvarPrograma(w http.ResponseWriter, r *http.Request) {
	id := 0
	if texto := chi.URLParam(r, "id"); texto != "" {
		var err error
		if id, err = strconv.Atoi(texto); err != nil || id <= 0 {
			writeErr(w, http.StatusNotFound, "nao_encontrado", "Programa não encontrado.")
			return
		}
	}
	var p catalogo.Programa
	if !decodeBody(w, r, &p) {
		return
	}
	s.responderProgramas(w, func(c cadastroProgramas) (json.RawMessage, error) {
		return c.SalvarPrograma(r.Context(), id, p, auth.EmailFromContext(r.Context()))
	})
}
