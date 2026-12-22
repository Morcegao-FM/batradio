// Comando conferir-playlist aplica as regras de troca a arquivos .m3u e resume o
// resultado. Serve para validar mudança de regra contra playlists reais, que não
// ficam no repositório.
//
//	go run ./hack/conferir-playlist ~/playlists/*.m3u
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/grade"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/model"
)

func ler(caminho string) ([]model.Song, error) {
	f, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var fila []model.Song
	s := bufio.NewScanner(f)
	for s.Scan() {
		linha := strings.TrimRight(s.Text(), "\r")
		if linha == "" || strings.HasPrefix(linha, "#") {
			continue
		}
		fila = append(fila, model.Song{File: linha, Pos: len(fila)})
	}
	return fila, s.Err()
}

func main() {
	for _, caminho := range os.Args[1:] {
		fila, err := ler(caminho)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		a := grade.Analisar(fila, grade.PastasPadrao())
		trocaveis, motivos := 0, map[string]int{}
		for _, f := range a.Faixas {
			if f.Motivo == "" {
				trocaveis++
			} else {
				motivos[f.Motivo]++
			}
		}
		incompletos, semNome := 0, 0
		for _, p := range a.Programas {
			if !p.Completo {
				incompletos++
			}
			if p.Nome == "" {
				semNome++
			}
		}
		fmt.Printf("%s\n  itens %d, programas %d (incompletos %d, sem nome %d), trocáveis %d, travadas %v\n",
			caminho, len(fila), len(a.Programas), incompletos, semNome, trocaveis, motivos)
		for _, p := range a.PastasDesconhecidas {
			fmt.Printf("  pasta desconhecida: %q (%d)\n", p.Pasta, p.Faixas)
		}
	}
}
