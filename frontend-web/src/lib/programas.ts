export type Papel = 'abertura' | 'fechamento'

export type Programa = {
  id: number
  nome: string
  imagemUrl: string | null
  ativo: boolean
  aberturas: string[]
  fechamentos: string[]
  editadoPor: string | null
  atualizadoEm: string
}

export type Cadastro = {
  programas: Programa[]
  semPrograma: { arquivo: string; papel: Papel }[]
  tipos: Record<string, number>
}

export type Deteccao = { faixasNovas: number; reclassificadas: number; ligados: number; semPrograma: number }

export const ROTULO_TIPO: [string, string][] = [
  ['musica', 'Músicas'],
  ['vinheta', 'Vinhetas'],
  ['campanha', 'Campanhas'],
  ['abertura', 'Aberturas'],
  ['fechamento', 'Fechamentos'],
  ['bg', 'BGs'],
]

export const nomeBase = (arquivo: string) => arquivo.slice(arquivo.lastIndexOf('/') + 1)
