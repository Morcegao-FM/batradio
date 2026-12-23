import { useCallback, useEffect, useRef, useState } from 'react'
import { enviarArquivo, nomeDaGravacao } from '../lib/arquivos'
import { formatDuration } from '../lib/format'
import styles from './Gravador.module.css'

type Pendente = { blob: Blob; nome: string; pasta: string; url: string }

// Mesa de som e gravador externo chegam como entrada de áudio. Os filtros do
// navegador são feitos para chamada de voz e estragam música.
const SEM_FILTRO = { echoCancellation: false, noiseSuppression: false, autoGainControl: false }

const MIMES = ['audio/webm;codecs=opus', 'audio/mp4', 'audio/ogg;codecs=opus']

function mensagemDoMicrofone(e: unknown): string {
  const nome = e instanceof DOMException ? e.name : ''
  if (nome === 'NotAllowedError') return 'O navegador bloqueou o microfone. Libere o acesso no cadeado da barra de endereço.'
  if (nome === 'NotFoundError' || nome === 'OverconstrainedError') return 'Entrada de áudio não encontrada. Confira se o aparelho está conectado.'
  if (nome === 'NotReadableError') return 'Outro programa está usando essa entrada de áudio.'
  return 'Não deu para começar a gravar.'
}

export default function Gravador({ pasta, aoSalvar }: { pasta: string; aoSalvar: (caminho: string) => void }) {
  const [entradas, setEntradas] = useState<MediaDeviceInfo[]>([])
  const [entrada, setEntrada] = useState('')
  const [titulo, setTitulo] = useState('')
  const [situacao, setSituacao] = useState<'parado' | 'abrindo' | 'gravando' | 'salvando'>('parado')
  const [segundos, setSegundos] = useState(0)
  const [nivel, setNivel] = useState(0)
  const [progresso, setProgresso] = useState(0)
  const [erro, setErro] = useState('')
  const [salvo, setSalvo] = useState('')
  const [pendente, setPendente] = useState<Pendente | null>(null)

  const gravador = useRef<MediaRecorder | null>(null)
  const montado = useRef(true)
  const suportado = typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia

  const listarEntradas = useCallback(async () => {
    if (!navigator.mediaDevices?.enumerateDevices) return
    const todas = await navigator.mediaDevices.enumerateDevices()
    if (montado.current) setEntradas(todas.filter((d) => d.kind === 'audioinput' && d.deviceId))
  }, [])

  useEffect(() => {
    montado.current = true
    void listarEntradas()
    navigator.mediaDevices?.addEventListener?.('devicechange', listarEntradas)
    return () => {
      montado.current = false
      navigator.mediaDevices?.removeEventListener?.('devicechange', listarEntradas)
      // Sair da tela encerra a gravação, e o encerramento salva.
      if (gravador.current?.state === 'recording') gravador.current.stop()
    }
  }, [listarEntradas])

  useEffect(() => {
    if (situacao !== 'gravando') return
    const inicio = Date.now()
    const t = setInterval(() => setSegundos((Date.now() - inicio) / 1000), 250)
    return () => clearInterval(t)
  }, [situacao])

  const emRisco = situacao !== 'parado' || pendente !== null
  useEffect(() => {
    if (!emRisco) return
    const avisar = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', avisar)
    return () => window.removeEventListener('beforeunload', avisar)
  }, [emRisco])

  const salvar = async (p: Pendente) => {
    setSituacao('salvando')
    setErro('')
    setProgresso(0)
    try {
      const { caminho } = await enviarArquivo(p.pasta, p.nome, p.blob, setProgresso)
      URL.revokeObjectURL(p.url)
      setPendente(null)
      setSalvo(caminho)
      setTitulo('')
      aoSalvar(caminho)
    } catch (e) {
      setPendente(p)
      setErro(`A gravação não foi salva: ${(e as Error).message}`)
    } finally {
      setSituacao('parado')
    }
  }

  const gravar = async () => {
    setErro('')
    setSalvo('')
    setSegundos(0)
    setSituacao('abrindo')
    let fluxo: MediaStream | undefined
    let audio: AudioContext | undefined
    try {
      fluxo = await navigator.mediaDevices.getUserMedia({
        audio: { ...SEM_FILTRO, ...(entrada ? { deviceId: { exact: entrada } } : {}) },
      })
      const fluxoAberto = fluxo
      const soltar = () => {
        fluxoAberto.getTracks().forEach((t) => t.stop())
        void audio?.close()
      }
      if (!montado.current) {
        soltar()
        return
      }
      // Só depois da permissão o navegador revela o nome das entradas.
      void listarEntradas()

      const mimeType = MIMES.find((m) => MediaRecorder.isTypeSupported(m))
      const rec = new MediaRecorder(fluxo, { mimeType, audioBitsPerSecond: 256_000 })
      const partes: Blob[] = []
      const nome = nomeDaGravacao(titulo, new Date(), rec.mimeType || mimeType || '')
      rec.ondataavailable = (e) => {
        if (e.data.size > 0) partes.push(e.data)
      }
      rec.onstop = () => {
        soltar()
        setNivel(0)
        const blob = new Blob(partes, { type: rec.mimeType })
        if (blob.size === 0) {
          setSituacao('parado')
          setErro('Nada foi gravado: a entrada não mandou áudio.')
          return
        }
        void salvar({ blob, nome, pasta, url: URL.createObjectURL(blob) })
      }

      // Medidor: gravar uma hora de silêncio por cabo solto é o erro clássico.
      audio = new AudioContext()
      const medidor = audio.createAnalyser()
      audio.createMediaStreamSource(fluxo).connect(medidor)
      const amostras = new Float32Array(medidor.fftSize)
      const medir = () => {
        if (rec.state !== 'recording') return
        medidor.getFloatTimeDomainData(amostras)
        setNivel(Math.min(1, amostras.reduce((m, a) => Math.max(m, Math.abs(a)), 0)))
        setTimeout(medir, 100)
      }

      gravador.current = rec
      rec.start(1000)
      medir()
      setSituacao('gravando')
    } catch (e) {
      fluxo?.getTracks().forEach((t) => t.stop())
      void audio?.close()
      setSituacao('parado')
      setErro(mensagemDoMicrofone(e))
    }
  }

  const descartar = () => {
    if (pendente) URL.revokeObjectURL(pendente.url)
    setPendente(null)
    setErro('')
  }

  if (!suportado) {
    return (
      <section className={styles.card}>
        <h2 className={styles.titulo}>Gravar</h2>
        <p className={styles.dica}>
          Este navegador só libera o microfone em endereço seguro (HTTPS) ou em localhost.
        </p>
      </section>
    )
  }

  const gravando = situacao === 'gravando'
  return (
    <section className={styles.card}>
      <h2 className={styles.titulo}>Gravar</h2>
      <div className={styles.campos}>
        <label className={styles.campo}>
          <span>Entrada de áudio</span>
          <select value={entrada} onChange={(e) => setEntrada(e.target.value)} disabled={situacao !== 'parado'}>
            <option value="">Padrão do computador</option>
            {entradas
              .filter((d) => d.deviceId !== 'default')
              .map((d, i) => (
                <option key={d.deviceId} value={d.deviceId}>
                  {d.label || `Entrada ${i + 1}`}
                </option>
              ))}
          </select>
        </label>
        <label className={styles.campo}>
          <span>Nome</span>
          <input
            value={titulo}
            onChange={(e) => setTitulo(e.target.value)}
            maxLength={100}
            placeholder="Gravação"
            disabled={situacao !== 'parado'}
          />
        </label>
      </div>

      <div className={styles.linha}>
        {gravando ? (
          <button type="button" className={styles.parar} onClick={() => gravador.current?.stop()}>
            ■ Parar e salvar
          </button>
        ) : (
          <button
            type="button"
            className={styles.gravar}
            onClick={() => void gravar()}
            disabled={situacao !== 'parado' || pendente !== null}
          >
            {situacao === 'abrindo' ? 'Abrindo…' : situacao === 'salvando' ? `Salvando… ${Math.round(progresso * 100)}%` : '● Gravar'}
          </button>
        )}
        {gravando && (
          <>
            <span className={styles.tempo} role="timer">
              {formatDuration(segundos)}
            </span>
            <meter className={styles.nivel} min={0} max={1} low={0.02} high={0.95} optimum={0.5} value={nivel} aria-label="Nível do áudio" />
          </>
        )}
      </div>

      <p className={styles.dica}>
        Ao parar, a gravação vira MP3 e é salva em <strong>{pasta}</strong>.
      </p>
      {salvo && (
        <p className={styles.ok} role="status">
          Salva em {salvo}
        </p>
      )}
      {erro && (
        <p className={styles.erro} role="alert">
          {erro}
        </p>
      )}
      {pendente && situacao === 'parado' && (
        <div className={styles.pendente}>
          <audio controls src={pendente.url} />
          <div className={styles.linha}>
            <button type="button" className={styles.gravar} onClick={() => void salvar(pendente)}>
              Tentar de novo
            </button>
            <a className={styles.secundario} href={pendente.url} download={pendente.nome}>
              Baixar no computador
            </a>
            <button type="button" className={styles.secundario} onClick={descartar}>
              Descartar
            </button>
          </div>
        </div>
      )}
    </section>
  )
}
