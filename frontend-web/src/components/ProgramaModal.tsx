import { useEffect, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { api, post, put } from '../lib/api'
import type { Song } from '../lib/types'
import { nomeBase, type Programa } from '../lib/programas'
import modal from './EditTrackModal.module.css'
import styles from './ProgramaModal.module.css'

function EscolherArquivos({
  rotulo,
  sugestoes,
  escolhidos,
  aoMudar,
}: {
  rotulo: string
  sugestoes: string[]
  escolhidos: string[]
  aoMudar: (arquivos: string[]) => void
}) {
  const [busca, setBusca] = useState('')
  const [termo, setTermo] = useState('')
  useEffect(() => {
    const t = setTimeout(() => setTermo(busca.trim()), 300)
    return () => clearTimeout(t)
  }, [busca])

  const { data, error } = useQuery({
    queryKey: ['programa-busca', termo],
    queryFn: () => api<{ items: Song[] }>(`/api/library?${new URLSearchParams({ q: termo, limit: '20' })}`),
    enabled: termo.length >= 2,
  })
  const opcoes = (termo.length >= 2 ? (data?.items ?? []).map((s) => s.file) : sugestoes).filter(
    (a) => !escolhidos.includes(a),
  )

  return (
    <fieldset className={styles.arquivos}>
      <legend>{rotulo}</legend>
      {escolhidos.map((a) => (
        <div key={a} className={styles.escolhido} title={a}>
          <span>{nomeBase(a)}</span>
          <button type="button" aria-label={`Tirar ${nomeBase(a)}`} onClick={() => aoMudar(escolhidos.filter((x) => x !== a))}>
            ✕
          </button>
        </div>
      ))}
      <input
        value={busca}
        onChange={(e) => setBusca(e.target.value)}
        placeholder="Buscar no acervo"
        aria-label={`Buscar arquivo: ${rotulo}`}
      />
      {error && <p className={modal.error}>A busca falhou: {(error as Error).message}</p>}
      {opcoes.length > 0 && (
        <ul className={styles.opcoes}>
          {opcoes.map((a) => (
            <li key={a}>
              <button type="button" title={a} onClick={() => aoMudar([...escolhidos, a])}>
                + {nomeBase(a)}
              </button>
            </li>
          ))}
        </ul>
      )}
      {termo.length >= 2 && data && opcoes.length === 0 && <p className={modal.subtitle}>Nada encontrado.</p>}
    </fieldset>
  )
}

export default function ProgramaModal({
  programa,
  aberturasSoltas,
  fechamentosSoltos,
  aoFechar,
  aoSalvar,
}: {
  programa: Programa | null
  aberturasSoltas: string[]
  fechamentosSoltos: string[]
  aoFechar: () => void
  aoSalvar: () => void
}) {
  const [nome, setNome] = useState(programa?.nome ?? '')
  const [imagemUrl, setImagemUrl] = useState(programa?.imagemUrl ?? '')
  const [ativo, setAtivo] = useState(programa?.ativo ?? true)
  const [aberturas, setAberturas] = useState(programa?.aberturas ?? [])
  const [fechamentos, setFechamentos] = useState(programa?.fechamentos ?? [])

  const salvar = useMutation({
    mutationFn: () => {
      const corpo = { nome, imagemUrl, ativo, aberturas, fechamentos }
      return programa ? put(`/api/programas/${programa.id}`, corpo) : post('/api/programas', corpo)
    },
    onSuccess: aoSalvar,
  })

  return (
    <div className={modal.backdrop}>
      <form
        className={modal.dialog}
        role="dialog"
        aria-label={programa ? `Editar ${programa.nome}` : 'Novo programa'}
        onSubmit={(e) => {
          e.preventDefault()
          salvar.mutate()
        }}
      >
        <h2 className={modal.title}>{programa ? 'Editar programa' : 'Novo programa'}</h2>
        <div className={modal.fields}>
          <label className={modal.field}>
            <span>Nome</span>
            <input value={nome} onChange={(e) => setNome(e.target.value)} maxLength={120} required />
          </label>
          <label className={modal.field}>
            <span>Imagem</span>
            <input value={imagemUrl} onChange={(e) => setImagemUrl(e.target.value)} maxLength={500} placeholder="https://..." />
          </label>
          <EscolherArquivos rotulo="O que abre" sugestoes={aberturasSoltas} escolhidos={aberturas} aoMudar={setAberturas} />
          <EscolherArquivos rotulo="O que fecha" sugestoes={fechamentosSoltos} escolhidos={fechamentos} aoMudar={setFechamentos} />
          <label className={styles.ativo}>
            <input type="checkbox" checked={ativo} onChange={(e) => setAtivo(e.target.checked)} />
            Programa no ar
          </label>
        </div>
        {salvar.isError && (
          <p className={modal.error} role="alert">
            {(salvar.error as Error).message}
          </p>
        )}
        <div className={modal.actions}>
          <button type="button" className={modal.secondary} onClick={aoFechar}>
            Cancelar
          </button>
          <button type="submit" className={modal.primary} disabled={salvar.isPending || !nome.trim()}>
            {salvar.isPending ? 'Salvando…' : 'Salvar'}
          </button>
        </div>
      </form>
    </div>
  )
}
