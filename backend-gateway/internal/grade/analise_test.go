package grade

import (
	"testing"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

const (
	abreBlues  = "07- Aberturas 2012/ABERTURA 2012 - MOMENTO BLUE - 01 - ABERTURA.mp3"
	fechaBlues = "07- Aberturas 2012/ABERTURA 2012 - MOMENTO BLUE - 12 - FECHA.mp3"
	abreMini   = "06- Vinhetas/ABERTURA 2012 - PROXIMO EVENTO - MINI ESPECIAL - SAZONAL SILVIO SANTOS - ABERTURA.mp3"
	fechaMini  = "06- Vinhetas/mini especial - 10 - FECHA.mp3"
	vinheta    = "06- Vinhetas/VINHETA GUTA - A EQUIPE MFM NAO E MELHOR E DIFERENTE.mp3"
	petty      = "01- 70 e 80/Tom Petty - American Girl.mp3"
	rainbow    = "01- 70 e 80/Rainbow - Stargazer.mp3"
	dio        = "01- 70 e 80/Dio - Holy Diver.mp3"
)

func fila(arquivos ...string) []model.Song {
	songs := make([]model.Song, len(arquivos))
	for i, a := range arquivos {
		songs[i] = model.Song{File: a, Pos: i, ID: i + 100, Time: 240}
	}
	return songs
}

func TestClassificar(t *testing.T) {
	casos := map[string]Tipo{
		petty: Musica,
		"04-AO VIVO II/Pink Floyd - Another Brick In The Wall  12 min ao vivo.mp3": Musica,
		// O token VELHINHAS da pasta não faz da música uma vinheta.
		"10 Velhinhas/Chuck Berry - Rock And Roll Music.mp3":           Musica,
		"11 - Country 1001/Corpus Cel Get together - Big Mountain.mp3": Musica,
		// Pasta de música com vinheta no meio.
		"04-AO VIVO II/V H   VH    CAPELA -    JOAOZINHO - KISS 89FM--.mp3":                        Vinheta,
		"11 - Country 1001/APENAS SEXTA FEIRA - HOJE E DIA DE ROCK CURTA- NOVA CURTAvgggvvccb.mp3": Vinheta,
		"11 - Country 1001/Sexta - Thalia Pastelaria.mp3":                                          Vinheta,
		vinheta: Vinheta,
		"Z- Locucoes/CHAMADA CORPUS CELESTES 2024.mp3":                         Vinheta,
		"Z- Locucoes/Tom Petty - Wildflowers com traducao e recado cok.mp3":    Vinheta,
		"01 - Trilhas Cartoon/BG - Lava a mão Libras - Arnaldo Antunes.mp3":    Vinheta,
		"07- Aberturas 2012/ABERTURA 2012 - PROXIMO EVENTO - DUELO DE TITAS U": Vinheta,
		// Na dúvida, trava, mas aparece para o dono conferir.
		"99 - Pasta Nova/Rush - 2112.mp3":                         Desconhecida,
		"solta-na-raiz.mp3":                                       Desconhecida,
		"02- 90 e 2000/Jimi Hendrix - If 6 Was 9 - vh stereo.mp3": Desconhecida,
		"01- 70 e 80/Montagem de sexta vvvbbccc.mp3":              Desconhecida,
	}
	for arquivo, quer := range casos {
		if got := classificar(arquivo, PastasPadrao()); got != quer {
			t.Errorf("%q: got %v, quer %v", arquivo, got, quer)
		}
	}
}

func TestProgramaTravaDaAberturaAoFechamento(t *testing.T) {
	a := Analisar(fila(petty, vinheta, abreBlues, rainbow, vinheta, dio, fechaBlues, vinheta, rainbow), PastasPadrao())

	if len(a.Programas) != 1 {
		t.Fatalf("programas: %+v", a.Programas)
	}
	p := a.Programas[0]
	if p.Nome != "Momento Blues" || p.Inicio != 2 || p.Fim != 6 || !p.Completo {
		t.Errorf("programa: %+v", p)
	}
	for _, i := range []int{3, 5} {
		if a.Faixas[i].Motivo != MotivoPrograma {
			t.Errorf("faixa %d deveria travar por programa: %+v", i, a.Faixas[i])
		}
	}
	for _, i := range []int{0, 8} {
		if a.Faixas[i].Motivo != "" {
			t.Errorf("faixa %d deveria ser trocável: %+v", i, a.Faixas[i])
		}
	}
}

// Abre com "PROXIMO EVENTO" no nome e fecha com outro nome: o par é por posição.
func TestMiniEspecialPareiaComNomesDiferentes(t *testing.T) {
	a := Analisar(fila(petty, abreMini, rainbow, fechaMini, dio), PastasPadrao())
	if len(a.Programas) != 1 || a.Programas[0].Nome != "Mini Especial" || !a.Programas[0].Completo {
		t.Fatalf("programas: %+v", a.Programas)
	}
	if a.Faixas[2].Motivo != MotivoPrograma || a.Faixas[4].Motivo != "" {
		t.Errorf("faixas: %+v", a.Faixas)
	}
}

func TestAberturaSemFechamentoTravaAteAProximaAbertura(t *testing.T) {
	a := Analisar(fila(abreBlues, petty, vinheta, rainbow, abreMini, dio, fechaMini, petty), PastasPadrao())
	if len(a.Programas) != 2 || a.Programas[0].Completo || a.Programas[0].Fim != 3 {
		t.Fatalf("programas: %+v", a.Programas)
	}
	if a.Faixas[1].Motivo != MotivoPrograma || a.Faixas[3].Motivo != MotivoPrograma || a.Faixas[7].Motivo != "" {
		t.Errorf("faixas: %+v", a.Faixas)
	}
}

func TestAberturaSemFechamentoTravaAteOFim(t *testing.T) {
	a := Analisar(fila(petty, vinheta, abreBlues, rainbow, vinheta, dio), PastasPadrao())
	if a.Faixas[5].Motivo != MotivoPrograma || a.Faixas[0].Motivo != "" {
		t.Errorf("faixas: %+v", a.Faixas)
	}
}

func TestFechamentoOrfaoTravaOsAnterioresAteOUltimoFechamento(t *testing.T) {
	a := Analisar(fila(abreMini, dio, fechaMini, petty, vinheta, rainbow, fechaBlues, dio), PastasPadrao())
	if a.Faixas[3].Motivo != MotivoPrograma || a.Faixas[5].Motivo != MotivoPrograma {
		t.Errorf("anteriores ao órfão deveriam travar: %+v", a.Faixas)
	}
	if a.Faixas[7].Motivo != "" {
		t.Errorf("depois do órfão é programação normal: %+v", a.Faixas[7])
	}
}

func TestFechamentoOrfaoTravaNoMaximo70(t *testing.T) {
	var arquivos []string
	for i := 0; i < 50; i++ {
		arquivos = append(arquivos, petty, vinheta)
	}
	a := Analisar(fila(append(arquivos, fechaBlues)...), PastasPadrao())
	if a.Faixas[28].Motivo != "" || a.Faixas[30].Motivo != MotivoPrograma {
		t.Errorf("limite errado: 28=%q 30=%q", a.Faixas[28].Motivo, a.Faixas[30].Motivo)
	}
}

func TestContexto(t *testing.T) {
	const (
		corpus     = "Z- Locucoes/CHAMADA CORPUS CELESTES 2024.mp3"
		abreStones = "06- Vinhetas/A B E R T U R A -  ROLLING STONES - ABERTURA COM PUBLICO.mp3"
		fechaElvis = "06- Vinhetas/A B E R T U R A -  E L V I S  P R E S L E Y -  f e c h a   deixou o predio- - - -  [VINHETA].mp3"
		aviso      = "07- Aberturas 2012/ABERTURA 2012 - MOMENTO BLUE - 00 - DEPOIS DESSA MUSICA.mp3"
		citaDio    = "06- Vinhetas/VINHETA LADIES - com voces Dio.mp3"
		citaPetty  = "06- Vinhetas/VINHETA LADIES - Tom Petty.mp3"
	)
	casos := []struct {
		nome     string
		arquivos []string
		quer     string
	}{
		{"depois da chamada do Corpus", []string{corpus, petty, vinheta}, MotivoContexto},
		{"depois da abertura de artista", []string{abreStones, petty, vinheta}, MotivoContexto},
		{"antes do fechamento de artista", []string{vinheta, petty, fechaElvis}, MotivoContexto},
		{"depois do fechamento de artista é livre", []string{fechaElvis, petty, vinheta}, ""},
		{"vinheta seguinte cita o artista", []string{vinheta, petty, citaPetty}, MotivoContexto},
		{"vinheta cita outro artista", []string{citaDio, petty, vinheta}, ""},
		{"dobradinha colada", []string{vinheta, petty, "01- 70 e 80/Tom Petty   -  Refugee.mp3"}, MotivoContexto},
		{"vizinha de outro artista", []string{vinheta, petty, rainbow}, ""},
		{"antes do aviso de programa", []string{vinheta, petty, aviso}, MotivoAnunciada},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := Analisar(fila(c.arquivos...), PastasPadrao()).Faixas[1].Motivo; got != c.quer {
				t.Errorf("got %q, quer %q", got, c.quer)
			}
		})
	}
}

// A tag do MPD pega a dobradinha que o nome do arquivo esconde.
func TestDobradinhaPelaTag(t *testing.T) {
	f := fila(petty, "11 - Country 1001/Corpus Cel Refugee - Petty e banda.mp3")
	f[0].Artist, f[1].Artist = "Tom Petty", "Tom Petty"
	if got := Analisar(f, PastasPadrao()).Faixas[0].Motivo; got != MotivoContexto {
		t.Errorf("got %q", got)
	}
}

func TestPastasDesconhecidas(t *testing.T) {
	a := Analisar(fila(petty, "99 - Nova/a - b.mp3", "99 - Nova/c - d.mp3", vinheta), PastasPadrao())
	if len(a.PastasDesconhecidas) != 1 || a.PastasDesconhecidas[0] != (PastaDesconhecida{Pasta: "99 - Nova", Faixas: 2}) {
		t.Errorf("got %+v", a.PastasDesconhecidas)
	}
	if a.Faixas[1].Motivo != MotivoNaoLiberada {
		t.Errorf("pasta desconhecida trava: %+v", a.Faixas[1])
	}
}
