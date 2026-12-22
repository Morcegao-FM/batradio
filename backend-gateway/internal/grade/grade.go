package grade

import (
	"sort"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/schedule"
)

// Antecedencia mínima entre a troca e a hora prevista da faixa.
const Antecedencia = 30 * time.Minute

// Item é uma linha da grade: "musica" ou "programa". Os campos do outro tipo
// saem ausentes do JSON.
type Item struct {
	Tipo string `json:"tipo"`

	ID           int        `json:"id,omitempty"`
	Arquivo      string     `json:"arquivo,omitempty"`
	Artista      string     `json:"artista,omitempty"`
	Titulo       string     `json:"titulo,omitempty"`
	DuracaoSeg   int        `json:"duracaoSeg,omitempty"`
	PrevistaPara *time.Time `json:"previstaPara,omitempty"`
	Trocavel     bool       `json:"trocavel"`
	Motivo       *string    `json:"motivo,omitempty"`

	Nome     string     `json:"nome,omitempty"`
	Inicio   *time.Time `json:"inicio,omitempty"`
	Fim      *time.Time `json:"fim,omitempty"`
	Musicas  *int       `json:"musicas,omitempty"`
	Completo *bool      `json:"completo,omitempty"`
}

func (i Item) quando() time.Time {
	if i.Inicio != nil {
		return *i.Inicio
	}
	return *i.PrevistaPara
}

type Resumo struct {
	Trocaveis int            `json:"trocaveis"`
	Travadas  map[string]int `json:"travadas"`
}

type Grade struct {
	GeradaEm            time.Time           `json:"geradaEm"`
	Disponivel          bool                `json:"disponivel"`
	MotivoIndisponivel  *string             `json:"motivoIndisponivel"`
	Itens               []Item              `json:"itens"`
	Resumo              Resumo              `json:"resumo"`
	PastasDesconhecidas []PastaDesconhecida `json:"pastasDesconhecidas"`
}

// Montar devolve o que toca em [de, ate), com o veredito de cada música.
func Montar(fila []model.Song, st model.Status, pastas Pastas, agora, de, ate time.Time) Grade {
	g := Grade{
		GeradaEm:            agora,
		Itens:               []Item{},
		Resumo:              Resumo{Travadas: map[string]int{}},
		PastasDesconhecidas: []PastaDesconhecida{},
	}

	atual := -1
	for i, s := range fila {
		if s.Pos == st.Song {
			atual = i
			break
		}
	}

	// Sem estes três a hora prevista é ficção, e a janela depende dela.
	indisponivel := ""
	switch {
	case len(fila) == 0:
		indisponivel = "fila_vazia"
	case st.State != "play":
		indisponivel = "radio_parada"
	case st.Random:
		indisponivel = "ordem_aleatoria"
	case atual < 0:
		indisponivel = "fila_vazia"
	}
	if indisponivel != "" {
		g.MotivoIndisponivel = &indisponivel
		return g
	}

	g.Disponivel = true
	analise := Analisar(fila, pastas)
	if analise.PastasDesconhecidas != nil {
		g.PastasDesconhecidas = analise.PastasDesconhecidas
	}
	grade := schedule.ComputeTimes(fila, st, agora)

	for n := range analise.Programas {
		if item, ok := blocoDoPrograma(analise, n, grade); ok && item.Inicio.Before(ate) && item.Fim.After(de) {
			g.Itens = append(g.Itens, item)
			g.Resumo.Travadas[MotivoPrograma] += *item.Musicas
		}
	}

	for i, s := range grade {
		f := analise.Faixas[i]
		if f.Tipo == Vinheta || f.Programa != semPrograma {
			continue
		}
		quando := s.NextPresentation
		// Sem repeat, o que já tocou fica com hora no passado.
		if quando.Before(grade[atual].NextPresentation) || quando.Before(de) || !quando.Before(ate) {
			continue
		}

		motivo := f.Motivo
		if i == atual {
			motivo = MotivoNoAr
		} else if motivo == "" && (i == atual+1 || quando.Sub(agora) < Antecedencia) {
			motivo = MotivoEmCimaDaHora
		}

		item := Item{
			Tipo: "musica", ID: s.ID, Arquivo: s.File, Artista: s.Artist, Titulo: s.Title,
			DuracaoSeg: s.Time, PrevistaPara: &quando, Trocavel: motivo == "",
		}
		if motivo == "" {
			g.Resumo.Trocaveis++
		} else {
			item.Motivo = &motivo
			g.Resumo.Travadas[motivo]++
		}
		g.Itens = append(g.Itens, item)
	}

	sort.SliceStable(g.Itens, func(a, b int) bool { return g.Itens[a].quando().Before(g.Itens[b].quando()) })
	return g
}

// blocoDoPrograma calcula o início para trás, a partir do fechamento. Ler a hora
// da abertura direto daria errado no programa em andamento: com repeat, o que já
// passou ganha a hora da próxima volta da fila.
func blocoDoPrograma(a Analise, n int, grade []schedule.QueueItem) (Item, bool) {
	p := a.Programas[n]
	ultimo := grade[p.Fim]
	if ultimo.NextPresentation.IsZero() {
		return Item{}, false
	}
	inicio := ultimo.NextPresentation
	musicas := 0
	for i := p.Inicio; i <= p.Fim; i++ {
		if i < p.Fim {
			inicio = inicio.Add(-time.Duration(grade[i].Time) * time.Second)
		}
		if a.Faixas[i].Tipo != Vinheta {
			musicas++
		}
	}
	fim := ultimo.NextPresentation.Add(time.Duration(ultimo.Time) * time.Second)
	completo := p.Completo
	return Item{
		Tipo: "programa", Nome: p.Nome, Inicio: &inicio, Fim: &fim, Musicas: &musicas, Completo: &completo,
	}, true
}
