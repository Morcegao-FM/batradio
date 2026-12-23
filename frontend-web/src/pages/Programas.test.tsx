import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Programas from './Programas'

const cadastro = {
  programas: [{ id: 3, nome: 'Momento Blues', imagemUrl: null, ativo: true, aberturas: ['p/abre.mp3'], fechamentos: [], editadoPor: null, atualizadoEm: '' }],
  semPrograma: [{ arquivo: 'p/fecha.mp3', papel: 'fechamento' }],
  tipos: { musica: 4200 },
}
const pedidos: { rota: string; corpo: unknown }[] = []

beforeEach(() => {
  pedidos.length = 0
  vi.stubGlobal('fetch', async (rota: string, init?: RequestInit) => {
    if (init?.method) pedidos.push({ rota: `${init.method} ${rota}`, corpo: JSON.parse(String(init.body)) })
    return new Response(JSON.stringify(rota === '/api/programas' ? cadastro : {}))
  })
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

describe('Programas', () => {
  it('mostra o que falta e liga o arquivo solto ao programa', async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter>
          <Programas />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    fireEvent.click(await screen.findByRole('button', { name: 'Editar Momento Blues' }, { timeout: 5000 }))
    expect(screen.getByText('Não definido')).toBeTruthy()
    expect(screen.getByText('4.200')).toBeTruthy()

    const janela = within(screen.getByRole('dialog'))
    fireEvent.click(janela.getByRole('button', { name: '+ fecha.mp3' }))
    await act(async () => void fireEvent.click(janela.getByRole('button', { name: 'Salvar' })))

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(pedidos[0]).toEqual({
      rota: 'PUT /api/programas/3',
      corpo: { nome: 'Momento Blues', imagemUrl: '', ativo: true, aberturas: ['p/abre.mp3'], fechamentos: ['p/fecha.mp3'] },
    })
  })
})
