import type { FactoryGraph } from '../lib/factory/types'
import { Card, CardBody, CardTitle, Tooltip } from '@patternfly/react-core'

export function FactoryGraphView({ graph, onSelect }: { graph: FactoryGraph; onSelect?: (id: string) => void }) {
  const w = Math.max(800, Math.max(...graph.nodes.map((n) => (n.x ?? 0) + (n.width ?? 100))) + 40)
  const h = Math.max(240, Math.max(...graph.nodes.map((n) => (n.y ?? 0) + (n.height ?? 60))) + 40)
  return (
    <Card>
      <CardTitle>Blueprint</CardTitle>
      <CardBody>
        <svg width={w} height={h} role="img" aria-label="Factory blueprint graph" style={{ display: 'block', maxWidth: '100%' }}>
          {/* edges */}
          {graph.edges.map((e) => {
            const s = graph.nodes.find((n) => n.id === e.source)!
            const t = graph.nodes.find((n) => n.id === e.target)!
            if (!s || !t) return null
            const x1 = (s.x ?? 0) + (s.width ?? 60)
            const y1 = (s.y ?? 0) + (s.height ?? 30) / 2
            const x2 = t.x ?? 0
            const y2 = (t.y ?? 0) + (t.height ?? 30) / 2
            const midX = (x1 + x2) / 2
            return (
              <g key={e.id}>
                <path d={`M ${x1} ${y1} C ${midX} ${y1}, ${midX} ${y2}, ${x2} ${y2}`} fill="none" stroke={e.isConditional ? '#8a8d90' : '#0066cc'} strokeWidth={2} strokeDasharray={e.isConditional ? '6 4' : undefined} markerEnd="url(#arrow)" />
                {e.when && (
                  <g>
                    <rect x={midX - 40} y={(y1 + y2) / 2 - 10} width={80} height={14} rx={7} fill="#fff" stroke="#d2d2d2" />
                    <Tooltip content={e.when}><text x={midX} y={(y1 + y2) / 2} textAnchor="middle" fontSize={9} fill="#151515" dominantBaseline="middle">{truncate(e.when, 18)}</text></Tooltip>
                  </g>
                )}
              </g>
            )
          })}
          <defs>
            <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M 0 0 L 10 5 L 0 10 z" fill="#0066cc" />
            </marker>
          </defs>
          {/* nodes */}
          {graph.nodes.map((n) => {
            const isStartEnd = n.type === 'start' || n.type === 'end'
            return (
              <g key={n.id} onClick={() => onSelect?.(n.id)} style={{ cursor: onSelect ? 'pointer' : undefined }} tabIndex={0} role="button" aria-label={n.label}>
                {isStartEnd ? (
                  <circle cx={(n.x ?? 0) + 24} cy={(n.y ?? 0) + 24} r={22} fill={n.type === 'start' ? '#0066cc' : '#3e8635'} stroke="#fff" strokeWidth={2} />
                ) : (
                  <rect x={n.x} y={n.y} width={n.width} height={n.height} rx={8} fill="#fff" stroke="#0066cc" strokeWidth={1.5} />
                )}
                <text x={(n.x ?? 0) + (isStartEnd ? 24 : (n.width ?? 100) / 2)} y={(n.y ?? 0) + (isStartEnd ? 28 : (n.height ?? 36) / 2)} textAnchor="middle" fontSize={isStartEnd ? 10 : 11} fontWeight={600} fill={isStartEnd ? '#fff' : '#151515'}>
                  {n.label}
                </text>
                {n.worker && !isStartEnd && (
                  <text x={(n.x ?? 0) + (n.width ?? 100) / 2} y={(n.y ?? 0) + (n.height ?? 36) / 2 + 12} textAnchor="middle" fontSize={9} fill="#6a6e73">
                    {n.worker}
                  </text>
                )}
                {n.gates && n.gates.length > 0 && !isStartEnd && (
                  <g>
                    <rect x={(n.x ?? 0) + (n.width ?? 100) - 14} y={(n.y ?? 0) - 6} width={18} height={18} rx={4} fill="#f0ab00" stroke="#fff" />
                    <text x={(n.x ?? 0) + (n.width ?? 100) - 5} y={(n.y ?? 0) + 6} textAnchor="middle" fontSize={9} fontWeight={700} fill="#fff">
                      {n.gates.length}
                    </text>
                  </g>
                )}
              </g>
            )
          })}
        </svg>
      </CardBody>
    </Card>
  )
}

function truncate(s: string, n: number) {
  return s.length > n ? s.slice(0, n - 1) + '…' : s
}
