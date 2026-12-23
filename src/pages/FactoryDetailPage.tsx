import { useEffect, useState } from 'react'
import { useParams, Link } from 'react-router'
import { PageSection, Title, Card, CardBody, CardTitle, Grid, GridItem, Tabs, Tab, TabTitleText, Alert, Spinner, Bullseye, Button, Content, Label, CodeBlock, CodeBlockCode } from '@patternfly/react-core'
import { Table, Thead, Tr, Th, Tbody, Td } from '@patternfly/react-table'
import { getFactory } from '../lib/api'
import type { Factory } from '../lib/factory/types'
import { deriveGraph, layoutGraph } from '../lib/factory/graph'
import { FactoryGraphView } from '../components/FactoryGraph'

const TAB_ORDER = ['overview', 'blueprint', 'workers', 'runners', 'automations', 'webhooks', 'yaml'] as const

export function FactoryDetailPage() {
  const { name, tab } = useParams<{ name: string; tab?: string }>()
  const active = (tab as typeof TAB_ORDER[number]) ?? 'overview'
  const [factory, setFactory] = useState<Factory | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!name) return
    getFactory(name).then(setFactory).catch((e) => setError(String(e)))
  }, [name])

  if (error) return <PageSection><Alert variant="danger" title={error} /></PageSection>
  if (!factory) return <PageSection><Bullseye><Spinner /></Bullseye></PageSection>

  return (
    <>
      <PageSection>
        <Title headingLevel="h1">{factory.name} <Label>{factory.status.phase}</Label></Title>
        <Content component="p">{factory.displayName ?? factory.spec.displayName ?? ''}</Content>
        <Button component={(p: unknown) => <Link to="/factories" {...(p as object)} /> as never} variant="link">← Back to factories</Button>
      </PageSection>

      <PageSection isFilled>
        <Tabs activeKey={active} onSelect={() => (window.location.hash = '')} aria-label="Factory tabs">
          {TAB_ORDER.map((t) => (
            <Tab key={t} eventKey={t} title={<TabTitleText><Link to={`/factories/${name}/${t === 'overview' ? '' : t}`.replace(/\/$/, '')}>{label(t)}</Link></TabTitleText>} />
          ))}
        </Tabs>

        {active === 'overview' && <OverviewTab factory={factory} />}
        {active === 'blueprint' && <BlueprintTab factory={factory} />}
        {active === 'workers' && <WorkersTab factory={factory} />}
        {active === 'runners' && <RunnersTab factory={factory} />}
        {active === 'automations' && <AutomationsTab factory={factory} />}
        {active === 'webhooks' && <WebhooksTab factory={factory} />}
        {active === 'yaml' && <YamlTab factory={factory} />}
      </PageSection>
    </>
  )
}

function label(t: string) {
  return t[0].toUpperCase() + t.slice(1)
}

function OverviewTab({ factory }: { factory: Factory }) {
  return (
    <Grid hasGutter style={{ marginTop: 16 }}>
      <GridItem span={4}><Card><CardTitle>Details</CardTitle><CardBody><Content component="p"><strong>UID</strong>: {factory.uid}</Content><Content component="p"><strong>Created</strong>: {new Date(factory.creationTimestamp).toLocaleString()}</Content><Content component="p"><strong>Phase</strong>: {factory.status.phase}</Content></CardBody></Card></GridItem>
      <GridItem span={4}><Card><CardTitle>Status</CardTitle><CardBody>{factory.status.conditions.length === 0 ? <Alert variant="info" isInline title="No conditions yet" /> : factory.status.conditions.map((c) => <Alert key={c.type} variant={c.status === 'True' ? 'success' : 'warning'} isInline title={`${c.type}: ${c.status}`}><p>{c.message}</p></Alert>)}</CardBody></Card></GridItem>
      <GridItem span={4}><Card><CardTitle>Components</CardTitle><CardBody><Table variant="compact"><Tbody><Tr><Td>Workers</Td><Td>{factory.status.components.workers}</Td></Tr><Tr><Td>Runners</Td><Td>{factory.status.components.runners}</Td></Tr><Tr><Td>Stages</Td><Td>{factory.status.components.stages}</Td></Tr><Tr><Td>Automations</Td><Td>{factory.status.components.automations}</Td></Tr></Tbody></Table></CardBody></Card></GridItem>
      {factory.status.validationErrors.length > 0 && (
        <GridItem span={12}><Alert variant="danger" title="Validation errors">{factory.status.validationErrors.map((e) => <div key={e.path}>{e.path}: {e.message}</div>)}</Alert></GridItem>
      )}
    </Grid>
  )
}

function BlueprintTab({ factory }: { factory: Factory }) {
  const bp = factory.spec.factorySpec?.blueprint
  const graph = bp ? layoutGraph(deriveGraph(bp)!) : factory.status.blueprintGraph ? layoutGraph(factory.status.blueprintGraph) : undefined
  if (!graph) return <Empty>No blueprint defined for this factory. Add a <code>blueprint</code> to <code>factory.yaml</code>.</Empty>
  return <div style={{ marginTop: 16 }}><FactoryGraphView graph={graph} onSelect={(id) => alert(`Stage ${id} — drawer todo`)} /></div>
}

function WorkersTab({ factory }: { factory: Factory }) {
  const files = factory.spec.source.inline?.files ?? {}
  const workers = Object.keys(files).filter((p) => p.startsWith('workers/') && p.endsWith('/worker.md'))
  if (workers.length === 0) return <Empty>No workers defined. Add <code>workers/&lt;name&gt;/worker.md</code>.</Empty>
  return (
    <Card style={{ marginTop: 16 }}>
      <Table variant="compact"><Thead><Tr><Th>Path</Th><Th>Preview</Th></Tr></Thead><Tbody>{workers.map((w) => <Tr key={w}><Td>{w}</Td><Td>{files[w].slice(0, 120)}…</Td></Tr>)}</Tbody></Table>
    </Card>
  )
}
function RunnersTab({ factory }: { factory: Factory }) {
  const files = factory.spec.source.inline?.files ?? {}
  const runners = Object.keys(files).filter((p) => p.startsWith('runners/'))
  if (runners.length === 0) return <Empty>No runners defined.</Empty>
  return <Card style={{ marginTop: 16 }}><Table variant="compact"><Thead><Tr><Th>Path</Th></Tr></Thead><Tbody>{runners.map((r) => <Tr key={r}><Td>{r}</Td></Tr>)}</Tbody></Table></Card>
}
function AutomationsTab({ factory }: { factory: Factory }) {
  const files = factory.spec.source.inline?.files ?? {}
  const autos = Object.keys(files).filter((p) => p.startsWith('automations/'))
  if (autos.length === 0) return <Empty>No automations defined.</Empty>
  return <Card style={{ marginTop: 16 }}><Table variant="compact"><Thead><Tr><Th>Path</Th></Tr></Thead><Tbody>{autos.map((r) => <Tr key={r}><Td>{r}</Td></Tr>)}</Tbody></Table></Card>
}
function WebhooksTab({ factory }: { factory: Factory }) {
  const files = factory.spec.source.inline?.files ?? {}
  const wh = Object.keys(files).filter((p) => p.startsWith('webhooks/'))
  if (wh.length === 0) return <Empty>No webhooks defined.</Empty>
  return <Card style={{ marginTop: 16 }}><Table variant="compact"><Thead><Tr><Th>Path</Th></Tr></Thead><Tbody>{wh.map((r) => <Tr key={r}><Td>{r}</Td></Tr>)}</Tbody></Table></Card>
}
function YamlTab({ factory }: { factory: Factory }) {
  const files = factory.spec.source.inline?.files ?? {}
  return (
    <div style={{ marginTop: 16 }}>
      {Object.entries(files).map(([path, content]) => (
        <Card key={path} style={{ marginBottom: 12 }}>
          <CardTitle>{path}</CardTitle>
          <CardBody><CodeBlock><CodeBlockCode>{content}</CodeBlockCode></CodeBlock></CardBody>
        </Card>
      ))}
    </div>
  )
}

function Empty({ children }: { children: React.ReactNode }) {
  return <Card style={{ marginTop: 16 }}><CardBody><Content component="p">{children}</Content></CardBody></Card>
}
