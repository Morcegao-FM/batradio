package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

// nodeVivo muda a fila de verdade, ao contrário do fakeNode, e sabe falhar.
type nodeVivo struct {
	fila     []map[string]string
	proximo  int
	naAdd    func(n *nodeVivo) bool // devolve true para responder 500 depois de agir
	naDelete func(n *nodeVivo) bool
	mudo     bool // toda leitura falha
	escritas []string
	tocando  string
	repeat   string
}

func (n *nodeVivo) numerar() {
	for i := range n.fila {
		n.fila[i]["Pos"] = fmt.Sprint(i)
	}
}

func (n *nodeVivo) inserir(arquivo string, pos int) {
	n.proximo++
	m := map[string]string{"file": arquivo, "Artist": "X", "Title": arquivo, "Time": "240", "Id": fmt.Sprint(n.proximo)}
	n.fila = append(n.fila[:pos], append([]map[string]string{m}, n.fila[pos:]...)...)
	n.numerar()
}

func (n *nodeVivo) apagar(pos int) {
	n.fila = append(n.fila[:pos:pos], n.fila[pos+1:]...)
	n.numerar()
}

func (n *nodeVivo) arquivos() string {
	var a []string
	for _, m := range n.fila {
		a = append(a, strings.TrimSuffix(strings.TrimPrefix(m["file"], "rock/"), ".mp3"))
	}
	return strings.Join(a, " ")
}

func (n *nodeVivo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	falhar := false
	switch r.URL.Path {
	case "/status":
		fmt.Fprintf(w, `{"state":"play","song":%q,"elapsed":"0","repeat":%q,"random":"0"}`, n.tocando, n.repeat)
		return
	case "/addtoplaylist":
		var fs []string
		var pos int
		json.Unmarshal([]byte(r.Header.Get("files")), &fs)
		fmt.Sscan(r.Header.Get("position"), &pos)
		n.escritas = append(n.escritas, fmt.Sprintf("add %s %d", fs[0], pos))
		if n.naAdd != nil {
			falhar = n.naAdd(n)
		} else {
			n.inserir(fs[0], pos)
		}
	case "/delete":
		var ps []string
		var pos int
		json.Unmarshal([]byte(r.Header.Get("files")), &ps)
		fmt.Sscan(ps[0], &pos)
		n.escritas = append(n.escritas, fmt.Sprintf("delete %d", pos))
		if n.naDelete != nil {
			falhar = n.naDelete(n)
		} else {
			n.apagar(pos)
		}
	}
	if falhar || n.mudo {
		w.WriteHeader(500)
		return
	}
	b, _ := json.Marshal(n.fila)
	w.Write(b)
}

// Vinte faixas de 10 min a partir de testNow: a de índice 6 toca em 1 h.
func cenarioDeTroca(t *testing.T) (*nodeVivo, *Server) {
	t.Helper()
	antes := esperaReleitura
	esperaReleitura = time.Millisecond
	t.Cleanup(func() { esperaReleitura = antes })

	n := &nodeVivo{proximo: 100, tocando: "0", repeat: "1"}
	for i := 0; i < 20; i++ {
		n.fila = append(n.fila, map[string]string{
			"file": fmt.Sprintf("rock/m%d.mp3", i), "Artist": fmt.Sprintf("Banda %d", i),
			"Title": fmt.Sprintf("Faixa %d", i), "Time": "600", "Id": fmt.Sprint(i),
		})
	}
	n.numerar()
	web := httptest.NewServer(n)
	t.Cleanup(web.Close)
	srv := newTestServer(t, web.URL)
	srv.cfg.ServicoChave = chaveServico
	srv.cfg.PastasMusica = []string{"rock"}
	srv.lib.Set([]model.Song{
		{File: "rock/nova.mp3", Artist: "Rainbow", Title: "Stargazer", Time: 300},
		{File: "rock/ação.mp3", Artist: "Legião", Title: "Ação", Time: 300},
		{File: "rock/longa.mp3", Artist: "Yes", Title: "Longa", Time: 481},
		{File: "rock/vizinha.mp3", Artist: "Banda 8", Title: "Outra", Time: 200},
		{File: "outra/m9.mp3", Artist: "Banda 9", Title: "Faixa 9", Time: 200},
		{File: "rock/m9.mp3", Artist: "Banda 9", Title: "Faixa 9", Time: 200},
		{File: "misterio/x.mp3", Artist: "Quem", Title: "X", Time: 200},
		{File: "rock/VINHETA - x.mp3", Artist: "Rainbow", Title: "V", Time: 20},
	}, testNow)
	return n, srv
}

func chamarServico(t *testing.T, srv *Server, metodo, rota string, corpo any) (int, resultadoTroca, []byte) {
	t.Helper()
	req := httptest.NewRequest(metodo, rota, strings.NewReader(string(mustJSON(corpo))))
	req.Header.Set("X-Servico-Key", chaveServico)
	rec := httptest.NewRecorder()
	srv.RotasServico().ServeHTTP(rec, req)
	var r resultadoTroca
	json.Unmarshal(rec.Body.Bytes(), &r)
	return rec.Code, r, rec.Body.Bytes()
}

func pedido(nova string) pedidoTroca {
	return pedidoTroca{ID: 6, Arquivo: "rock/m6.mp3", Nova: nova, De: testNow, Ate: testNow.Add(9 * time.Hour),
		PrevistaPara: testNow.Add(time.Hour)}
}

func trocarNoTeste(t *testing.T, srv *Server, p pedidoTroca) resultadoTroca {
	t.Helper()
	cod, r, corpo := chamarServico(t, srv, "POST", "/servico/trocas", p)
	if cod != 200 {
		t.Fatalf("%d: %s", cod, corpo)
	}
	return r
}

const filaOriginal = "m0 m1 m2 m3 m4 m5 m6 m7 m8 m9 m10 m11 m12 m13 m14 m15 m16 m17 m18 m19"

func TestTrocaFeita(t *testing.T) {
	for _, nova := range []string{"nova", "ação"} {
		n, srv := cenarioDeTroca(t)
		r := trocarNoTeste(t, srv, pedido("rock/"+nova+".mp3"))
		if r.Situacao != trocaFeita || r.IDNovo != 101 || !r.PrevistaPara.Equal(testNow.Add(time.Hour)) {
			t.Fatalf("%+v", r)
		}
		if want := strings.Replace(filaOriginal, "m6", nova, 1); n.arquivos() != want {
			t.Errorf("fila: %s", n.arquivos())
		}
		if got := strings.Join(n.escritas, ","); got != "add rock/"+nova+".mp3 7,delete 6" {
			t.Errorf("escritas: %s", got)
		}
	}
}

func TestTrocaRecusadaNaoTocaNaFila(t *testing.T) {
	mudar := func(f func(*pedidoTroca)) pedidoTroca { p := pedido("rock/nova.mp3"); f(&p); return p }
	casos := map[string]struct {
		p      pedidoTroca
		motivo string
	}{
		"mudou de lugar":     {mudar(func(p *pedidoTroca) { p.ID = 7 }), "mudou"},
		"no ar":              {mudar(func(p *pedidoTroca) { p.ID, p.Arquivo = 0, "rock/m0.mp3" }), "no_ar"},
		"em cima da hora":    {mudar(func(p *pedidoTroca) { p.ID, p.Arquivo = 2, "rock/m2.mp3" }), "em_cima_da_hora"},
		"antes da janela":    {mudar(func(p *pedidoTroca) { p.De = testNow.Add(2 * time.Hour) }), "fora_janela"},
		"fim da janela":      {mudar(func(p *pedidoTroca) { p.Ate = testNow.Add(time.Hour) }), "fora_janela"},
		"sem janela":         {mudar(func(p *pedidoTroca) { p.De, p.Ate = time.Time{}, time.Time{} }), "fora_janela"},
		"fora do acervo":     {pedido("rock/inventada.mp3"), "nao_liberada"},
		"pasta desconhecida": {pedido("misterio/x.mp3"), "nao_liberada"},
		"vinheta":            {pedido("rock/VINHETA - x.mp3"), "nao_liberada"},
		"longa":              {pedido("rock/longa.mp3"), "longa"},
		"já toca":            {pedido("rock/m9.mp3"), "toca_perto"},
		"artista do lado":    {pedido("rock/vizinha.mp3"), "artista_perto"},
	}
	for nome, c := range casos {
		n, srv := cenarioDeTroca(t)
		r := trocarNoTeste(t, srv, c.p)
		if r.Situacao != trocaRecusada || r.Motivo != c.motivo {
			t.Errorf("%s: %+v", nome, r)
		}
		if len(n.escritas) != 0 || n.arquivos() != filaOriginal {
			t.Errorf("%s mexeu na fila: %v", nome, n.escritas)
		}
	}
}

func TestMesmaMusicaEmOutraPastaContaComoRepetida(t *testing.T) {
	_, srv := cenarioDeTroca(t)
	srv.cfg.PastasMusica = []string{"rock", "outra"}
	r := trocarNoTeste(t, srv, pedido("outra/m9.mp3"))
	if r.Motivo != "toca_perto" || r.Quando == nil || !r.Quando.Equal(testNow.Add(90*time.Minute)) {
		t.Errorf("%+v", r)
	}
}

// Erro do Node não prova nada: quem decide é a fila relida.
func TestTrocaComErroNoMeio(t *testing.T) {
	comNova := strings.Replace(filaOriginal, "m6", "nova", 1)
	casos := map[string]struct {
		preparar func(n *nodeVivo)
		situacao string
		fila     string
	}{
		"inseriu mas respondeu erro": {func(n *nodeVivo) {
			n.naAdd = func(n *nodeVivo) bool { n.inserir("rock/nova.mp3", 7); return true }
		}, trocaFeita, comNova},
		"não inseriu e respondeu 200": {func(n *nodeVivo) {
			n.naAdd = func(n *nodeVivo) bool { return false }
		}, trocaFalhou, filaOriginal},
		"inseriu e o Node sumiu": {func(n *nodeVivo) {
			n.naAdd = func(n *nodeVivo) bool { n.inserir("rock/nova.mp3", 7); n.mudo = true; return true }
		}, trocaEmConferencia, strings.Replace(filaOriginal, "m6", "m6 nova", 1)},
		"apagou mas respondeu erro": {func(n *nodeVivo) {
			n.naDelete = func(n *nodeVivo) bool { n.apagar(6); return true }
		}, trocaFeita, comNova},
		"não apagou": {func(n *nodeVivo) {
			n.naDelete = func(n *nodeVivo) bool { return true }
		}, trocaEmConferencia, strings.Replace(filaOriginal, "m6", "m6 nova", 1)},
		"operador mexeu antes de apagar": {func(n *nodeVivo) {
			n.naDelete = func(n *nodeVivo) bool { n.apagar(5); return false }
		}, trocaEmConferencia, strings.Replace(filaOriginal, "m5 m6", "m6 nova", 1)},
	}
	for nome, c := range casos {
		n, srv := cenarioDeTroca(t)
		c.preparar(n)
		if r := trocarNoTeste(t, srv, pedido("rock/nova.mp3")); r.Situacao != c.situacao {
			t.Errorf("%s: %+v", nome, r)
		}
		if n.arquivos() != c.fila {
			t.Errorf("%s: fila %s", nome, n.arquivos())
		}
	}
}

func TestConferirTroca(t *testing.T) {
	conferir := func(srv *Server, p pedidoTroca) resultadoTroca {
		_, r, _ := chamarServico(t, srv, "POST", "/servico/trocas/conferir", p)
		return r
	}
	comNova := strings.Replace(filaOriginal, "m6", "nova", 1)

	n, srv := cenarioDeTroca(t)
	n.inserir("rock/nova.mp3", 7)
	// Duas vezes: a rotina do site pode repetir.
	for range 2 {
		if r := conferir(srv, pedido("rock/nova.mp3")); r.Situacao != trocaFeita || r.IDNovo != 101 || n.arquivos() != comNova {
			t.Fatalf("no meio: %+v, fila %s", r, n.arquivos())
		}
	}

	n, srv = cenarioDeTroca(t)
	if r := conferir(srv, pedido("rock/nova.mp3")); r.Situacao != trocaFalhou || len(n.escritas) != 0 {
		t.Errorf("nada aconteceu: %+v", r)
	}

	n, srv = cenarioDeTroca(t)
	n.apagar(6)
	if r := conferir(srv, pedido("rock/nova.mp3")); r.Situacao != trocaPerdida {
		t.Errorf("sumiu: %+v", r)
	}

	n, srv = cenarioDeTroca(t)
	n.mudo = true
	if r := conferir(srv, pedido("rock/nova.mp3")); r.Situacao != trocaEmConferencia {
		t.Errorf("Node fora: %+v", r)
	}

	// A antiga já está no ar: apagar cortaria a música.
	n, srv = cenarioDeTroca(t)
	n.inserir("rock/nova.mp3", 1)
	p := pedido("rock/nova.mp3")
	p.ID, p.Arquivo = 0, "rock/m0.mp3"
	if r := conferir(srv, p); r.Situacao != trocaFeita || len(n.escritas) != 0 {
		t.Errorf("no ar: %+v %v", r, n.escritas)
	}
}

func TestAcervoDeTrocas(t *testing.T) {
	type resposta struct {
		Motivo string
		Itens  []faixaCurta
		Total  int
	}
	buscar := func(srv *Server, id, q string) resposta {
		_, _, corpo := chamarServico(t, srv, "GET", "/servico/trocas/acervo?id="+id+"&arquivo=rock/m"+id+".mp3&q="+q, nil)
		var r resposta
		if err := json.Unmarshal(corpo, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	n, srv := cenarioDeTroca(t)

	if r := buscar(srv, "6", "acao"); len(r.Itens) != 1 || r.Itens[0].Arquivo != "rock/ação.mp3" || r.Itens[0].Motivo != "" {
		t.Errorf("busca sem acento: %+v", r)
	}
	if r := buscar(srv, "6", "banda"); r.Total != 2 || r.Itens[0].Motivo == "" || r.Itens[1].Motivo == "" {
		t.Errorf("travadas aparecem com motivo: %+v", r)
	}
	if r := buscar(srv, "6", "rainbow"); r.Total != 1 {
		t.Errorf("vinheta apareceu na busca: %+v", r)
	}
	if r := buscar(srv, "0", "rainbow"); r.Motivo != "no_ar" || len(r.Itens) != 0 {
		t.Errorf("vaga travada: %+v", r)
	}

	seq := 0
	srv.randInt = func(m int) int { seq++; return seq % m }
	if r := buscar(srv, "6", ""); len(r.Itens) != 2 {
		t.Errorf("sugestões só com quem pode: %+v", r)
	}
	// A curtida que não pode entrar (longa) fica de fora.
	r := buscar(srv, "6", "&prefere=rock/ação.mp3&prefere=rock/longa.mp3")
	if len(r.Itens) != 2 || r.Itens[0].Arquivo != "rock/ação.mp3" || !r.Itens[0].Preferida || r.Itens[1].Preferida {
		t.Errorf("curtidas primeiro: %+v", r)
	}
	if len(n.escritas) != 0 {
		t.Errorf("busca mexeu na fila: %v", n.escritas)
	}
}
