import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import Layout from '../components/Layout'
import ListState from '../components/ListState'
import ProgramaModal from '../components/ProgramaModal'
import { api, post } from '../lib/api'
import { nomeBase, ROTULO_TIPO, type Cadastro, type Deteccao, type Programa } from '../lib/programas'
import styles from './Programas.module.css'

function Arquivos({ rotulo, arquivos }: { rotulo: string; arquivos: string[] }) {
  return (
    <div>
      <dt>{rotulo}</dt>
      {arquivos.length === 0 ? (
        <dd className={styles.falta}>Não definido</dd>
      ) : (
        arquivos.map((a) => (
          <dd key={a} title={a}>
            {nomeBase(a)}
          </dd>
        ))
      )}
    </div>
  )
}

export default function Programas() {
  const queryClient = useQueryClient()
  const { data, error, isFetching } = useQuery({
    queryKey: ['programas'],
    queryFn: () => api<Cadastro>('/api/programas'),
  })
  // null = fechado; 'novo' = criando.
  const [aberto, setAberto] = useState<Programa | 'novo' | null>(null)
  const atualizar = () => queryClient.invalidateQueries({ queryKey: ['programas'] })
  const detectar = useMutation({
    mutationFn: () => post<Deteccao>('/api/programas/detectar'),
    onSuccess: atualizar,
  })

  const soltos = (papel: string) => (data?.semPrograma ?? []).filter((s) => s.papel === papel).map((s) => s.arquivo)

  return (
    <Layout title="Programas" subtitle="O que abre e o que fecha cada um">
      <div className={styles.stack}>
        <div className={styles.topo}>
          <button type="button" className={styles.primario} onClick={() => detectar.mutate()} disabled={detectar.isPending}>
            {detectar.isPending ? 'Lendo o acervo…' : 'Detectar pelo nome dos arquivos'}
          </button>
          <button type="button" className={styles.secundario} onClick={() => setAberto('novo')}>
            Novo programa
          </button>
        </div>
        {detectar.isSuccess && (
          <p role="status">
            {detectar.data.ligados} arquivos ligados a programas, {detectar.data.reclassificadas} faixas com tipo corrigido e{' '}
            {detectar.data.faixasNovas} faixas novas no catálogo.
          </p>
        )}
        {detectar.isError && (
          <p role="alert" className={styles.erro}>
            {(detectar.error as Error).message}
          </p>
        )}

        {!data ? (
          <ListState error={error} isFetching={isFetching} emptyMessage="Nenhum programa cadastrado." />
        ) : (
          <>
            <ul className={styles.tipos} aria-label="Faixas no catálogo por tipo">
              {ROTULO_TIPO.map(([tipo, rotulo]) => (
                <li key={tipo}>
                  <strong>{(data.tipos[tipo] ?? 0).toLocaleString('pt-BR')}</strong> {rotulo}
                </li>
              ))}
            </ul>

            <div className={styles.grid}>
              {data.programas.map((p) => (
                <article key={p.id} className={`${styles.card} ${p.ativo ? '' : styles.inativo}`}>
                  <h2>{p.nome}</h2>
                  {!p.ativo && <span className={styles.falta}>Fora do ar</span>}
                  <dl>
                    <Arquivos rotulo="Abre" arquivos={p.aberturas} />
                    <Arquivos rotulo="Fecha" arquivos={p.fechamentos} />
                  </dl>
                  <button type="button" className={styles.secundario} onClick={() => setAberto(p)} aria-label={`Editar ${p.nome}`}>
                    Editar
                  </button>
                </article>
              ))}
            </div>

            {data.semPrograma.length > 0 && (
              <section className={styles.card}>
                <h2>Sem programa</h2>
                <p>Pelo nome, estes arquivos abrem ou fecham um programa que não está no cadastro.</p>
                <ul className={styles.soltos}>
                  {data.semPrograma.map((s) => (
                    <li key={s.arquivo}>
                      {s.arquivo} <span className={styles.falta}>({s.papel})</span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </>
        )}
      </div>

      {aberto && (
        <ProgramaModal
          programa={aberto === 'novo' ? null : aberto}
          aberturasSoltas={soltos('abertura')}
          fechamentosSoltos={soltos('fechamento')}
          aoFechar={() => setAberto(null)}
          aoSalvar={() => {
            setAberto(null)
            void atualizar()
          }}
        />
      )}
    </Layout>
  )
}
