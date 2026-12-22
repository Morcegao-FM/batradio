package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/grade"
)

var chaveServico = strings.Repeat("s", 32)

func pedirGrade(t *testing.T, srv *Server, chave, de, ate string) *httptest.ResponseRecorder {
	t.Helper()
	q := url.Values{"de": {de}, "ate": {ate}}
	req := httptest.NewRequest("GET", "/servico/trocas/grade?"+q.Encode(), nil)
	if chave != "" {
		req.Header.Set("X-Servico-Key", chave)
	}
	rec := httptest.NewRecorder()
	srv.RotasServico().ServeHTTP(rec, req)
	return rec
}

func umaNoite() (string, string) {
	return testNow.Add(-time.Hour).Format(time.RFC3339), testNow.Add(11 * time.Hour).Format(time.RFC3339)
}

// A porta interna tem a própria rede de proteção: toda rota responde 401 sem chave.
func TestNenhumaRotaDeServicoSemChave(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	srv.cfg.ServicoChave = chaveServico
	router := srv.RotasServico().(chi.Router)

	verificadas := 0
	err := chi.Walk(router, func(metodo, rota string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		for _, chave := range []string{"", "errada", chaveServico + "x"} {
			req := httptest.NewRequest(metodo, rota, nil)
			req.Header.Set("X-Servico-Key", chave)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s com chave %q respondeu %d", metodo, rota, chave, rec.Code)
			}
		}
		verificadas++
		return nil
	})
	if err != nil || verificadas == 0 {
		t.Fatalf("walk: %v, %d rotas", err, verificadas)
	}
}

func TestServicoSemChaveConfiguradaNegaTudo(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	de, ate := umaNoite()
	if rec := pedirGrade(t, srv, "", de, ate); rec.Code != http.StatusUnauthorized {
		t.Errorf("got %d", rec.Code)
	}
}

func TestServicoNaoExisteNaPortaPublica(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	srv.cfg.ServicoChave = chaveServico
	req := httptest.NewRequest("GET", "/servico/trocas/grade", nil)
	req.Header.Set("X-Servico-Key", chaveServico)
	rec := httptest.NewRecorder()
	srv.Routes(nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("rota de serviço vazou para a porta pública: %d", rec.Code)
	}
}

func TestGradeLeAFilaSemMandarOMPDReler(t *testing.T) {
	f, node := newFakeNode(t)
	defer node.Close()
	srv := newTestServer(t, node.URL)
	srv.cfg.ServicoChave = chaveServico
	srv.cfg.PastasMusica = []string{"rock"}
	f.queue[2]["file"] = "rock/Dio - Holy Diver.mp3"

	de, ate := umaNoite()
	rec := pedirGrade(t, srv, chaveServico, de, ate)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body)
	}
	var g grade.Grade
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	if !g.Disponivel || len(g.Itens) != 2 || *g.Itens[0].Motivo != grade.MotivoNoAr {
		t.Errorf("grade: %s", rec.Body)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "update=true") || (strings.HasPrefix(c, "POST") && !strings.HasPrefix(c, "POST /playlist")) {
			t.Errorf("a grade é só leitura; chamou %q", c)
		}
	}
}

func TestGradeRecusaIntervaloInvalido(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	srv.cfg.ServicoChave = chaveServico
	de, ate := umaNoite()
	for _, c := range [][2]string{{"", ate}, {de, "amanhã"}, {ate, de}, {de, testNow.Add(48 * time.Hour).Format(time.RFC3339)}} {
		if rec := pedirGrade(t, srv, chaveServico, c[0], c[1]); rec.Code != http.StatusBadRequest {
			t.Errorf("%v respondeu %d", c, rec.Code)
		}
	}
}

func TestGradeComNodeForaDoAr(t *testing.T) {
	f, node := newFakeNode(t)
	defer node.Close()
	f.down = true
	srv := newTestServer(t, node.URL)
	srv.cfg.ServicoChave = chaveServico
	de, ate := umaNoite()
	if rec := pedirGrade(t, srv, chaveServico, de, ate); rec.Code != http.StatusBadGateway {
		t.Errorf("got %d", rec.Code)
	}
}
