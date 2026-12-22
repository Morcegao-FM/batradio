package grade

import (
	"sort"
	"strings"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

// Motivos de trava. O texto que a pessoa lê é do site; aqui só sai o código.
const (
	MotivoPrograma       = "programa"
	MotivoAnunciada      = "anunciada"
	MotivoContexto       = "contexto"
	MotivoVinheta        = "vinheta"
	MotivoNaoLiberada    = "nao_liberada"
	MotivoNoAr           = "no_ar"
	MotivoEmCimaDaHora   = "em_cima_da_hora"
	limiteFechamentoSolo = 70
	semPrograma          = -1
)

// Faixa é o veredito de uma posição da fila. Motivo vazio = trocável.
type Faixa struct {
	Tipo     Tipo
	Motivo   string
	Programa int // índice em Analise.Programas, ou -1
}

// Programa vai da abertura (Inicio) ao fechamento (Fim), índices inclusivos.
type Programa struct {
	Nome        string
	Inicio, Fim int
	Completo    bool // false quando o fechamento não apareceu
}

type PastaDesconhecida struct {
	Pasta  string `json:"pasta"`
	Faixas int    `json:"faixas"`
}

type Analise struct {
	Faixas              []Faixa
	Programas           []Programa
	PastasDesconhecidas []PastaDesconhecida
}

// Analisar julga a fila inteira, na ordem. Só olha nomes e vizinhança; o que
// depende do relógio (no ar, em cima da hora) é de Montar.
func Analisar(fila []model.Song, pastas Pastas) Analise {
	a := Analise{Faixas: make([]Faixa, len(fila))}
	contagem := map[string]int{}

	for i, s := range fila {
		a.Faixas[i] = Faixa{Tipo: classificar(s.File, pastas), Programa: semPrograma}
		dir := normalizar(pasta(s.File))
		if !pastas.Musica[dir] && !pastas.Vinheta[dir] {
			contagem[pasta(s.File)]++
		}
	}
	for nome, n := range contagem {
		a.PastasDesconhecidas = append(a.PastasDesconhecidas, PastaDesconhecida{Pasta: nome, Faixas: n})
	}
	sort.Slice(a.PastasDesconhecidas, func(x, y int) bool {
		p, q := a.PastasDesconhecidas[x], a.PastasDesconhecidas[y]
		if p.Faixas != q.Faixas {
			return p.Faixas > q.Faixas
		}
		return p.Pasta < q.Pasta
	})

	travado := a.marcarProgramas(fila)

	for i := range a.Faixas {
		f := &a.Faixas[i]
		switch {
		case f.Tipo == Vinheta:
			f.Motivo = MotivoVinheta
		case travado[i]:
			f.Motivo = MotivoPrograma
		case f.Tipo == Desconhecida:
			f.Motivo = MotivoNaoLiberada
		case i+1 < len(fila) && ehAvisoDePrograma(fila[i+1].File):
			f.Motivo = MotivoAnunciada
		case a.amarrada(fila, i):
			f.Motivo = MotivoContexto
		}
	}
	return a
}

// marcarProgramas pareia abertura e fechamento por posição, não por nome: o Mini
// Especial abre e fecha com nomes diferentes.
func (a *Analise) marcarProgramas(fila []model.Song) []bool {
	travado := make([]bool, len(fila))
	aberto, ultimoFechamento := -1, -1

	encerrar := func(fim int, completo bool) {
		n := len(a.Programas)
		a.Programas = append(a.Programas, Programa{
			Nome: nomeDoPrograma(fila[aberto].File), Inicio: aberto, Fim: fim, Completo: completo,
		})
		for j := aberto; j <= fim; j++ {
			travado[j] = true
			a.Faixas[j].Programa = n
		}
		aberto = -1
	}

	for i, s := range fila {
		switch {
		case ehAbertura(s.File):
			if aberto >= 0 {
				encerrar(i-1, false)
			}
			aberto = i
		case ehFechamento(s.File):
			if aberto >= 0 {
				encerrar(i, true)
			} else {
				// Não dá para saber onde começou: trava uma folga para trás.
				for j := max(ultimoFechamento+1, i-limiteFechamentoSolo); j <= i; j++ {
					travado[j] = true
				}
			}
			ultimoFechamento = i
		}
	}
	if aberto >= 0 {
		encerrar(len(fila)-1, false)
	}
	return travado
}

// amarrada diz se a faixa faz sentido por causa da vizinha: a locução fala dela,
// ou é dobradinha do mesmo artista.
func (a *Analise) amarrada(fila []model.Song, i int) bool {
	if i > 0 {
		anterior := fila[i-1].File
		if abre, _ := aberturaDeArtista(anterior); abre || ehChamadaCorpus(anterior) {
			return true
		}
	}
	if i+1 < len(fila) {
		if _, fecha := aberturaDeArtista(fila[i+1].File); fecha {
			return true
		}
	}

	doArquivo, daTag := artistaDoArquivo(fila[i].File), limparArtista(fila[i].Artist)
	for _, j := range []int{i - 1, i + 1} {
		if j < 0 || j >= len(fila) {
			continue
		}
		vizinha := fila[j]
		if a.Faixas[j].Tipo == Vinheta {
			nome := normalizar(nomeBase(vizinha.File))
			if citado(nome, doArquivo) || citado(nome, daTag) {
				return true
			}
			continue
		}
		if mesmoArtista(doArquivo, artistaDoArquivo(vizinha.File)) ||
			mesmoArtista(daTag, limparArtista(vizinha.Artist)) {
			return true
		}
	}
	return false
}

func mesmoArtista(a, b string) bool { return a != "" && a == b }

// citado exige mais de 3 letras: "YES" e "DIO" casariam no meio de qualquer frase.
func citado(nome, artista string) bool { return len(artista) > 3 && strings.Contains(nome, artista) }
