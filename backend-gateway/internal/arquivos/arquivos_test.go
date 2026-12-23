package arquivos

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const mp3 = "ID3\x04conteudo"

func novo(t *testing.T) (*Volume, string) {
	t.Helper()
	dir := t.TempDir()
	v, err := Abrir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return v, dir
}

func TestSalvarListarEAbrir(t *testing.T) {
	v, dir := novo(t)
	c, err := v.Salvar(context.Background(), "06- Vinhetas/Novas", "Olá, ouvinte.MP3", strings.NewReader(mp3))
	if err != nil || c != "06- Vinhetas/Novas/Olá, ouvinte.mp3" {
		t.Fatalf("caminho %q, erro %v", c, err)
	}
	l, err := v.Listar("06- Vinhetas/Novas")
	if err != nil || len(l.Arquivos) != 1 || l.Arquivos[0].Caminho != c {
		t.Fatalf("listagem %+v, erro %v", l, err)
	}
	f, info, err := v.AbrirArquivo(c)
	if err != nil || info.Size() != int64(len(mp3)) {
		t.Fatalf("abrir: %v", err)
	}
	f.Close()
	sobras, _ := filepath.Glob(filepath.Join(dir, ".envio-*"))
	if len(sobras) != 0 {
		t.Errorf("temporários sobraram: %v", sobras)
	}
}

func TestNaoSobrescreve(t *testing.T) {
	v, dir := novo(t)
	os.WriteFile(filepath.Join(dir, "a.mp3"), []byte("original"), 0o644)
	if _, err := v.Salvar(context.Background(), "", "a.mp3", strings.NewReader(mp3)); !errors.Is(err, ErrExiste) {
		t.Fatalf("esperava ErrExiste, veio %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.mp3")); string(b) != "original" {
		t.Error("arquivo existente foi alterado")
	}
}

func TestNaoSaiDoVolume(t *testing.T) {
	v, dir := novo(t)
	fora := t.TempDir()
	os.WriteFile(filepath.Join(fora, "segredo.mp3"), []byte("x"), 0o644)
	os.Symlink(fora, filepath.Join(dir, "atalho"))
	for _, p := range []string{"../x.mp3", "/etc/passwd", "a/../../x", "atalho/segredo.mp3", `..\x`, ".envio-1.mp3", "a\x00b"} {
		if f, _, err := v.AbrirArquivo(p); err == nil {
			f.Close()
			t.Errorf("abriu %q", p)
		}
	}
	for _, p := range []string{"..", "/tmp", "atalho", "a/../.."} {
		if _, err := v.Salvar(context.Background(), p, "x.mp3", strings.NewReader(mp3)); err == nil {
			t.Errorf("salvou em %q", p)
		}
	}
	for _, n := range []string{"../x.mp3", "a/b.mp3", ".mp3", "", ".oculto.mp3"} {
		if _, err := v.Salvar(context.Background(), "", n, strings.NewReader(mp3)); err == nil {
			t.Errorf("aceitou nome %q", n)
		}
	}
	if _, err := os.Stat(filepath.Join(fora, "x.mp3")); err == nil {
		t.Error("gravou fora do volume")
	}
}

func TestRecusaOQueNaoEAudio(t *testing.T) {
	v, _ := novo(t)
	if _, err := v.Salvar(context.Background(), "", "x.exe", strings.NewReader("MZ")); !errors.Is(err, ErrFormato) {
		t.Errorf("exe: %v", err)
	}
	if _, err := v.Salvar(context.Background(), "", "x.mp3", strings.NewReader("<html>")); !errors.Is(err, ErrNaoEAudio) {
		t.Errorf("html como mp3: %v", err)
	}
}

func TestConverteGravacaoDoNavegador(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("sem ffmpeg")
	}
	v, dir := novo(t)
	origem := filepath.Join(t.TempDir(), "g.webm")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=duration=1", "-c:a", "libopus", origem).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg sem opus: %s", out)
	}
	f, _ := os.Open(origem)
	defer f.Close()
	c, err := v.Salvar(context.Background(), "Gravações", "teste.webm", f)
	if err != nil || c != "Gravações/teste.mp3" {
		t.Fatalf("%q %v", c, err)
	}
	if err := conferirMP3(v.raiz, c); err != nil {
		t.Error(err)
	}
	if _, err := v.Salvar(context.Background(), "", "falso.webm", strings.NewReader("nada")); !errors.Is(err, ErrNaoEAudio) {
		t.Errorf("webm falso: %v", err)
	}
	if itens, _ := os.ReadDir(dir); len(itens) != 1 {
		t.Errorf("sobras na raiz: %v", itens)
	}
}
