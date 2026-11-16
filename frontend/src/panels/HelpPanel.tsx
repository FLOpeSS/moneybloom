import { FUNCTIONS } from './registry'

const KEYS: [string, string][] = [
  ['Ctrl K  or  /', 'Focus the command line'],
  ['AAPL ⏎', 'Load AAPL in the focused panel'],
  ['AAPL GP ⏎', 'Open a function for a security'],
  ['⇧ ⏎', 'Run the command in a new panel'],
  ['Tab / ⇧ Tab', 'Next / previous panel (when not typing)'],
  ['Alt 1 … 9', 'Jump to panel by position'],
  ['Ctrl ⏎', 'Maximise or restore the focused panel'],
  ['Ctrl W', 'Close the focused panel'],
  ['Ctrl ⇧ L', 'Cycle the focused panel’s link colour'],
  ['↑ ↓ ⏎', 'Move through table rows and open one'],
  ['Del', 'Remove a symbol from the watchlist'],
  ['Esc', 'Leave the command line'],
]

export default function HelpPanel() {
  return (
    <div className="panel-scroll help">
      <section>
        <h3>Functions</h3>
        <p className="muted">Type a code alone, or after a ticker: <code>MSFT FA</code>, <code>N</code>, <code>BTC-USD GP</code>, <code>USD-BRL GP</code>, <code>BR CTRY</code>, just <code>brazil</code>, or <code>MAP</code> to pick a country on a world map.</p>
        <table className="dt" aria-label="Functions">
          <tbody>
            {FUNCTIONS.map((f) => (
              <tr key={f.code}>
                <td className="help-code">{f.code}</td>
                <td>{f.title}</td>
                <td className="muted">{f.blurb}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <section>
        <h3>Keyboard</h3>
        <table className="dt" aria-label="Keyboard shortcuts">
          <tbody>
            {KEYS.map(([k, v]) => (
              <tr key={k}>
                <td className="help-key"><kbd>{k}</kbd></td>
                <td>{v}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <section>
        <h3>Linked panels</h3>
        <p className="muted">
          The coloured dot in a panel header is its link group. Panels sharing a colour follow the same security:
          pick a row in a linked watchlist and every chart, profile and news panel in that colour updates.
          Click the dot to change the colour or unlink.
        </p>
      </section>
    </div>
  )
}
