package httpapi

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"time"

	"github.com/Morcegao-FM/batradio/backend-gateway/internal/arquivos"
	"github.com/Morcegao-FM/batradio/backend-gateway/internal/auth"
)

// UsarVolume liga a tela de arquivos. Sem volume, as rotas respondem 503.
func (s *Server) UsarVolume(v *arquivos.Volume) { s.volume = v }

func (s *Server) comVolume(h func(http.ResponseWriter, *http.Request, *arquivos.Volume)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.volume == nil {
			writeErr(w, http.StatusServiceUnavailable, "volume_indisponivel", "O volume de músicas não está configurado neste gateway.")
			return
		}
		h(w, r, s.volume)
	}
}

func writeArquivoErr(w http.ResponseWriter, err error) {
	var grande *http.MaxBytesError
	switch {
	case errors.As(err, &grande):
		writeErr(w, http.StatusRequestEntityTooLarge, "arquivo_grande", "O arquivo passa do limite de 1,5 GB.")
	case errors.Is(err, arquivos.ErrExiste):
		writeErr(w, http.StatusConflict, "arquivo_existe", "Já existe um arquivo com esse nome nesta pasta.")
	case errors.Is(err, arquivos.ErrInvalido):
		writeErr(w, http.StatusBadRequest, "caminho_invalido", "Nome ou pasta inválidos.")
	case errors.Is(err, arquivos.ErrFormato):
		writeErr(w, http.StatusUnsupportedMediaType, "formato", "Formato não aceito. Envie MP3, WAV, M4A, OGG, FLAC, AAC ou WebM.")
	case errors.Is(err, arquivos.ErrNaoEAudio):
		writeErr(w, http.StatusUnprocessableEntity, "nao_e_audio", "O arquivo não contém áudio que a rádio consiga tocar.")
	case errors.Is(err, fs.ErrNotExist):
		writeErr(w, http.StatusNotFound, "nao_encontrado", "Arquivo ou pasta não encontrados.")
	default:
		// O detalhe tem caminho do servidor: fica no log.
		log.Printf("arquivos: %v", err)
		writeErr(w, http.StatusInternalServerError, "internal", "Não foi possível acessar o arquivo.")
	}
}

func (s *Server) handleListarArquivos(w http.ResponseWriter, r *http.Request, v *arquivos.Volume) {
	l, err := v.Listar(r.URL.Query().Get("pasta"))
	if err != nil {
		writeArquivoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleBaixarArquivo(w http.ResponseWriter, r *http.Request, v *arquivos.Volume) {
	f, info, err := v.AbrirArquivo(r.URL.Query().Get("caminho"))
	if err != nil {
		writeArquivoErr(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// handleEnviarArquivo recebe o áudio cru no corpo, um arquivo por request: não
// passa pela memória, e o navegador mostra o progresso de cada um.
func (s *Server) handleEnviarArquivo(w http.ResponseWriter, r *http.Request, v *arquivos.Volume) {
	q := r.URL.Query()
	caminho, err := v.Salvar(r.Context(), q.Get("pasta"), q.Get("nome"), http.MaxBytesReader(w, r.Body, arquivos.MaxBytes))
	if err != nil {
		writeArquivoErr(w, err)
		return
	}
	// A linha da auditoria comum só tem a rota; aqui importa qual arquivo entrou.
	log.Printf("auditoria: %s enviou %q", auth.EmailFromContext(r.Context()), caminho)
	s.reindexarEmBreve()
	writeJSON(w, http.StatusCreated, map[string]string{"caminho": caminho})
}

// reindexarEmBreve atualiza o acervo depois que os envios param. Um lote de
// centenas de arquivos vira uma varredura só, e dá tempo de o MPD (auto_update)
// enxergar os novos.
func (s *Server) reindexarEmBreve() {
	s.reindexMu.Lock()
	defer s.reindexMu.Unlock()
	if s.reindex != nil {
		s.reindex.Stop()
	}
	s.reindex = time.AfterFunc(15*time.Second, func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		musicas, err := s.node.GetFiles(ctx, true)
		if err != nil {
			log.Printf("arquivos: acervo não atualizado depois do envio: %v", err)
			return
		}
		s.lib.Set(musicas, s.now())
	})
}
