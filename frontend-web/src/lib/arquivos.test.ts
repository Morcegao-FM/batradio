import { describe, expect, it } from 'vitest'
import { eAudio, formatBytes, nomeDaGravacao, pastaDoEnvio, urlDeDownload } from './arquivos'

const arquivo = (relativo: string) => ({ webkitRelativePath: relativo }) as File

describe('arquivos', () => {
  it('reconhece áudio pela extensão e ignora ocultos', () => {
    expect(eAudio('Faixa.MP3')).toBe(true)
    expect(eAudio('capa.jpg')).toBe(false)
    // O macOS deixa um "._Faixa.mp3" ao lado de cada arquivo em disco externo.
    expect(eAudio('._Faixa.mp3')).toBe(false)
  })

  it('recria as subpastas do envio dentro da pasta aberta', () => {
    expect(pastaDoEnvio('Blues', arquivo('Disco/Lado A/01.mp3'))).toBe('Blues/Disco/Lado A')
    expect(pastaDoEnvio('', arquivo(''))).toBe('')
  })

  it('nomeia a gravação sem deixar passar separador de pasta', () => {
    const quando = new Date(2026, 11, 23, 9, 5, 7)
    expect(nomeDaGravacao('', quando, 'audio/webm;codecs=opus')).toBe('Gravação 2026-12-23 09h05m07.webm')
    expect(nomeDaGravacao('../AC/DC', quando, 'audio/mp4')).toBe('AC DC 2026-12-23 09h05m07.m4a')
  })

  it('escapa o caminho no download e formata tamanho', () => {
    expect(urlDeDownload('A & B/x#1.mp3')).toBe('/api/arquivos/baixar?caminho=A%20%26%20B%2Fx%231.mp3')
    expect(formatBytes(5 * 1024 * 1024)).toBe('5 MB')
  })
})
