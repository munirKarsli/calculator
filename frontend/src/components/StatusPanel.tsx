import type { ReactNode } from 'react'
import type { BackendCheck, CheckState, CheckTone } from '../hooks/useBackendStatus'
import {
  ActivityIcon,
  AlertTriangleIcon,
  CheckCircleIcon,
  KeyIcon,
  LoaderIcon,
  RefreshIcon,
  XCircleIcon,
} from './Icons'

interface StatusPanelProps {
  health: BackendCheck
  ping: BackendCheck
  isChecking: boolean
  lastCheckedAt: number | null
  onRecheck: () => void
  baseUrl: string
  apiKeyConfigured: boolean
}

type SummaryTone = 'neutral' | 'positive' | 'warning' | 'danger'

interface Summary {
  tone: SummaryTone
  title: string
  detail?: string
}

const TONE_STYLES: Record<CheckTone, { card: string; tile: string; pill: string }> = {
  neutral: {
    card: 'border-white/10 bg-white/[0.025]',
    tile: 'border-sky-300/20 bg-sky-300/[0.08] text-sky-200',
    pill: 'border-sky-300/25 bg-sky-300/10 text-sky-100',
  },
  positive: {
    card: 'border-teal-300/20 bg-teal-300/[0.03]',
    tile: 'border-teal-300/25 bg-teal-300/10 text-teal-200',
    pill: 'border-teal-300/25 bg-teal-300/10 text-teal-100',
  },
  warning: {
    card: 'border-amber-300/20 bg-amber-300/[0.035]',
    tile: 'border-amber-300/25 bg-amber-300/10 text-amber-200',
    pill: 'border-amber-300/25 bg-amber-300/10 text-amber-100',
  },
  danger: {
    card: 'border-rose-300/20 bg-rose-400/[0.035]',
    tile: 'border-rose-300/25 bg-rose-400/10 text-rose-200',
    pill: 'border-rose-300/25 bg-rose-400/10 text-rose-100',
  },
}

const SUMMARY_STYLES: Record<SummaryTone, string> = {
  neutral: 'border-sky-300/20 bg-sky-300/[0.06] text-slate-100',
  positive: 'border-teal-300/20 bg-teal-300/[0.07] text-teal-50',
  warning: 'border-amber-300/20 bg-amber-300/[0.07] text-amber-50',
  danger: 'border-rose-300/20 bg-rose-400/[0.07] text-rose-50',
}

const SUMMARY_ICON_STYLES: Record<SummaryTone, string> = {
  neutral: 'text-sky-300',
  positive: 'text-teal-300',
  warning: 'text-amber-300',
  danger: 'text-rose-300',
}

function summarise(health: BackendCheck, ping: BackendCheck, isChecking: boolean): Summary {
  if (isChecking) {
    return { tone: 'neutral', title: 'Running connection checks…' }
  }

  const healthOk = health.state === 'ok'
  const pingOk = ping.state === 'ok'

  if (healthOk && pingOk) {
    return {
      tone: 'positive',
      title: 'All checks passed',
      detail: 'The API is reachable and the configured key was accepted.',
    }
  }
  if (healthOk && ping.code === 'missing_api_key') {
    return { tone: 'warning', title: 'The API is reachable — add an API key' }
  }
  if (healthOk) {
    return {
      tone: ping.tone === 'warning' ? 'warning' : 'danger',
      title: 'The API is reachable, but the key check failed',
    }
  }
  if (pingOk) {
    return { tone: 'danger', title: 'The key check passed, but the health check failed' }
  }
  return { tone: 'danger', title: 'Both checks failed' }
}

function StateIcon({
  state,
  tone,
  className,
}: {
  state: CheckState
  tone: CheckTone
  className?: string
}) {
  if (state === 'checking') {
    return <LoaderIcon className={`${className ?? ''} motion-safe:animate-spin`} />
  }
  if (tone === 'positive') {
    return <CheckCircleIcon className={className} />
  }
  if (tone === 'warning') {
    return <AlertTriangleIcon className={className} />
  }
  return <XCircleIcon className={className} />
}

function SummaryIcon({ tone }: { tone: SummaryTone }) {
  const className = `h-4 w-4 ${SUMMARY_ICON_STYLES[tone]}`
  if (tone === 'neutral') {
    return <LoaderIcon className={`${className} motion-safe:animate-spin`} />
  }
  if (tone === 'positive') {
    return <CheckCircleIcon className={className} />
  }
  if (tone === 'warning') {
    return <AlertTriangleIcon className={className} />
  }
  return <XCircleIcon className={className} />
}

interface StatusCheckCardProps {
  id: string
  title: string
  endpoint: string
  access: string
  icon: ReactNode
  check: BackendCheck
}

function StatusCheckCard({ id, title, endpoint, access, icon, check }: StatusCheckCardProps) {
  const tone = TONE_STYLES[check.tone]
  const meta =
    check.state === 'error'
      ? [check.httpStatus ? `HTTP ${check.httpStatus}` : null, check.code ?? null].filter(
          (item): item is string => item !== null,
        )
      : []

  return (
    <article
      aria-labelledby={`${id}-title`}
      className={`rounded-2xl border p-4 transition-colors duration-200 sm:p-5 ${tone.card}`}
    >
      <div className="flex items-start gap-3.5">
        <span
          className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border ${tone.tile}`}
        >
          {icon}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-2">
            <div className="min-w-0">
              <h3 id={`${id}-title`} className="text-sm font-semibold tracking-tight text-white">
                {title}
              </h3>
              <p className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono text-[11px] text-slate-400">
                <span className="text-slate-300">{endpoint}</span>
                <span aria-hidden="true" className="text-slate-600">
                  ·
                </span>
                <span>{access}</span>
              </p>
            </div>
            <span
              className={`inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium leading-none ${tone.pill}`}
            >
              <StateIcon state={check.state} tone={check.tone} className="h-3.5 w-3.5" />
              {check.label}
            </span>
          </div>

          <p className="mt-2.5 text-[13px] leading-relaxed text-slate-300">{check.detail}</p>

          {meta.length > 0 ? (
            <ul aria-label="Error details" className="mt-2.5 flex flex-wrap items-center gap-1.5">
              {meta.map((item) => (
                <li
                  key={item}
                  className="rounded-md border border-white/10 bg-black/30 px-1.5 py-0.5 font-mono text-[10px] leading-none text-slate-300"
                >
                  {item}
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      </div>
    </article>
  )
}

function formatCheckedTime(timestamp: number): string {
  return new Date(timestamp).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

export function StatusPanel({
  health,
  ping,
  isChecking,
  lastCheckedAt,
  onRecheck,
  baseUrl,
  apiKeyConfigured,
}: StatusPanelProps) {
  const summary = summarise(health, ping, isChecking)

  return (
    <section
      id="system-status"
      aria-labelledby="status-heading"
      className="relative min-w-0 overflow-hidden rounded-3xl border border-white/10 bg-panel/90 p-5 shadow-2xl shadow-black/50 backdrop-blur-xl sm:p-6"
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -right-24 -top-28 h-64 w-64 rounded-full bg-teal-400/10 blur-3xl"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -bottom-32 -left-24 h-64 w-64 rounded-full bg-indigo-500/10 blur-3xl"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-8 top-0 h-px bg-linear-to-r from-transparent via-teal-200/40 to-transparent"
      />

      <div className="relative">
        <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-4 sm:flex-nowrap">
          <div className="min-w-0 sm:flex-1">
            <p className="font-mono text-[10px] font-medium uppercase tracking-[0.2em] text-teal-300">
              Live connectivity
            </p>
            <h2 id="status-heading" className="mt-2 text-2xl font-semibold tracking-tight text-white">
              System status
            </h2>
            <p className="mt-1.5 max-w-xs text-[13px] leading-relaxed text-slate-400">
              Two requests to the Go API: an open health check and a key-protected ping.
            </p>
          </div>
          <button
            type="button"
            onClick={onRecheck}
            className="inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-full border border-teal-300/30 bg-teal-300/10 px-4 text-sm font-medium text-teal-50 transition-colors hover:border-teal-200/50 hover:bg-teal-300/15 active:bg-teal-300/20"
          >
            <RefreshIcon className={`h-4 w-4 ${isChecking ? 'motion-safe:animate-spin' : ''}`} />
            Recheck
          </button>
        </div>

        <div role="status" aria-live="polite" className="mt-5 space-y-3">
          <div
            className={`flex items-start gap-2.5 rounded-2xl border px-4 py-3 ${SUMMARY_STYLES[summary.tone]}`}
          >
            <span className="mt-0.5 shrink-0">
              <SummaryIcon tone={summary.tone} />
            </span>
            <div className="min-w-0">
              <p className="text-sm font-medium leading-snug">{summary.title}</p>
              {summary.detail ? (
                <p className="mt-0.5 text-[13px] leading-relaxed opacity-80">{summary.detail}</p>
              ) : null}
            </div>
          </div>

          <StatusCheckCard
            id="health-check"
            title="Backend health"
            endpoint="GET /healthz"
            access="public"
            icon={<ActivityIcon className="h-5 w-5" />}
            check={health}
          />
          <StatusCheckCard
            id="ping-check"
            title="API key check"
            endpoint="GET /api/v1/ping"
            access="X-API-Key"
            icon={<KeyIcon className="h-5 w-5" />}
            check={ping}
          />
        </div>

        <div className="mt-5 flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-white/[0.07] pt-4 font-mono text-[10px] text-slate-400">
          <span className="inline-flex min-w-0 items-center gap-1.5">
            <span className="uppercase tracking-[0.12em]">API</span>
            <span className="break-all text-slate-300">{baseUrl}</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span
              aria-hidden="true"
              className={`h-1.5 w-1.5 rounded-full ${apiKeyConfigured ? 'bg-teal-300' : 'bg-amber-300'}`}
            />
            <span className={apiKeyConfigured ? 'text-slate-300' : 'text-amber-200'}>
              {apiKeyConfigured ? 'Key configured' : 'Key missing'}
            </span>
          </span>
          <span className="sm:ml-auto">
            {lastCheckedAt !== null ? `Checked ${formatCheckedTime(lastCheckedAt)}` : 'Awaiting result'}
          </span>
        </div>
      </div>
    </section>
  )
}
