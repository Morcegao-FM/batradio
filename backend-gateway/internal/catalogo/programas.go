package catalogo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

var ErrDesligado = errors.New("o cadastro do site não está configurado neste gateway")

// ErroSite é uma recusa do site com explicação para quem está na tela.
type ErroSite struct {
	Status   int
	Mensagem string
}

func (e *ErroSite) Error() string { return e.Mensagem }

// Programa são os campos que o painel edita.
type Programa struct {
	Nome        string   `json:"nome"`
	ImagemURL   string   `json:"imagemUrl"`
	Ativo       bool     `json:"ativo"`
	Aberturas   []string `json:"aberturas"`
	Fechamentos []string `json:"fechamentos"`
}

type programaCorpo struct {
	Programa
	EditadoPor string `json:"editadoPor"`
}

// Programas devolve o cadastro como o site o mandou: quem desenha é a tela, e o
// gateway não tem opinião sobre os campos.
func (c *Client) Programas(ctx context.Context) (json.RawMessage, error) {
	return c.programas(ctx, http.MethodGet, "", nil)
}

// SalvarPrograma cria (id 0) ou altera. editadoPor é o e-mail da sessão.
func (c *Client) SalvarPrograma(ctx context.Context, id int, p Programa, editadoPor string) (json.RawMessage, error) {
	if editadoPor == "" {
		return nil, errors.New("editadoPor é obrigatório")
	}
	corpo := programaCorpo{Programa: p, EditadoPor: editadoPor}
	if id == 0 {
		return c.programas(ctx, http.MethodPost, "", corpo)
	}
	return c.programas(ctx, http.MethodPut, "/"+strconv.Itoa(id), corpo)
}

// DetectarProgramas pede ao site que leia o acervo e ligue aberturas e
// fechamentos pelo nome dos arquivos.
func (c *Client) DetectarProgramas(ctx context.Context, editadoPor string) (json.RawMessage, error) {
	if editadoPor == "" {
		return nil, errors.New("editadoPor é obrigatório")
	}
	return c.programas(ctx, http.MethodPost, "/detectar", map[string]string{"editadoPor": editadoPor})
}

func (c *Client) programas(ctx context.Context, metodo, sufixo string, corpo any) (json.RawMessage, error) {
	if !c.ligado() {
		return nil, ErrDesligado
	}
	var leitor io.Reader
	if corpo != nil {
		b, err := json.Marshal(corpo)
		if err != nil {
			return nil, err
		}
		leitor = bytes.NewReader(b)
	}
	// Detectar lê o acervo inteiro: não cabe nos 3 s do cliente da capa.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, metodo, c.baseURL+"/api/servico/programas"+sufixo, leitor)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Servico-Key", c.chave)

	resp, err := (&http.Client{Transport: c.http.Transport}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("site indisponível: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("site indisponível: %w", err)
	}

	switch resp.StatusCode {
	case http.StatusOK:
		if !json.Valid(b) {
			return nil, errors.New("o site devolveu uma resposta inesperada")
		}
		if metodo != http.MethodGet {
			// Salvar e detectar mudam o tipo das faixas.
			c.mu.Lock()
			clear(c.cache)
			c.mu.Unlock()
		}
		return b, nil
	case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict:
		var e struct {
			Erro string `json:"erro"`
		}
		if json.Unmarshal(b, &e) == nil && e.Erro != "" {
			return nil, &ErroSite{Status: resp.StatusCode, Mensagem: e.Erro}
		}
	}
	return nil, fmt.Errorf("site respondeu %d", resp.StatusCode)
}
