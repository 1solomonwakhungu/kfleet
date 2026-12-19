import * as React from 'react'
import { Check, Copy, Terminal } from 'lucide-react'
import { TonalChip } from '@/components/tonal/chip'
import { siteCopy, type McpClientId, type McpHubTarget } from '@/content/siteCopy'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { tokenize, type CodeTokenKind } from '@/lib/highlight'
import { capture } from '@/lib/posthog'
import { cn } from '@/lib/utils'

const TOKEN_CLASS: Record<CodeTokenKind, string | undefined> = {
  key: 'text-[var(--t-blue)]',
  flag: 'text-[var(--t-blue)]',
  string: 'text-[var(--t-chip-mint-fg)]',
  variable: 'text-[var(--t-chip-warning-fg)]',
  punctuation: 'text-[var(--t-ink-muted)]',
  plain: undefined,
}

interface McpQuickConnectProps {
  /** 'hero' renders the centered inline quick-connect strip; 'section' renders full-width inside McpSection. */
  readonly variant: 'hero' | 'section'
  readonly className?: string
}

export function McpQuickConnect({ variant, className }: McpQuickConnectProps) {
  const { mcpQuickConnect } = siteCopy.hero
  const instanceId = React.useId()
  const tabRefs = React.useRef<Array<HTMLButtonElement | null>>([])
  const [clientId, setClientId] = React.useState<McpClientId>(mcpQuickConnect.clients[0].id)
  const [target, setTarget] = React.useState<McpHubTarget>('demo')
  const [copiedCode, setCopiedCode] = React.useState<string | null>(null)
  const [copyFailed, setCopyFailed] = React.useState(false)
  const copyEvent = variant === 'hero' ? 'hero_mcp_config_copied' : 'mcp_command_copied'
  const { copied, copy } = useCopyToClipboard(copyEvent)

  const clients = mcpQuickConnect.clients
  const activeClient = clients.find((client) => client.id === clientId) ?? clients[0]
  const code = target === 'demo' ? activeClient.demoCode : activeClient.selfHostedCode
  const isCurrentCopied = copied && copiedCode === code
  const isSingleLine = !code.includes('\n')
  const helperNote =
    target === 'demo' ? mcpQuickConnect.demoNote : mcpQuickConnect.selfHostedNote
  const targetLabel =
    target === 'demo' ? mcpQuickConnect.demoTargetLabel : mcpQuickConnect.selfHostedTargetLabel

  const getTabId = (id: McpClientId) => `${instanceId}-tab-${id}`
  const panelId = `${instanceId}-panel`

  const handleSelectClient = (nextClientId: McpClientId) => {
    setClientId(nextClientId)
    setCopyFailed(false)
    capture(variant === 'hero' ? `hero_mcp_client_${nextClientId}` : `mcp_tab_${nextClientId}`)
  }

  const handleSelectTarget = (nextTarget: McpHubTarget) => {
    setTarget(nextTarget)
    setCopyFailed(false)
    capture(variant === 'hero' ? `hero_mcp_target_${nextTarget}` : `mcp_target_${nextTarget}`)
  }

  const handleTabKeyDown = (event: React.KeyboardEvent<HTMLButtonElement>, index: number) => {
    let nextIndex: number | null = null
    if (event.key === 'ArrowRight') {
      nextIndex = (index + 1) % clients.length
    } else if (event.key === 'ArrowLeft') {
      nextIndex = (index - 1 + clients.length) % clients.length
    } else if (event.key === 'Home') {
      nextIndex = 0
    } else if (event.key === 'End') {
      nextIndex = clients.length - 1
    }

    if (nextIndex === null) {
      return
    }
    event.preventDefault()
    handleSelectClient(clients[nextIndex].id)
    tabRefs.current[nextIndex]?.focus()
  }

  const handleCopy = () => {
    void copy(code).then((ok) => {
      if (ok) {
        setCopiedCode(code)
        setCopyFailed(false)
      } else {
        setCopyFailed(true)
      }
    })
  }

  return (
    <div
      className={cn(
        'flex w-full min-w-0 flex-col',
        variant === 'hero' ? 'mx-auto max-w-3xl items-center gap-3.5' : 'gap-4',
        className,
      )}
    >
      <div
        className={cn(
          'flex flex-wrap items-center gap-2',
          variant === 'hero' ? 'justify-center' : 'justify-start',
        )}
      >
        {variant === 'hero' ? (
          <span className="inline-flex items-center gap-1.5 text-[13px] font-medium text-[var(--t-ink-muted)]">
            <Terminal aria-hidden="true" className="h-3.5 w-3.5 text-[var(--t-blue)]" />
            {mcpQuickConnect.promptLabel}
          </span>
        ) : null}

        <div
          role="tablist"
          aria-label="MCP client"
          className={cn(
            'flex flex-wrap items-center gap-1.5',
            variant === 'hero' ? 'justify-center' : 'justify-start',
          )}
        >
          {clients.map((client, index) => {
            const active = client.id === activeClient.id
            return (
              <button
                key={client.id}
                ref={(el) => {
                  tabRefs.current[index] = el
                }}
                id={getTabId(client.id)}
                type="button"
                role="tab"
                aria-selected={active}
                aria-controls={panelId}
                tabIndex={active ? 0 : -1}
                onClick={() => handleSelectClient(client.id)}
                onKeyDown={(event) => handleTabKeyDown(event, index)}
                className={cn(
                  'cursor-pointer rounded-full px-3.5 py-1.5 text-[12.5px] font-medium transition-all duration-200 [transition-timing-function:var(--t-ease)] active:scale-[0.98]',
                  active
                    ? 'bg-[var(--t-ink)] text-[var(--t-bg)]'
                    : 'border border-[var(--t-border-subtle)] bg-[var(--t-elevated)] text-[var(--t-ink-secondary)] hover:border-[var(--t-border)] hover:bg-[var(--t-blue-tint)] hover:text-[var(--t-ink)]',
                )}
              >
                {client.label}
              </button>
            )
          })}
        </div>
      </div>

      <div
        id={panelId}
        role="tabpanel"
        aria-labelledby={getTabId(activeClient.id)}
        className="w-full min-w-0 overflow-hidden rounded-[20px] border border-[var(--t-border-subtle)] bg-[var(--t-elevated)] text-left"
      >
        <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-[var(--t-border-subtle)] bg-[var(--t-surface)]/80 px-3.5 py-2.5">
          <div
            role="group"
            aria-label="Target kfleet hub"
            className="inline-flex flex-wrap items-center gap-1 rounded-2xl border border-[var(--t-border-subtle)] bg-[var(--t-surface-muted)] p-0.5 sm:rounded-full"
          >
            <button
              type="button"
              aria-pressed={target === 'demo'}
              onClick={() => handleSelectTarget('demo')}
              className={cn(
                'inline-flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 text-[12px] font-medium transition-colors duration-150',
                target === 'demo'
                  ? 'bg-[var(--t-elevated)] text-[var(--t-ink)]'
                  : 'text-[var(--t-ink-muted)] hover:text-[var(--t-ink)]',
              )}
            >
              <span
                aria-hidden="true"
                className="h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--t-chip-mint-fg)]"
              />
              <span>{mcpQuickConnect.demoTargetLabel}</span>
            </button>

            <button
              type="button"
              aria-pressed={target === 'self-hosted'}
              onClick={() => handleSelectTarget('self-hosted')}
              className={cn(
                'cursor-pointer rounded-full px-3 py-1 text-[12px] font-medium transition-colors duration-150',
                target === 'self-hosted'
                  ? 'bg-[var(--t-elevated)] text-[var(--t-ink)]'
                  : 'text-[var(--t-ink-muted)] hover:text-[var(--t-ink)]',
              )}
            >
              {mcpQuickConnect.selfHostedTargetLabel}
            </button>
          </div>

          <div className="flex items-center gap-2">
            <span className="hidden font-mono text-[11.5px] text-[var(--t-ink-muted)] sm:inline">
              {activeClient.fileHint}
            </span>
            {target === 'demo' ? (
              <TonalChip tone="mint" className="hidden px-2.5 py-0.5 text-[11px] md:inline-flex">
                {mcpQuickConnect.demoTargetBadge}
              </TonalChip>
            ) : null}
            <button
              type="button"
              onClick={handleCopy}
              aria-label={`Copy ${activeClient.label} ${targetLabel} config`}
              className={cn(
                'inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-3 py-1 text-[12px] font-medium transition-colors duration-150 active:scale-[0.98]',
                isCurrentCopied
                  ? 'border-[var(--t-chip-mint-fg)]/35 bg-[var(--t-surface-mint)] text-[var(--t-chip-mint-fg)]'
                  : 'border-[var(--t-border-subtle)] bg-[var(--t-elevated)] text-[var(--t-ink-secondary)] hover:border-[var(--t-border)] hover:bg-[var(--t-surface-muted)] hover:text-[var(--t-ink)]',
              )}
            >
              {isCurrentCopied ? (
                <>
                  <Check aria-hidden="true" className="h-3.5 w-3.5 shrink-0" />
                  <span>Copied</span>
                </>
              ) : (
                <>
                  <Copy aria-hidden="true" className="h-3.5 w-3.5 shrink-0" />
                  <span>Copy</span>
                </>
              )}
            </button>
            <span role="status" className="sr-only">
              {isCurrentCopied
                ? `Copied ${activeClient.label} ${targetLabel} config`
                : copyFailed
                  ? 'Copy failed — select and copy manually'
                  : ''}
            </span>
          </div>
        </div>

        <pre
          className={cn(
            'scrollbar-subtle p-4 font-mono text-[12.5px] leading-[1.65] text-[var(--t-ink)] sm:text-[13px]',
            isSingleLine ? 'wrap-break-word whitespace-pre-wrap' : 'overflow-x-auto',
          )}
        >
          <code>
            {tokenize(code, activeClient.language).map((token, index) => (
              <span key={index} className={TOKEN_CLASS[token.kind]}>
                {token.text}
              </span>
            ))}
          </code>
        </pre>

        <div className="border-t border-[var(--t-border-subtle)] bg-[var(--t-surface)]/55 px-4 py-2 text-[12px] leading-snug break-words text-pretty text-[var(--t-ink-muted)]">
          {copyFailed ? (
            <p className="mb-1 font-medium text-[var(--t-chip-danger-fg)]">
              Copy failed — select and copy manually.
            </p>
          ) : null}
          <p>{helperNote}</p>
        </div>
      </div>
    </div>
  )
}
