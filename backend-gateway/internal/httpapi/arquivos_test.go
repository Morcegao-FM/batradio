package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/arquivos"
)

func TestEnviarListarEBaixar(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	v, err := arquivos.Abrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv.UsarVolume(v)
	pedir := func(h func(http.ResponseWriter, *http.Request, *arquivos.Volume), metodo, alvo, corpo string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.comVolume(h)(rec, httptest.NewRequest(metodo, alvo, strings.NewReader(corpo)))
		return rec
	}
	alvo := "/api/arquivos?pasta=" + url.QueryEscape("Gravações") + "&nome=" + url.QueryEscape("São João.mp3")
	if rec := pedir(srv.handleEnviarArquivo, "POST", alvo, "ID3abc"); rec.Code != http.StatusCreated {
		t.Fatalf("envio: %d %s", rec.Code, rec.Body)
	}
	srv.reindex.Stop()
	if rec := pedir(srv.handleEnviarArquivo, "POST", alvo, "ID3abc"); rec.Code != http.StatusConflict {
		t.Errorf("repetido: %d", rec.Code)
	}
	if rec := pedir(srv.handleListarArquivos, "GET", "/api/arquivos?pasta="+url.QueryEscape("Gravações"), ""); !strings.Contains(rec.Body.String(), "São João.mp3") {
		t.Errorf("listagem: %s", rec.Body)
	}
	rec := pedir(srv.handleBaixarArquivo, "GET", "/api/arquivos/baixar?caminho="+url.QueryEscape("Gravações/São João.mp3"), "")
	if rec.Body.String() != "ID3abc" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("download: %d %v", rec.Code, rec.Header())
	}
	if rec := pedir(srv.handleBaixarArquivo, "GET", "/api/arquivos/baixar?caminho=../../etc/passwd", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("travessia: %d", rec.Code)
	}
}

func TestSemVolumeResponde503(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	srv.comVolume(srv.handleListarArquivos)(rec, httptest.NewRequest("GET", "/api/arquivos", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("veio %d", rec.Code)
	}
}
