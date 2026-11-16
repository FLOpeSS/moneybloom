import { useState } from 'react'
import { useProfile } from '../api/client'
import type { Profile } from '../api/types'
import { Empty, QueryView } from '../components/States'
import type { FnCode } from '../state/workspace'
import type { PanelProps } from './registry'

const ACTIONS: { fn: FnCode; label: string }[] = [
  { fn: 'GP', label: 'Price chart' },
  { fn: 'FA', label: 'Financials' },
  { fn: 'N', label: 'News' },
  { fn: 'FIL', label: 'Filings' },
]

export default function DescriptionPanel({ panel, open, width }: PanelProps) {
  const symbol = panel.symbol
  const query = useProfile(symbol)

  if (!symbol) return <Empty title="No security loaded" hint="Type a ticker such as AAPL and press Enter" />

  return (
    <div className="panel-scroll des">
      <QueryView
        query={query}
        isEmpty={(d) => !d.keyStats?.length && !d.description}
        empty={<Empty title={`No company data for ${symbol}`} hint="This ticker has no profile on file" />}
      >
        {(profile) => <ProfileBody profile={profile} symbol={symbol} open={open} wide={width > 480} />}
      </QueryView>
    </div>
  )
}

function ProfileBody({
  profile, symbol, open, wide,
}: {
  profile: Profile
  symbol: string
  open: PanelProps['open']
  wide: boolean
}) {
  const [expanded, setExpanded] = useState(false)
  const meta = [profile.sector, profile.industry, profile.exchange].filter(Boolean).join(' · ')
  const desc = profile.description
  const long = desc.length > 600
  const clamped = long && !expanded

  return (
    <>
      <h2 className="des-name">{profile.name}</h2>
      {meta && <div className="des-meta">{meta}</div>}

      {profile.keyStats?.length ? (
        <dl className={`des-grid${wide ? ' wide' : ''}`}>
          {profile.keyStats.map((kv) => (
            <div className="des-row" key={kv.label}>
              <dt>{kv.label}</dt>
              <dd className="num">{kv.value}</dd>
            </div>
          ))}
        </dl>
      ) : null}

      {profile.website && (
        <a className="des-site" href={profile.website} target="_blank" rel="noreferrer">
          {profile.website}
        </a>
      )}

      {desc && (
        <div className="des-desc-wrap">
          <p className={`des-desc${clamped ? ' clamp' : ''}`}>{desc}</p>
          {long && (
            <button className="btn des-more" onClick={() => setExpanded((v) => !v)}>
              {expanded ? 'Show less' : 'Show more'}
            </button>
          )}
        </div>
      )}

      <div className="des-actions">
        {ACTIONS.map((a) => (
          <button key={a.fn} className="btn" onClick={() => open(a.fn, symbol, { newPanel: true })}>
            {a.label}
          </button>
        ))}
      </div>
    </>
  )
}
