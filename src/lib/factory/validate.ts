import type { FactorySpec, ValidationError } from './types'
import { runInvariants } from './invariants'
import * as yamlLib from 'js-yaml'

// Client-side validation. AJV + schemas wired after `make fetch-schemas` (see schemas/README.md).
export function validateFactoryTree(files: Record<string, string>): {
  valid: boolean
  errors: ValidationError[]
  spec?: FactorySpec
} {
  const errors: ValidationError[] = []
  const raw = files['factory.yaml'] ?? files['factory.yml']
  if (!raw) {
    errors.push({ path: 'factory.yaml', message: 'Missing factory.yaml (required at factory root)' })
    return { valid: false, errors }
  }
  let spec: FactorySpec | undefined
  try {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const parsed = yamlLib.load(raw) as unknown as FactorySpec
    if (parsed == null || typeof parsed !== 'object' || Array.isArray(parsed)) {
      errors.push({ path: 'factory.yaml', message: 'factory.yaml must be a YAML mapping (object) at root' })
      return { valid: false, errors }
    }
    spec = parsed
  } catch (e) {
    errors.push({ path: 'factory.yaml', message: `YAML parse error: ${(e as Error).message}` })
    return { valid: false, errors }
  }
  if (!spec) return { valid: false, errors }
  if (spec.schemaVersion !== '0.2.0') {
    errors.push({ path: 'factory.yaml#schemaVersion', message: 'schemaVersion must be "0.2.0"' })
  }
  if (!spec.name) errors.push({ path: 'factory.yaml#name', message: 'name is required' })
  if (!spec.repositories || !Array.isArray(spec.repositories) || spec.repositories.length === 0) {
    errors.push({ path: 'factory.yaml#repositories', message: 'at least one repository required' })
  }
  errors.push(...runInvariants(spec, files))
  return { valid: errors.length === 0, errors, spec }
}
