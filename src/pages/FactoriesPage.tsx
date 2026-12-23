import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { PageSection, Title, Toolbar, ToolbarContent, ToolbarItem, SearchInput, Button, Card, CardBody, EmptyState, Spinner, Alert, Bullseye } from '@patternfly/react-core'
import { Table, Thead, Tr, Th, Tbody, Td } from '@patternfly/react-table'
import type { FactorySummary } from '../lib/factory/types'
import { listFactories } from '../lib/api'

const MOCK: FactorySummary[] = [
  { name: 'demo-factory', displayName: 'Demo Factory', phase: 'Ready', conditions: [], components: { workers: 2, runners: 1, automations: 1, webhooks: 0, stages: 4 }, creationTimestamp: new Date().toISOString(), uid: 'mock-1' },
  { name: 'acme-pipelines', displayName: 'ACME Pipelines', phase: 'Pending', conditions: [], components: { workers: 1, runners: 1, automations: 0, webhooks: 1, stages: 3 }, creationTimestamp: new Date().toISOString(), uid: 'mock-2' },
]

export function FactoriesPage() {
  const [items, setItems] = useState<FactorySummary[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [q, setQ] = useState('')

  useEffect(() => {
    listFactories().then(setItems).catch((e) => {
      setError(String(e))
      // fallback to mock for demo UX when API not yet deployed
      setItems(MOCK)
    })
  }, [])

  const filtered = (items ?? []).filter((f) => !q || f.name.includes(q.toLowerCase()) || (f.displayName ?? '').toLowerCase().includes(q.toLowerCase()))

  return (
    <>
      <PageSection>
        <Title headingLevel="h1">Factories</Title>
      </PageSection>
      <PageSection>
        <Toolbar>
          <ToolbarContent>
            <ToolbarItem><SearchInput placeholder="Filter by name" value={q} onChange={(_, v) => setQ(v)} onClear={() => setQ('')} /></ToolbarItem>
            <ToolbarItem align={{ default: 'alignEnd' }}><Button component={(p: unknown) => <Link to="/factories/import" {...(p as object)} /> as never} variant="primary">Import Factory</Button></ToolbarItem>
          </ToolbarContent>
        </Toolbar>

        {error && <Alert variant="warning" isInline title={`API unavailable — showing mock data: ${error}`} style={{ marginBottom: 16 }} />}

        {!items ? (
          <Bullseye><Spinner /></Bullseye>
        ) : filtered.length === 0 ? (
          <Card><CardBody><EmptyState headingLevel="h4" titleText="No factories" /></CardBody></Card>
        ) : (
          <Card>
            <Table variant="compact">
              <Thead><Tr><Th>Name</Th><Th>Phase</Th><Th>Workers</Th><Th>Runners</Th><Th>Stages</Th><Th>Created</Th></Tr></Thead>
              <Tbody>
                {filtered.map((f) => (
                  <Tr key={f.name}>
                    <Td><Link to={`/factories/${f.name}`}>{f.name}</Link>{f.displayName && ` — ${f.displayName}`}</Td>
                    <Td>{phaseLabel(f.phase)}</Td>
                    <Td>{f.components.workers}</Td>
                    <Td>{f.components.runners}</Td>
                    <Td>{f.components.stages}</Td>
                    <Td>{new Date(f.creationTimestamp).toLocaleString()}</Td>
                  </Tr>
                ))}
              </Tbody>
            </Table>
          </Card>
        )}
      </PageSection>
    </>
  )
}

function phaseLabel(p: FactorySummary['phase']) {
  const color = p === 'Ready' ? 'green' : p === 'Failed' ? 'red' : 'gold'
  return <span style={{ color: `var(--pf-t--global--color--status--${color}--default, #000)` }}>{p}</span>
}
