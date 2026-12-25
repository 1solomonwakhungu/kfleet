import { Check, Copy, Link2, ShieldCheck, Sparkles } from 'lucide-react'
import { McpQuickConnect } from '@/components/mcp-quick-connect'
import { Section, SectionHeader } from '@/components/section'
import { TonalChip } from '@/components/tonal/chip'
import { SurfaceTile } from '@/components/tonal/surface-tile'
import { siteCopy, type McpGuidedPrompt } from '@/content/siteCopy'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'

const HIGHLIGHT_ICONS = [Sparkles, ShieldCheck, Link2] as const

function GuidedPromptCard({ prompt }: { readonly prompt: McpGuidedPrompt }) {
  const { copied, copy } = useCopyToClipboard('mcp_guided_prompt_copied')

  return (
    <li>
      <button
        type="button"
        onClick={() => void copy(prompt.copyText)}
        className="flex w-full cursor-pointer flex-col gap-2 rounded-[16px] border border-[var(--t-border-subtle)] bg-[var(--t-elevated)] p-4 text-left transition-colors duration-200 hover:border-[var(--t-blue)] hover:bg-[var(--t-surface)]"
      >
        <span className="flex w-full flex-wrap items-center justify-between gap-2">
          <span className="flex flex-wrap items-center gap-2">
            <code className="font-mono text-[13px] font-medium text-[var(--t-blue)]">
              {prompt.name}
            </code>
            <TonalChip tone="blue" className="px-2.5 py-0.5 text-[11px]">
              {prompt.badge}
            </TonalChip>
          </span>
          <span
            aria-hidden="true"
            className="inline-flex shrink-0 items-center gap-1 text-[12px] text-[var(--t-ink-muted)] [&_svg]:size-3.5"
          >
            {copied ? (
              <>
                <Check className="text-[var(--t-chip-mint-fg)]" />
                <span className="font-medium text-[var(--t-chip-mint-fg)]">Copied</span>
              </>
            ) : (
              <>
                <Copy />
                <span>Copy</span>
              </>
            )}
          </span>
        </span>
        <span className="block text-[13.5px] leading-[1.5] text-pretty text-[var(--t-ink-secondary)]">
          {prompt.summary}
        </span>
        <span className="sr-only">Copy {prompt.name} prompt</span>
      </button>
      <span role="status" className="sr-only">
        {copied ? `Copied ${prompt.name} prompt` : ''}
      </span>
    </li>
  )
}

function SamplePrompt({ prompt }: { readonly prompt: string }) {
  const { copied, copy } = useCopyToClipboard('mcp_prompt_copied')

  return (
    <li>
      <button
        type="button"
        onClick={() => void copy(prompt)}
        className="flex w-full cursor-pointer items-start gap-3 rounded-[16px] border border-[var(--t-border-subtle)] bg-[var(--t-elevated)] px-4 py-3 text-left text-[14px] leading-snug text-[var(--t-ink)] transition-colors duration-200 hover:border-[var(--t-blue)] hover:bg-[var(--t-surface)]"
      >
        <span className="sr-only">Copy prompt: </span>
        <span className="flex-1">{prompt}</span>
        <span
          aria-hidden="true"
          className="mt-0.5 flex shrink-0 items-center gap-1 text-[12px] text-[var(--t-ink-muted)] [&_svg]:size-3.5"
        >
          {copied ? (
            <>
              <Check className="text-[var(--t-chip-mint-fg)]" />
              <span className="font-medium text-[var(--t-chip-mint-fg)]">Copied</span>
            </>
          ) : (
            <Copy />
          )}
        </span>
      </button>
      <span role="status" className="sr-only">
        {copied ? 'Prompt copied' : ''}
      </span>
    </li>
  )
}

export function McpSection() {
  const { mcp } = siteCopy

  return (
    <Section id={mcp.id} aria-labelledby="mcp-heading">
      <div className="grid gap-10 lg:grid-cols-2 lg:gap-12">
        <div className="flex min-w-0 flex-col gap-6">
          <SectionHeader
            headingId="mcp-heading"
            eyebrow={mcp.eyebrow}
            title={mcp.title}
            subtitle={mcp.subtitle}
          />

          <ul className="grid gap-2.5 sm:grid-cols-3">
            {mcp.highlights.map((item, index) => {
              const Icon = HIGHLIGHT_ICONS[index] ?? ShieldCheck
              return (
                <li
                  key={item.label}
                  className="flex flex-col gap-1.5 rounded-[18px] border border-[var(--t-border-subtle)] bg-[var(--t-surface)] p-4"
                >
                  <span className="inline-flex items-center gap-1.5 text-[13px] font-medium text-[var(--t-ink)]">
                    <Icon aria-hidden="true" className="h-3.5 w-3.5 shrink-0 text-[var(--t-blue)]" />
                    {item.label}
                  </span>
                  <p className="text-[12.5px] leading-snug text-pretty text-[var(--t-ink-muted)]">
                    {item.detail}
                  </p>
                </li>
              )
            })}
          </ul>

          <SurfaceTile tone="cool" padding="md">
            <McpQuickConnect variant="section" />
          </SurfaceTile>

          <SurfaceTile tone="warm" padding="md" className="flex flex-col gap-4">
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.01em] text-[var(--t-ink)]">
                Guided diagnostic MCP prompts
              </h3>
              <p className="mt-1 text-[13.5px] text-pretty text-[var(--t-ink-muted)]">
                Invoke from your client’s MCP prompt picker or slash menu (e.g.{' '}
                <code className="font-mono text-[12.5px] text-[var(--t-ink-secondary)]">
                  /mcp__kfleet-demo__triage_fleet
                </code>{' '}
                in Claude Code), or select one below to copy.
              </p>
            </div>
            <ul className="flex flex-col gap-2.5">
              {mcp.guidedPrompts.map((prompt) => (
                <GuidedPromptCard key={prompt.name} prompt={prompt} />
              ))}
            </ul>
          </SurfaceTile>

          <SurfaceTile tone="neutral" padding="md" className="flex flex-col gap-4">
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.01em] text-[var(--t-ink)]">
                Prompts to try
              </h3>
              <p className="mt-1 text-[13.5px] text-[var(--t-ink-muted)]">
                Select a prompt to copy it.
              </p>
            </div>
            <ul className="flex flex-col gap-2.5">
              {mcp.samplePrompts.map((prompt) => (
                <SamplePrompt key={prompt} prompt={prompt} />
              ))}
            </ul>
          </SurfaceTile>
        </div>

        <SurfaceTile
          tone="white"
          bordered
          padding="none"
          className="min-w-0 self-start overflow-hidden"
        >
          <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-[var(--t-border-subtle)] bg-[var(--t-surface)] px-6 py-4">
            <h3 className="text-[16px] font-medium tracking-[-0.015em] text-[var(--t-ink)]">
              {mcp.tools.length} read-only MCP tools
            </h3>
            <div className="flex flex-wrap items-center gap-1.5">
              <TonalChip tone="mint" className="font-mono text-[11px]">
                readOnlyHint: true
              </TonalChip>
              <TonalChip tone="blue" className="font-mono text-[11px]">
                stdio
              </TonalChip>
            </div>
          </div>
          <ul className="divide-y divide-[var(--t-border-subtle)]">
            {mcp.tools.map((tool) => (
              <li
                key={tool.name}
                className="flex flex-col gap-1 px-6 py-3 transition-colors duration-150 hover:bg-[var(--t-surface)]/70"
              >
                <div className="flex items-center justify-between gap-3">
                  <code className="font-mono text-[13px] font-medium text-[var(--t-ink)]">
                    {tool.name}
                  </code>
                  <TonalChip tone="neutral" className="px-2.5 py-0.5 text-[11px]">
                    {tool.category}
                  </TonalChip>
                </div>
                <p className="text-[13px] leading-[1.48] text-pretty text-[var(--t-ink-secondary)]">
                  {tool.summary}
                </p>
              </li>
            ))}
          </ul>
        </SurfaceTile>
      </div>
    </Section>
  )
}
