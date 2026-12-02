/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { SettingsPageProvider } from '@/features/system-settings/components/settings-page-context'
import { api } from '@/lib/api'

import { ChatComposer } from '../chat-composer'
import { classifyCommunityFile, formatFileSize } from '../file-preview-utils'
import { ChatMessageBubble } from '../message-bubble'
import { CommunitySettings } from '../settings'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('community file preview classification', () => {
  test('classifies video, audio, html, svg, pdf, markdown, code, and binary files', () => {
    expect(classifyCommunityFile('ScreenRecording.mp4')).toMatchObject({
      category: 'video',
      mimeType: 'video/mp4',
      previewable: true,
    })
    expect(classifyCommunityFile('cyber-pelican.html')).toMatchObject({
      category: 'html',
      previewable: true,
    })
    expect(classifyCommunityFile('diagram.svg')).toMatchObject({
      category: 'svg',
      previewable: true,
    })
    expect(classifyCommunityFile('report.pdf')).toMatchObject({
      category: 'pdf',
      previewable: true,
    })
    expect(classifyCommunityFile('README.md')).toMatchObject({
      category: 'markdown',
      previewable: true,
    })
    expect(classifyCommunityFile('config.json')).toMatchObject({
      category: 'code',
      isJson: true,
      previewable: true,
    })
    expect(classifyCommunityFile('archive.zip')).toMatchObject({
      category: 'none',
      previewable: false,
    })
    expect(formatFileSize(8_615_012, 'en')).toBe('8.22 MB')
  })
})

describe('community file modal preview', () => {
  test('opens video attachment in a modal player using typed blob URL and revokes on close', async () => {
    const createObjectURL = vi
      .spyOn(URL, 'createObjectURL')
      .mockReturnValue('blob:video-preview')
    const revokeObjectURL = vi
      .spyOn(URL, 'revokeObjectURL')
      .mockImplementation(() => {})
    const getSpy = vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: new Uint8Array([0, 1, 2, 3]).buffer,
    })

    render(
      <ChatMessageBubble
        message={{
          id: 77,
          user_id: 2,
          name: 'Alice',
          avatar: '',
          text: 'Cyber pelican video',
          kind: 'file',
          url: 'https://img.example.com/community/demo.mp4',
          filename: 'ScreenRecording.mp4',
          size: 8_615_012,
          created_at: 1700000000,
          deleted: false,
        }}
      />
    )

    fireEvent.click(
      screen.getByRole('button', { name: 'Preview ScreenRecording.mp4' })
    )

    const dialog = await screen.findByRole('dialog')
    await waitFor(() =>
      expect(getSpy).toHaveBeenCalledWith(
        '/api/community/messages/77/preview',
        expect.objectContaining({ responseType: 'arraybuffer' })
      )
    )
    const video = await waitFor(() => {
      const el = dialog.querySelector('video')
      expect(el).toBeInTheDocument()
      return el as HTMLVideoElement
    })
    expect(video.getAttribute('src')).toBe('blob:video-preview')
    expect(video.hasAttribute('controls')).toBe(true)
    expect(video.hasAttribute('playsinline')).toBe(true)
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))

    fireEvent.click(within(dialog).getAllByRole('button', { name: 'Close' })[0])
    await waitFor(() =>
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    )
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:video-preview')
  })

  test('renders HTML attachment in a sandboxed iframe without allow-same-origin and toggles source view', async () => {
    const htmlBytes = new TextEncoder().encode(
      '<!doctype html><html><body><h1>Cyber Pelican</h1></body></html>'
    ).buffer
    vi.spyOn(api, 'get').mockResolvedValueOnce({ data: htmlBytes })

    render(
      <ChatMessageBubble
        message={{
          id: 88,
          user_id: 2,
          name: 'Bob',
          avatar: '',
          text: '',
          kind: 'file',
          url: 'https://img.example.com/community/pelican.html',
          filename: 'pelican.html',
          size: htmlBytes.byteLength,
          created_at: 1700000000,
          deleted: false,
        }}
      />
    )

    fireEvent.click(
      screen.getByRole('button', { name: 'Preview pelican.html' })
    )

    const dialog = await screen.findByRole('dialog')
    const iframe = await waitFor(() => {
      const el = dialog.querySelector('iframe')
      expect(el).toBeInTheDocument()
      return el as HTMLIFrameElement
    })
    expect(iframe.getAttribute('sandbox')).toBe('allow-scripts')
    expect(iframe.getAttribute('sandbox')).not.toContain('allow-same-origin')
    expect(iframe.getAttribute('srcdoc')).toContain('Cyber Pelican')

    fireEvent.click(within(dialog).getByRole('button', { name: 'Source' }))
    expect(dialog.querySelector('iframe')).not.toBeInTheDocument()
    expect(dialog).toHaveTextContent('<h1>Cyber Pelican</h1>')
  })

  test('renders non-previewable binary attachments as direct download links', () => {
    render(
      <ChatMessageBubble
        message={{
          id: 99,
          user_id: 2,
          name: 'Carol',
          avatar: '',
          text: '',
          kind: 'file',
          url: 'https://img.example.com/community/bundle.zip',
          filename: 'bundle.zip',
          size: 4096,
          created_at: 1700000000,
          deleted: false,
        }}
      />
    )

    const link = screen.getByRole('link', { name: /bundle\.zip/ })
    expect(link).toHaveAttribute(
      'href',
      'https://img.example.com/community/bundle.zip'
    )
  })
})

describe('configurable community upload size limits', () => {
  test('ChatComposer applies custom max_image_size_mb and max_file_size_mb from status', () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    render(
      <QueryClientProvider client={queryClient}>
        <ChatComposer
          connected
          status={{
            name: 'Lobby',
            enabled: true,
            bot_enabled: false,
            bot_name: 'helper',
            history_days: 7,
            max_image_size_mb: 15,
            max_file_size_mb: 25,
          }}
          users={[]}
          reply={null}
          onCancelReply={() => {}}
          currentUser={{ user_id: 1, name: 'Alice', avatar: '' }}
          onSending={() => {}}
          onDelivered={() => {}}
          onFailed={() => true}
          onSent={() => {}}
        />
      </QueryClientProvider>
    )

    expect(
      screen.getByText(
        'Paste or select up to 9 images (15 MiB each). Files: 25 MiB.'
      )
    ).toBeInTheDocument()

    // Select a 20 MiB video file (larger than old 10 MiB default, within 25 MiB limit)
    fireEvent.click(screen.getByRole('button', { name: 'File' }))
    const fileInput = screen.getByLabelText('Upload attachment')
    const allowedVideo = new File(['x'], 'demo-20mb.mp4', { type: 'video/mp4' })
    Object.defineProperty(allowedVideo, 'size', { value: 20 * 1024 * 1024 })
    fireEvent.change(fileInput, { target: { files: [allowedVideo] } })
    expect(screen.getByText('demo-20mb.mp4')).toBeInTheDocument()

    // Clear and try a 26 MiB file (exceeds 25 MiB limit)
    fireEvent.click(screen.getByRole('button', { name: 'Remove attachment' }))
    const oversizedVideo = new File(['x'], 'demo-26mb.mp4', {
      type: 'video/mp4',
    })
    Object.defineProperty(oversizedVideo, 'size', { value: 26 * 1024 * 1024 })
    fireEvent.change(fileInput, { target: { files: [oversizedVideo] } })
    expect(screen.queryByText('demo-26mb.mp4')).not.toBeInTheDocument()
  })

  test('CommunitySettings loads and saves custom upload size limits', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: {
        success: true,
        has_secret: false,
        has_callback_token: false,
        data: {
          name: 'Lobby',
          enabled: true,
          history_days: 7,
          red_packet_retention_minutes: 10,
          max_image_size_mb: 12,
          max_file_size_mb: 50,
          bot_enabled: false,
          bot_name: 'helper',
          bot_reply: '',
          app_id: '',
          template_id: '',
          receiver: '',
          app_secret: '',
          callback_token: '',
        },
      },
    })
    const putSpy = vi
      .spyOn(api, 'put')
      .mockResolvedValueOnce({ data: { success: true } })

    function SettingsHarness() {
      const [actionsContainer, setActionsContainer] =
        useState<HTMLDivElement | null>(null)
      return (
        <QueryClientProvider client={queryClient}>
          <div ref={setActionsContainer} />
          <SettingsPageProvider actionsContainer={actionsContainer}>
            <CommunitySettings />
          </SettingsPageProvider>
        </QueryClientProvider>
      )
    }

    render(<SettingsHarness />)

    const imageInput = (await screen.findByLabelText(
      'Max image size (MiB)'
    )) as HTMLInputElement
    const fileInput = screen.getByLabelText(
      'Max file size (MiB)'
    ) as HTMLInputElement
    expect(imageInput.value).toBe('12')
    expect(fileInput.value).toBe('50')

    fireEvent.change(imageInput, { target: { value: '20' } })
    fireEvent.change(fileInput, { target: { value: '100' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(putSpy).toHaveBeenCalledWith(
        '/api/option/community',
        expect.objectContaining({
          max_image_size_mb: 20,
          max_file_size_mb: 100,
        })
      )
    )
  })
})
