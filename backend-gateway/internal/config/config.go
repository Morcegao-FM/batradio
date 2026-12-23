// Package config carrega e valida a configuração do gateway a partir de
// variáveis de ambiente.
package config

import (
	"fmt"
	"strings"
)

type Config struct {
	Port               string
	NodeBackendURL     string
	NodeAPIKey         string
	GoogleClientID     string
	GoogleClientSecret string
	OAuthRedirectURL   string
	AllowedEmails      []string
	SessionSecret      []byte
	StreamURL          string
	DevMode            bool

	// CookieSecure marca o cookie de sessão como Secure. Padrão: ligado fora do
	// DEV_MODE. COOKIE_SECURE=true/false força explicitamente.
	CookieSecure bool

	// API do website, que serve o catálogo de faixas (capa, artista, ano).
	// Vazios deixam o enriquecimento desligado — o painel funciona sem ele.
	CatalogoURL   string
	CatalogoChave string

	// Porta interna que o website chama. Sem chave ela nem abre.
	ServicoPort  string
	ServicoChave string

	// Pastas de música liberadas para troca além das conhecidas pelo código.
	PastasMusica []string

	// Pasta do volume de músicas (a mesma que o MPD lê). Vazia desliga a tela
	// de arquivos.
	MusicasDir string
}

func Load(getenv func(string) string) (*Config, error) {
	c := &Config{
		Port:               getenv("PORT"),
		NodeBackendURL:     strings.TrimRight(getenv("NODE_BACKEND_URL"), "/"),
		NodeAPIKey:         getenv("NODE_API_KEY"),
		GoogleClientID:     getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: getenv("GOOGLE_CLIENT_SECRET"),
		OAuthRedirectURL:   getenv("OAUTH_REDIRECT_URL"),
		SessionSecret:      []byte(getenv("SESSION_SECRET")),
		StreamURL:          getenv("STREAM_URL"),
		MusicasDir:         getenv("MUSICAS_DIR"),
		CatalogoURL:        strings.TrimRight(getenv("CATALOGO_URL"), "/"),
		CatalogoChave:      getenv("CATALOGO_CHAVE"),
		ServicoPort:        getenv("SERVICO_PORT"),
		ServicoChave:       getenv("SERVICO_CHAVE"),
		DevMode:            strings.EqualFold(getenv("DEV_MODE"), "true"),
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	if c.ServicoPort == "" {
		c.ServicoPort = "8081"
	}
	if c.ServicoChave != "" {
		if len(c.ServicoChave) < 32 {
			return nil, fmt.Errorf("SERVICO_CHAVE deve ter pelo menos 32 caracteres")
		}
		if c.ServicoChave == c.CatalogoChave {
			return nil, fmt.Errorf("SERVICO_CHAVE deve ser diferente de CATALOGO_CHAVE")
		}
		if c.ServicoPort == c.Port {
			return nil, fmt.Errorf("SERVICO_PORT deve ser diferente de PORT: a porta pública vai para a internet")
		}
	}
	// "|" e não vírgula: há pasta com vírgula no nome ("01- 70, 80, 90 E 2000").
	for _, p := range strings.Split(getenv("PASTAS_MUSICA"), "|") {
		if p = strings.TrimSpace(p); p != "" {
			c.PastasMusica = append(c.PastasMusica, p)
		}
	}
	if c.NodeBackendURL == "" {
		return nil, fmt.Errorf("NODE_BACKEND_URL é obrigatório")
	}
	if c.NodeAPIKey == "" {
		return nil, fmt.Errorf("NODE_API_KEY é obrigatório")
	}
	if len(c.SessionSecret) < 32 {
		return nil, fmt.Errorf("SESSION_SECRET deve ter pelo menos 32 bytes")
	}
	for _, e := range strings.Split(getenv("ALLOWED_EMAILS"), ",") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e != "" {
			c.AllowedEmails = append(c.AllowedEmails, e)
		}
	}
	if len(c.AllowedEmails) == 0 {
		return nil, fmt.Errorf("ALLOWED_EMAILS deve conter pelo menos um e-mail")
	}
	if c.DevMode {
		// O login de desenvolvimento assina sessão como dev@localhost; precisa
		// estar na allowlist para passar no middleware.
		c.AllowedEmails = append(c.AllowedEmails, "dev@localhost")
	} else {
		if c.GoogleClientID == "" || c.GoogleClientSecret == "" || c.OAuthRedirectURL == "" {
			return nil, fmt.Errorf("GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET e OAUTH_REDIRECT_URL são obrigatórios fora do DEV_MODE")
		}
	}
	if c.DevMode && strings.HasPrefix(strings.ToLower(c.OAuthRedirectURL), "https://") {
		return nil, fmt.Errorf(
			"DEV_MODE=true com OAUTH_REDIRECT_URL https:// — isso subiria um painel " +
				"de rádio com login falso em produção; desligue DEV_MODE")
	}

	c.CookieSecure = !c.DevMode
	switch strings.ToLower(strings.TrimSpace(getenv("COOKIE_SECURE"))) {
	case "true":
		c.CookieSecure = true
	case "false":
		c.CookieSecure = false
	}

	return c, nil
}
