import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import Layout from '../components/Layout'
import Gravador from '../components/Gravador'
import ListState from '../components/ListState'
import { api } from '../lib/api'
import { eAudio, enviarArquivo, FORMATOS, formatBytes, pastaDoEnvio, urlDeDownload, type Listagem } from '../lib/arquivos'
import { formatDate } from '../lib/format'
import styles from './Arquivos.module.css'

const PASTA_GRAVACOES = 'Gravações'

type Falha = { nome: string; motivo: string }
type Lote = { total: number; feitos: number; atual: string; fracao: number; falhas: Falha[]; ignorados: number; fim: boolean }

export default function Arquivos() {
  const queryClient = useQueryClient()
  // Na URL para o Voltar do navegador subir de pasta.
  const [params, setParams] = useSearchParams()
  const pasta = params.get('pasta') ?? ''
  const { data, error, isFetching } = useQuery({
    queryKey: ['arquivos', pasta],
    queryFn: () => api<Listagem>(`/api/arquivos?pasta=${encodeURIComponent(pasta)}`),
  })

  const [lote, setLote] = useState<Lote | null>(null)
  const [arrastando, setArrastando] = useState(false)
  const cancelar = useRef<AbortController | null>(null)
  const inputPasta = useRef<HTMLInputElement>(null)

  // React não conhece o atributo webkitdirectory.
  useEffect(() => inputPasta.current?.setAttribute('webkitdirectory', ''), [])
  useEffect(() => () => cancelar.current?.abort(), [])

  const enviando = lote !== null && !lote.fim
  const abrir = (p: string) => setParams(p ? { pasta: p } : {})
  const atualizar = () => void queryClient.invalidateQueries({ queryKey: ['arquivos'] })

  // Um por vez: o servidor converte na chegada, e dezenas de ffmpeg juntos
  // disputariam CPU com a transmissão.
  const enviar = async (lista: FileList | null) => {
    if (enviando || !lista?.length) return
    const todos = Array.from(lista)
    const audios = todos.filter((a) => eAudio(a.name))
    const controle = new AbortController()
    cancelar.current = controle
    const falhas: Falha[] = []
    const estado = (feitos: number, atual: string, fracao: number, fim = false) =>
      setLote({ total: audios.length, feitos, atual, fracao, falhas: [...falhas], ignorados: todos.length - audios.length, fim })

    let feitos = 0
    for (const a of audios) {
      estado(feitos, a.name, 0)
      try {
        await enviarArquivo(pastaDoEnvio(pasta, a), a.name, a, (f) => estado(feitos, a.name, f), controle.signal)
        feitos++
      } catch (e) {
        if (controle.signal.aborted) break
        falhas.push({ nome: a.webkitRelativePath || a.name, motivo: (e as Error).message })
      }
    }
    estado(feitos, '', 0, true)
    atualizar()
  }

  const partes = pasta ? pasta.split('/') : []
  const vazia = data && data.pastas.length === 0 && data.arquivos.length === 0

  return (
    <Layout title="Arquivos e Gravador" subtitle="Acervo da rádio">
      <div className={styles.stack}>
        <Gravador pasta={pasta || PASTA_GRAVACOES} aoSalvar={atualizar} />

        <section
          className={`${styles.card} ${arrastando ? styles.arrastando : ''}`}
          onDragOver={(e) => {
            e.preventDefault()
            setArrastando(true)
          }}
          onDragLeave={() => setArrastando(false)}
          onDrop={(e) => {
            e.preventDefault()
            setArrastando(false)
            void enviar(e.dataTransfer.files)
          }}
        >
          <header className={styles.topo}>
            <nav className={styles.trilha} aria-label="Pasta atual">
              <button type="button" onClick={() => abrir('')} disabled={!pasta}>
                Músicas
              </button>
              {partes.map((p, i) => (
                <span key={i}>
                  {' / '}
                  <button type="button" onClick={() => abrir(partes.slice(0, i + 1).join('/'))} disabled={i === partes.length - 1}>
                    {p}
                  </button>
                </span>
              ))}
            </nav>
            <div className={styles.acoes}>
              <label className={`${styles.botao} ${enviando ? styles.inativo : ''}`}>
                Enviar arquivos
                <input
                  type="file"
                  multiple
                  accept={FORMATOS.join(',')}
                  disabled={enviando}
                  onChange={(e) => {
                    void enviar(e.target.files)
                    e.target.value = ''
                  }}
                />
              </label>
              <label className={`${styles.botao} ${enviando ? styles.inativo : ''}`}>
                Enviar pasta
                <input
                  ref={inputPasta}
                  type="file"
                  multiple
                  disabled={enviando}
                  onChange={(e) => {
                    void enviar(e.target.files)
                    e.target.value = ''
                  }}
                />
              </label>
            </div>
          </header>

          {lote && (
            <div className={styles.lote} role="status">
              {lote.fim ? (
                <p>
                  {lote.feitos} de {lote.total} enviados.
                  {lote.ignorados > 0 && ` ${lote.ignorados} ignorados por não serem áudio.`}
                  {lote.feitos > 0 && ' Eles aparecem no acervo em alguns segundos.'}
                </p>
              ) : (
                <>
                  <p>
                    Enviando {lote.feitos + lote.falhas.length + 1} de {lote.total}: {lote.atual}
                    {lote.fracao === 1 && ' (processando)'}
                  </p>
                  <progress value={lote.fracao} max={1} />
                  <button type="button" className={styles.botao} onClick={() => cancelar.current?.abort()}>
                    Cancelar envio
                  </button>
                </>
              )}
              {lote.falhas.length > 0 && (
                <ul className={styles.falhas}>
                  {lote.falhas.map((f) => (
                    <li key={f.nome}>
                      <strong>{f.nome}</strong>: {f.motivo}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}

          {!data || vazia ? (
            <ListState error={error} isFetching={isFetching} emptyMessage="Pasta vazia. Arraste arquivos para cá ou use os botões acima." />
          ) : (
            <ul className={styles.lista}>
              {data.pastas.map((p) => (
                <li key={p.caminho}>
                  <button type="button" className={styles.pasta} onClick={() => abrir(p.caminho)}>
                    <span aria-hidden>▸</span> {p.nome}
                  </button>
                </li>
              ))}
              {data.arquivos.map((a) => (
                <li key={a.caminho}>
                  <span className={styles.nome}>{a.nome}</span>
                  <span className={styles.meta}>
                    {formatBytes(a.bytes)} · {formatDate(a.modificadoEm)}
                  </span>
                  <a className={styles.baixar} href={urlDeDownload(a.caminho)} aria-label={`Baixar ${a.nome}`} download>
                    Baixar
                  </a>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </Layout>
  )
}
