package grade

import (
	"strings"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/schedule"
)

// Motivos que só existem na hora de trocar.
const (
	MotivoForaJanela   = "fora_janela"
	MotivoMudou        = "mudou"
	MotivoTocaPerto    = "toca_perto"
	MotivoArtistaPerto = "artista_perto"
	MotivoLonga        = "longa"
)

const (
	raioRepeticao = 150 // músicas para cada lado
	raioArtista   = 3
	duracaoMaxima = 8 * time.Minute
)

// Painel é a fila julgada num instante.
type Painel struct {
	fila    []model.Song
	pastas  Pastas
	analise Analise
	grade   []schedule.QueueItem
	atual   int
	agora   time.Time
}

// Preparar devolve o motivo quando a hora prevista seria ficção: sem ela não dá
// para julgar nada.
func Preparar(fila []model.Song, st model.Status, pastas Pastas, agora time.Time) (*Painel, string) {
	atual := -1
	for i, s := range fila {
		if s.Pos == st.Song {
			atual = i
			break
		}
	}
	switch {
	case len(fila) == 0:
		return nil, "fila_vazia"
	case st.State != "play":
		return nil, "radio_parada"
	case st.Random:
		return nil, "ordem_aleatoria"
	case atual < 0:
		return nil, "fila_vazia"
	}
	return &Painel{
		fila: fila, pastas: pastas, analise: Analisar(fila, pastas),
		grade: schedule.ComputeTimes(fila, st, agora), atual: atual, agora: agora,
	}, ""
}

// Achar confere id E arquivo: os ids do MPD recomeçam quando ele reinicia.
func (p *Painel) Achar(id int, arquivo string) int { return Achar(p.fila, id, arquivo) }

func Achar(fila []model.Song, id int, arquivo string) int {
	for i, s := range fila {
		if s.ID == id && s.File == arquivo {
			return i
		}
	}
	return -1
}

func (p *Painel) Quando(i int) time.Time { return p.grade[i].NextPresentation }

func (p *Painel) NoAr(i int) bool { return i == p.atual }

// JaPassou vale para a que está no ar e, sem repeat, para as anteriores.
func (p *Painel) JaPassou(i int) bool {
	return i == p.atual || p.Quando(i).Before(p.Quando(p.atual))
}

// Motivo junta a análise da fila com o relógio. Vazio = trocável.
func (p *Painel) Motivo(i int) string {
	motivo := p.analise.Faixas[i].Motivo
	if i == p.atual {
		return MotivoNoAr
	}
	if motivo == "" && (i == p.atual+1 || p.Quando(i).Sub(p.agora) < Antecedencia) {
		return MotivoEmCimaDaHora
	}
	return motivo
}

// Vaga guarda o que toca em volta de uma posição, para julgar o acervo inteiro
// sem percorrer a fila a cada música.
type Vaga struct {
	pastas   Pastas
	perto    map[string]time.Time
	artistas map[string]bool
}

func (p *Painel) Vaga(i int) *Vaga {
	v := &Vaga{pastas: p.pastas, perto: map[string]time.Time{}, artistas: map[string]bool{}}
	v.anotar(p, i, 0)
	for _, passo := range []int{-1, 1} {
		distancia := 0
		for j := i + passo; j >= 0 && j < len(p.fila) && distancia < raioRepeticao; j += passo {
			// Vinheta não separa duas músicas para quem está ouvindo.
			if p.analise.Faixas[j].Tipo == Vinheta {
				continue
			}
			distancia++
			v.anotar(p, j, distancia)
		}
	}
	return v
}

func (v *Vaga) anotar(p *Painel, j, distancia int) {
	s := p.fila[j]
	for _, c := range chaves(s) {
		if _, existe := v.perto[c]; !existe {
			v.perto[c] = p.Quando(j)
		}
	}
	if distancia >= 1 && distancia <= raioArtista {
		for _, a := range artistas(s) {
			v.artistas[a] = true
		}
	}
}

// Veredito da música que quer entrar. Motivo vazio = pode.
type Veredito struct {
	Motivo string
	Quando *time.Time // hora em que ela já toca, em toca_perto
}

func (v *Vaga) Julgar(s model.Song) Veredito {
	if classificar(s.File, v.pastas) != Musica || s.Time <= 0 {
		return Veredito{Motivo: MotivoNaoLiberada}
	}
	if time.Duration(s.Time)*time.Second > duracaoMaxima {
		return Veredito{Motivo: MotivoLonga}
	}
	for _, c := range chaves(s) {
		if q, toca := v.perto[c]; toca {
			return Veredito{Motivo: MotivoTocaPerto, Quando: &q}
		}
	}
	for _, a := range artistas(s) {
		if v.artistas[a] {
			return Veredito{Motivo: MotivoArtistaPerto}
		}
	}
	return Veredito{}
}

// EhMusica diz se a faixa do acervo pode aparecer na busca do padrinho.
func EhMusica(arquivo string, pastas Pastas) bool { return classificar(arquivo, pastas) == Musica }

// chaves reconhece a mesma música guardada em duas pastas ou com nome diferente.
func chaves(s model.Song) []string {
	c := []string{"a:" + normalizar(nomeBase(s.File))}
	if artista, titulo := limparArtista(s.Artist), normalizar(strings.TrimSpace(s.Title)); artista != "" && titulo != "" {
		c = append(c, "t:"+artista+"|"+titulo)
	}
	return c
}

func artistas(s model.Song) []string {
	var r []string
	if a := limparArtista(s.Artist); a != "" {
		r = append(r, a)
	}
	if a := artistaDoArquivo(s.File); a != "" && (len(r) == 0 || r[0] != a) {
		r = append(r, a)
	}
	return r
}

// CasaBusca exige todos os termos, sem ligar para acento ou maiúscula.
func CasaBusca(s model.Song, busca string) bool {
	alvo := normalizar(s.Artist + " " + s.Title + " " + nomeBase(s.File))
	for _, t := range strings.Fields(normalizar(busca)) {
		if !strings.Contains(alvo, t) {
			return false
		}
	}
	return true
}

// ArtistaDe agrupa sugestões, para não oferecer dez da mesma banda.
func ArtistaDe(s model.Song) string {
	if a := artistas(s); len(a) > 0 {
		return a[0]
	}
	return s.File
}
