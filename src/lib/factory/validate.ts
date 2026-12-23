import type { FactorySpec, ValidationError } from './types'
import { runInvariants } from './invariants'
import * as yamlLib from 'js-yaml'
import Ajv2020 from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

// Embedded schemas via Vite ?raw — mirrors Go go:embed schemas/*.schema.json
import factorySchemaRaw from '../../../schemas/factory.schema.json?raw'
import workerSchemaRaw from '../../../schemas/worker.schema.json?raw'
import runnerSchemaRaw from '../../../schemas/runner.schema.json?raw'
import automationSchemaRaw from '../../../schemas/automation.schema.json?raw'
import webhookSchemaRaw from '../../../schemas/webhook.schema.json?raw'
import commonSchemaRaw from '../../../schemas/common.schema.json?raw'
import importSchemaRaw from '../../../schemas/import.schema.json?raw'

let ajv: InstanceType<typeof Ajv2020> | null = null
let validateFactoryFn: ((data: unknown) => boolean) | null = null
let validateWorkerFn: ((data: unknown) => boolean) | null = null
let validateRunnerFn: ((data: unknown) => boolean) | null = null
let validateAutomationFn: ((data: unknown) => boolean) | null = null
let validateWebhookFn: ((data: unknown) => boolean) | null = null

function getAjv(): InstanceType<typeof Ajv2020> {
  // Guard on the compiled validators, not the ajv instance: if a schema
  // failed to parse/compile, the next call must retry initialization.
  if (
    ajv &&
    validateFactoryFn &&
    validateWorkerFn &&
    validateRunnerFn &&
    validateAutomationFn &&
    validateWebhookFn
  )
    return ajv
  // Build on a fresh local instance and publish the globals only after every
  // schema parses and compiles — a mid-init throw must not leave a partially
  // populated Ajv that rejects duplicate schema IDs on retry.
  const instance = new Ajv2020({ allErrors: true, strict: false, verbose: true })
  addFormats(instance)
  // Register shared defs first so $ref: "common.schema.json#/$defs/..." resolves
  const commonSchema = JSON.parse(commonSchemaRaw as unknown as string)
  // Assign the fallback $id BEFORE registering — Ajv derives the base URI
  // from $id at addSchema time, so a late assignment leaves relative $refs
  // in other schemas unresolvable.
  if (!commonSchema.$id) commonSchema.$id = 'common.schema.json'
  instance.addSchema(commonSchema, 'common.schema.json')
  // common.schema.json refs import.schema.json ($defs/source, sourcePath) —
  // register it before compiling, or every compile fails on unresolved refs.
  const importSchema = JSON.parse(importSchemaRaw as unknown as string)
  if (!importSchema.$id) importSchema.$id = 'import.schema.json'
  instance.addSchema(importSchema, 'import.schema.json')
  const factorySchema = JSON.parse(factorySchemaRaw as unknown as string)
  const workerSchema = JSON.parse(workerSchemaRaw as unknown as string)
  const runnerSchema = JSON.parse(runnerSchemaRaw as unknown as string)
  const automationSchema = JSON.parse(automationSchemaRaw as unknown as string)
  const webhookSchema = JSON.parse(webhookSchemaRaw as unknown as string)
  // Ensure each has an $id matching its filename for relative refs (Ajv resolves via added schemas)
  if (!factorySchema.$id) factorySchema.$id = 'factory.schema.json'
  if (!workerSchema.$id) workerSchema.$id = 'worker.schema.json'
  if (!runnerSchema.$id) runnerSchema.$id = 'runner.schema.json'
  if (!automationSchema.$id) automationSchema.$id = 'automation.schema.json'
  if (!webhookSchema.$id) webhookSchema.$id = 'webhook.schema.json'
  const factoryFn = instance.compile(factorySchema)
  const workerFn = instance.compile(workerSchema)
  const runnerFn = instance.compile(runnerSchema)
  const automationFn = instance.compile(automationSchema)
  const webhookFn = instance.compile(webhookSchema)
  ajv = instance
  validateFactoryFn = factoryFn
  validateWorkerFn = workerFn
  validateRunnerFn = runnerFn
  validateAutomationFn = automationFn
  validateWebhookFn = webhookFn
  return instance
}

function ajvErrorsToValidationErrors(
  ajvErrors: NonNullable<InstanceType<typeof Ajv2020>['errors']>,
  filePath: string,
): ValidationError[] {
  return (ajvErrors ?? []).map((e) => {
    // instancePath is JSON Pointer like "/repositories/0/owner" — tokens may
    // be ~0/~1 encoded (RFC 6901); decode before flattening to a dotted path.
    const pointer = e.instancePath || ''
    const path = pointer
      ? `${filePath}#${pointer
          .split('/')
          .slice(1)
          .map((t) => t.replace(/~1/g, '/').replace(/~0/g, '~'))
          .join('.')}`
      : filePath
    const schemaRef =
      (e as unknown as { schema?: string }).schema ?? e.schemaPath ?? e.keyword ?? ''
    return {
      path,
      message: `${e.message ?? 'schema error'}${e.params ? ` (${JSON.stringify(e.params)})` : ''}`,
      schemaRef: schemaRef || undefined,
    }
  })
}

function parseFrontmatterRaw(md: string): { frontmatter: Record<string, unknown> | null; body: string; error?: string } {
  const m = md.match(/^---\s*\n([\s\S]*?)\n---\s*\n?([\s\S]*)$/)
  if (!m) return { frontmatter: null, body: md, error: 'missing frontmatter fence ---' }
  try {
    const fm = yamlLib.load(m[1]) as Record<string, unknown>
    return { frontmatter: fm ?? {}, body: m[2] }
  } catch (e) {
    return { frontmatter: null, body: m[2], error: `frontmatter YAML parse: ${(e as Error).message}` }
  }
}

// Client-side validation: AJV (schemas) + SPEC §5 invariants — server is authoritative.
export function validateFactoryTree(files: Record<string, string>): {
  valid: boolean
  errors: ValidationError[]
  spec?: FactorySpec
} {
  const errors: ValidationError[] = []
  // File paths must stay inside the factory tree — reject absolute paths
  // and traversal segments up front (paths come from user-supplied inline
  // specs). Segment-based: "foo..bar" is a legal name, ".." is not
  // (mirrors Go).
  for (const p of Object.keys(files)) {
    const bad =
      p.startsWith('/') ||
      p.split('/').some((seg) => seg === '.' || seg === '..')
    if (bad) {
      errors.push({
        path: p,
        message: 'file path must be relative and must not contain "." or ".." segments',
      })
    }
  }
  if (files['factory.yaml'] && files['factory.yml']) {
    errors.push({
      path: 'factory.yaml',
      message: 'both factory.yaml and factory.yml present — exactly one factory manifest allowed',
    })
    return { valid: false, errors }
  }
  const raw = files['factory.yaml'] ?? files['factory.yml']
  const fileKey = files['factory.yaml'] !== undefined ? 'factory.yaml' : 'factory.yml'
  // Key presence, not truthiness: an empty manifest must report parse/root
  // errors, not "missing" (parity with Go).
  if (raw === undefined) {
    errors.push({ path: 'factory.yaml', message: 'Missing factory.yaml (required at factory root)' })
    return { valid: false, errors }
  }
  let spec: FactorySpec | undefined
  try {
    const parsed = yamlLib.load(raw) as unknown as FactorySpec
    if (parsed == null || typeof parsed !== 'object' || Array.isArray(parsed)) {
      errors.push({ path: fileKey, message: 'factory.yaml must be a YAML mapping (object) at root' })
      return { valid: false, errors }
    }
    spec = parsed
  } catch (e) {
    errors.push({ path: fileKey, message: `YAML parse error: ${(e as Error).message}` })
    return { valid: false, errors }
  }
  if (!spec) return { valid: false, errors }

  // AJV schema validation — factory.yaml
  try {
    getAjv()
    if (validateFactoryFn && !validateFactoryFn(spec)) {
      const ajvErrs = (validateFactoryFn as unknown as { errors: InstanceType<typeof Ajv2020>['errors'] }).errors ?? []
      errors.push(...ajvErrorsToValidationErrors(ajvErrs as NonNullable<typeof ajvErrs>, fileKey))
    }
  } catch (e) {
    // Ajv compile failure should not block invariants, but surface
    errors.push({ path: fileKey, message: `schema compile error: ${(e as Error).message}` })
  }

  // Companion files: workers/*/worker.md frontmatter + runners/*.yaml
  for (const [p, content] of Object.entries(files)) {
    if (p.startsWith('workers/') && p.endsWith('/worker.md')) {
      const { frontmatter, error } = parseFrontmatterRaw(content)
      if (error) {
        errors.push({ path: p, message: error })
        continue
      }
      if (frontmatter && validateWorkerFn) {
        if (!validateWorkerFn(frontmatter)) {
          const ajvErrs = (validateWorkerFn as unknown as { errors: InstanceType<typeof Ajv2020>['errors'] }).errors ?? []
          errors.push(...ajvErrorsToValidationErrors(ajvErrs as NonNullable<typeof ajvErrs>, p))
        }
      }
    } else if (p.startsWith('runners/') && (p.endsWith('.yaml') || p.endsWith('.yml'))) {
      try {
        const parsed = yamlLib.load(content) as unknown
        if (parsed == null) {
          // Empty/null runner documents must not silently pass (parity with Go).
          errors.push({ path: p, message: 'runner file must contain a mapping document, not empty' })
        } else if (typeof parsed !== 'object' || Array.isArray(parsed)) {
          // Explicit root-shape error: scalar/array roots must be reported
          // even when the schema is unavailable (parity with Go).
          errors.push({ path: p, message: 'runner file must contain a mapping document at root' })
        } else if (validateRunnerFn && !validateRunnerFn(parsed)) {
          const ajvErrs = (validateRunnerFn as unknown as { errors: InstanceType<typeof Ajv2020>['errors'] }).errors ?? []
          errors.push(...ajvErrorsToValidationErrors(ajvErrs as NonNullable<typeof ajvErrs>, p))
        }
      } catch (e) {
        errors.push({ path: p, message: `YAML parse error: ${(e as Error).message}` })
      }
    } else if (p.startsWith('automations/') && p.endsWith('/automation.md')) {
      const { frontmatter, error } = parseFrontmatterRaw(content)
      if (error) {
        errors.push({ path: p, message: error })
      } else if (frontmatter && validateAutomationFn && !validateAutomationFn(frontmatter)) {
        const ajvErrs = (validateAutomationFn as unknown as { errors: InstanceType<typeof Ajv2020>['errors'] }).errors ?? []
        errors.push(...ajvErrorsToValidationErrors(ajvErrs as NonNullable<typeof ajvErrs>, p))
      }
    } else if (p.startsWith('webhooks/') && (p.endsWith('.yaml') || p.endsWith('.yml'))) {
      try {
        const parsed = yamlLib.load(content) as unknown
        if (parsed == null) {
          errors.push({ path: p, message: 'webhook file must contain a mapping document, not empty' })
        } else if (typeof parsed !== 'object' || Array.isArray(parsed)) {
          // Explicit root-shape error: scalar/array roots must be reported
          // even when the schema is unavailable (parity with Go/runner).
          errors.push({ path: p, message: 'webhook file must contain a mapping document at root' })
        } else if (validateWebhookFn && !validateWebhookFn(parsed)) {
          const ajvErrs = (validateWebhookFn as unknown as { errors: InstanceType<typeof Ajv2020>['errors'] }).errors ?? []
          errors.push(...ajvErrorsToValidationErrors(ajvErrs as NonNullable<typeof ajvErrs>, p))
        }
      } catch (e) {
        errors.push({ path: p, message: `YAML parse error: ${(e as Error).message}` })
      }
    }
  }

  // Light legacy checks kept for UX parity (Ajv already covers, but messages are friendlier)
  if (spec.schemaVersion !== '0.2.0') {
    // Only add if Ajv didn't already report (avoid duplicate)
    if (!errors.some((e) => e.path.includes('schemaVersion'))) {
      errors.push({ path: `${fileKey}#schemaVersion`, message: 'schemaVersion must be "0.2.0"' })
    }
  }
  if (!spec.name) {
    if (!errors.some((e) => e.path.includes('#name'))) {
      errors.push({ path: `${fileKey}#name`, message: 'name is required' })
    }
  }
  if (!spec.repositories || !Array.isArray(spec.repositories) || spec.repositories.length === 0) {
    if (!errors.some((e) => e.path.includes('repositories'))) {
      errors.push({ path: `${fileKey}#repositories`, message: 'at least one repository required' })
    }
  }
  errors.push(...runInvariants(spec, files))
  return { valid: errors.length === 0, errors, spec }
}
