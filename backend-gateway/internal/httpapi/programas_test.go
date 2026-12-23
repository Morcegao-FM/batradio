package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/auth"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/catalogo"
)

func chamarProgramas(t *testing.T, s *Server, metodo, rota, corpo string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/programas", s.handleListarProgramas)
	r.Post("/programas", s.handleSalvarPrograma)
	r.Put("/programas/{id}", s.handleSalvarPrograma)
	r.Post("/programas/detectar", s.handleDetectarProgramas)
	req := httptest.NewRequest(metodo, rota, strings.NewReader(corpo))
	req = req.WithContext(auth.ContextComEmail(req.Context(), "sessao@teste.com"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestProgramasMandaOAutorDaSessao(t *testing.T) {
	var rota, chave string
	var corpo map[string]any
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rota, chave = r.Method+" "+r.URL.Path, r.Header.Get("X-Servico-Key")
		corpo = nil
		json.NewDecoder(r.Body).Decode(&corpo)
		w.Write([]byte(`{"id":7}`))
	}))
	defer site.Close()
	s := newTestServer(t, "http://127.0.0.1:1")
	s.catalogo = catalogo.New(site.URL, "segredo", time.Minute)

	rec := chamarProgramas(t, s, "PUT", "/programas/7", `{"nome":"Blues","ativo":true,"aberturas":["a.mp3"],"editadoPor":"forjado@teste.com"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"id":7`) {
		t.Fatalf("veio %d %s", rec.Code, rec.Body)
	}
	if rota != "PUT /api/servico/programas/7" || chave != "segredo" {
		t.Errorf("chamada errada: %s", rota)
	}
	if corpo["editadoPor"] != "sessao@teste.com" || corpo["nome"] != "Blues" {
		t.Errorf("corpo errado: %v", corpo)
	}

	chamarProgramas(t, s, "POST", "/programas/detectar", "")
	if rota != "POST /api/servico/programas/detectar" || corpo["editadoPor"] != "sessao@teste.com" {
		t.Errorf("detectar errado: %s %v", rota, corpo)
	}
}

func TestProgramasRepassaRecusaEEscondeFalha(t *testing.T) {
	status := http.StatusConflict
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(`{"erro":"Já existe um programa com esse nome."}`))
	}))
	defer site.Close()
	s := newTestServer(t, "http://127.0.0.1:1")
	s.catalogo = catalogo.New(site.URL, "segredo", time.Minute)

	rec := chamarProgramas(t, s, "POST", "/programas", `{"nome":"Blues"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Já existe") {
		t.Errorf("recusa: %d %s", rec.Code, rec.Body)
	}
	status = http.StatusUnauthorized
	if rec = chamarProgramas(t, s, "GET", "/programas", ""); rec.Code != http.StatusBadGateway {
		t.Errorf("chave recusada pelo site deveria virar 502, veio %d", rec.Code)
	}
}

func TestProgramasSemCatalogo(t *testing.T) {
	s := newTestServer(t, "http://127.0.0.1:1")
	s.catalogo = catalogo.New("", "", time.Minute)
	if rec := chamarProgramas(t, s, "GET", "/programas", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("esperava 503, veio %d", rec.Code)
	}
}
