'use client'

/**
 * 道人府页面 - AI Agent 管理
 * 道人卡片列表（道教仙人风格头像占位）
 * 创建道人按钮 + 表单
 * H5 优化: 单列卡片
 */
import { useState, useEffect } from 'react'
import Link from 'next/link'
import { useLocale, useTranslations } from 'next-intl'
import {
  Plus,
  Users,
  Loader2,
  X,
  UserPlus,
  Sparkles,
  Cpu,
  Search,
  AlertCircle,
  RefreshCw,
  Globe2,
} from 'lucide-react'
import { ArchivePicker } from '@/components/agents/archive'
import { isDesktop } from '@/services/api'
import type { ArchiveBinding } from '@/services/types'
import { useAgent } from '@/contexts/AgentContext'
import { AgentCard } from '@/components/agent-card'
import { AvatarSourceInput, type AvatarSourceError } from '@/components/avatar-source-input'
import { validateAvatarField } from '@/lib/avatar-validation'
import * as modelService from '@/services/modelService'
import * as distillationService from '@/services/distillationService'
import type { ModelOption } from '@/services/modelService'
import type { AgentListParams, AgentStatus } from '@/services/types'

/** 状态筛选三态;all 不带 status 参数(拉全量) */
type StatusFilter = AgentStatus | 'all'

function paramsFor(filter: StatusFilter): AgentListParams | undefined {
  return filter === 'all' ? undefined : { status: filter }
}

export default function AgentsPage() {
  const t = useTranslations('agents')
  const locale = useLocale() === 'en' ? 'en' : 'zh-CN'
  const { state, fetchAgents, addAgent } = useAgent()
  const [showCreate, setShowCreate] = useState(false)
  const [name, setName] = useState('')
  const [personality, setPersonality] = useState('')
  const [avatar, setAvatar] = useState('')
  const [avatarError, setAvatarError] = useState<AvatarSourceError | null>(null)
  const [modelOptions, setModelOptions] = useState<ModelOption[]>([])
  const [modelOptionsLoading, setModelOptionsLoading] = useState(false)
  const [modelName, setModelName] = useState('')
  const [searchQuery, setSearchQuery] = useState('')
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('active')
  const [networkFilling, setNetworkFilling] = useState(false)
  const [networkFillError, setNetworkFillError] = useState('')

  // 初始化加载 + 筛选切换:状态筛选走 API 参数,不做前端过滤
  useEffect(() => {
    fetchAgents(paramsFor(statusFilter))
  }, [fetchAgents, statusFilter])

  // 每次打开创建表单都刷新启用模型列表。
  useEffect(() => {
    if (!showCreate) return
    let cancelled = false
    modelService.options()
      .then(opts => {
        if (cancelled) return
        setModelOptions(opts)
        setModelName(prev => opts.some(model => model.name === prev) ? prev : opts[0]?.name ?? '')
      })
      .catch(() => {
        if (!cancelled) setModelOptions([])
      })
      .finally(() => {
        if (!cancelled) setModelOptionsLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [showCreate])

  const [binding, setBinding] = useState<ArchiveBinding>()
  const openCreate = () => {
    setBinding(undefined)
    setModelOptionsLoading(true)
    setShowCreate(true)
  }

  const hasSelectedModel = !modelOptionsLoading && modelOptions.some(model => model.name === modelName)

  /** 创建道人 */
  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    // 头像校验独立于道号必填:非法值即使名字为空也转为字段错误,不静默吞掉
    const trimmedAvatar = avatar.trim()
    const avatarErr = trimmedAvatar ? validateAvatarField(trimmedAvatar) : undefined
    if (avatarErr) {
      setAvatarError(avatarErr)
      return
    }
    setAvatarError(null)
    if (!name.trim() || !hasSelectedModel) return
    const agent = await addAgent({
      ...(binding ? { archive_binding: binding } : {}),
      name: name.trim(),
      model_name: modelName,
      personality: personality.trim() || undefined,
      avatar: trimmedAvatar || undefined,
    })
    if (agent) {
      setShowCreate(false)
      setName('')
      setPersonality('')
      setAvatar('')
      setModelName('')
    }
  }

  /** 复用女娲公开资料蒸馏，只将头像与基础性格写入当前表单草稿。 */
  const handleNetworkFill = async () => {
    const subject = name.trim()
    if (!subject || networkFilling) return
    setNetworkFilling(true)
    setNetworkFillError('')
    try {
      const draft = await distillationService.distillNuwa({
        subject,
        brief: t('modal.networkFillBrief'),
        locale,
      })
      if (draft.persona_summary.trim()) setPersonality(draft.persona_summary.trim())
      if (draft.avatar?.trim()) {
        setAvatar(draft.avatar.trim())
        setAvatarError(null)
      }
    } catch (error) {
      setNetworkFillError(error instanceof Error ? error.message : t('modal.networkFillFailed'))
    } finally {
      setNetworkFilling(false)
    }
  }

  /** 过滤道人 */
  const filteredAgents = state.agents.filter(agent =>
    agent.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
    (agent.personality?.toLowerCase() || '').includes(searchQuery.toLowerCase())
  )

  return (
    <div className="mx-auto max-w-6xl px-4 py-8 sm:px-6">
      {/* 页面头部 */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 mb-6">
        <div>
          <div className="flex items-center gap-3">
            <Users className="w-6 h-6 text-gold" />
            <h1 className="page-title">{t('title')}</h1>
          </div>
          <p className="page-subtitle">{t('subtitle')}</p>
        </div>

        <button
          onClick={openCreate}
          className="dao-btn-primary self-start whitespace-nowrap"
        >
          <Plus className="w-4 h-4" />
          {t('create')}
        </button>
      </div>

      {/* 搜索栏 + 状态筛选(筛选走 API 参数) */}
      <div className="mb-6 flex flex-col gap-3 sm:flex-row sm:items-center">
        <div className="relative min-w-0 flex-1">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground" />
          <input
            type="text"
            placeholder={t('searchPlaceholder')}
            value={searchQuery}
            onChange={e => setSearchQuery(e.target.value)}
            className="dao-input pl-10"
          />
        </div>
        <div role="group" aria-label={t('filter.label')} className="flex shrink-0 gap-1 rounded-lg border border-border/70 bg-muted p-1">
          {(['active', 'inactive', 'all'] as StatusFilter[]).map(value => (
            <button
              key={value}
              type="button"
              aria-pressed={statusFilter === value}
              onClick={() => setStatusFilter(value)}
              className={`whitespace-nowrap rounded-md px-3 py-1 text-xs transition-colors ${
                statusFilter === value
                  ? 'bg-gold/15 text-gold'
                  : 'text-muted-foreground hover:text-foreground'
              }`}
            >
              {t(`filter.${value}`)}
            </button>
          ))}
        </div>
      </div>

      {/* 创建道人弹窗 */}
      {showCreate && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-foreground/40 backdrop-blur-sm">
          <div className="dao-card w-full max-w-md p-6 animate-in fade-in duration-300 max-h-[90vh] overflow-y-auto">
            <div className="flex items-center justify-between gap-2 mb-5">
              <div className="flex items-center gap-2 min-w-0 flex-1">
                <UserPlus className="w-5 h-5 text-sage shrink-0" />
                <h2 className="text-lg font-serif font-bold text-gold truncate">
                  {t('modal.title')}
                </h2>
              </div>
              <button
                aria-label={t('closeModal')}
                onClick={() => setShowCreate(false)}
                className="p-1.5 rounded-lg hover:bg-muted text-muted-foreground hover:text-foreground transition-colors shrink-0"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={handleCreate} className="space-y-4">
              <div>
                <label className="dao-label">{t('modal.nameLabel')}</label>
                <input
                  type="text"
                  value={name}
                  onChange={e => setName(e.target.value)}
                  placeholder={t('modal.namePlaceholder')}
                  className="dao-input"
                  autoFocus
                  required
                />
                <div className="mt-2 flex items-center justify-between gap-3">
                  <p className="text-[10px] text-sage">{t('modal.networkFillHint')}</p>
                  <button
                    type="button"
                    onClick={handleNetworkFill}
                    disabled={!name.trim() || networkFilling}
                    className="dao-btn-ghost shrink-0 px-3 py-1.5 text-xs disabled:opacity-50"
                  >
                    {networkFilling
                      ? <Loader2 className="h-3.5 w-3.5 animate-spin" />
                      : <Globe2 className="h-3.5 w-3.5" />}
                    {networkFilling ? t('modal.networkFilling') : t('modal.networkFill')}
                  </button>
                </div>
                {networkFillError && (
                  <p role="alert" className="mt-1 text-xs text-primary">{networkFillError}</p>
                )}
              </div>

              <div>
                <label className="dao-label">{t('modal.personaLabel')}</label>
                <textarea
                  value={personality}
                  onChange={e => setPersonality(e.target.value)}
                  placeholder={t('modal.personaPlaceholder')}
                  className="dao-textarea"
                  rows={4}
                />
                <p className="text-[10px] text-sage mt-1">
                  {t('modal.personaHint')}
                </p>
              </div>

              <div>
                <AvatarSourceInput
                  inputId="create-avatar"
                  name={name.trim() || t('modal.namePlaceholder')}
                  value={avatar}
                  onChange={setAvatar}
                  onError={setAvatarError}
                  label={t('modal.avatarLabel')}
                  linkPlaceholder={t('modal.avatarPlaceholder')}
                  uploadLabel={t('modal.avatarUpload')}
                  previewAlt={t('modal.avatarPreviewAlt')}
                />
                <p className="text-[10px] text-sage mt-1">
                  {t('modal.avatarHint')}
                </p>
                {avatarError && (
                  <p className="mt-1 text-xs text-primary">
                    {avatarError === 'tooLong'
                      ? t('modal.avatarTooLong')
                      : avatarError === 'readFailed'
                        ? t('modal.avatarReadFailed')
                        : t('modal.avatarInvalid')}
                  </p>
                )}
              </div>

              <div>
                <label className="dao-label flex items-center gap-1.5">
                  <Cpu className="w-3.5 h-3.5" />
                  {t('modal.modelLabel')}
                </label>
                {modelOptionsLoading ? (
                  <p role="status" className="text-xs text-muted-foreground">{t('modal.modelLoading')}</p>
                ) : modelOptions.length === 0 ? (
                  <p className="text-xs text-muted-foreground bg-muted border border-border/70 rounded-lg px-3 py-2.5">
                    {t('modal.modelEmpty')}
                    <Link href="/settings" className="text-gold hover:text-gold/80 mx-1 whitespace-nowrap">
                      {t('modal.modelLink')}
                    </Link>
                    {t('modal.modelEmptySuffix')}
                  </p>
                ) : (
                  <select
                    value={modelName}
                    onChange={e => setModelName(e.target.value)}
                    className="dao-input"
                  >
                    {modelOptions.map(model => (
                      <option key={`${model.provider_name}/${model.name}`} value={model.name}>
                        {model.display_name || model.name}（{model.provider_display_name || model.provider_name}）
                      </option>
                    ))}
                  </select>
                )}
              </div>

              {isDesktop() && <ArchivePicker onChange={setBinding} />}
              <div className="flex items-center gap-3 pt-2 flex-wrap">
                <button
                  type="button"
                  onClick={() => setShowCreate(false)}
                  className="dao-btn-ghost flex-1 whitespace-nowrap"
                >
                  {t('modal.cancel')}
                </button>
                <button
                  type="submit"
                  disabled={!name.trim() || !hasSelectedModel || state.loading}
                  className="dao-btn-primary flex-1 disabled:opacity-50 whitespace-nowrap"
                >
                  {state.loading ? (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  ) : (
                    <Sparkles className="w-4 h-4" />
                  )}
                  {t('modal.submit')}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* 加载状态 */}
      {state.loading && state.agents.length === 0 && (
        <div className="flex flex-col items-center justify-center py-16">
          <Loader2 className="w-8 h-8 text-gold animate-spin mb-3" />
          <p className="text-sm text-muted-foreground">{t('loading')}</p>
        </div>
      )}

      {!state.loading && state.error && (
        <div className="dao-card flex flex-col items-center px-6 py-10 text-center">
          <AlertCircle className="mb-3 h-10 w-10 text-primary" />
          <h3 className="mb-1 font-medium text-foreground">{t('loadErrorTitle')}</h3>
          <p className="mb-4 max-w-xl break-words text-sm text-muted-foreground">{state.error}</p>
          <button
            type="button"
            onClick={() => fetchAgents(paramsFor(statusFilter))}
            className="dao-btn-ghost"
          >
            <RefreshCw className="h-4 w-4" />
            {t('retry')}
          </button>
        </div>
      )}

      {/* 空状态 */}
      {!state.loading && !state.error && filteredAgents.length === 0 && (
        <div className="flex flex-col items-center justify-center py-16 text-center">
          <Users className="w-12 h-12 text-muted-foreground/50 mb-3" />
          <h3 className="text-base font-medium text-muted-foreground mb-1">
            {searchQuery
              ? t('emptySearchTitle')
              : statusFilter !== 'active'
                ? t('emptyFiltered')
                : t('emptyTitle')}
          </h3>
          {(searchQuery || statusFilter === 'active') && (
            <p className="text-sm text-sage mb-4">
              {searchQuery ? t('emptySearchDesc') : t('emptyDesc')}
            </p>
          )}
          {!searchQuery && statusFilter === 'active' && (
            <button onClick={openCreate} className="dao-btn-primary whitespace-nowrap">
              <Plus className="w-4 h-4" />
              {t('create')}
            </button>
          )}
        </div>
      )}

      {/* 道人列表 */}
      {filteredAgents.length > 0 && (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {filteredAgents.map(agent => (
            <AgentCard
              key={agent.id}
              agent={agent}
            />
          ))}
        </div>
      )}
    </div>
  )
}
