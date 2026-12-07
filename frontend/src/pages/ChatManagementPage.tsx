import { useCallback, useEffect, useRef, useState } from 'react'
import { Lock, MessageCircle, Pause, Play, Trash2 } from 'lucide-react'
import { ChatPanel } from '../ChatPanel'
import { chatApi, chatJSON } from '../chatApi'
import { Dialog } from '../dialog'
import type { ChatDMConversation, ChatRoom, ChatSnapshot, Notify } from '../types'
import { Button, EmptyState } from '../ui'

export function ChatManagementPage({ classId, notify }: { classId: number; notify: Notify }) {
  const managing = useRef(false)
  const [room, setRoom] = useState<ChatRoom | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [clearOpen, setClearOpen] = useState(false)
  const [view, setView] = useState<'group' | 'direct'>('group')
  const [conversations, setConversations] = useState<ChatDMConversation[] | null>(null)
  const [activeKey, setActiveKey] = useState('')
  const [clearDMOpen, setClearDMOpen] = useState(false)
  const refresh = useCallback(async (signal: AbortSignal) => {
    if (managing.current) return
    if (!classId) { setRoom(null); setLoading(false); return }
    try {
      const rooms = await chatApi<ChatRoom[]>(`/chat/rooms?classId=${classId}`, { signal })
      if (signal.aborted || managing.current) return
      const current = rooms[0] ?? null
      setRoom(current); setError('')
      if (current && view === 'direct') {
        const list = await chatApi<ChatDMConversation[]>(`/chat/rooms/${current.roomId}/dm`, { signal })
        if (!signal.aborted && !managing.current) {
          setConversations(list)
          setActiveKey(key => list.some(item => item.key === key) ? key : '')
        }
      } else if (!current) { setConversations(null); setActiveKey('') }
    } catch (reason) { if (!signal.aborted) setError((reason as Error).message) }
    finally { if (!signal.aborted) setLoading(false) }
  }, [classId, view])
  useEffect(() => {
    const controller = new AbortController()
    setRoom(null); setLoading(true); setError(''); setClearOpen(false); setConversations(null); setActiveKey(''); setClearDMOpen(false)
    void refresh(controller.signal)
    const timer = setInterval(() => void refresh(controller.signal), 15000)
    return () => { controller.abort(); clearInterval(timer) }
  }, [refresh])
  const manage = async (clear: boolean) => {
    if (!room) return
    const roomId = room.roomId
    managing.current = true
    setBusy(true)
    try {
      const result = await chatApi<ChatSnapshot>(`/chat/rooms/${roomId}${clear ? '/messages' : ''}`, clear ? chatJSON('DELETE') : chatJSON('PATCH', { paused: !room.paused }))
      setRoom(current => current?.roomId === roomId ? { ...current, paused: result.paused } : current)
      setClearOpen(false); notify(clear ? '本场聊天消息已清空' : result.paused ? '已暂停学生发言' : '已恢复学生发言')
    } catch (reason) { notify((reason as Error).message, 'error') }
    finally { managing.current = false; setBusy(false) }
  }
  const clearConversation = async () => {
    if (!room || !activeKey) return
    const roomId = room.roomId
    const key = activeKey
    managing.current = true
    setBusy(true)
    try {
      await chatApi<ChatSnapshot>(`/chat/rooms/${roomId}/dm/${key}/messages`, chatJSON('DELETE'))
      setClearDMOpen(false); notify('该私聊消息已清空')
      const controller = new AbortController()
      void refresh(controller.signal)
    } catch (reason) { notify((reason as Error).message, 'error') }
    finally { managing.current = false; setBusy(false) }
  }
  const activeConversation = conversations?.find(item => item.key === activeKey) ?? null
  const conversationLabel = (item: ChatDMConversation) => item.members.map(member => member.role === 'teacher' ? `${member.name}（老师）` : member.name).join(' ↔ ')
  const teacherInConversation = !!activeConversation?.members.some(member => member.role === 'teacher')
  return <div className="chat-management">
    <div className="chat-management-heading"><div><h1>班级聊天室</h1><p>{room?.title || '选择班级，管理本场课堂讨论。'}</p></div>{room && view === 'group' && <div className="chat-header-actions"><Button variant="outline" disabled={busy} onClick={() => void manage(false)}>{room.paused ? <Play size={15} /> : <Pause size={15} />}{room.paused ? '恢复发言' : '暂停发言'}</Button><Button variant="danger" disabled={busy} onClick={() => setClearOpen(true)}><Trash2 size={15} />清空消息</Button></div>}{room && view === 'direct' && activeConversation && <div className="chat-header-actions"><Button variant="danger" disabled={busy} onClick={() => setClearDMOpen(true)}><Trash2 size={15} />清空该私聊</Button></div>}</div>
    <div className="segment segment-full chat-view-switch">
      <button className={view === 'group' ? 'active' : ''} onClick={() => setView('group')}><MessageCircle size={14} />群聊</button>
      <button className={view === 'direct' ? 'active' : ''} onClick={() => setView('direct')}><Lock size={14} />私聊</button>
    </div>
    {loading ? <p role="status">正在读取课堂…</p> : error ? <EmptyState icon={<MessageCircle />} title="聊天室暂不可用" detail={error} /> : !room ? <EmptyState icon={<MessageCircle />} title="暂无进行中的课堂" detail="请先为当前班级发起签到；学生签到后即可从学习导航进入聊天室。" /> : view === 'group' ? <ChatPanel key={room.roomId} base={`/chat/rooms/${room.roomId}`} teacher /> : <div className={`dm-layout dm-management${activeKey ? ' dm-open' : ''}`}>
      <aside className="dm-peers" aria-label="私聊会话列表">
        {conversations === null && <div className="dm-peers-empty" role="status">正在加载私聊会话…</div>}
        {conversations?.length === 0 && <div className="dm-peers-empty">本场还没有私聊消息</div>}
        {conversations?.map(item => <button key={item.key} className={`dm-peer${activeKey === item.key ? ' active' : ''}`} onClick={() => setActiveKey(item.key)}>
          <span className="dm-peer-name"><strong>{conversationLabel(item)}</strong></span>
          <span className="dm-peer-count">{item.messageCount} 条</span>
          {item.lastMessage && <span className="dm-peer-preview">{item.lastMessage.sender.name}：{item.lastMessage.text}</span>}
        </button>)}
      </aside>
      <div className="dm-conversation">
        {activeConversation ? <>
          <div className="dm-conversation-bar"><Button className="dm-back" variant="ghost" size="sm" onClick={() => setActiveKey('')}>返回列表</Button>{!teacherInConversation && <span className="dm-observe-note">观察模式 · 仅查看</span>}</div>
          <ChatPanel key={activeConversation.key} base={`/chat/rooms/${room.roomId}/dm/${activeConversation.key}`} teacher direct selfId={teacherInConversation ? '1' : undefined} title={conversationLabel(activeConversation)} presence={`${activeConversation.messageCount} 条消息`} emptyHint="该私聊暂无消息。" />
        </> : <div className="chat-panel dm-placeholder"><div className="chat-empty"><Lock size={26} /><strong>选择一个私聊会话查看</strong></div></div>}
      </div>
    </div>}
    <Dialog open={clearOpen} onOpenChange={setClearOpen} title={`清空 ${room?.className || ''} 的聊天消息？`} description="本场已发送的消息将从服务器和在线页面清除，无法恢复。学生仍可继续发言，考勤和积分不受影响。" footer={<><Button variant="outline" disabled={busy} onClick={() => setClearOpen(false)}>取消</Button><Button variant="danger" disabled={busy} onClick={() => void manage(true)}>确认清空</Button></>}><p>消息不会进入数据库备份；已经保存的截图无法收回。</p></Dialog>
    <Dialog open={clearDMOpen} onOpenChange={setClearDMOpen} title="清空该私聊消息？" description={activeConversation ? `「${conversationLabel(activeConversation)}」的消息将从服务器和在线页面清除，无法恢复。` : ''} footer={<><Button variant="outline" disabled={busy} onClick={() => setClearDMOpen(false)}>取消</Button><Button variant="danger" disabled={busy} onClick={() => void clearConversation()}>确认清空</Button></>}><p>清空只影响这一个私聊会话，不结束课堂；操作会记入审计日志。</p></Dialog>
  </div>
}
