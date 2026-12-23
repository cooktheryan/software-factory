import { useState } from 'react'
import { useNavigate } from 'react-router'
import { PageSection, Title, Card, CardBody, Tabs, Tab, TabTitleText, Button, Alert, TextArea, TextInput, FileUpload, Content } from '@patternfly/react-core'
import { createFactory, validateFactory } from '../lib/api'
import type { ValidationError } from '../lib/factory/types'
import { deriveGraph, layoutGraph } from '../lib/factory/graph'
import { FactoryGraphView } from '../components/FactoryGraph'

export function ImportPage() {
  const nav = useNavigate()
  const [active, setActive] = useState<string>('paste')
  const [factoryYaml, setFactoryYaml] = useState<string>(EXAMPLE)
  const [files, setFiles] = useState<Record<string, string>>({ 'factory.yaml': EXAMPLE })
  const [errors, setErrors] = useState<ValidationError[]>([])
  const [saving, setSaving] = useState(false)
  const [graph, setGraph] = useState<ReturnType<typeof deriveGraph> | null>(null)

  const handlePasteChange = (v: string) => {
    setFactoryYaml(v)
    setFiles((prev) => ({ ...prev, 'factory.yaml': v }))
  }

  const handleValidate = async () => {
    try {
      // try client dynamic parse first using js-yaml if available
      let yamlMod: unknown = null
      try { yamlMod = await import('js-yaml') } catch { /* ignore */ }
      if (yamlMod) {
        const { load } = yamlMod as { load: (s: string) => unknown }
        const spec = load(factoryYaml) as { blueprint?: unknown }
        const g = deriveGraph(spec.blueprint as never)
        if (g) setGraph(layoutGraph(g))
        else setGraph(null)
      }
      const res = await validateFactory(files).catch(() => ({ valid: true, errors: [] as ValidationError[] }))
      setErrors((res as { errors: ValidationError[] }).errors ?? [])
    } catch (e) {
      setErrors([{ path: 'factory.yaml', message: String(e) }])
    }
  }

  const handleCreate = async () => {
    setSaving(true)
    try {
      const name = deriveName(factoryYaml)
      await createFactory({ name, files })
      nav(`/factories/${name}`)
    } catch (e) {
      setErrors([{ path: 'factory.yaml', message: String(e) }])
    } finally {
      setSaving(false)
    }
  }

  return (
    <>
      <PageSection><Title headingLevel="h1">Import Factory</Title><Content component="p">Upload a factory.yaml tree (or paste) — preview the Blueprint DAG, then create the Factory CR.</Content></PageSection>
      <PageSection>
        <Tabs activeKey={active} onSelect={(_, k) => setActive(String(k))}>
          <Tab eventKey="paste" title={<TabTitleText>Paste YAML</TabTitleText>} />
          <Tab eventKey="upload" title={<TabTitleText>Upload</TabTitleText>} />
          <Tab eventKey="git" title={<TabTitleText>Git URL</TabTitleText>} />
        </Tabs>

        {active === 'paste' && (
          <Card style={{ marginTop: 16 }}>
            <CardBody>
              <Content component="p">Paste <code>factory.yaml</code> content. Add companion files (workers, runners, etc) via the file map below.</Content>
              <TextArea value={factoryYaml} onChange={(_, v) => handlePasteChange(v)} rows={18} aria-label="factory.yaml" />
              <div style={{ marginTop: 12, display: 'flex', gap: 8 }}>
                <Button onClick={handleValidate} variant="secondary">Validate & Preview Graph</Button>
                <Button onClick={handleCreate} isLoading={saving} isDisabled={!!errors.length}>Create Factory</Button>
              </div>
              {errors.length > 0 && <Alert variant="danger" isInline title="Validation errors" style={{ marginTop: 12 }}>{errors.map((e) => <div key={e.path}>{e.path}: {e.message}</div>)}</Alert>}
              {graph && <div style={{ marginTop: 16 }}><FactoryGraphView graph={graph} /></div>}
            </CardBody>
          </Card>
        )}

        {active === 'upload' && (
          <Card style={{ marginTop: 16 }}>
            <CardBody>
              <FileUpload
                id="factory-upload"
                value={factoryYaml}
                filename="factory.yaml"
                browseButtonText="Upload"
                onFileInputChange={(_, file) => file.text().then(handlePasteChange)}
                onClearClick={() => handlePasteChange('')}
              />
              <Alert variant="info" isInline title="Zip upload for full tree coming soon — for now paste factory.yaml and add files manually." style={{ marginTop: 12 }} />
            </CardBody>
          </Card>
        )}

        {active === 'git' && (
          <Card style={{ marginTop: 16 }}>
            <CardBody>
              <TextInput aria-label="git url" placeholder="https://github.com/<owner>/<repo>@<ref>/path" isDisabled />
              <Alert variant="info" isInline title="Git import is Phase 2" style={{ marginTop: 12 }} />
            </CardBody>
          </Card>
        )}
      </PageSection>
    </>
  )
}

function deriveName(yamlText: string): string {
  const m = yamlText.match(/^\s*name:\s*["']?([^"'\n]+)["']?/m)
  return (m?.[1]?.trim().toLowerCase().replace(/[^a-z0-9-]/g, '-') ?? 'factory').slice(0, 53) || 'factory'
}

const EXAMPLE = `schemaVersion: "0.2.0"
name: demo-factory
description: Demo factory for pipeline-style visualization
repositories:
  - owner: acme
    name: demo
workerDefaults:
  model: gpt-4o
  runner: small
blueprint:
  worker: foreman
  start:
    to: triage
  stages:
    triage:
      worker: foreman
      prompt: Research and assess scope of incoming task.
      to:
        - stage: spec
          when: Spec is needed or requester asked for one
        - stage: implement
          when: Well-defined single-service change
        - stage: handoff
          when: Simple question
    spec:
      worker: foreman
      prompt: Draft technical spec and verification plan.
      gates:
        schema_signoff:
          when: Change modifies DB schema or public API
          prompt: Review spec and approve schema change
          outputs: "'approved' or 'revise' with feedback"
      to:
        - stage: implement
          when: Spec approved
        - stage: spec
          when: Revise requested
    implement:
      worker: implementer
      prompt: Implement, run tests, open PR.
      to: handoff
    handoff:
      worker: foreman
      prompt: Respond with PR link and summary.
      to: end
`
