package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

func acompanhar(t *testing.T, srv *Server, itens ...itemAcompanhar) (bool, []andamentoTroca) {
	t.Helper()
	cod, _, corpo := chamarServico(t, srv, "POST", "/servico/trocas/acompanhar", pedidoAcompanhar{Itens: itens})
	if cod != 200 {
		t.Fatalf("%d: %s", cod, corpo)
	}
	var r struct {
		Disponivel bool
		Itens      []andamentoTroca
	}
	if err := json.Unmarshal(corpo, &r); err != nil {
		t.Fatal(err)
	}
	return r.Disponivel, r.Itens
}

func TestAcompanharTrocas(t *testing.T) {
	n, srv := cenarioDeTroca(t)
	n.tocando = "3"
	hora := func(h float64) time.Time { return testNow.Add(time.Duration(h * float64(time.Hour))) }
	casos := []struct {
		nome   string
		item   itemAcompanhar
		estado string
		id     int
	}{
		{"na fila", itemAcompanhar{6, "rock/m6.mp3", hora(0.5)}, estadoNaFila, 6},
		{"no ar", itemAcompanhar{3, "rock/m3.mp3", hora(0)}, estadoNoAr, 3},
		{"id renumerado", itemAcompanhar{999, "rock/m6.mp3", hora(0.6)}, estadoNaFila, 6},
		{"id reaproveitado por outra", itemAcompanhar{6, "rock/fora.mp3", hora(0.5)}, estadoSumiu, 0},
		{"mesmo arquivo longe da hora", itemAcompanhar{999, "rock/m6.mp3", hora(5)}, estadoSumiu, 0},
		// Com repeat, a m1 volta a tocar no fim da volta: a hora dela é a próxima.
		{"primeira da volta seguinte ainda vai tocar", itemAcompanhar{1, "rock/m1.mp3", hora(3)}, estadoNaFila, 1},
		{"passou", itemAcompanhar{1, "rock/m1.mp3", hora(-22)}, estadoPassou, 1},
	}
	for _, c := range casos {
		ok, itens := acompanhar(t, srv, c.item)
		if !ok || len(itens) != 1 || itens[0].Estado != c.estado || itens[0].ID != c.id {
			t.Errorf("%s: %v %+v", c.nome, ok, itens)
		}
	}
	if len(n.escritas) != 0 {
		t.Errorf("escreveu na fila: %v", n.escritas)
	}

	// Sem repeat, a que ficou para trás passou; se foi antes da hora, foi pulada.
	n.repeat = "0"
	if _, i := acompanhar(t, srv, itemAcompanhar{1, "rock/m1.mp3", hora(0)}, itemAcompanhar{2, "rock/m2.mp3", hora(4)}); i[0].Estado != estadoPassou || i[1].Estado != estadoSumiu {
		t.Errorf("sem repeat: %+v", i)
	}

	n.fila = nil
	if ok, itens := acompanhar(t, srv, casos[0].item); ok || len(itens) != 0 {
		t.Errorf("fila vazia não prova que a música sumiu: %v %+v", ok, itens)
	}
	for _, corpo := range []pedidoAcompanhar{{}, {Itens: make([]itemAcompanhar, 101)}} {
		if cod, _, _ := chamarServico(t, srv, "POST", "/servico/trocas/acompanhar", corpo); cod != 400 {
			t.Errorf("%d itens: %d", len(corpo.Itens), cod)
		}
	}
}

func TestDesfazerTroca(t *testing.T) {
	preparar := func() (*nodeVivo, *Server, pedidoTroca) {
		n, srv := cenarioDeTroca(t)
		srv.lib.Set(append(srv.lib.Todas(), model.Song{File: "rock/m6.mp3", Artist: "Banda 6", Title: "Faixa 6", Time: 600}), testNow)
		if r := trocarNoTeste(t, srv, pedido("rock/nova.mp3")); r.Situacao != trocaFeita {
			t.Fatalf("%+v", r)
		}
		n.escritas = nil
		return n, srv, pedidoTroca{ID: 101, Arquivo: "rock/nova.mp3", Nova: "rock/m6.mp3", PrevistaPara: testNow.Add(time.Hour)}
	}
	desfazer := func(srv *Server, p pedidoTroca) resultadoTroca {
		_, r, _ := chamarServico(t, srv, "POST", "/servico/trocas/desfazer", p)
		return r
	}

	// Duas vezes: se a resposta se perder, o admin clica de novo.
	n, srv, p := preparar()
	for range 2 {
		if r := desfazer(srv, p); r.Situacao != trocaFeita || n.arquivos() != filaOriginal {
			t.Fatalf("%+v, fila %s", r, n.arquivos())
		}
	}
	if got := strings.Join(n.escritas, ","); got != "add rock/m6.mp3 7,delete 6" {
		t.Errorf("escritas: %s", got)
	}

	// Parou depois de inserir: a segunda vez só apaga.
	n, srv, p = preparar()
	n.naDelete = func(*nodeVivo) bool { return true }
	if r := desfazer(srv, p); r.Situacao != trocaEmConferencia {
		t.Fatalf("no meio: %+v", r)
	}
	n.naDelete = nil
	if r := desfazer(srv, p); r.Situacao != trocaFeita || n.arquivos() != filaOriginal {
		t.Errorf("retomada: %+v, fila %s", r, n.arquivos())
	}

	recusas := []struct {
		motivo string
		mudar  func(*nodeVivo, *Server, *pedidoTroca)
	}{
		{"no_ar", func(n *nodeVivo, _ *Server, _ *pedidoTroca) { n.tocando = "6" }},
		{"em_cima_da_hora", func(n *nodeVivo, _ *Server, _ *pedidoTroca) { n.tocando = "5" }},
		{"ja_tocou", func(n *nodeVivo, _ *Server, _ *pedidoTroca) { n.tocando, n.repeat = "8", "0" }},
		{"mudou", func(n *nodeVivo, _ *Server, _ *pedidoTroca) { n.apagar(6) }},
		{"nao_liberada", func(_ *nodeVivo, _ *Server, p *pedidoTroca) { p.Nova = "rock/nao-existe.mp3" }},
	}
	for _, c := range recusas {
		n, srv, p := preparar()
		c.mudar(n, srv, &p)
		if r := desfazer(srv, p); r.Situacao != trocaRecusada || r.Motivo != c.motivo || len(n.escritas) != 0 {
			t.Errorf("%s: %+v %v", c.motivo, r, n.escritas)
		}
	}

	n, srv, p = preparar()
	n.mudo = true
	if r := desfazer(srv, p); r.Situacao != trocaFalhou {
		t.Errorf("Node fora: %+v", r)
	}
}
