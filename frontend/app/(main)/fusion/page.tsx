'use client'

/**
 * 融合炉页面 - 投丹入炉,合而新之（融合两阶段：预览不消耗 → 确认原子消耗）
 * - 左 dao-card: 库存池(分页加载 + 搜索 + 卡片网格,点击 toggle 加入融合槽)
 * - 右 dao-card: 融合槽(已选卡片可移除) + 炉火动画 + [开始融合]
 * - 融合中: 卡片飞入炉中 + 火焰爆燃(forceIntensity=1)
 * - 预览完成: 弹出 FusionPreviewModal(算子徽标/血统/可编辑/保存入库)
 * - 保存入库: 只调用 confirm（幂等），原子消耗全部材料并产出新丹；
 *   不再前端 createPill + deletePill，也没有内置材料豁免
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useRouter } from 'next/navigation'
import { useTranslations } from 'next-intl'
import { FlaskConical, X, Search, Loader2, AlertCircle, AlertTriangle, Check } from 'lucide-react'
import { recipeDetailHref } from '@/lib/entity-detail-route'
import { listPillItems, previewFusion, confirmFusion } from '@/services/pillInventoryService'
import {
  startPendingOperation,
  clearPendingOperation,
  recoverOperation,
} from '@/lib/pending-operations'
import { options, type ModelOption } from '@/services/modelService'
import { PillWorkspaceHeader, PillWorkspacePage } from '@/components/layout/pill-workspace-layout'
import type { FusionPreview, PillItemListItem, PillOperationResult } from '@/services/types'
import { BaguaFurnace } from '@/components/alchemy/bagua-furnace'
import type { FurnaceWindow } from '@/components/alchemy/bagua-furnace-fire'
import { FusionPreviewModal } from '@/components/fusion/fusion-preview-modal'

const FURNACE_WINDOWS: FurnaceWindow[] = [
  { id: 'left',   x: 37.35, width: 7.71, top: 50.10, height: 9.08, phase: 0.00 },
  { id: 'center', x: 50.29, width: 8.79, top: 50.49, height: 8.98, phase: 0.45 },
  { id: 'right',  x: 63.18, width: 7.81, top: 50.20, height: 9.08, phase: 0.90 },
]

/** 材料池分页大小（库存可能超过百枚，支持加载更多，不一次取完） */
const POOL_PAGE_SIZE = 48

export default function FusionPage() {
  const t = useTranslations('fusion')
  const router = useRouter()
  const [pool, setPool] = useState<PillItemListItem[]>([])
  const [poolTotal, setPoolTotal] = useState(0)
  const [poolLoadingMore, setPoolLoadingMore] = useState(false)
  const [keyword, setKeyword] = useState('')
  const [selected, setSelected] = useState<PillItemListItem[]>([])
  const [fusing, setFusing] = useState(false)
  const [result, setResult] = useState<FusionPreview | null>(null)
  const [errorModal, setErrorModal] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const poolPageRef = useRef(1)
  const poolInFlightRef = useRef(false)

  const [showPicker, setShowPicker] = useState(false)
  const [modelOptions, setModelOptions] = useState<ModelOption[]>([])
  const [selectedModelId, setSelectedModelId] = useState('')
  const [pickerLoading, setPickerLoading] = useState(true)
  const [pickerFailed, setPickerFailed] = useState(false)
  const fusionModel = modelOptions.find(model => model.id === selectedModelId) ?? modelOptions[0]

  /** 加载库存材料池（真实实例；append 追加下一页） */
  const loadPool = useCallback(async (page: number, append: boolean) => {
    if (poolInFlightRef.current) return
    poolInFlightRef.current = true
    if (append) setPoolLoadingMore(true)
    try {
      const data = await listPillItems({ page, size: POOL_PAGE_SIZE })
      setPool((prev) => (append ? [...prev, ...data.items] : data.items))
      setPoolTotal(data.total)
      poolPageRef.current = page
    } catch {
      // 池加载失败静默：banner 已有配置警告，不阻塞已选材料的融合
    } finally {
      poolInFlightRef.current = false
      setPoolLoadingMore(false)
    }
  }, [])

  useEffect(() => {
    void loadPool(1, false)
  }, [loadPool])

  const refreshModelOptions = useCallback(async () => {
    setPickerLoading(true)
    setPickerFailed(false)
    try {
      setModelOptions(await options())
    } catch {
      setModelOptions([])
      setPickerFailed(true)
    } finally {
      setPickerLoading(false)
    }
  }, [])

  useEffect(() => {
    void refreshModelOptions()
  }, [refreshModelOptions])

  const openPicker = () => {
    setShowPicker(true)
    if (!pickerLoading) void refreshModelOptions()
  }

  const selectedIds = useMemo(() => new Set(selected.map((p) => p.id)), [selected])
  const filteredPool = useMemo(
    () => pool.filter((p) => !keyword || p.name.includes(keyword)),
    [pool, keyword],
  )
  const canFuse = selected.length >= 2 && !fusing && !!fusionModel && !pickerLoading

  const toggle = (pill: PillItemListItem) => {
    if (selectedIds.has(pill.id)) setSelected((s) => s.filter((p) => p.id !== pill.id))
    else setSelected((s) => [...s, pill])
  }

  /** 开始融合 = 预览：校验材料 → 模型生成 → 持久化（不消耗任何材料） */
  const doFuse = async () => {
    if (!canFuse || !fusionModel) return
    setFusing(true)
    setErrorModal(null)
    try {
      const r = await previewFusion(selected.map((p) => p.id), fusionModel.id)
      setResult(r)
    } catch (e) {
      setErrorModal(e instanceof Error ? e.message : String(e))
    } finally {
      setFusing(false)
    }
  }

  /**
   * 保存入库 = 原子确认：confirm 一次性扣全部材料并产出新金丹。
   * 幂等键 per 用户动作（同 preview 重复点击复用同 key）；断线先 recover，
   * 404 才按失败处理（仍可同 key 重试）；成功后清 key 并刷新材料池。
   */
  const handleSave = async (
    edited: { name: string; description: string },
    goEdit: boolean,
  ) => {
    if (!result || saving) return
    setSaving(true)
    setErrorModal(null)
    const key = startPendingOperation('confirm_fusion', `${result.preview_id}→${edited.name}`)
    const finish = (op: PillOperationResult) => {
      clearPendingOperation(key)
      if (goEdit && op.recipe_id) {
        router.push(recipeDetailHref(op.recipe_id))
      } else {
        setResult(null)
        setSelected([])
        // 刷新材料池：材料已消耗（consumed_by_fusion）、新丹已入库
        void loadPool(1, false)
      }
    }
    try {
      finish(await confirmFusion(key, result.preview_id, edited.name, edited.description))
    } catch (err) {
      try {
        const recovered = await recoverOperation(key)
        if (recovered) {
          finish(recovered)
          return
        }
      } catch {}
      setErrorModal(err instanceof Error ? err.message : String(err))
    } finally {
      setSaving(false)
    }
  }

  const isFusionConfigError = (msg: string) =>
    msg.includes('金丹融合') ||
    msg.toLowerCase().includes('pill fusion') ||
    msg.includes('融合模型') ||
    msg.includes('请更换模型') ||
    msg.includes('fusion model')

  return (
    <PillWorkspacePage>
      <PillWorkspaceHeader
        icon={<FlaskConical className="h-6 w-6 shrink-0 text-gold" />}
        title={t('title')}
        subtitle={t('subtitle')}
      />

      {/* 当前融合模型 banner:已配置显示模型名,未配置显示醒目警告 */}
      <div className={`mb-4 flex items-start gap-2 rounded-lg border px-3 py-2 text-xs ${
        fusionModel
          ? 'border-sage/30 bg-sage/5 text-sage'
          : 'border-primary/30 bg-primary/5 text-primary'
      }`}>
        {fusionModel ? (
          <Check className="w-4 h-4 mt-0.5 shrink-0" />
        ) : (
          <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        )}
        <div className="flex-1 min-w-0">
          {fusionModel ? (
            <span className="break-words">
              {t('preview.fusionModelLabel')}:
              <span className="font-medium ml-1">
                {fusionModel.display_name || fusionModel.name}
              </span>
              <span className="ml-1 text-sage/70">
                ({fusionModel.provider_display_name || fusionModel.provider_name})
              </span>
            </span>
          ) : (
            <span className="break-words">{pickerLoading ? t('preview.picker.loading') : t(pickerFailed ? 'preview.picker.loadFailed' : 'preview.noFusionModel')}</span>
          )}
        </div>
        <button
          onClick={openPicker}
          disabled={fusing}
          className="inline-flex items-center gap-1 text-xs font-medium underline-offset-2 hover:underline whitespace-nowrap"
        >
          {fusionModel ? t('preview.changeCta') : t('preview.picker.title')}
        </button>
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_1fr]">
        {/* 左: 金丹池 */}
        <div className="dao-card p-5">
          <div className="mb-4 flex items-baseline justify-between gap-3">
            <h2 className="font-serif text-lg font-bold text-foreground">
              {t('poolTitle')}
            </h2>
            <span className="text-xs text-sage">
              {filteredPool.length} / {poolTotal}
            </span>
          </div>

          <div className="relative mb-4">
            <Search className="pointer-events-none absolute left-3 top-1/2 w-4 h-4 -translate-y-1/2 text-muted-foreground" />
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder={t('poolSearchPlaceholder')}
              className="dao-input pl-9"
            />
          </div>

          <div className="max-h-[480px] overflow-y-auto pr-1">
            {filteredPool.length === 0 ? (
              <p className="py-8 text-center text-sm text-muted-foreground">—</p>
            ) : (
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                {filteredPool.map((p) => {
                  const sel = selectedIds.has(p.id)
                  return (
                    <button
                      key={p.id}
                      onClick={() => toggle(p)}
                      disabled={fusing}
                      className={`
                        group relative flex flex-col items-center gap-1 rounded-xl border p-2.5 text-center transition-all min-w-0
                        ${sel
                          ? 'border-gold/60 bg-gold/10 ring-1 ring-gold/30'
                          : 'border-border/70 bg-secondary/40 hover:border-gold/30 hover:bg-gold/5'
                        }
                        disabled:opacity-50
                      `}
                    >
                      <div className="w-9 h-9 rounded-lg bg-gradient-to-br from-sage to-sage/70 text-primary-foreground font-serif font-bold flex items-center justify-center shrink-0">
                        {p.name.charAt(0)}
                      </div>
                      <p className="w-full truncate text-xs font-medium text-foreground">
                        {p.name}
                      </p>
                    </button>
                  )
                })}
              </div>
            )}
          </div>
          {/* 分页加载更多：库存可能超过单页，追加下一页 */}
          {pool.length < poolTotal && (
            <button
              type="button"
              onClick={() => loadPool(poolPageRef.current + 1, true)}
              disabled={poolLoadingMore}
              className="dao-btn-ghost mt-3 w-full text-xs"
            >
              {poolLoadingMore ? (
                <Loader2 className="w-4 h-4 animate-spin" />
              ) : (
                <Search className="w-4 h-4" />
              )}
              {t('loadMore')}
            </button>
          )}
        </div>

        {/* 右: 融合槽 + 炉火动画 + 开始按钮 */}
        <div className="dao-card p-5">
          <div className="mb-4 flex items-baseline justify-between gap-3">
            <h2 className="font-serif text-lg font-bold text-foreground">
              {t('slotTitle')}
            </h2>
            <span className="text-xs text-sage">
              {selected.length} / —
            </span>
          </div>

          {selected.length === 0 ? (
            <p className="mb-4 text-xs text-muted-foreground">{t('slotEmpty')}</p>
          ) : (
            <div className="mb-4 flex flex-wrap gap-2">
              {selected.map((p) => (
                <span
                  key={p.id}
                  className={`
                    inline-flex items-center gap-1.5 rounded-full border border-gold/30 bg-gold/10 px-2.5 py-1 text-xs
                    ${fusing ? 'scale-50 opacity-0 translate-y-24 transition-all duration-500' : 'transition-all duration-200'}
                  `}
                >
                  {p.name}
                  {!fusing && (
                    <button
                      onClick={() => toggle(p)}
                      className="text-gold/70 hover:text-gold"
                      aria-label={`remove ${p.name}`}
                    >
                      <X className="w-3 h-3" />
                    </button>
                  )}
                </span>
              ))}
            </div>
          )}

          <div className="relative mx-auto w-56 aspect-square sm:w-64">
            <BaguaFurnace
              alt={t('title')}
              windows={FURNACE_WINDOWS}
              forceIntensity={fusing ? 1 : 0.35}
            />
          </div>

          <button
            onClick={() => doFuse()}
            disabled={!canFuse}
            className="dao-btn-primary mt-5 w-full"
          >
            {fusing ? (
              <>
                <Loader2 className="w-4 h-4 animate-spin" />
                {t('fusing')}
              </>
            ) : (
              <>
                <FlaskConical className="w-4 h-4" />
                {t('fuseCta')}
              </>
            )}
          </button>
          {selected.length < 2 && (
            <p className="mt-2 text-center text-[10px] text-sage">{t('fuseMinHint')}</p>
          )}
        </div>
      </div>

      {result && (
        <FusionPreviewModal
          result={result}
          parents={selected}
          saving={saving}
          onSave={(edited) => handleSave(edited, false)}
          onEdit={(edited) => handleSave(edited, true)}
          onClose={() => setResult(null)}
        />
      )}

      {/* 融合模型选择弹窗(内嵌,不跳设置) */}
      {showPicker && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50 backdrop-blur-sm"
          onClick={() => setShowPicker(false)}
        >
          <div
            className="dao-card w-full max-w-lg max-h-[80vh] flex flex-col p-5"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between gap-3 mb-1">
              <h2 className="font-serif text-lg font-bold text-foreground">
                {t('preview.picker.title')}
              </h2>
              <button
                onClick={() => setShowPicker(false)}
                className="text-muted-foreground hover:text-foreground disabled:opacity-30"
                aria-label="close"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <p className="mb-4 text-xs text-muted-foreground">
              {t('preview.picker.subtitle')}
            </p>

            <div className="flex-1 overflow-y-auto -mx-1 px-1">
              {pickerLoading ? (
                <div className="flex items-center justify-center py-12 text-muted-foreground">
                  <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                  {t('preview.picker.loading')}
                </div>
              ) : pickerFailed ? (
                <div className="py-10 text-center text-sm text-muted-foreground">
                  <p role="alert">{t('preview.picker.loadFailed')}</p>
                  <button type="button" className="dao-btn-ghost mt-2" onClick={() => void refreshModelOptions()}>
                    {t('preview.errorRetry')}
                  </button>
                </div>
              ) : modelOptions.length === 0 ? (
                <div className="py-10 text-center text-sm text-muted-foreground">
                  <p className="font-medium text-foreground mb-1">
                    {t('preview.picker.emptyTitle')}
                  </p>
                  <p>{t('preview.picker.emptyDesc')}</p>
                  <button type="button" className="dao-btn-ghost mt-2" onClick={() => router.push('/settings')}>
                    {t('preview.goToSettingsCta')}
                  </button>
                </div>
              ) : (
                <ul className="space-y-1.5">
                  {modelOptions.map(model => {
                    const isCurrent = model.id === fusionModel?.id
                    return (
                      <li key={model.id}>
                        <button
                          type="button"
                          onClick={() => {
                            setSelectedModelId(model.id)
                            setShowPicker(false)
                          }}
                          className={`group flex w-full items-center justify-between gap-3 rounded-lg border px-3 py-2 text-left transition-colors
                            ${isCurrent ? 'border-gold/50 bg-gold/10' : 'border-border/70 bg-secondary/40 hover:border-gold/30 hover:bg-gold/5'}`}
                        >
                          <div className="min-w-0 flex-1">
                            <p className="truncate text-sm font-medium text-foreground">{model.display_name || model.name}</p>
                            <p className="truncate text-xs text-muted-foreground">{model.provider_display_name || model.provider_name} · {model.name}</p>
                          </div>
                          {isCurrent ? (
                            <span className="inline-flex items-center gap-1 text-xs font-medium text-gold">
                              <Check className="w-3 h-3" />
                              {t('preview.picker.currentBadge')}
                            </span>
                          ) : (
                            <span className="text-xs text-muted-foreground group-hover:text-gold">{t('preview.picker.setCta')}</span>
                          )}
                        </button>
                      </li>
                    )
                  })}
                </ul>
              )}
            </div>
          </div>
        </div>
      )}

      {/* 错误弹窗:融合失败/保存失败统一展示,提供重试或关闭 */}
      {errorModal && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50 backdrop-blur-sm"
          onClick={() => setErrorModal(null)}
        >
          <div
            className="dao-card w-full max-w-md p-5"
            onClick={(e) => e.stopPropagation()}
            role="alertdialog"
            aria-modal="true"
          >
            <div className="flex items-start gap-3 mb-3">
              <div className="shrink-0 w-9 h-9 rounded-full bg-primary/10 text-primary flex items-center justify-center">
                <AlertCircle className="w-5 h-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="font-serif text-lg font-bold text-foreground">
                  {t('preview.errorTitle')}
                </h2>
                <p className="mt-2 text-sm text-foreground/90 break-words whitespace-pre-wrap leading-relaxed">
                  {errorModal}
                </p>
              </div>
            </div>
            <div className="mt-4 flex justify-end gap-2">
              <button
                onClick={() => setErrorModal(null)}
                className="dao-btn-ghost text-sm"
              >
                {t('preview.errorClose')}
              </button>
              {isFusionConfigError(errorModal) ? (
                <button
                  onClick={() => { setErrorModal(null); openPicker() }}
                  className="dao-btn-primary text-sm"
                >
                  {t('preview.picker.title')}
                </button>
              ) : (
                <button
                  onClick={() => { setErrorModal(null); doFuse() }}
                  disabled={fusing}
                  className="dao-btn-primary text-sm"
                >
                  {t('preview.errorRetry')}
                </button>
              )}
            </div>
          </div>
        </div>
      )}
    </PillWorkspacePage>
  )
}
