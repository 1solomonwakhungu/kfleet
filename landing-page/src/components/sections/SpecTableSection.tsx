import { Check } from 'lucide-react'
import { Section, SectionHeader } from '@/components/section'
import { siteCopy } from '@/content/siteCopy'

export function SpecTableSection() {
  const { specs } = siteCopy
  const [specCol, valueCol, notesCol] = specs.columns

  return (
    <Section id={specs.id} aria-labelledby="specs-heading">
      <SectionHeader
        headingId="specs-heading"
        eyebrow={specs.eyebrow}
        title={specs.title}
        subtitle={specs.subtitle}
      />

      <div className="mt-10 overflow-hidden rounded-[var(--t-radius-card)] border border-[var(--t-border-subtle)] bg-[var(--t-bg)]">
        <div
          role="region"
          aria-labelledby="specs-heading"
          tabIndex={0}
          className="scrollbar-subtle overflow-x-auto focus-visible:-outline-offset-2"
        >
          <table className="w-full min-w-[44rem] border-collapse text-left">
            <thead>
              <tr className="border-b border-[var(--t-border-subtle)] bg-[var(--t-surface)] text-[13px] font-medium text-[var(--t-ink-muted)]">
                <th scope="col" className="w-[24%] py-4 pr-4 pl-6 font-medium">
                  {specCol}
                </th>
                <th
                  scope="col"
                  className="w-[30%] bg-[var(--t-surface-sky)]/70 px-4 py-4 font-medium text-[var(--t-blue-hover)] shadow-[inset_0_2px_0_0_var(--t-blue)]"
                >
                  {valueCol}
                </th>
                <th scope="col" className="px-4 py-4 pr-6 font-medium text-[var(--t-ink)]">
                  {notesCol}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--t-border-subtle)] text-[13.5px]">
              {specs.rows.map((row) => (
                <tr
                  key={row.specification}
                  className="transition-colors duration-150 hover:bg-[var(--t-surface)]/55"
                >
                  <th
                    scope="row"
                    className="py-4 pr-4 pl-6 align-top text-[14px] font-medium whitespace-normal text-[var(--t-ink-muted)]"
                  >
                    {row.specification}
                  </th>
                  <td className="bg-[var(--t-surface-sky)]/45 px-4 py-4 align-top leading-snug font-medium text-[var(--t-ink)]">
                    <span className="inline-flex items-start gap-2">
                      <Check
                        aria-hidden="true"
                        className="mt-0.5 h-4 w-4 shrink-0 text-[var(--t-chip-mint-fg)]"
                      />
                      <span>{row.value}</span>
                    </span>
                  </td>
                  <td className="px-4 py-4 pr-6 align-top leading-snug text-[var(--t-ink-secondary)]">
                    {row.notes}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <div className="border-t border-[var(--t-border-subtle)] bg-[var(--t-surface)]/65 px-6 py-4">
          <p className="text-[13px] text-pretty text-[var(--t-ink-muted)]">{specs.updatedLabel}</p>
        </div>
      </div>
    </Section>
  )
}
