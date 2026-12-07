import { useCallback, useEffect, useRef, useState } from 'react'
import { ArrowLeft, Lock, LogOut, MessageCircle } from 'lucide-react'
import { ChatPanel } from '../ChatPanel'
import { chatApi, chatJSON } from '../chatApi'
import type { ChatIdentity, ChatPeer } from '../types'
import { Button, SiteFooter } from '../ui'

export function StudentChatPage() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [view, setView] = useState<'group' | 'direct'>('group')
  const [identity, setIdentity] = useState<ChatIdentity | null>(null)
  const [peers, setPeers] = useState<ChatPeer[] | null>(null)
  const [peerError, setPeerError] = useState('')
  const [active, setActive] = useState<ChatPeer | null>(null)
  const seen = useRef<Record<string, number>>({})
  const firstLoad = useRef(true)
  useEffect(() => { document.title = '班级聊天室 · ClassOrbit' }, [])

  const loadPeers = useCallback(async (signal: AbortSignal) => {
    try {
      const [session, list] = await Promise.all([
        chatApi<ChatIdentity>('/public/chat/session', { signal }),
        chatApi<ChatPeer[]>('/public/chat/dm/peers', { signal }),
      ])
      if (signal.aborted) return
      setIdentity(session); setPeers(list); setPeerError('')
      if (firstLoad.current) { list.forEach(peer => { seen.current[peer.peer] = peer.latestSeq }); firstLoad.current = false }
      setActive(current => current ? list.find(peer => peer.peer === current.peer) ?? null : null)
    } catch (reason) { if (!signal.aborted) setPeerError((reason as Error).message) }
  }, [])

  useEffect(() => {
    if (view !== 'direct') return
    const controller = new AbortController()
    void loadPeers(controller.signal)
    const timer = setInterval(() => void loadPeers(controller.signal), 5000)
    return () => { controller.abort(); clearInterval(timer) }
  }, [view, loadPeers])

  useEffect(() => {
    if (active && peers) {
      const current = peers.find(peer => peer.peer === active.peer)
      if (current) seen.current[current.peer] = current.latestSeq
    }
  }, [peers, active])

  const logout = async () => {
    setBusy(true); setError('')
    try { await chatApi('/public/chat/session', chatJSON('DELETE')); window.location.replace('/checkin') }
    catch (reason) { setError((reason as Error).message); setBusy(false) }
  }

  return <main className="checkin-page chat-page">
    <header className="checkin-header"><a className="checkin-brand" href="/navigation"><span className="brand-mark"><MessageCircle size={20} /></span><strong>班级聊天室</strong></a><div className="chat-header-actions"><a href="/navigation" className="button button-ghost button-sm"><ArrowLeft size={15} />学习导航</a><Button variant="outline" size="sm" disabled={busy} onClick={() => void logout()}><LogOut size={15} />退出身份</Button></div></header>
    <div className="chat-shell">
      {error && <p className="form-error" role="alert">{error}</p>}
      <div className="segment segment-full chat-view-switch">
        <button className={view === 'group' ? 'active' : ''} onClick={() => { setView('group'); setActive(null) }}><MessageCircle size={14} />群聊</button>
        <button className={view === 'direct' ? 'active' : ''} onClick={() => setView('direct')}><Lock size={14} />私聊</button>
      </div>
      {view === 'group' ? <ChatPanel base="/public/chat" /> : peerError && !peers ? <div className="chat-panel"><div className="chat-empty"><strong>{peerError}</strong><a className="button button-outline" href="/checkin">前往签到</a></div></div> : <div className={`dm-layout${active ? ' dm-open' : ''}`}>
        <aside className="dm-peers" aria-label="私聊对象">
          {peers === null && <div className="dm-peers-empty" role="status">正在加载私聊对象…</div>}
          {peers?.length === 0 && <div className="dm-peers-empty">本场还没有可私聊的同学</div>}
          {peers?.map(peer => {
            const unread = Math.max(0, peer.latestSeq - (seen.current[peer.peer] ?? peer.latestSeq))
            return <button key={peer.peer} className={`dm-peer${active?.peer === peer.peer ? ' active' : ''}`} onClick={() => { seen.current[peer.peer] = peer.latestSeq; setActive(peer) }}>
              <span className="dm-peer-name"><span className={`dm-peer-dot${peer.online ? ' online' : ''}`} /><strong>{peer.name}</strong>{peer.role === 'teacher' && <span className="chat-teacher-badge">老师</span>}</span>
              {unread > 0 && <span className="dm-peer-unread">{unread > 99 ? '99+' : unread}</span>}
              {peer.lastMessage && <span className="dm-peer-preview">{peer.lastMessage.sender.name}：{peer.lastMessage.text}</span>}
            </button>
          })}
        </aside>
        <div className="dm-conversation">
          {active ? <>
            <div className="dm-conversation-bar"><Button className="dm-back" variant="ghost" size="sm" onClick={() => setActive(null)}><ArrowLeft size={15} />返回</Button></div>
            <ChatPanel key={active.peer} base={`/public/chat/dm/${active.peer}`} direct selfId={identity ? String(identity.studentId) : undefined} title={<span className="dm-title">{active.name}{active.role === 'teacher' && <span className="chat-teacher-badge">老师</span>}</span>} />
          </> : <div className="chat-panel dm-placeholder"><div className="chat-empty"><Lock size={26} /><strong>选择一位同学或老师开始私聊</strong></div></div>}
        </div>
      </div>}
    </div>
    <SiteFooter note="友善交流，认真学习" />
  </main>
}
