package grade

import (
	"testing"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

var agora = time.Date(2026, 12, 22, 21, 0, 0, 0, time.UTC)

func tocando(pos int) model.Status { return model.Status{State: "play", Song: pos} }

func motivoDe(t *testing.T, g Grade, id int) string {
	t.Helper()
	for _, it := range g.Itens {
		if it.Tipo == "musica" && it.ID == id {
			if it.Trocavel != (it.Motivo == nil) {
				t.Errorf("trocavel e motivo se contradizem: %+v", it)
			}
			if it.Motivo == nil {
				return ""
			}
			return *it.Motivo
		}
	}
	t.Fatalf("faixa %d não está na grade: %+v", id, g.Itens)
	return ""
}

func TestMontarHorariosEMotivosDoRelogio(t *testing.T) {
	// 15 min por faixa: atual às 21:00, próxima 21:15, depois 21:30, 21:45.
	f := fila(petty, rainbow, dio, petty, vinheta)
	for i := range f {
		f[i].Time = 900
	}
	g := Montar(f, tocando(0), PastasPadrao(), agora, agora, agora.Add(12*time.Hour))

	if !g.Disponivel || len(g.Itens) != 4 {
		t.Fatalf("grade: %+v", g)
	}
	if m := motivoDe(t, g, 100); m != MotivoNoAr {
		t.Errorf("atual: %q", m)
	}
	// Faltam 15 minutos.
	if m := motivoDe(t, g, 101); m != MotivoEmCimaDaHora {
		t.Errorf("próxima: %q", m)
	}
	// Exatos 30 minutos já vale.
	if m := motivoDe(t, g, 102); m != "" {
		t.Errorf("30 min: %q", m)
	}
	if got := g.Itens[2].PrevistaPara; got == nil || !got.Equal(agora.Add(30*time.Minute)) {
		t.Errorf("hora prevista: %v", got)
	}
	if g.Resumo.Trocaveis != 2 || g.Resumo.Travadas[MotivoNoAr] != 1 {
		t.Errorf("resumo: %+v", g.Resumo)
	}
}

// A próxima trava mesmo quando a atual é longa e faltam mais de 30 minutos.
func TestProximaNuncaTroca(t *testing.T) {
	f := fila(petty, rainbow, dio)
	f[0].Time = 7200
	g := Montar(f, tocando(0), PastasPadrao(), agora, agora, agora.Add(12*time.Hour))
	if m := motivoDe(t, g, 101); m != MotivoEmCimaDaHora {
		t.Errorf("got %q", m)
	}
}

func TestMontarRecortaOIntervalo(t *testing.T) {
	f := fila(petty, rainbow, dio, petty)
	for i := range f {
		f[i].Time = 3600
	}
	g := Montar(f, tocando(0), PastasPadrao(), agora, agora.Add(time.Hour), agora.Add(3*time.Hour))
	if len(g.Itens) != 2 || g.Itens[0].ID != 101 || g.Itens[1].ID != 102 {
		t.Errorf("início inclusivo, fim exclusivo: %+v", g.Itens)
	}
}

// Programa que já estava no ar quando a noite começa continua aparecendo.
func TestProgramaQueAtravessaOInicioDoIntervalo(t *testing.T) {
	f := fila(petty, abreBlues, rainbow, dio, fechaBlues, petty)
	for i := range f {
		f[i].Time = 600
	}
	g := Montar(f, tocando(0), PastasPadrao(), agora, agora.Add(25*time.Minute), agora.Add(12*time.Hour))
	if len(g.Itens) != 2 {
		t.Fatalf("itens: %+v", g.Itens)
	}
	p := g.Itens[0]
	if p.Tipo != "programa" || p.Nome != "Momento Blues" || *p.Musicas != 2 || !*p.Completo {
		t.Errorf("programa: %+v", p)
	}
	if !p.Inicio.Equal(agora.Add(10*time.Minute)) || !p.Fim.Equal(agora.Add(50*time.Minute)) {
		t.Errorf("horário do programa: %v a %v", p.Inicio, p.Fim)
	}
	if g.Resumo.Travadas[MotivoPrograma] != 2 {
		t.Errorf("resumo: %+v", g.Resumo)
	}
}

// Com repeat, o que ficou para trás na fila ganha horário de daqui a semanas. O
// início do programa em andamento não pode herdar isso.
func TestProgramaEmAndamentoComRepeat(t *testing.T) {
	f := fila(abreBlues, rainbow, dio, fechaBlues, petty)
	for i := range f {
		f[i].Time = 600
	}
	st := tocando(2)
	st.Repeat = true
	g := Montar(f, st, PastasPadrao(), agora, agora.Add(-time.Hour), agora.Add(35*time.Minute))
	if len(g.Itens) == 0 || g.Itens[0].Tipo != "programa" {
		t.Fatalf("itens: %+v", g.Itens)
	}
	if !g.Itens[0].Inicio.Equal(agora.Add(-20 * time.Minute)) {
		t.Errorf("início: %v", g.Itens[0].Inicio)
	}
}

func TestGradeIndisponivel(t *testing.T) {
	aleatorio := tocando(0)
	aleatorio.Random = true
	casos := []struct {
		nome string
		fila []model.Song
		st   model.Status
		quer string
	}{
		{"fila vazia", nil, tocando(0), "fila_vazia"},
		{"parada", fila(petty), model.Status{State: "stop"}, "radio_parada"},
		{"pausada", fila(petty), model.Status{State: "pause"}, "radio_parada"},
		{"aleatória", fila(petty), aleatorio, "ordem_aleatoria"},
		{"atual fora da fila", fila(petty), tocando(9), "fila_vazia"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			g := Montar(c.fila, c.st, PastasPadrao(), agora, agora, agora.Add(time.Hour))
			if g.Disponivel || g.MotivoIndisponivel == nil || *g.MotivoIndisponivel != c.quer {
				t.Errorf("got %+v", g)
			}
			if g.Itens == nil || g.PastasDesconhecidas == nil {
				t.Error("listas vazias saem como [], não null")
			}
		})
	}
}
