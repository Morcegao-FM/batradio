import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Gravador from './Gravador'
import { enviarArquivo } from '../lib/arquivos'

vi.mock('../lib/arquivos', async (original) => ({
  ...(await original<typeof import('../lib/arquivos')>()),
  enviarArquivo: vi.fn(),
}))

class GravadorFake {
  static isTypeSupported = () => true
  state = 'inactive'
  mimeType = 'audio/webm'
  ondataavailable: ((e: { data: Blob }) => void) | null = null
  onstop: (() => void) | null = null
  start() {
    this.state = 'recording'
  }
  stop() {
    this.state = 'inactive'
    this.ondataavailable?.({ data: new Blob(['som']) })
    this.onstop?.()
  }
}

class AudioFake {
  createAnalyser = () => ({ fftSize: 4, getFloatTimeDomainData: () => {} })
  createMediaStreamSource = () => ({ connect: () => {} })
  close = async () => {}
}

const pararFaixa = vi.fn()
const getUserMedia = vi.fn()

beforeEach(() => {
  vi.stubGlobal('MediaRecorder', GravadorFake)
  vi.stubGlobal('AudioContext', AudioFake)
  URL.createObjectURL = () => 'blob:x'
  URL.revokeObjectURL = () => {}
  getUserMedia.mockResolvedValue({ getTracks: () => [{ stop: pararFaixa }] })
  Object.defineProperty(navigator, 'mediaDevices', {
    configurable: true,
    value: { getUserMedia, enumerateDevices: async () => [] },
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

const clicar = (nome: RegExp) => act(async () => void fireEvent.click(screen.getByRole('button', { name: nome })))

describe('Gravador', () => {
  it('parar salva sozinho na pasta indicada e solta o microfone', async () => {
    vi.mocked(enviarArquivo).mockResolvedValue({ caminho: 'Gravações/a.mp3' })
    const aoSalvar = vi.fn()
    render(<Gravador pasta="Gravações" aoSalvar={aoSalvar} />)
    await clicar(/gravar/i)
    await clicar(/parar e salvar/i)

    expect(vi.mocked(enviarArquivo).mock.calls[0][0]).toBe('Gravações')
    expect(aoSalvar).toHaveBeenCalledWith('Gravações/a.mp3')
    expect(pararFaixa).toHaveBeenCalled()
    expect(getUserMedia.mock.calls[0][0].audio.noiseSuppression).toBe(false)
  })

  it('falha no envio não perde a gravação', async () => {
    vi.mocked(enviarArquivo).mockRejectedValueOnce(new Error('caiu')).mockResolvedValueOnce({ caminho: 'a.mp3' })
    render(<Gravador pasta="Gravações" aoSalvar={() => {}} />)
    await clicar(/gravar/i)
    await clicar(/parar e salvar/i)
    expect(screen.getByRole('alert').textContent).toMatch(/caiu/)
    expect(screen.getByRole('link', { name: /baixar no computador/i })).toBeTruthy()

    await clicar(/tentar de novo/i)
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.getByRole('status').textContent).toMatch(/a\.mp3/)
  })

  it('sair da tela no meio da gravação também salva', async () => {
    vi.mocked(enviarArquivo).mockResolvedValue({ caminho: 'a.mp3' })
    const { unmount } = render(<Gravador pasta="Gravações" aoSalvar={() => {}} />)
    await clicar(/gravar/i)
    await act(async () => unmount())
    expect(enviarArquivo).toHaveBeenCalledOnce()
  })
})
