#!/usr/bin/env node
/**
 * Validates DWOSM workflow YAML/JSON definitions against workflow.schema.json.
 *
 * Usage:
 *   node scripts/validate-workflows.js [--schema-only] [file ...]
 *
 * Default: validates all examples/workflows/*.yaml
 */

const fs = require('fs');
const path = require('path');
const Ajv = require('ajv/dist/2020');
const addFormats = require('ajv-formats');
const yaml = require('yaml');

const ROOT = path.resolve(__dirname, '..');
const SCHEMA_PATH = path.join(ROOT, 'schemas/workflow-dsl/workflow.schema.json');
const EXAMPLES_DIR = path.join(ROOT, 'examples/workflows');

const args = process.argv.slice(2);
const schemaOnly = args.includes('--schema-only');
const fileArgs = args.filter((a) => !a.startsWith('--'));

function loadJson(filePath) {
  return JSON.parse(fs.readFileSync(filePath, 'utf8'));
}

function loadWorkflow(filePath) {
  const raw = fs.readFileSync(filePath, 'utf8');
  if (filePath.endsWith('.yaml') || filePath.endsWith('.yml')) {
    return yaml.parse(raw);
  }
  return JSON.parse(raw);
}

function collectStepIds(steps, ids = new Set(), location = 'root') {
  if (!Array.isArray(steps)) return ids;
  for (const step of steps) {
    if (step.id) {
      if (ids.has(step.id)) {
        throw new Error(`Duplicate step id '${step.id}' at ${location}`);
      }
      ids.add(step.id);
    }
    if (step.branches) {
      for (const branch of step.branches) {
        collectStepIds(branch.steps, ids, `${location}/${branch.id}`);
      }
    }
  }
  return ids;
}

function validateReferences(workflow, filePath) {
  const steps = workflow.spec?.steps ?? [];
  const stepIds = collectStepIds(steps);
  const errors = [];

  function checkNext(next, context) {
    if (next && !stepIds.has(next)) {
      errors.push(`${filePath}: ${context} references unknown step '${next}'`);
    }
  }

  function walk(stepList, prefix = '') {
    for (const step of stepList) {
      checkNext(step.next, `step '${step.id}'`);
      if (step.choices) {
        for (const choice of step.choices) {
          checkNext(choice.next, `choice in step '${step.id}'`);
        }
      }
      if (step.onError?.catch) {
        for (const c of step.onError.catch) {
          checkNext(c.next, `onError.catch in step '${step.id}'`);
        }
      }
      if (step.branches) {
        for (const branch of step.branches) {
          walk(branch.steps, `${prefix}${branch.id}/`);
        }
      }
    }
  }

  walk(steps);
  return errors;
}

function main() {
  const schema = loadJson(SCHEMA_PATH);
  const ajv = new Ajv({ allErrors: true, strict: false });
  addFormats(ajv);
  const validate = ajv.compile(schema);

  // Verify the schema itself is well-formed
  try {
    ajv.compile(schema);
    console.log(`✓ Schema is valid: ${SCHEMA_PATH}`);
  } catch (err) {
    console.error(`✗ Schema compilation failed: ${err.message}`);
    process.exit(1);
  }

  if (schemaOnly) {
    process.exit(0);
  }

  const files =
    fileArgs.length > 0
      ? fileArgs.map((f) => path.resolve(f))
      : fs.readdirSync(EXAMPLES_DIR).filter((f) => f.endsWith('.yaml') || f.endsWith('.yml') || f.endsWith('.json')).map((f) => path.join(EXAMPLES_DIR, f));

  if (files.length === 0) {
    console.error('No workflow files found to validate.');
    process.exit(1);
  }

  let failed = false;

  for (const file of files) {
    let workflow;
    try {
      workflow = loadWorkflow(file);
    } catch (err) {
      console.error(`✗ ${file}: parse error — ${err.message}`);
      failed = true;
      continue;
    }

    const valid = validate(workflow);
    const refErrors = validateReferences(workflow, path.relative(ROOT, file));

    if (!valid) {
      failed = true;
      console.error(`✗ ${path.relative(ROOT, file)}: schema validation failed`);
      for (const err of validate.errors ?? []) {
        const loc = err.instancePath || '/';
        console.error(`    ${loc}: ${err.message}${err.params ? ` (${JSON.stringify(err.params)})` : ''}`);
      }
    } else if (refErrors.length > 0) {
      failed = true;
      console.error(`✗ ${path.relative(ROOT, file)}: semantic validation failed`);
      for (const err of refErrors) {
        console.error(`    ${err}`);
      }
    } else {
      const stepCount = workflow.spec?.steps?.length ?? 0;
      const mode = workflow.spec?.executionMode ?? 'unknown';
      console.log(`✓ ${path.relative(ROOT, file)} (${mode}, ${stepCount} top-level steps)`);
    }
  }

  console.log('');
  if (failed) {
    console.error('Validation FAILED');
    process.exit(1);
  }
  console.log(`Validation PASSED (${files.length} workflow(s))`);
}

main();
