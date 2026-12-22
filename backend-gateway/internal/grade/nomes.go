// Package grade diz quais faixas da fila um padrinho pode trocar, e por que as
// outras não podem.
//
// A regra que manda em todas: na dúvida, trava. Deixar de oferecer uma música
// custa pouco; trocar uma vinheta ou furar um programa vai ao ar.
package grade

import (
	"regexp"
	"strings"
)

// Tipo da faixa para efeito de troca. Não é o `kind` do catálogo do site: lá,
// locução sem marca no nome cai como música.
type Tipo int

const (
	Vinheta Tipo = iota // vinheta, locução, campanha, abertura, BG
	Musica
	Desconhecida // pode ser música, mas ninguém liberou
)

// Pastas separa o acervo. Pasta fora das duas listas é desconhecida.
type Pastas struct {
	Musica  map[string]bool
	Vinheta map[string]bool
}

func conjunto(nomes ...string) map[string]bool {
	c := make(map[string]bool, len(nomes))
	for _, n := range nomes {
		if n = normalizar(strings.TrimSpace(n)); n != "" {
			c[n] = true
		}
	}
	return c
}

// PastasPadrao são as pastas das playlists "Nova Fase" de 2026.
func PastasPadrao() Pastas {
	return Pastas{
		Musica: conjunto(
			"01- 70 e 80", "01- 70, 80, 90 E 2000 - 2", "02- 70  II", "02- 90 e 2000",
			"02- ANOS 90 II", "02- Nacionais", "02- Nacionais 2", "02- Nacionais Novas",
			"04- Ao vivo I", "04-AO VIVO II", "05- Pastelaria", "05- Pastelaria Nova Fase",
			"01 - MOMENTO BLUE", "01- MOMENTO BLUES II", "01 - SURF MUSIC",
			"10 Velhinhas", "10 Velhinhas - 2", "DEPOIS DE 2000 II", "DEPOIS DE 2005",
			"MUSICAS NOVAS NA PROG", "Z- Sazonais 02 - manter outraX", "Z NACIONAIS 2000",
			"Z- sem tratamento",
		),
		Vinheta: conjunto(
			"06- Vinhetas", "07- Aberturas 2012", "Z- Locucoes", "01 - Trilhas Cartoon",
			"A1 - Mix e Montagens", "A1 - VINHETAS", "11 - Country", "11 - Country 1001",
		),
	}
}

// ComMusica acrescenta pastas liberadas por configuração.
func (p Pastas) ComMusica(extras []string) Pastas {
	for nome := range conjunto(extras...) {
		p.Musica[nome] = true
		delete(p.Vinheta, nome)
	}
	return p
}

var semAcento = strings.NewReplacer(
	"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
	"É", "E", "È", "E", "Ê", "E", "Ë", "E",
	"Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
	"Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
	"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
	"Ç", "C", "Ñ", "N",
)

func normalizar(s string) string { return semAcento.Replace(strings.ToUpper(s)) }

func pasta(arquivo string) string {
	if i := strings.LastIndex(arquivo, "/"); i >= 0 {
		return arquivo[:i]
	}
	return ""
}

func nomeBase(arquivo string) string { return arquivo[strings.LastIndex(arquivo, "/")+1:] }

var (
	reFecha = regexp.MustCompile(`(?i)-\s*(\d+\s*-\s*)?FECHA\.mp3$`)
	reAviso = regexp.MustCompile(`-\s*00\s*-\s*DEPOIS`)

	// Marcas no começo do nome: vinheta guardada em pasta de música.
	reMarcaVinheta = regexp.MustCompile(`^\s*(VH|V H|CAPELA|BG|APENAS|VINHETA|MENSAGEM)\b|^\s*SEXTA -`)
	reTokenVH      = regexp.MustCompile(`\bVH\b`)
	// Sufixo de tecla repetida ("...vvvbbccc.mp3"), que só aparece em montagem.
	reMontagem = regexp.MustCompile(`(?i)vvv|vvbb`)

	reCorteArtista = regexp.MustCompile(`\s+-\s*|\s*-\s+|\s{2,}`)
)

func ehAbertura(arquivo string) bool {
	partes := strings.Split(nomeBase(arquivo), "-")
	return len(partes) >= 3 && strings.EqualFold(strings.TrimSpace(partes[len(partes)-1]), "ABERTURA.mp3")
}

func ehFechamento(arquivo string) bool { return reFecha.MatchString(nomeBase(arquivo)) }

func ehAvisoDePrograma(arquivo string) bool {
	return reAviso.MatchString(normalizar(nomeBase(arquivo)))
}

func ehChamadaCorpus(arquivo string) bool {
	n := normalizar(nomeBase(arquivo))
	return strings.Contains(n, "CHAMADA") && strings.Contains(n, "CORPUS")
}

// A rádio soletra a abertura de artista ("A B E R T U R A - JETHRO TULL"). O
// mesmo prefixo serve para o fechamento do Elvis, que tem "f e c h a" no nome e
// se refere à música de antes, não à de depois.
func aberturaDeArtista(arquivo string) (abre, fecha bool) {
	n := normalizar(nomeBase(arquivo))
	if !strings.Contains(n, "A B E R T U R A") {
		return false, false
	}
	fecha = strings.Contains(strings.ReplaceAll(n, " ", ""), "FECHA")
	return !fecha, fecha
}

func classificar(arquivo string, pastas Pastas) Tipo {
	base := normalizar(nomeBase(arquivo))
	dir := normalizar(pasta(arquivo))

	if ehAbertura(arquivo) || ehFechamento(arquivo) || reMarcaVinheta.MatchString(base) {
		return Vinheta
	}
	// Pasta mista: só o quadro Corpus Celestes é música.
	if strings.HasPrefix(dir, "11 - COUNTRY") && strings.HasPrefix(base, "CORPUS CEL") {
		return Musica
	}
	if pastas.Vinheta[dir] {
		return Vinheta
	}
	if !pastas.Musica[dir] || reTokenVH.MatchString(base) || strings.Contains(base, "RECADO") ||
		reMontagem.MatchString(base) {
		return Desconhecida
	}
	return Musica
}

func limparArtista(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(normalizar(s), "THE ", ""))
}

// artistaDoArquivo lê "Artista - Título.mp3". Vazio quando não há separador.
func artistaDoArquivo(arquivo string) string {
	nome := nomeBase(arquivo)
	if i := strings.LastIndex(nome, "."); i > 0 {
		nome = nome[:i]
	}
	partes := reCorteArtista.Split(strings.TrimSpace(nome), 2)
	if len(partes) < 2 {
		return ""
	}
	return limparArtista(partes[0])
}

// programasConhecidos repete os nomes de exibição do ProgramImageCatalog do site.
var programasConhecidos = []struct{ chave, nome string }{
	{"10 VELHINHAS", "As 10 Velhinhas"},
	{"MINI ESPECIAL", "Mini Especial"},
	{"10 NACIONAIS", "10 Nacionais"},
	{"DUELO DE TITAS", "Duelo de Titãs"},
	{"CORPUS CELESTES", "Corpus Celestes"},
	{"MOMENTO BLUE", "Momento Blues"},
	{"THE BEATLES", "Momento Beatles"},
	{"DOSE TRIPLA", "Dose Tripla"},
	{"PASTELARIA DA MITIKO", "Pastelaria da Mitiko"},
	{"ROCK POWHA", "Rock Powha"},
	{"LIVE CONCERT", "Live in Concert"},
}

func nomeDoPrograma(arquivo string) string {
	n := normalizar(nomeBase(arquivo))
	for _, p := range programasConhecidos {
		if strings.Contains(n, p.chave) {
			return p.nome
		}
	}
	return ""
}
