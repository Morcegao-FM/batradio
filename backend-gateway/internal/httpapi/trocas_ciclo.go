package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/grade"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

// Onde está, agora, a música que entrou numa troca.
const (
	estadoNaFila = "na_fila"
	estadoNoAr   = "no_ar"
	estadoPassou = "passou"
	estadoSumiu  = "sumiu" // fora da fila, ou pulada muito antes da hora
)

const (
	maxAcompanhar = 100
	// Com repeat, a que já tocou reaparece com a hora da próxima volta da fila,
	// que leva semanas. Uma hora prevista tão adiante quer dizer que já passou.
	voltaDaFila = 24 * time.Hour
	// O MPD já carrega a próxima música: apagar em cima da hora cortaria o som.
	antecedenciaDesfazer = 5 * time.Minute

	motivoJaTocou = "ja_tocou"
)

type pedidoAcompanhar struct {
	Itens []itemAcompanhar `json:"itens"`
}

type itemAcompanhar struct {
	ID           int       `json:"id"`
	Arquivo      string    `json:"arquivo"`
	PrevistaPara time.Time `json:"previstaPara"`
}

type andamentoTroca struct {
	Estado       string     `json:"estado"`
	ID           int        `json:"id,omitempty"`
	PrevistaPara *time.Time `json:"previstaPara,omitempty"`
}

// handleAcompanharTrocas só lê, na ordem do pedido. Como a grade, usa a memória
// do Node (update=false): roda a cada minuto e não pode atrapalhar o operador.
func (s *Server) handleAcompanharTrocas(w http.ResponseWriter, r *http.Request) {
	var p pedidoAcompanhar
	if !decodeBody(w, r, &p) {
		return
	}
	if len(p.Itens) == 0 || len(p.Itens) > maxAcompanhar {
		writeErr(w, http.StatusBadRequest, "bad_request", "mande de 1 a 100 itens")
		return
	}
	fila, err := s.node.GetPlaylist(r.Context(), false)
	if err != nil {
		writeNodeErr(w, err)
		return
	}
	st, err := s.node.GetStatus(r.Context())
	if err != nil {
		writeNodeErr(w, err)
		return
	}
	painel, indisponivel := grade.Preparar(fila, st, s.pastas(), s.now())
	itens := []andamentoTroca{}
	if indisponivel == "" {
		for _, it := range p.Itens {
			itens = append(itens, s.andamento(fila, painel, it))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"disponivel": indisponivel == "", "itens": itens})
}

func (s *Server) andamento(fila []model.Song, painel *grade.Painel, it itemAcompanhar) andamentoTroca {
	i := localizar(fila, painel, it.ID, it.Arquivo, it.PrevistaPara)
	if i < 0 {
		return andamentoTroca{Estado: estadoSumiu}
	}
	quando := painel.Quando(i)
	switch {
	case painel.NoAr(i):
		return andamentoTroca{Estado: estadoNoAr, ID: fila[i].ID, PrevistaPara: &quando}
	case !jaTocou(painel, i, it.PrevistaPara):
		return andamentoTroca{Estado: estadoNaFila, ID: fila[i].ID, PrevistaPara: &quando}
	case s.now().Before(it.PrevistaPara.Add(-folgaConferencia)):
		// Ficou para trás bem antes da hora: o operador pulou para adiante dela.
		return andamentoTroca{Estado: estadoSumiu}
	default:
		return andamentoTroca{Estado: estadoPassou, ID: fila[i].ID}
	}
}

func jaTocou(painel *grade.Painel, i int, prevista time.Time) bool {
	return painel.JaPassou(i) || painel.Quando(i).Sub(prevista) > voltaDaFila
}

// localizar aceita id novo: recarregar a playlist ou reiniciar o MPD renumera a
// fila sem tirar a música do lugar. Aí vale o arquivo perto da hora prevista.
func localizar(fila []model.Song, painel *grade.Painel, id int, arquivo string, prevista time.Time) int {
	if i := painel.Achar(id, arquivo); i >= 0 {
		return i
	}
	for i, m := range fila {
		if m.File == arquivo && painel.Quando(i).Sub(prevista).Abs() <= folgaConferencia {
			return i
		}
	}
	return -1
}

func (s *Server) handleDesfazerTroca(w http.ResponseWriter, r *http.Request) {
	s.responderTroca(w, r, s.desfazerTroca)
}

// desfazerTroca é a troca ao contrário: ID e Arquivo são da música que entrou,
// Nova é a original. Repetir é seguro. As regras de repetição não valem: a
// original volta para onde a programação a pôs.
func (s *Server) desfazerTroca(ctx context.Context, p pedidoTroca) resultadoTroca {
	fila, painel, ok := s.lerPainel(ctx)
	if !ok {
		return resultadoTroca{Situacao: trocaFalhou, Motivo: motivoIndisponivel}
	}
	i := localizar(fila, painel, p.ID, p.Arquivo, p.PrevistaPara)
	if i < 0 {
		if j := localizar(fila, painel, 0, p.Nova, p.PrevistaPara); j >= 0 {
			// Já desfeita: a resposta da primeira vez é que se perdeu.
			return resultadoTroca{Situacao: trocaFeita, IDNovo: fila[j].ID}
		}
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoMudou}
	}
	switch {
	case painel.NoAr(i):
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoNoAr}
	case jaTocou(painel, i, p.PrevistaPara):
		return resultadoTroca{Situacao: trocaRecusada, Motivo: motivoJaTocou}
	case painel.Quando(i).Sub(s.now()) < antecedenciaDesfazer || (i > 0 && painel.NoAr(i-1)):
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoEmCimaDaHora}
	}

	p.ID = fila[i].ID
	quando := painel.Quando(i)
	res := resultadoTroca{PrevistaPara: &quando}
	if i+1 < len(fila) && fila[i+1].File == p.Nova {
		// Uma tentativa anterior parou depois de inserir.
		return s.apagarAntiga(ctx, p, fila, i, res)
	}
	existe := false
	for _, m := range s.lib.Todas() {
		existe = existe || m.File == p.Nova
	}
	if !existe {
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoNaoLiberada}
	}
	return s.substituir(ctx, p, fila, i, res)
}
