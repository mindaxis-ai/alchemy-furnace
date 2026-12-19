'use client'

/**
 * 设置页 tab 容器（client）
 * ?tab=models|about，默认 models；非法值回退 models
 * tab 切换用 router.replace 同步 URL（不产生 history 记录、不滚动）
 */
import Image from 'next/image'
import { useRouter, useSearchParams } from 'next/navigation'
import { useTranslations } from 'next-intl'
import { useState, useEffect } from 'react'
import { ExternalLink, Download } from 'lucide-react'
import { getVersion, openExternalUrl, type VersionInfo } from '@/services/systemService'
import { isDesktop } from '@/services/api'
import { UpdateDialog } from '@/components/update-dialog'
import { TopTabs } from '@/components/interaction/top-tabs'
import { ArchiveSettings } from '@/components/agents/archive'
import { ModelsPanel } from '@/components/models/models-panel'
import { FireEffectPanel } from '@/components/settings/fire-effect-panel'
import { ProfilePanel } from '@/components/settings/profile-panel'
import { LanguagePanel } from '@/components/settings/language-panel'
import { DiagnosticsPanel } from '@/components/settings/diagnostics-panel'

const TAB_KEYS = ['models', 'archive', 'fire', 'profile', 'language', 'about', 'diagnostics'] as const
type TabKey = (typeof TAB_KEYS)[number]

const WEBSITE_URL = 'https://mindaxis-ai.pages.dev/alchemy-furnace/'
const REPO_URL = 'https://github.com/mindaxis-ai/alchemy-furnace'
const AUTHOR = 'yusanwen-code'
const AUTHOR_URL = 'https://github.com/yusanwen-code'

function isTabKey(v: string | null): v is TabKey {
  return (
    (v === 'archive' && isDesktop()) ||
    v === 'models' ||
    v === 'fire' ||
    v === 'profile' ||
    v === 'language' ||
    v === 'about' ||
    v === 'diagnostics'
  )
}

export function SettingsTabs() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const t = useTranslations('settings.tabs')

  const raw = searchParams.get('tab')
  const active: TabKey = isTabKey(raw) ? raw : 'models'

  const switchTab = (key: string) => {
    router.replace(key === 'models' ? '/settings' : `/settings?tab=${key}`, {
      scroll: false,
    })
  }

  return (
    <>
      <div className="mx-auto max-w-6xl px-4 pt-6 sm:px-6">
        <TopTabs
          tabs={[
            { key: 'models', label: t('models') },
            ...(isDesktop() ? [{ key: 'archive', label: t('archive') }] : []),
            { key: 'fire', label: t('fire') },
            { key: 'profile', label: t('profile') },
            { key: 'language', label: t('language') },
            { key: 'about', label: t('about') },
            ...(isDesktop() ? [{ key: 'diagnostics', label: t('diagnostics') }] : []),
          ]}
          activeKey={active}
          onChange={switchTab}
        />
      </div>
      {active === 'models' ? (
        <ModelsPanel />
      ) : active === 'archive' ? (
        <ArchiveSettings />
      ) : active === 'fire' ? (
        <FireEffectPanel />
      ) : active === 'profile' ? (
        <ProfilePanel />
      ) : active === 'language' ? (
        <LanguagePanel />
      ) : active === 'diagnostics' ? (
        <DiagnosticsPanel />
      ) : (
        <AboutPanel />
      )}
    </>
  )
}

function AboutPanel() {
  const t = useTranslations('about')
  const [version, setVersion] = useState<VersionInfo | null>(null)
  const [showUpdate, setShowUpdate] = useState(false)

  useEffect(() => {
    getVersion().then(setVersion).catch(() => setVersion(null))
  }, [])

  const links = [
    { label: t('officialWebsite'), url: WEBSITE_URL, detail: 'mindaxis-ai.pages.dev' },
    { label: t('author'), url: AUTHOR_URL, detail: AUTHOR },
    { label: t('githubRepo'), url: REPO_URL, detail: REPO_URL.replace('https://github.com/', '') },
  ]

  return (
    <div className="mx-auto max-w-3xl px-4 py-10 sm:px-6">
      <section className="overflow-hidden rounded-2xl border border-border bg-card" aria-labelledby="about-title">
        <header className="flex items-start gap-5 px-5 py-7 sm:items-center sm:gap-7 sm:px-8 sm:py-9">
          <Image
            src="/favicon.svg"
            alt=""
            width={84}
            height={84}
            unoptimized
            className="size-16 shrink-0 rounded-xl border border-border p-2 sm:size-[84px] sm:p-3"
          />
          <div className="min-w-0 flex-1">
            <h1 id="about-title" className="font-serif text-2xl font-bold text-foreground sm:text-3xl">
              {t('pageSubtitle')}
            </h1>
            {version && (
              <p className="mt-2 font-mono text-xs text-muted-foreground">
                {t('version')} {version.version}
              </p>
            )}
          </div>
        </header>

        <div className="flex flex-wrap items-center justify-between gap-4 border-t border-border px-5 py-5 sm:px-8">
          <p className="max-w-md text-sm leading-6 text-muted-foreground">
            {t('productBody1')}{' '}{t('productBody2')}
          </p>
          {version && (
            <button type="button" onClick={() => setShowUpdate(true)} className="dao-btn-ghost text-sm">
              <Download className="size-4" aria-hidden="true" />
              {t('checkUpdate')}
            </button>
          )}
        </div>

        <ul className="divide-y divide-border border-t border-border">
          {links.map(({ label, url, detail }) => (
            <li key={url}>
              <a
                href={url}
                target="_blank"
                rel="noopener noreferrer"
                onClick={(e) => {
                  if (!isDesktop()) return
                  e.preventDefault()
                  void openExternalUrl(url).catch(() => undefined)
                }}
                className="group flex items-center gap-3 px-5 py-3.5 hover:bg-secondary/60 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-gold sm:px-8"
              >
                <span className="flex-1 text-sm font-medium text-foreground">{label}</span>
                <span className="break-all text-right font-mono text-xs text-muted-foreground">{detail}</span>
                <ExternalLink className="size-3.5 shrink-0 text-muted-foreground group-hover:text-foreground" aria-hidden="true" />
              </a>
            </li>
          ))}
        </ul>
      </section>

      <details className="mt-5 px-2 text-xs text-muted-foreground">
        <summary className="w-fit cursor-pointer rounded font-medium hover:text-foreground focus-visible:outline-2 focus-visible:outline-gold">
          {t('technicalDetails')}
        </summary>
        {version && (
          <dl className="mt-3 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5">
            <dt>{t('commit')}</dt>
            <dd className="break-all font-mono">{version.commit || '–'}</dd>
            <dt>{t('buildDate')}</dt>
            <dd className="break-all font-mono">{version.buildDate || '–'}</dd>
          </dl>
        )}
        <h2 className="mt-3 font-medium">{t('techStack')}</h2>
        <ul className="mt-1 flex flex-wrap gap-x-3 gap-y-1">
          {t.raw('techList').map((tech: string) => <li key={tech}>{tech}</li>)}
        </ul>
      </details>

      {showUpdate && <UpdateDialog onClose={() => setShowUpdate(false)} />}
    </div>
  )
}
