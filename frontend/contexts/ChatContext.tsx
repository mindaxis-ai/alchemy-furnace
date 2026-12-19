'use client'

/**
 * 对话状态管理 Context
 * 使用 React Context + useReducer 管理对话相关状态
 * 流式输出通过标准 SSE:POST /api/v1/chat/sse/:session_id(fetch + ReadableStream)
 * - 停止生成 = AbortController 中断连接,部分内容落定为「已停止」
 * - 流式中网络中断的回复标记「可能不完整」,错误消息以错误气泡内联展示
 *
 * 流式性能:按 SSE 到达顺序直接交付，不做人工逐字队列；结束事件统一收拢状态。
 */
import React, { createContext, useContext, useReducer, useCallback, useRef, useEffect } from 'react'
import * as chatService from '@/services/chatService'
import type { PromptDebugPayload, StreamChunk, StreamSpeakerInfo, StreamHandlers } from '@/services/chatService'
import { createStreamDispatcher } from '@/services/streamDispatcher'
import { notifyDesktop } from '@/services/api'
import type { ChatSession, ChatMessage, ChatRecoveryMode } from '@/services/types'
import { getPromptDebugEnabled } from '@/lib/prompt-debug-pref'

/** 对话状态 */
interface ChatState {
  sessions: ChatSession[]
  currentSession: ChatSession | null
  messages: ChatMessage[]
  loading: boolean
  streaming: boolean // 是否正在流式输出
  error: string | null
  /** 会话列表加载错误；与创建、消息等操作错误分开归属。 */
  sessionsError: string | null
  /** 当前 URL 会话的独立加载生命周期，不与列表/创建错误共享。 */
  sessionLoad: {
    status: 'idle' | 'loading' | 'ready' | 'not-found' | 'error'
    message?: string
  }
  history: {
    page: number
    pageSize: number
    total: number
    hasOlder: boolean
    loadingOlder: boolean
    olderError: string | null
  }
  /** 群聊: 当前正在发言的道人(用于 typing 指示器显示名字/头像) */
  currentSpeaker: { agent_id: string; agent_name: string; agent_avatar?: string } | null
  /** 当前被中断的编排回合 run_id(仅中断时非空;续跑控件据此定位,不持久化) */
  interruptedRunId: string | null
}

/** 操作类型 */
type ChatAction =
  | { type: 'SET_SESSIONS'; payload: ChatSession[] }
  | { type: 'MERGE_SESSIONS'; payload: { remote: ChatSession[]; preserveIds: string[] } }
  | { type: 'SET_CURRENT_SESSION'; payload: ChatSession | null }
  | { type: 'SET_MESSAGES'; payload: ChatMessage[] }
  | { type: 'ADD_MESSAGE'; payload: ChatMessage }
  | { type: 'CONSUME_RECOVERY'; payload: { messageId: string } }
  | { type: 'ADD_STREAM_CHUNK'; payload: StreamChunk & { prompt_debug?: PromptDebugPayload; run_id?: string } } // 追加流式输出内容
  | { type: 'ATTACH_PROMPT_DEBUG'; payload: { agent_id: string; prompt_debug: PromptDebugPayload } }
  | { type: 'FINISH_STREAM' }
  | { type: 'FINALIZE_STREAM' }
  | { type: 'STOP_STREAM' } // 流式输出被停止(保留部分内容)
  | { type: 'MARK_STREAM_INCOMPLETE'; payload: { agent_id?: string; recovery: ChatRecoveryMode } }
  | { type: 'DISCARD_EMPTY_STREAM'; payload?: { agent_id?: string } }
  | { type: 'ADD_ERROR_MESSAGE'; payload: { text: string; recovery: ChatRecoveryMode } }
  /** 回合内系统通知(群聊单道人失败等): 追加系统条,不动 streaming 状态 */
  | { type: 'ADD_SYSTEM_NOTICE'; payload: { text: string; isError: boolean; retryable?: boolean } }
  | { type: 'SPEAKER_START'; payload: { agent_id: string; agent_name: string; agent_avatar?: string; prompt_debug?: PromptDebugPayload; run_id?: string } }
  | { type: 'SPEAKER_DONE'; payload: StreamSpeakerInfo }
  /** 群聊:用服务端真实 message_id 替换本地临时 id，可附 mentions */
  | { type: 'FINALIZE_STREAM_WITH_ID'; payload: StreamSpeakerInfo & { message_id: string; mentions?: import('@/services/types').ChatMessage['mentions'] } }
  | { type: 'SET_SESSION_TITLE'; payload: { sessionId: string; title: string } }
  | { type: 'SET_SESSION_AVATAR'; payload: { sessionId: string; avatar: string } }
  | { type: 'UPDATE_SESSION_MEMBERS'; payload: { sessionId: string; members: import('@/services/types').GroupMember[] } }
  | { type: 'ADD_SESSION'; payload: ChatSession }
  | { type: 'UPSERT_SESSION'; payload: ChatSession }
  | { type: 'REMOVE_SESSION'; payload: { sessionId: string } }
  | { type: 'SET_LOADING'; payload: boolean }
  | { type: 'SET_STREAMING'; payload: boolean }
  | { type: 'SET_ERROR'; payload: string | null }
  | { type: 'SET_SESSIONS_ERROR'; payload: string | null }
  | { type: 'SESSION_LOAD_START' }
  | { type: 'SESSION_LOAD_READY'; payload: { session: ChatSession; messages: ChatMessage[]; page: number; pageSize: number; total: number } }
  | { type: 'SESSION_LOAD_NOT_FOUND' }
  | { type: 'SESSION_LOAD_ERROR'; payload: string }
  | { type: 'HISTORY_LOAD_OLDER_START' }
  | { type: 'HISTORY_LOAD_OLDER_SUCCESS'; payload: { messages: ChatMessage[]; page: number; pageSize: number; total: number } }
  | { type: 'HISTORY_LOAD_OLDER_ERROR'; payload: string }
  | { type: 'CLEAR_CURRENT' }
  | { type: 'SET_INTERRUPTED_RUN'; payload: string }
  | { type: 'CLEAR_INTERRUPTED_RUN' }
  | { type: 'DISCARD_RUN_FRAGMENT'; payload: { runId: string } }

/** 初始状态 */
const initialState: ChatState = {
  sessions: [],
  currentSession: null,
  messages: [],
  loading: false,
  streaming: false,
  error: null,
  sessionsError: null,
  sessionLoad: { status: 'idle' },
  history: { page: 1, pageSize: 200, total: 0, hasOlder: false, loadingOlder: false, olderError: null },
  currentSpeaker: null,
  interruptedRunId: null,
}

let localMessageSequence = 0
const localMessageID = (prefix: string) => `${prefix}-${Date.now()}-${++localMessageSequence}`
const streamMessageID = () => localMessageID('stream')
const isStreamMessage = (message?: ChatMessage) => Boolean(message?.id.startsWith('stream-'))

/** 将当前流式临时消息转换为正式消息 */
function findStreamMessageIndex(messages: ChatMessage[], agentId?: string): number {
  for (let i = messages.length - 1; i >= 0; i -= 1) {
    const message = messages[i]
    if (message.role !== 'assistant' || !isStreamMessage(message)) continue
    if (!agentId || message.agent_id === agentId) return i
  }
  return -1
}

function finalizeStreamMessage(messages: ChatMessage[], patch?: Partial<ChatMessage>, agentId?: string): ChatMessage[] {
  const result = [...messages]
  const index = findStreamMessageIndex(result, agentId)
  if (index >= 0) {
    result[index] = { ...result[index], id: localMessageID('assistant'), ...patch }
  }
  return result
}

/** Reducer */
function chatReducer(state: ChatState, action: ChatAction): ChatState {
  switch (action.type) {
    case 'SET_SESSIONS':
      return { ...state, sessions: action.payload, sessionsError: null, loading: false }
    case 'MERGE_SESSIONS': {
      const preserve = new Set(action.payload.preserveIds)
      const localById = new Map(state.sessions.map(session => [session.id, session]))
      const remoteIds = new Set(action.payload.remote.map(session => session.id))
      const preservedMissing = state.sessions.filter(session => preserve.has(session.id) && !remoteIds.has(session.id))
      const mergedRemote = action.payload.remote.map(session => preserve.has(session.id)
        ? localById.get(session.id) || session
        : session)
      return { ...state, sessions: [...preservedMissing, ...mergedRemote], sessionsError: null, loading: false }
    }
    case 'SET_CURRENT_SESSION':
      return { ...state, currentSession: action.payload, messages: [] }
    case 'SET_MESSAGES':
      return { ...state, messages: action.payload, loading: false }
    case 'ADD_MESSAGE':
      return { ...state, messages: [...state.messages, action.payload] }
    case 'CONSUME_RECOVERY':
      return {
        ...state,
        messages: state.messages.map(message => message.id === action.payload.messageId
          ? { ...message, retryable: false, recovery: 'none' }
          : message),
      }
    case 'ADD_STREAM_CHUNK': {
      // 群聊按 chunk 自带身份定位气泡；单聊无身份时使用当前临时回复。
      const messages = [...state.messages]
      const index = findStreamMessageIndex(messages, action.payload.agent_id)
      if (index >= 0) {
        const current = messages[index]
        messages[index] = {
          ...current,
          content: current.content + action.payload.content,
          agent_id: action.payload.agent_id || current.agent_id,
          agent_name: action.payload.agent_name || current.agent_name,
          agent_avatar: action.payload.agent_avatar || current.agent_avatar,
          run_id: action.payload.run_id || current.run_id,
        }
      } else {
        messages.push({
          id: streamMessageID(),
          session_id: state.currentSession?.id || '',
          role: 'assistant',
          content: action.payload.content,
          agent_id: action.payload.agent_id,
          agent_name: action.payload.agent_name,
          agent_avatar: action.payload.agent_avatar,
          prompt_debug: action.payload.prompt_debug,
          run_id: action.payload.run_id,
          created_at: new Date().toISOString(),
        })
      }
      return { ...state, messages }
    }
    case 'ATTACH_PROMPT_DEBUG': {
      const messages = [...state.messages]
      const index = findStreamMessageIndex(messages, action.payload.agent_id)
      if (index >= 0) {
        messages[index] = { ...messages[index], prompt_debug: action.payload.prompt_debug }
      }
      return { ...state, messages }
    }
    case 'FINISH_STREAM':
      return { ...state, streaming: false }
    case 'FINALIZE_STREAM':
      return { ...state, messages: finalizeStreamMessage(state.messages) }
    case 'STOP_STREAM':
      // 停止生成:保留部分内容并标记「已停止」
      return { ...state, messages: finalizeStreamMessage(state.messages, { stopped: true }), streaming: false }
    case 'MARK_STREAM_INCOMPLETE': {
      const messages = finalizeStreamMessage(
        state.messages,
        { incomplete: true, retryable: action.payload.recovery !== 'none', recovery: action.payload.recovery },
        action.payload.agent_id,
      )
      return { ...state, messages }
    }
    case 'DISCARD_EMPTY_STREAM': {
      const messages = [...state.messages]
      const index = findStreamMessageIndex(messages, action.payload?.agent_id)
      if (index >= 0 && messages[index].content === '') {
        messages.splice(index, 1)
      }
      return { ...state, messages, currentSpeaker: null }
    }
    case 'ADD_ERROR_MESSAGE': {
      // 服务端错误:以错误气泡内联展示在消息流中
      const errorMessage: ChatMessage = {
        id: localMessageID('error'),
        session_id: state.currentSession?.id || '',
        role: 'system',
        content: action.payload.text,
        created_at: new Date().toISOString(),
        is_error: true,
        retryable: action.payload.recovery !== 'none',
        recovery: action.payload.recovery,
      }
      return { ...state, messages: [...state.messages, errorMessage], streaming: false }
    }
    case 'ADD_SYSTEM_NOTICE': {
      // 回合内通知(群聊单道人失败等): 按序插入系统条,回合流式状态保持不变
      const notice: ChatMessage = {
        id: localMessageID('notice'),
        session_id: state.currentSession?.id || '',
        role: 'system',
        content: action.payload.text,
        created_at: new Date().toISOString(),
        is_error: action.payload.isError,
        retryable: action.payload.retryable,
      }
      return { ...state, messages: [...state.messages, notice] }
    }
    case 'SPEAKER_START': {
      // 群聊:每位道人使用独立临时 ID，避免 React key 重复导致气泡错位。
      const messages = finalizeStreamMessage(state.messages)
      messages.push({
        id: streamMessageID(),
        session_id: state.currentSession?.id || '',
        role: 'assistant',
        content: '',
        agent_id: action.payload.agent_id,
        agent_name: action.payload.agent_name,
        agent_avatar: action.payload.agent_avatar,
        prompt_debug: action.payload.prompt_debug,
        run_id: action.payload.run_id,
        created_at: new Date().toISOString(),
      })
      return { ...state, messages, currentSpeaker: action.payload }
    }
    case 'SPEAKER_DONE':
      return {
        ...state,
        messages: finalizeStreamMessage(state.messages, undefined, action.payload.agent_id),
        currentSpeaker: state.currentSpeaker?.agent_id === action.payload.agent_id ? null : state.currentSpeaker,
      }
    case 'FINALIZE_STREAM_WITH_ID': {
      // 群聊:服务端已返回真实 message_id，替换当前临时 id。
      const messages = [...state.messages]
      const index = findStreamMessageIndex(messages, action.payload.agent_id)
      if (index >= 0) {
        messages[index] = {
          ...messages[index],
          id: action.payload.message_id,
          agent_id: action.payload.agent_id,
          agent_name: action.payload.agent_name,
          agent_avatar: action.payload.agent_avatar,
          mentions: action.payload.mentions || messages[index].mentions,
        }
      }
      return {
        ...state,
        messages,
        currentSpeaker: state.currentSpeaker?.agent_id === action.payload.agent_id ? null : state.currentSpeaker,
      }
    }
    case 'SET_SESSION_TITLE': {
      const { sessionId, title } = action.payload
      const sessions = state.sessions.map(s => s.id === sessionId ? { ...s, title } : s)
      const currentSession = state.currentSession?.id === sessionId ? { ...state.currentSession, title } : state.currentSession
      return { ...state, sessions, currentSession }
    }
    case 'SET_SESSION_AVATAR': {
      const { sessionId, avatar } = action.payload
      const sessions = state.sessions.map(s => s.id === sessionId ? { ...s, avatar } : s)
      const currentSession = state.currentSession?.id === sessionId ? { ...state.currentSession, avatar } : state.currentSession
      return { ...state, sessions, currentSession }
    }
    case 'UPDATE_SESSION_MEMBERS': {
      const { sessionId, members } = action.payload
      const sessions = state.sessions.map(s => s.id === sessionId ? { ...s, members } : s)
      const currentSession = state.currentSession?.id === sessionId ? { ...state.currentSession, members } : state.currentSession
      return { ...state, sessions, currentSession }
    }
    case 'ADD_SESSION':
      return { ...state, sessions: [action.payload, ...state.sessions], currentSession: action.payload, loading: false }
    case 'UPSERT_SESSION':
      return {
        ...state,
        sessions: [action.payload, ...state.sessions.filter(session => session.id !== action.payload.id)],
      }
    case 'REMOVE_SESSION': {
      const deletingCurrent = state.currentSession?.id === action.payload.sessionId
      if (!deletingCurrent) {
        return { ...state, sessions: state.sessions.filter(session => session.id !== action.payload.sessionId) }
      }
      return {
        ...state,
        sessions: state.sessions.filter(session => session.id !== action.payload.sessionId),
        currentSession: null,
        messages: [],
        loading: false,
        streaming: false,
        currentSpeaker: null,
        interruptedRunId: null,
        sessionLoad: { status: 'idle' },
        history: { page: 1, pageSize: 200, total: 0, hasOlder: false, loadingOlder: false, olderError: null },
      }
    }
    case 'SET_LOADING':
      return { ...state, loading: action.payload }
    case 'SET_STREAMING':
      return { ...state, streaming: action.payload }
    case 'SET_ERROR':
      return { ...state, error: action.payload, loading: false }
    case 'SET_SESSIONS_ERROR':
      return { ...state, sessionsError: action.payload, loading: false }
    case 'SESSION_LOAD_START':
      return {
        ...state,
        currentSession: null,
        messages: [],
        loading: true,
        streaming: false,
        currentSpeaker: null,
        interruptedRunId: null,
        sessionLoad: { status: 'loading' },
        history: { page: 1, pageSize: 200, total: 0, hasOlder: false, loadingOlder: false, olderError: null },
      }
    case 'SESSION_LOAD_READY':
      return {
        ...state,
        currentSession: action.payload.session,
        messages: action.payload.messages,
        loading: false,
        streaming: false,
        currentSpeaker: null,
        interruptedRunId: null,
        sessionLoad: { status: 'ready' },
        history: {
          page: action.payload.page,
          pageSize: action.payload.pageSize,
          total: action.payload.total,
          hasOlder: action.payload.page * action.payload.pageSize < action.payload.total,
          loadingOlder: false,
          olderError: null,
        },
      }
    case 'SESSION_LOAD_NOT_FOUND':
      return {
        ...state,
        currentSession: null,
        messages: [],
        loading: false,
        streaming: false,
        currentSpeaker: null,
        interruptedRunId: null,
        sessionLoad: { status: 'not-found' },
        history: { page: 1, pageSize: 200, total: 0, hasOlder: false, loadingOlder: false, olderError: null },
      }
    case 'SESSION_LOAD_ERROR':
      return {
        ...state,
        currentSession: null,
        messages: [],
        loading: false,
        streaming: false,
        currentSpeaker: null,
        interruptedRunId: null,
        sessionLoad: { status: 'error', message: action.payload },
        history: { page: 1, pageSize: 200, total: 0, hasOlder: false, loadingOlder: false, olderError: null },
      }
    case 'HISTORY_LOAD_OLDER_START':
      return { ...state, history: { ...state.history, loadingOlder: true, olderError: null } }
    case 'HISTORY_LOAD_OLDER_SUCCESS': {
      const existing = new Set(state.messages.map(message => message.id))
      const older = action.payload.messages.filter(message => !existing.has(message.id))
      return {
        ...state,
        messages: [...older, ...state.messages],
        history: {
          page: action.payload.page,
          pageSize: action.payload.pageSize,
          total: action.payload.total,
          hasOlder: action.payload.page * action.payload.pageSize < action.payload.total,
          loadingOlder: false,
          olderError: null,
        },
      }
    }
    case 'HISTORY_LOAD_OLDER_ERROR':
      return { ...state, history: { ...state.history, loadingOlder: false, olderError: action.payload } }
    case 'SET_INTERRUPTED_RUN':
      return { ...state, interruptedRunId: action.payload }
    case 'CLEAR_INTERRUPTED_RUN':
      return { ...state, interruptedRunId: null }
    case 'DISCARD_RUN_FRAGMENT':
      // 续跑前移除该 run 的不完整片段(已完成的回复保留;新流将重建完整终稿气泡)
      return {
        ...state,
        messages: state.messages.filter(message =>
          !(message.role === 'assistant' && message.incomplete && message.run_id === action.payload.runId)),
      }
    case 'CLEAR_CURRENT':
      return {
        ...state,
        currentSession: null,
        messages: [],
        loading: false,
        streaming: false,
        currentSpeaker: null,
        interruptedRunId: null,
        sessionLoad: { status: 'idle' },
        history: { page: 1, pageSize: 200, total: 0, hasOlder: false, loadingOlder: false, olderError: null },
      }
    default:
      return state
  }
}

/** Context 类型 */
interface ChatContextType {
  state: ChatState
  dispatch: React.Dispatch<ChatAction>
  // 异步操作
  fetchSessions: () => Promise<void>
  createSession: (agentId: string, title?: string) => Promise<ChatSession>
  createGroupSession: (memberAgentIds: string[], title?: string, avatar?: string) => Promise<ChatSession>
  renameSession: (sessionId: string, title: string) => Promise<ChatSession | null>
  deleteSession: (sessionId: string) => Promise<boolean>
  updateGroupAvatar: (sessionId: string, avatar: string) => Promise<ChatSession | null>
  inviteMembers: (sessionId: string, agentIds: string[]) => Promise<void>
  kickMember: (sessionId: string, agentId: string) => Promise<void>
  loadMessages: (sessionId: string) => Promise<void>
  loadOlderMessages: (sessionId: string) => Promise<void>
  clearCurrent: () => void
  streamMessage: (sessionId: string, content: string, opts?: {
    mcpApproval?: string
    retry?: boolean
    reuseUserMessage?: boolean
    retryBoundaryText?: string
    interruptedText?: string
  }) => Promise<void>
  /** 停止当前流式生成(中断 SSE 连接,部分内容落定为「已停止」) */
  stopStream: () => void
  /** 续跑当前 interrupted run(Task 14):不重发用户消息,消费 Python Resume 流 */
  continueRun: () => Promise<void>
}

const ChatContext = createContext<ChatContextType | null>(null)

/**
 * 流式调度器按 SSE 原序同步交付，不制造额外打字延迟。
 */

/** Provider 组件 */
export function ChatProvider({ children }: { children: React.ReactNode }) {
  const [state, dispatch] = useReducer(chatReducer, initialState)
  const sessionsRef = useRef<ChatSession[]>([])
  const currentSessionRef = useRef<ChatSession | null>(null)
  const historyRef = useRef(initialState.history)
  const sessionLoadRequestRef = useRef(0)
  const streamGenerationRef = useRef(0)
  const sessionListRequestRef = useRef(0)
  const sessionMutationVersionRef = useRef(0)
  const sessionMutationByIDRef = useRef(new Map<string, number>())
  // 已成功删除的 UUID 作为本地墓碑，过滤删除前发出的迟到列表响应。
  const deletedSessionIDsRef = useRef(new Set<string>())
  const interruptedRunRef = useRef<string | null>(null)

  const markSessionMutation = useCallback((sessionId: string) => {
    const version = ++sessionMutationVersionRef.current
    sessionMutationByIDRef.current.set(sessionId, version)
  }, [])

  // 同步会话列表引用,供 loadMessages 查找当前会话
  useEffect(() => {
    sessionsRef.current = state.sessions
  }, [state.sessions])

  useEffect(() => {
    currentSessionRef.current = state.currentSession
  }, [state.currentSession])

  useEffect(() => {
    historyRef.current = state.history
  }, [state.history])

  useEffect(() => {
    interruptedRunRef.current = state.interruptedRunId
  }, [state.interruptedRunId])

  /** 获取会话列表 */
  const fetchSessions = useCallback(async () => {
    const requestId = ++sessionListRequestRef.current
    const startedAtVersion = sessionMutationVersionRef.current
    dispatch({ type: 'SET_LOADING', payload: true })
    try {
      const data = await chatService.listSessions()
      if (requestId !== sessionListRequestRef.current) return
      const remote = (data.list || []).filter(session => !deletedSessionIDsRef.current.has(session.id))
      const preserveIds = new Set<string>()
      for (const [sessionId, version] of sessionMutationByIDRef.current) {
        if (version > startedAtVersion) preserveIds.add(sessionId)
      }
      if (currentSessionRef.current) preserveIds.add(currentSessionRef.current.id)
      if (preserveIds.size > 0) {
        dispatch({ type: 'MERGE_SESSIONS', payload: { remote, preserveIds: [...preserveIds] } })
      } else {
        dispatch({ type: 'SET_SESSIONS', payload: remote })
      }
    } catch (error) {
      if (requestId !== sessionListRequestRef.current) return
      dispatch({
        type: 'SET_SESSIONS_ERROR',
        payload: error instanceof Error ? error.message : '获取会话列表失败',
      })
    }
  }, [])

  /** 创建 1v1 会话 */
  const createSession = useCallback(async (agentId: string, title?: string): Promise<ChatSession> => {
    dispatch({ type: 'SET_LOADING', payload: true })
    try {
      // title 参数保留但忽略(后端自动命名)
      const session = await chatService.createSession({ agent_id: agentId, title })
      markSessionMutation(session.id)
      currentSessionRef.current = session
      dispatch({ type: 'ADD_SESSION', payload: session })
      return session
    } catch (error) {
      dispatch({ type: 'SET_ERROR', payload: error instanceof Error ? error.message : '创建会话失败' })
      throw error
    }
  }, [markSessionMutation])

  /** 建群(≥2 位道人;可选主题) */
  const createGroupSession = useCallback(async (memberAgentIds: string[], title?: string, avatar?: string): Promise<ChatSession> => {
    try {
      const session = avatar
        ? await chatService.createGroupSession(memberAgentIds, title, avatar)
        : await chatService.createGroupSession(memberAgentIds, title)
      markSessionMutation(session.id)
      currentSessionRef.current = session
      dispatch({ type: 'ADD_SESSION', payload: session })
      return session
    } catch (error) {
      dispatch({ type: 'SET_ERROR', payload: error instanceof Error ? error.message : '建群失败' })
      throw error
    }
  }, [markSessionMutation])

  /** 重命名会话 */
  const renameSession = useCallback(async (sessionId: string, title: string): Promise<ChatSession | null> => {
    try {
      const session = await chatService.renameSession(sessionId, title)
      markSessionMutation(sessionId)
      dispatch({ type: 'SET_SESSION_TITLE', payload: { sessionId, title: session.title || title } })
      return session
    } catch (error) {
      dispatch({ type: 'SET_ERROR', payload: error instanceof Error ? error.message : '改名失败' })
      return null
    }
  }, [markSessionMutation])

  /** 永久删除会话；成功后才更新本地状态，失败时保留现场供重试。 */
  const deleteSession = useCallback(async (sessionId: string): Promise<boolean> => {
    try {
      await chatService.deleteSession(sessionId)
      deletedSessionIDsRef.current.add(sessionId)
      markSessionMutation(sessionId)
      if (currentSessionRef.current?.id === sessionId) {
        sessionLoadRequestRef.current += 1
        streamGenerationRef.current += 1
        currentSessionRef.current = null
        chatService.stopStream()
      }
      sessionsRef.current = sessionsRef.current.filter(session => session.id !== sessionId)
      dispatch({ type: 'REMOVE_SESSION', payload: { sessionId } })
      return true
    } catch (error) {
      dispatch({ type: 'SET_ERROR', payload: error instanceof Error ? error.message : '删除会话失败' })
      return false
    }
  }, [markSessionMutation])

  const updateGroupAvatar = useCallback(async (sessionId: string, avatar: string): Promise<ChatSession | null> => {
    try {
      const session = await chatService.updateGroupAvatar(sessionId, avatar)
      markSessionMutation(sessionId)
      dispatch({ type: 'SET_SESSION_AVATAR', payload: { sessionId, avatar: session.avatar ?? avatar } })
      return session
    } catch (error) {
      dispatch({ type: 'SET_ERROR', payload: error instanceof Error ? error.message : '群头像更新失败' })
      return null
    }
  }, [markSessionMutation])

  /** 邀请入群(已在群静默跳过);更新本地 members */
  const inviteMembers = useCallback(async (sessionId: string, agentIds: string[]) => {
    try {
      const { members } = await chatService.addMembers(sessionId, agentIds)
      markSessionMutation(sessionId)
      dispatch({ type: 'UPDATE_SESSION_MEMBERS', payload: { sessionId, members } })
    } catch (error) {
      dispatch({ type: 'SET_ERROR', payload: error instanceof Error ? error.message : '邀请失败' })
    }
  }, [markSessionMutation])

  /** 移出群成员;更新本地 members */
  const kickMember = useCallback(async (sessionId: string, agentId: string) => {
    try {
      const { members } = await chatService.removeMember(sessionId, agentId)
      markSessionMutation(sessionId)
      dispatch({ type: 'UPDATE_SESSION_MEMBERS', payload: { sessionId, members } })
    } catch (error) {
      dispatch({ type: 'SET_ERROR', payload: error instanceof Error ? error.message : '踢人失败' })
    }
  }, [markSessionMutation])

  /** 加载消息历史并定位当前会话 */
  const loadMessages = useCallback(async (sessionId: string) => {
    const requestId = ++sessionLoadRequestRef.current
    streamGenerationRef.current += 1
    currentSessionRef.current = null
    chatService.stopStream()
    dispatch({ type: 'SESSION_LOAD_START' })
    try {
      // 定位会话:先查已有列表,查不到则按 UUID 直取；不受列表 100 条上限影响。
      let session = sessionsRef.current.find(s => s.id === sessionId)
      if (!session) {
        session = await chatService.getSession(sessionId)
        if (requestId !== sessionLoadRequestRef.current) return
        markSessionMutation(session.id)
        sessionsRef.current = [session, ...sessionsRef.current.filter(item => item.id !== sessionId)]
        dispatch({ type: 'UPSERT_SESSION', payload: session })
      }

      const data = await chatService.getMessages(sessionId)
      if (requestId !== sessionLoadRequestRef.current) return
      currentSessionRef.current = session
      dispatch({
        type: 'SESSION_LOAD_READY',
        payload: {
          session,
          messages: data.list || [],
          page: data.page || 1,
          pageSize: data.page_size || 200,
          total: data.total || 0,
        },
      })
    } catch (error) {
      if (requestId !== sessionLoadRequestRef.current) return
      const status = typeof error === 'object' && error !== null && 'status' in error
        ? Number((error as { status?: unknown }).status)
        : 0
      if (status === 404) {
        dispatch({ type: 'SESSION_LOAD_NOT_FOUND' })
      } else {
        dispatch({ type: 'SESSION_LOAD_ERROR', payload: error instanceof Error ? error.message : '加载消息失败' })
      }
    }
  }, [markSessionMutation])

  /** 向前加载一页更早历史，并保持页内及跨页时间正序。 */
  const loadOlderMessages = useCallback(async (sessionId: string) => {
    const history = historyRef.current
    if (!history.hasOlder || history.loadingOlder) return
    const requestId = sessionLoadRequestRef.current
    const nextPage = history.page + 1
    dispatch({ type: 'HISTORY_LOAD_OLDER_START' })
    try {
      const data = await chatService.getMessages(sessionId, { page: nextPage, page_size: history.pageSize })
      if (requestId !== sessionLoadRequestRef.current) return
      dispatch({
        type: 'HISTORY_LOAD_OLDER_SUCCESS',
        payload: {
          messages: data.list || [],
          page: data.page || nextPage,
          pageSize: data.page_size || history.pageSize,
          total: data.total || history.total,
        },
      })
    } catch (error) {
      if (requestId !== sessionLoadRequestRef.current) return
      dispatch({
        type: 'HISTORY_LOAD_OLDER_ERROR',
        payload: error instanceof Error ? error.message : '加载更早消息失败',
      })
    }
  }, [])

  /** 离开会话时同时让所有在途元数据/历史响应失效。 */
  const clearCurrent = useCallback(() => {
    sessionLoadRequestRef.current += 1
    streamGenerationRef.current += 1
    currentSessionRef.current = null
    chatService.stopStream()
    dispatch({ type: 'CLEAR_CURRENT' })
  }, [])

  /** 一轮对话的流式流水线(Task 14 提取):与发送/续跑共用同一事件契约与收尾纪律。
   * transport 决定发起路径(streamChatMessage / resumeChatRun),其余状态机完全一致。 */
  const runStreamPipeline = useCallback(async (
    sessionId: string,
    isGroup: boolean,
    transport: (handlers: StreamHandlers) => Promise<void>,
    opts?: { interruptedText?: string; runId?: string },
  ) => {
    const generation = ++streamGenerationRef.current
    const isActiveStream = () => generation === streamGenerationRef.current && currentSessionRef.current?.id === sessionId

    // 每个请求独立持有部分内容/当前发言人/终止状态；迟到的旧请求回调不能污染新回合。
    let turnRunId = opts?.runId || '' // accepted 携带的 run_id(中断收尾的回退定位)
    let turnPartial = false
    let speakerPartial = false
    let activeSpeaker: StreamSpeakerInfo | null = null
    let turnTerminated = false
    let accepted = Boolean(turnRunId)
    let singlePromptDebug: PromptDebugPayload | undefined
    const groupPromptDebug = new Map<string, PromptDebugPayload>()
    dispatch({ type: 'SET_STREAMING', payload: true })

    const chunker = createStreamDispatcher({
      onChunk: (chunk) => {
        if (!isActiveStream()) return
        dispatch({ type: 'ADD_STREAM_CHUNK', payload: { ...chunk, prompt_debug: singlePromptDebug, run_id: turnRunId } })
        singlePromptDebug = undefined
      },
      onSpeakerStart: (info) => {
        if (!isActiveStream()) return
        const promptDebug = groupPromptDebug.get(info.agent_id)
        groupPromptDebug.delete(info.agent_id)
        dispatch({ type: 'SPEAKER_START', payload: { ...info, prompt_debug: promptDebug, run_id: turnRunId } })
      },
      onSpeakerDone: (info) => {
        if (!isActiveStream()) return
        if (info.message_id) {
          dispatch({
            type: 'FINALIZE_STREAM_WITH_ID',
            payload: { ...info, message_id: info.message_id, mentions: info.mentions as ChatMessage['mentions'] },
          })
        } else {
          dispatch({ type: 'SPEAKER_DONE', payload: info })
        }
      },
      onNotice: (text, isError, retryable) => {
        if (!isActiveStream()) return
        dispatch({ type: 'ADD_SYSTEM_NOTICE', payload: { text, isError, retryable } })
      },
      onDrained: () => {
        if (!isActiveStream()) return
        dispatch({ type: 'FINALIZE_STREAM' })
        dispatch({ type: 'FINISH_STREAM' })
      },
    })
    const finishTerminal = (errorText: string, recovery: ChatRecoveryMode) => {
      if (!isActiveStream() || turnTerminated) return
      turnTerminated = true
      chunker.flushNow()
      const active = activeSpeaker
      if (isGroup) {
        if (active) {
          if (speakerPartial) {
            dispatch({ type: 'MARK_STREAM_INCOMPLETE', payload: { agent_id: active.agent_id, recovery: 'none' } })
          } else {
            dispatch({ type: 'DISCARD_EMPTY_STREAM', payload: { agent_id: active.agent_id } })
          }
        }
        dispatch({ type: 'ADD_ERROR_MESSAGE', payload: { text: errorText, recovery } })
      } else if (turnPartial) {
        dispatch({ type: 'MARK_STREAM_INCOMPLETE', payload: { recovery } })
        dispatch({ type: 'FINISH_STREAM' })
      } else {
        dispatch({ type: 'ADD_ERROR_MESSAGE', payload: { text: errorText, recovery } })
      }
      activeSpeaker = null
      speakerPartial = false
      turnPartial = false
    }

    await transport({
      onChunk: (chunk) => {
        if (!isActiveStream()) return
        turnPartial = true
        if (isGroup) {
          speakerPartial = true
          if (chunk.agent_id) {
            activeSpeaker = {
              agent_id: chunk.agent_id,
              agent_name: chunk.agent_name || activeSpeaker?.agent_name || '',
              agent_avatar: chunk.agent_avatar || activeSpeaker?.agent_avatar,
            }
          }
        }
        chunker.pushChunk(chunk)
      },
      onDone: () => {
        if (!isActiveStream() || turnTerminated) return
        turnTerminated = true
        turnPartial = false
        chunker.markDone()
        dispatch({ type: 'FINISH_STREAM' })
        // T6: 回合完成提醒(窗口未聚焦时 Dock 弹跳)
        notifyDesktop()
      },
      onStopped: (runId) => {
        if (!isActiveStream() || turnTerminated) return
        turnTerminated = true
        // 中断的 run 保留可续跑状态:服务端 stopped 事件的 run_id 优先,本地 abort 回退 accepted 值
        const interruptedRun = runId || turnRunId
        if (interruptedRun) dispatch({ type: 'SET_INTERRUPTED_RUN', payload: interruptedRun })
        chunker.flushNow()
        activeSpeaker = null
        speakerPartial = false
        turnPartial = false
        dispatch({ type: 'STOP_STREAM' })
      },
      onError: (error, info) => {
        if (!isActiveStream()) return
        if (info.terminal || !isGroup) {
          finishTerminal(error, info.recovery)
          return
        }
        const active = activeSpeaker
        if (active && (!info.agent_id || info.agent_id === active.agent_id)) {
          if (speakerPartial) {
            dispatch({ type: 'MARK_STREAM_INCOMPLETE', payload: { agent_id: active.agent_id, recovery: 'none' } })
          } else {
            dispatch({ type: 'DISCARD_EMPTY_STREAM', payload: { agent_id: active.agent_id } })
          }
          activeSpeaker = null
          speakerPartial = false
        }
        chunker.pushNotice(error, true, false)
      },
      onInterrupted: () => {
        if (!isActiveStream() || turnTerminated) return
        if (turnRunId) dispatch({ type: 'SET_INTERRUPTED_RUN', payload: turnRunId })
        finishTerminal(opts?.interruptedText || '', accepted ? 'persisted_retry' : 'none')
      },
      onAccepted: (runId) => {
        if (!isActiveStream()) return
        accepted = true
        if (runId) turnRunId = runId
      },
      onPromptDebug: (payload) => {
        if (!isActiveStream()) return
        if (isGroup && payload.agent_id) {
          if (activeSpeaker?.agent_id === payload.agent_id) {
            dispatch({ type: 'ATTACH_PROMPT_DEBUG', payload: { agent_id: payload.agent_id, prompt_debug: payload } })
          } else {
            groupPromptDebug.set(payload.agent_id, payload)
          }
        } else {
          singlePromptDebug = payload
        }
      },
      onSpeakerStart: (info) => {
        if (!isActiveStream()) return
        activeSpeaker = info
        speakerPartial = false
        chunker.pushSpeakerStart(info)
      },
      onSpeakerDone: (info) => {
        if (!isActiveStream()) return
        chunker.pushSpeakerDone(info)
        if (activeSpeaker?.agent_id === info.agent_id) {
          activeSpeaker = null
          speakerPartial = false
        }
      },
      onTurnDone: (info) => {
        if (!isActiveStream() || turnTerminated) return
        turnTerminated = true
        activeSpeaker = null
        speakerPartial = false
        turnPartial = false
        chunker.markDone()
        if (info.reason === 'user_stop') {
          dispatch({ type: 'ADD_SYSTEM_NOTICE', payload: { text: '已按你的要求停止', isError: false } })
        } else if (info.reason && info.reason !== 'answered') {
          dispatch({ type: 'ADD_ERROR_MESSAGE', payload: { text: '本轮未收到有效回复，请重试', recovery: 'persisted_retry' } })
        }
        dispatch({ type: 'FINISH_STREAM' })
        // T6: 群聊回合完成提醒
        notifyDesktop()
      },
      onTitle: (title) => {
        if (isActiveStream()) {
          markSessionMutation(sessionId)
          dispatch({ type: 'SET_SESSION_TITLE', payload: { sessionId, title } })
        }
      },
    })
  }, [markSessionMutation])

  /** 发送或重试消息(SSE 流式接收回复)。重试不追加本地用户气泡。 */
  const streamMessage = useCallback(async (
    sessionId: string,
    content: string,
    opts?: { retry?: boolean; reuseUserMessage?: boolean; retryBoundaryText?: string; interruptedText?: string; mcpApproval?: string },
  ) => {
    const session = currentSessionRef.current?.id === sessionId
      ? currentSessionRef.current
      : sessionsRef.current.find(item => item.id === sessionId)
    const isGroup = session?.type === 'group'
    if (!opts?.reuseUserMessage) {
      dispatch({
        type: 'ADD_MESSAGE',
        payload: {
          id: localMessageID('user'),
          session_id: sessionId,
          role: 'user',
          content,
          created_at: new Date().toISOString(),
        },
      })
    } else if (isGroup && opts.retryBoundaryText) {
      dispatch({ type: 'ADD_SYSTEM_NOTICE', payload: { text: opts.retryBoundaryText, isError: false } })
    }
    // 新用户消息作废旧 run(Task 14):清除上一轮的续跑控件定位
    dispatch({ type: 'CLEAR_INTERRUPTED_RUN' })

    await runStreamPipeline(sessionId, isGroup, (handlers) => chatService.streamChatMessage(sessionId, content, handlers, {
      retry: opts?.retry,
      ...(opts?.mcpApproval ? { mcpApproval: opts.mcpApproval } : {}),
      ...(getPromptDebugEnabled() ? { debugPrompt: true } : {}),
    }), { interruptedText: opts?.interruptedText })
  }, [runStreamPipeline])

  /** 续跑当前 interrupted run(Task 14):不重发用户消息、不新建 run,消费 Python Resume 流。 */
  const continueRun = useCallback(async () => {
    const runId = interruptedRunRef.current
    const sessionId = currentSessionRef.current?.id
    if (!runId || !sessionId) return
    const isGroup = currentSessionRef.current?.type === 'group'
    interruptedRunRef.current = null
    dispatch({ type: 'CLEAR_INTERRUPTED_RUN' })
    dispatch({ type: 'DISCARD_RUN_FRAGMENT', payload: { runId } })
    await runStreamPipeline(sessionId, isGroup, (handlers) => chatService.resumeChatRun(runId, handlers), { runId })
  }, [runStreamPipeline])

  /** 停止当前流式生成(中断连接,服务端保存部分内容) */
  const stopStream = useCallback(() => {
    chatService.stopStream()
  }, [])

  return (
    <ChatContext.Provider
      value={{
        state,
        dispatch,
        fetchSessions,
        createSession,
        createGroupSession,
        renameSession,
        deleteSession,
        updateGroupAvatar,
        inviteMembers,
        kickMember,
        loadMessages,
        loadOlderMessages,
        clearCurrent,
        streamMessage,
        stopStream,
        continueRun,
      }}
    >
      {children}
    </ChatContext.Provider>
  )
}

/** Hook */
export function useChat(): ChatContextType {
  const context = useContext(ChatContext)
  if (!context) {
    throw new Error('useChat must be used within a ChatProvider')
  }
  return context
}
