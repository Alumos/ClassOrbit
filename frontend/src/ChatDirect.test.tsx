import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ChatPanel } from './ChatPanel'
import { StudentChatPage } from './pages/StudentChatPage'
import { ChatManagementPage } from './pages/ChatManagementPage'
import type { ChatSnapshot } from './types'

class FakeEvents extends EventTarget {
  static instances: FakeEvents[] = []
  onerror: (() => void) | null = null
  close = vi.fn()
  constructor(readonly url: string) { super(); FakeEvents.instances.push(this) }
  emit(name: string, value: unknown) { this.dispatchEvent(new MessageEvent(name, { data: JSON.stringify(value) })) }
}
const dmSnapshot: ChatSnapshot = { roomId: 1, epoch: 'dm-epoch', latestSeq: 0, messages: [], onlineStudents: 1, paused: false, onlinePeers: ['s2', 's9'] }
const identity = { roomId: 1, classId: 1, className: '三 1 班', title: '信息课', studentId: 9, name: '张同学', expiresAt: 0 }

function stubStreams() {
  FakeEvents.instances = []
  vi.stubGlobal('EventSource', FakeEvents)
}
afterEach(() => { cleanup(); vi.unstubAllGlobals(); vi.useRealTimers() })

it('renders a direct conversation with peer presence, self alignment and a scoped send', async () => {
  stubStreams()
  const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.endsWith('/public/chat/session')) return { ok: true, json: async () => identity }
    if (url.endsWith('/messages')) return { ok: true, json: async () => JSON.parse(init?.body as string) }
    throw new Error(url)
  })
  vi.stubGlobal('fetch', fetchMock)
  const view = render(<ChatPanel base="/public/chat/dm/2" direct selfId="9" />)
  await waitFor(() => expect(FakeEvents.instances).toHaveLength(1))
  expect(FakeEvents.instances[0].url).toBe('/api/public/chat/dm/2/events')
  act(() => FakeEvents.instances[0].emit('snapshot', dmSnapshot))
  expect(screen.getByText('对方在线')).toBeInTheDocument()
  act(() => FakeEvents.instances[0].emit('message', { epoch: 'dm-epoch', message: { id: 'dm-epoch:1', seq: 1, clientMessageId: 'x', text: '我发的', createdAt: '2026-12-07T10:00:00Z', sender: { role: 'student', id: '9', name: '张同学' } } }))
  act(() => FakeEvents.instances[0].emit('message', { epoch: 'dm-epoch', message: { id: 'dm-epoch:2', seq: 2, clientMessageId: 'y', text: '对方发的', createdAt: '2026-12-07T10:00:01Z', sender: { role: 'student', id: '2', name: '李同学' } } }))
  const articles = view.container.querySelectorAll('.chat-message')
  expect(articles[0].className).toContain('chat-message-self')
  expect(articles[1].className).not.toContain('chat-message-self')
  fireEvent.change(screen.getByLabelText('聊天消息'), { target: { value: '悄悄话' } })
  fireEvent.click(screen.getByRole('button', { name: '发送' }))
  await waitFor(() => expect(screen.getByLabelText('聊天消息')).toHaveValue(''))
  const send = fetchMock.mock.calls.find(([url]) => url.endsWith('/messages'))!
  expect(send[0]).toBe('/api/public/chat/dm/2/messages')
  expect(JSON.parse(send[1]!.body as string)).toMatchObject({ text: '悄悄话', epoch: 'dm-epoch' })
})

it('shows offline presence when only self is online and hides the composer in teacher observe mode', async () => {
  stubStreams()
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url.endsWith('/public/chat/session')) return { ok: true, json: async () => identity }
    if (url.endsWith('/chat/rooms')) return { ok: true, json: async () => [{ roomId: 1, classId: 1, className: '三 1 班', title: '信息课', messageCount: 0, onlineStudents: 1, paused: false }] }
    throw new Error(url)
  }))
  const student = render(<ChatPanel base="/public/chat/dm/2" direct selfId="9" />)
  await waitFor(() => expect(FakeEvents.instances).toHaveLength(1))
  act(() => FakeEvents.instances[0].emit('snapshot', { ...dmSnapshot, onlinePeers: ['s9'] }))
  expect(screen.getByText('对方离线')).toBeInTheDocument()
  student.unmount()

  stubStreams()
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url.endsWith('/chat/rooms')) return { ok: true, json: async () => [{ roomId: 1, classId: 1, className: '三 1 班', title: '信息课', messageCount: 0, onlineStudents: 1, paused: false }] }
    throw new Error(url)
  }))
  render(<ChatPanel base="/chat/rooms/1/dm/1-s2-s9" teacher direct title="李同学 ↔ 张同学" />)
  await waitFor(() => expect(FakeEvents.instances).toHaveLength(1))
  expect(FakeEvents.instances[0].url).toBe('/api/chat/rooms/1/dm/1-s2-s9/events')
  act(() => FakeEvents.instances[0].emit('snapshot', dmSnapshot))
  expect(screen.queryByLabelText('聊天消息')).not.toBeInTheDocument()
  expect(screen.getByText('李同学 ↔ 张同学')).toBeInTheDocument()
})

it('switches between group and direct views and opens a peer conversation with unread badges', async () => {
  stubStreams()
  const peers = [
    { peer: 'teacher', role: 'teacher', id: '1', name: 'teacher', online: true, messageCount: 0, latestSeq: 0 },
    { peer: '2', role: 'student', id: '2', name: '李同学', studentNo: '2', online: true, messageCount: 2, latestSeq: 5, lastMessage: { id: 'e:5', seq: 5, clientMessageId: 'z', text: '在吗', createdAt: '2026-12-07T10:00:00Z', sender: { role: 'student', id: '2', name: '李同学' } } },
  ]
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url.endsWith('/public/chat/session')) return { ok: true, json: async () => identity }
    if (url.endsWith('/public/chat/dm/peers')) return { ok: true, json: async () => peers }
    if (url.endsWith('/messages')) return { ok: true, json: async () => ({}) }
    throw new Error(url)
  }))
  render(<StudentChatPage />)
  // Group view is the default and opens the group stream.
  await waitFor(() => expect(FakeEvents.instances.some(item => item.url === '/api/public/chat/events')).toBe(true))
  fireEvent.click(screen.getByRole('button', { name: '私聊' }))
  expect(await screen.findByText('李同学')).toBeInTheDocument()
  expect(screen.getByText('teacher')).toBeInTheDocument()
  // First load seeds seen seq, so no unread badge yet; a later poll raises latestSeq.
  expect(screen.queryByText('3')).not.toBeInTheDocument()
  fireEvent.click(screen.getByText('李同学'))
  await waitFor(() => expect(FakeEvents.instances.some(item => item.url === '/api/public/chat/dm/2/events')).toBe(true))
  expect(screen.getByRole('button', { name: '返回' })).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: '返回' }))
  expect(screen.queryByRole('button', { name: '返回' })).not.toBeInTheDocument()
})

it('lets the teacher browse conversations, observe read-only and clear one with confirmation', async () => {
  stubStreams()
  const conversations = [{ key: '1-s2-s9', members: [{ role: 'student', id: '2', name: '李同学' }, { role: 'student', id: '9', name: '张同学' }], messageCount: 2, latestSeq: 2, onlineStudents: 1, paused: false, lastMessage: { id: 'e:2', seq: 2, clientMessageId: 'z', text: '你好', createdAt: '2026-12-07T10:00:00Z', sender: { role: 'student', id: '2', name: '李同学' } } }]
  const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.includes('/chat/rooms?classId=') || url.endsWith('/chat/rooms')) return { ok: true, json: async () => [{ roomId: 1, classId: 1, className: '三 1 班', title: '信息课', messageCount: 0, onlineStudents: 1, paused: false }] }
    if (url.endsWith('/chat/rooms/1/dm')) return { ok: true, json: async () => conversations }
    if (url.endsWith('/chat/rooms/1/dm/1-s2-s9/messages') && init?.method === 'DELETE') return { ok: true, json: async () => ({ roomId: 1, epoch: 'new', latestSeq: 0, messages: [], onlineStudents: 0, paused: false }) }
    throw new Error(url)
  })
  vi.stubGlobal('fetch', fetchMock)
  const notify = vi.fn()
  render(<ChatManagementPage classId={1} notify={notify} />)
  fireEvent.click(await screen.findByRole('button', { name: '私聊' }))
  expect(await screen.findByText('李同学 ↔ 张同学')).toBeInTheDocument()
  fireEvent.click(screen.getByText('李同学 ↔ 张同学'))
  await waitFor(() => expect(FakeEvents.instances.some(item => item.url === '/api/chat/rooms/1/dm/1-s2-s9/events')).toBe(true))
  expect(screen.getByText('观察模式 · 仅查看')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: '清空该私聊' }))
  fireEvent.click(await screen.findByRole('button', { name: '确认清空' }))
  await waitFor(() => expect(notify).toHaveBeenCalledWith('该私聊消息已清空'))
  const del = fetchMock.mock.calls.find(([url, init]) => url.endsWith('/chat/rooms/1/dm/1-s2-s9/messages') && (init as RequestInit)?.method === 'DELETE')
  expect(del).toBeTruthy()
})
