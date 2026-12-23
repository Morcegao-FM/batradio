// Package arquivos lista, envia e baixa arquivos do volume de músicas da rádio.
//
// Todo acesso passa por os.Root: caminho com "..", absoluto ou link que aponte
// para fora do volume falha no próprio sistema, sem depender de validação de texto.
package arquivos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalido  = errors.New("nome ou pasta inválidos")
	ErrExiste    = errors.New("já existe um arquivo com esse nome nesta pasta")
	ErrFormato   = errors.New("formato não aceito")
	ErrNaoEAudio = errors.New("o arquivo não contém áudio que a rádio consiga tocar")
)

// MaxBytes cobre um programa de duas horas em WAV.
const MaxBytes = 1500 << 20

// formatos aceitos. true = vira MP3 na chegada: a rádio inteira (fila, regras de
// programa, cliente Windows) conta com .mp3, e WebM/M4A é o que o navegador grava.
var formatos = map[string]bool{
	".mp3": false, ".wav": true, ".webm": true, ".ogg": true, ".m4a": true, ".mp4": true, ".aac": true, ".flac": true,
}

type Pasta struct {
	Nome    string `json:"nome"`
	Caminho string `json:"caminho"`
}

type Arquivo struct {
	Nome         string    `json:"nome"`
	Caminho      string    `json:"caminho"`
	Bytes        int64     `json:"bytes"`
	ModificadoEm time.Time `json:"modificadoEm"`
}

type Listagem struct {
	Pasta    string    `json:"pasta"`
	Pastas   []Pasta   `json:"pastas"`
	Arquivos []Arquivo `json:"arquivos"`
}

type Volume struct {
	dir  string
	raiz *os.Root
	// injetável em teste
	converter func(ctx context.Context, de, para string) error
}

func Abrir(dir string) (*Volume, error) {
	raiz, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Volume{dir: dir, raiz: raiz, converter: ffmpegParaMP3}, nil
}

// limpar devolve o caminho relativo canônico ("." é a raiz).
func limpar(p string) (string, error) {
	if !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl) || strings.Contains(p, `\`) {
		return "", ErrInvalido
	}
	if p == "" {
		return ".", nil
	}
	if !fs.ValidPath(p) {
		return "", ErrInvalido
	}
	for _, parte := range strings.Split(p, "/") {
		if p != "." && strings.HasPrefix(parte, ".") {
			return "", ErrInvalido // ocultos: inclui os temporários de envio
		}
	}
	return p, nil
}

func juntar(pasta, nome string) string {
	if pasta == "." {
		return nome
	}
	return path.Join(pasta, nome)
}

func (v *Volume) Listar(pasta string) (Listagem, error) {
	pasta, err := limpar(pasta)
	if err != nil {
		return Listagem{}, err
	}
	itens, err := fs.ReadDir(v.raiz.FS(), pasta)
	if err != nil {
		return Listagem{}, err
	}
	l := Listagem{Pastas: []Pasta{}, Arquivos: []Arquivo{}}
	if pasta != "." {
		l.Pasta = pasta
	}
	for _, it := range itens {
		if strings.HasPrefix(it.Name(), ".") {
			continue
		}
		c := juntar(pasta, it.Name())
		if it.IsDir() {
			l.Pastas = append(l.Pastas, Pasta{Nome: it.Name(), Caminho: c})
			continue
		}
		info, err := it.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		l.Arquivos = append(l.Arquivos, Arquivo{Nome: it.Name(), Caminho: c, Bytes: info.Size(), ModificadoEm: info.ModTime()})
	}
	sort.Slice(l.Arquivos, func(a, b int) bool {
		return strings.ToLower(l.Arquivos[a].Nome) < strings.ToLower(l.Arquivos[b].Nome)
	})
	return l, nil
}

// AbrirArquivo devolve o arquivo para download. Quem chama fecha.
func (v *Volume) AbrirArquivo(caminho string) (*os.File, fs.FileInfo, error) {
	caminho, err := limpar(caminho)
	if err != nil {
		return nil, nil, err
	}
	f, err := v.raiz.Open(caminho)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, fs.ErrNotExist
	}
	return f, info, nil
}

// Salvar grava o conteúdo em pasta/nome e devolve o caminho final, que muda de
// extensão quando há conversão. Nunca sobrescreve: trocar em silêncio uma faixa
// que está na fila iria ao ar.
func (v *Volume) Salvar(ctx context.Context, pasta, nome string, conteudo io.Reader) (string, error) {
	pasta, err := limpar(pasta)
	if err != nil {
		return "", err
	}
	if nome, err = limpar(strings.TrimSpace(nome)); err != nil || nome == "." || strings.Contains(nome, "/") || len(nome) > 200 {
		return "", ErrInvalido
	}
	ext := strings.ToLower(path.Ext(nome))
	converte, ok := formatos[ext]
	if !ok {
		return "", ErrFormato
	}
	base := strings.TrimSpace(nome[:len(nome)-len(ext)])
	if base == "" {
		return "", ErrInvalido
	}
	destino := juntar(pasta, base+".mp3")
	if _, err := v.raiz.Lstat(destino); err == nil {
		return "", ErrExiste
	}
	if err := v.raiz.MkdirAll(pasta, 0o755); err != nil {
		return "", err
	}

	// Temporário oculto no mesmo volume: o MPD não o indexa e o link é atômico.
	marca := fmt.Sprintf(".envio-%d", time.Now().UnixNano())
	bruto, pronto := marca+ext, marca+".pronto.mp3"
	defer v.raiz.Remove(bruto)
	defer v.raiz.Remove(pronto)

	f, err := v.raiz.OpenFile(bruto, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, conteudo)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}

	if converte {
		err = v.converter(ctx, filepath.Join(v.dir, bruto), filepath.Join(v.dir, pronto))
	} else {
		pronto = bruto
		err = conferirMP3(v.raiz, bruto)
	}
	if err != nil {
		return "", err
	}
	// Link, e não Rename: Rename substituiria um arquivo criado nesse meio-tempo.
	if err := v.raiz.Link(pronto, destino); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", ErrExiste
		}
		return "", err
	}
	return destino, nil
}

// conferirMP3 olha a assinatura: ID3 ou sincronismo de quadro MPEG.
func conferirMP3(raiz *os.Root, nome string) error {
	f, err := raiz.Open(nome)
	if err != nil {
		return err
	}
	defer f.Close()
	b := make([]byte, 3)
	if _, err := io.ReadFull(f, b); err != nil {
		return ErrNaoEAudio
	}
	if string(b) == "ID3" || (b[0] == 0xFF && b[1]&0xE0 == 0xE0) {
		return nil
	}
	return ErrNaoEAudio
}

func ffmpegParaMP3(ctx context.Context, de, para string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	// -protocol_whitelist file: um "áudio" que na verdade é playlist não pode
	// fazer o servidor buscar URL. Argumentos literais, sem shell.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-i", de, "-vn", "-map", "0:a:0",
		"-ar", "44100", "-ac", "2", "-b:a", "192k", "-f", "mp3", para)
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || ctx.Err() != nil {
			return fmt.Errorf("conversão para MP3: %w", err)
		}
		return ErrNaoEAudio
	}
	return nil
}
