package httpapi

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/grade"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

// Situações que o site grava em troca_musica.
const (
	trocaFeita         = "feita"
	trocaRecusada      = "recusada" // regra; a fila não foi tocada
	trocaFalhou        = "falhou"   // técnica; a fila ficou como estava
	trocaEmConferencia = "em_conferencia"
	trocaPerdida       = "perdida"
)

const (
	motivoIndisponivel = "indisponivel"
	limiteSugestoes    = 12
	limitePreferidas   = 6
	limiteBusca        = 40
	// Folga sobre a hora prevista ao procurar uma troca já feita.
	folgaConferencia = time.Hour
	prazoDaTroca     = 2 * time.Minute
)

// var, e não const, para o teste não dormir.
var esperaReleitura = 2 * time.Second

type pedidoTroca struct {
	ID      int       `json:"id"`
	Arquivo string    `json:"arquivo"`
	Nova    string    `json:"nova"`
	De      time.Time `json:"de"`
	Ate     time.Time `json:"ate"`

	// Só na conferência.
	PrevistaPara time.Time `json:"previstaPara"`
	IDNovo       int       `json:"idNovo"`
}

type resultadoTroca struct {
	Situacao     string      `json:"situacao"`
	Motivo       string      `json:"motivo,omitempty"`
	IDNovo       int         `json:"idNovo,omitempty"`
	PrevistaPara *time.Time  `json:"previstaPara,omitempty"`
	Quando       *time.Time  `json:"quando,omitempty"`
	Saiu         *faixaCurta `json:"saiu,omitempty"`
	Entrou       *faixaCurta `json:"entrou,omitempty"`
}

type faixaCurta struct {
	Arquivo    string     `json:"arquivo"`
	Artista    string     `json:"artista"`
	Titulo     string     `json:"titulo"`
	DuracaoSeg int        `json:"duracaoSeg"`
	Motivo     string     `json:"motivo,omitempty"`
	Quando     *time.Time `json:"quando,omitempty"`
	Preferida  bool       `json:"preferida,omitempty"`
}

func curta(s model.Song) *faixaCurta {
	return &faixaCurta{Arquivo: s.File, Artista: s.Artist, Titulo: s.Title, DuracaoSeg: s.Time}
}

func (s *Server) pastas() grade.Pastas { return grade.PastasPadrao().ComMusica(s.cfg.PastasMusica) }

// handleAcervoDeTrocas busca o que pode entrar no lugar de uma música da fila.
// Sem busca, sugere músicas que já passam nas regras: primeiro as de `prefere`
// (arquivos que a pessoa curtiu no site), depois um sorteio do acervo.
func (s *Server) handleAcervoDeTrocas(w http.ResponseWriter, r *http.Request) {
	id, erroID := strconv.Atoi(r.URL.Query().Get("id"))
	arquivo, busca := r.URL.Query().Get("arquivo"), r.URL.Query().Get("q")
	if erroID != nil || arquivo == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "id e arquivo são obrigatórios")
		return
	}
	acervo := s.lib.Todas()
	if len(acervo) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "node_busy", "Acervo ainda sendo indexado.")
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
	pastas := s.pastas()
	responder := func(motivo string, itens []faixaCurta, total int) {
		writeJSON(w, http.StatusOK, map[string]any{"motivo": motivo, "itens": itens, "total": total})
	}
	painel, indisponivel := grade.Preparar(fila, st, pastas, s.now())
	if indisponivel != "" {
		responder(motivoIndisponivel, []faixaCurta{}, 0)
		return
	}
	i := painel.Achar(id, arquivo)
	if i < 0 {
		responder(grade.MotivoMudou, []faixaCurta{}, 0)
		return
	}
	if m := painel.Motivo(i); m != "" {
		responder(m, []faixaCurta{}, 0)
		return
	}

	vaga := painel.Vaga(i)
	livres, travadas := []faixaCurta{}, []faixaCurta{}
	if busca == "" {
		vistos := map[string]bool{}
		prefere := map[string]bool{}
		for _, a := range r.URL.Query()["prefere"] {
			prefere[a] = true
		}
		for _, m := range acervo {
			if len(livres) == limitePreferidas || len(prefere) == 0 {
				break
			}
			if a := grade.ArtistaDe(m); prefere[m.File] && !vistos[a] && vaga.Julgar(m).Motivo == "" {
				vistos[a] = true
				f := *curta(m)
				f.Preferida = true
				livres = append(livres, f)
			}
		}
		// Sorteio com teto: num acervo quase todo travado, não gira para sempre.
		for n := 0; n < 600 && len(livres) < limiteSugestoes; n++ {
			m := acervo[s.randInt(len(acervo))]
			a := grade.ArtistaDe(m)
			if !vistos[a] && vaga.Julgar(m).Motivo == "" {
				vistos[a] = true
				livres = append(livres, *curta(m))
			}
		}
		responder("", livres, len(livres))
		return
	}

	total := 0
	for _, m := range acervo {
		if !grade.EhMusica(m.File, pastas) || !grade.CasaBusca(m, busca) {
			continue
		}
		total++
		f := *curta(m)
		if v := vaga.Julgar(m); v.Motivo == "" {
			livres = append(livres, f)
		} else {
			f.Motivo, f.Quando = v.Motivo, v.Quando
			travadas = append(travadas, f)
		}
	}
	itens := append(livres, travadas...)
	responder("", itens[:min(len(itens), limiteBusca)], total)
}

func (s *Server) handleTrocar(w http.ResponseWriter, r *http.Request) {
	s.responderTroca(w, r, s.trocar)
}

func (s *Server) handleConferirTroca(w http.ResponseWriter, r *http.Request) {
	s.responderTroca(w, r, s.conferirTroca)
}

func (s *Server) responderTroca(w http.ResponseWriter, r *http.Request, fazer func(context.Context, pedidoTroca) resultadoTroca) {
	var p pedidoTroca
	if !decodeBody(w, r, &p) {
		return
	}
	if p.Arquivo == "" || p.Nova == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "id, arquivo e nova são obrigatórios")
		return
	}
	// O site desistir de esperar não pode parar a troca entre inserir e apagar.
	ctx, cancelar := context.WithTimeout(context.WithoutCancel(r.Context()), prazoDaTroca)
	defer cancelar()

	s.escrita.Lock()
	defer s.escrita.Unlock()
	res := fazer(ctx, p)
	log.Printf("auditoria: site %s id=%d saiu=%q entrou=%q -> %s %s", r.URL.Path, p.ID, p.Arquivo, p.Nova, res.Situacao, res.Motivo)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) lerPainel(ctx context.Context) ([]model.Song, *grade.Painel, bool) {
	// Aqui, sim, update=true: vai apagar por posição e precisa da fila de verdade.
	fila, err := s.node.GetPlaylist(ctx, true)
	if err != nil {
		return nil, nil, false
	}
	st, err := s.node.GetStatus(ctx)
	if err != nil {
		return nil, nil, false
	}
	painel, indisponivel := grade.Preparar(fila, st, s.pastas(), s.now())
	return fila, painel, indisponivel == ""
}

func (s *Server) trocar(ctx context.Context, p pedidoTroca) resultadoTroca {
	if p.De.IsZero() || !p.Ate.After(p.De) {
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoForaJanela}
	}
	fila, painel, ok := s.lerPainel(ctx)
	if !ok {
		return resultadoTroca{Situacao: trocaFalhou, Motivo: motivoIndisponivel}
	}
	i := painel.Achar(p.ID, p.Arquivo)
	if i < 0 {
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoMudou}
	}
	if m := painel.Motivo(i); m != "" {
		return resultadoTroca{Situacao: trocaRecusada, Motivo: m}
	}
	quando := painel.Quando(i)
	if quando.Before(p.De) || !quando.Before(p.Ate) {
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoForaJanela}
	}
	var nova *model.Song
	for _, m := range s.lib.Todas() {
		if m.File == p.Nova {
			nova = &m
			break
		}
	}
	if nova == nil {
		return resultadoTroca{Situacao: trocaRecusada, Motivo: grade.MotivoNaoLiberada}
	}
	if v := painel.Vaga(i).Julgar(*nova); v.Motivo != "" {
		return resultadoTroca{Situacao: trocaRecusada, Motivo: v.Motivo, Quando: v.Quando}
	}

	res := resultadoTroca{PrevistaPara: &quando, Saiu: curta(fila[i]), Entrou: curta(*nova)}

	return s.substituir(ctx, p, fila, i, res)
}

// substituir põe p.Nova no lugar de fila[i] (que é p.ID e p.Arquivo) e relê a
// fila a cada passo: só ela diz o que aconteceu.
func (s *Server) substituir(ctx context.Context, p pedidoTroca, fila []model.Song, i int, res resultadoTroca) resultadoTroca {
	// Inserir antes de apagar: o pior caso é uma música a mais, não um buraco.
	depois, err := s.node.Add(ctx, []string{p.Nova}, fila[i].Pos+1)
	if err != nil {
		// Erro do Node não prova que nada aconteceu. Quem diz é a fila.
		if depois, err = s.reler(ctx); err != nil {
			return res.com(trocaEmConferencia, motivoIndisponivel)
		}
	}
	s.setQueue(depois, true)

	j := grade.Achar(depois, p.ID, p.Arquivo)
	if j < 0 {
		return res.com(trocaEmConferencia, grade.MotivoMudou)
	}
	if j+1 >= len(depois) || depois[j+1].File != p.Nova {
		if len(depois) > len(fila) {
			return res.com(trocaEmConferencia, grade.MotivoMudou)
		}
		return res.com(trocaFalhou, motivoIndisponivel)
	}
	return s.apagarAntiga(ctx, p, depois, j, res)
}

func (r resultadoTroca) com(situacao, motivo string) resultadoTroca {
	r.Situacao, r.Motivo = situacao, motivo
	return r
}

// apagarAntiga recebe a fila com a antiga em j e a nova em j+1.
func (s *Server) apagarAntiga(ctx context.Context, p pedidoTroca, antes []model.Song, j int, res resultadoTroca) resultadoTroca {
	res.IDNovo = antes[j+1].ID
	final, err := s.node.Delete(ctx, []int{antes[j].Pos})
	if err != nil {
		if final, err = s.reler(ctx); err != nil {
			return res.com(trocaEmConferencia, motivoIndisponivel)
		}
	}
	s.setQueue(final, true)

	antiga, nova := grade.Achar(final, p.ID, p.Arquivo), grade.Achar(final, res.IDNovo, p.Nova)
	if antiga < 0 && nova >= 0 {
		return res.com(trocaFeita, "")
	}
	if antiga >= 0 && len(final) < len(antes) {
		// Só acontece se o operador mexeu na fila entre os dois comandos.
		log.Printf("ATENÇÃO: a troca do id %d apagou outra faixa da fila; confira perto da posição %d", p.ID, antes[j].Pos)
	}
	return res.com(trocaEmConferencia, grade.MotivoMudou)
}

// reler insiste um pouco: depois de um erro o Node costuma estar só ocupado.
func (s *Server) reler(ctx context.Context) (fila []model.Song, err error) {
	for n := 0; n < 3; n++ {
		if fila, err = s.node.GetPlaylist(ctx, true); err == nil && len(fila) > 0 {
			return fila, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(esperaReleitura):
		}
	}
	if err == nil {
		err = context.DeadlineExceeded // fila vazia: rádio indisponível
	}
	return nil, err
}

// conferirTroca descobre como ficou uma troca de resultado incerto e, se ela
// parou no meio, termina. Pode ser chamada quantas vezes for preciso.
func (s *Server) conferirTroca(ctx context.Context, p pedidoTroca) resultadoTroca {
	fila, painel, ok := s.lerPainel(ctx)
	if !ok {
		return resultadoTroca{Situacao: trocaEmConferencia, Motivo: motivoIndisponivel}
	}
	if j := painel.Achar(p.ID, p.Arquivo); j >= 0 {
		if j+1 >= len(fila) || fila[j+1].File != p.Nova {
			return resultadoTroca{Situacao: trocaFalhou, Motivo: motivoIndisponivel}
		}
		if painel.JaPassou(j) {
			// Apagar o que está no ar cortaria a música. As duas tocam.
			return resultadoTroca{Situacao: trocaFeita, IDNovo: fila[j+1].ID}
		}
		return s.apagarAntiga(ctx, p, fila, j, resultadoTroca{})
	}
	for i, m := range fila {
		if m.File != p.Nova {
			continue
		}
		distancia := painel.Quando(i).Sub(p.PrevistaPara).Abs()
		if (p.IDNovo != 0 && m.ID == p.IDNovo) || (p.IDNovo == 0 && distancia <= folgaConferencia) {
			return resultadoTroca{Situacao: trocaFeita, IDNovo: m.ID}
		}
	}
	return resultadoTroca{Situacao: trocaPerdida, Motivo: grade.MotivoMudou}
}
