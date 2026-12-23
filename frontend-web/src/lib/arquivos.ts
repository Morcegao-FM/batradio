import { ApiError } from './api'

export type Pasta = { nome: string; caminho: string }
export type Arquivo = { nome: string; caminho: string; bytes: number; modificadoEm: string }
export type Listagem = { pasta: string; pastas: Pasta[]; arquivos: Arquivo[] }

export const FORMATOS = ['.mp3', '.wav', '.webm', '.ogg', '.m4a', '.mp4', '.aac', '.flac']

export function eAudio(nome: string): boolean {
  const n = nome.toLowerCase()
  return !n.startsWith('.') && FORMATOS.some((f) => n.endsWith(f))
}

// Envio de pasta traz webkitRelativePath ("Disco/Lado A/01.mp3"): as subpastas
// são recriadas dentro da pasta aberta.
export function pastaDoEnvio(atual: string, arquivo: File): string {
  const partes = (arquivo.webkitRelativePath || '').split('/').slice(0, -1)
  return [atual, ...partes].filter(Boolean).join('/')
}

// Segundos no nome: o servidor não sobrescreve, e duas vinhetas gravadas no
// mesmo minuto bateriam uma na outra.
export function nomeDaGravacao(titulo: string, quando: Date, mime: string): string {
  const d = (n: number) => String(n).padStart(2, '0')
  const data = `${quando.getFullYear()}-${d(quando.getMonth() + 1)}-${d(quando.getDate())}`
  const hora = `${d(quando.getHours())}h${d(quando.getMinutes())}m${d(quando.getSeconds())}`
  // eslint-disable-next-line no-control-regex
  const limpo = titulo.replace(/[/\\\u0000-\u001f]/g, ' ').replace(/^[.\s]+/, '').trim().slice(0, 100)
  const ext = mime.includes('mp4') ? '.m4a' : mime.includes('ogg') ? '.ogg' : '.webm'
  return `${limpo || 'Gravação'} ${data} ${hora}${ext}`
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`
  const mb = bytes / (1024 * 1024)
  if (mb < 1024) return `${mb.toLocaleString('pt-BR', { maximumFractionDigits: 1 })} MB`
  return `${(mb / 1024).toLocaleString('pt-BR', { maximumFractionDigits: 1 })} GB`
}

export const urlDeDownload = (caminho: string) =>
  `/api/arquivos/baixar?caminho=${encodeURIComponent(caminho)}`

// XHR, e não fetch: fetch não informa o progresso do envio.
export function enviarArquivo(
  pasta: string,
  nome: string,
  conteudo: Blob,
  aoProgredir?: (fracao: number) => void,
  sinal?: AbortSignal,
): Promise<{ caminho: string }> {
  return new Promise((resolve, reject) => {
    if (sinal?.aborted) {
      reject(new ApiError(0, 'cancelado', 'Envio cancelado.'))
      return
    }
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `/api/arquivos?${new URLSearchParams({ pasta, nome })}`)
    xhr.setRequestHeader('Content-Type', 'application/octet-stream')
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && e.total > 0) aoProgredir?.(e.loaded / e.total)
    }
    xhr.onload = () => {
      let corpo: { caminho?: string; error?: { code?: string; message?: string } } = {}
      try {
        corpo = JSON.parse(xhr.responseText)
      } catch {
        // resposta que não é JSON (proxy no caminho): vale o status
      }
      if (xhr.status === 201 && corpo.caminho) {
        resolve({ caminho: corpo.caminho })
        return
      }
      // Sem redirecionar no 401: sair da página perderia a gravação não salva.
      const padrao =
        xhr.status === 401 ? 'Sua sessão expirou. Entre de novo em outra aba.' : `HTTP ${xhr.status}`
      reject(new ApiError(xhr.status, corpo.error?.code ?? 'unknown', xhr.status === 401 ? padrao : (corpo.error?.message ?? padrao)))
    }
    xhr.onerror = () => reject(new ApiError(0, 'rede', 'A conexão caiu durante o envio.'))
    xhr.onabort = () => reject(new ApiError(0, 'cancelado', 'Envio cancelado.'))
    sinal?.addEventListener('abort', () => xhr.abort(), { once: true })
    xhr.send(conteudo)
  })
}
