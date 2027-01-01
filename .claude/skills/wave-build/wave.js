export const meta = {
  name: 'wave-build',
  description: 'Build the packages of one wave test-first in their worktrees, review each branch, fix the findings',
  phases: [{ title: 'Build' }, { title: 'Review' }, { title: 'Fix' }],
}
const text = { type: 'string' }
const texts = { type: 'array', items: text }
const REPORT = {
  type: 'object',
  required: ['status', 'summary', 'commits', 'red_green', 'suites', 'changed_assertions', 'deviations', 'open'],
  properties: {
    status: { type: 'string', enum: ['done', 'partial', 'blocked'] },
    summary: text, commits: texts, red_green: texts, suites: texts, changed_assertions: texts, deviations: texts, open: texts,
  },
}
const REVIEW = {
  type: 'object',
  required: ['verdict', 'findings', 'checked'],
  properties: {
    verdict: { type: 'string', enum: ['approve', 'changes'] },
    checked: texts,
    findings: {
      type: 'array',
      items: {
        type: 'object',
        required: ['severity', 'file', 'problem', 'scenario', 'fix'],
        properties: { severity: { type: 'string', enum: ['blocker', 'major', 'minor'] }, file: text, problem: text, scenario: text, fix: text },
      },
    },
  },
}
const MAX_ROUNDS = 3
const CODER = { agentType: 'lean-coder', model: 'sonnet', effort: 'low' }
const READER = { agentType: 'lean-reader' }

async function run(prompt, { agentType, ...options }) {
  try {
    return await agent(prompt, { ...options, agentType })
  } catch (error) {
    if (!String(error && error.message).includes('not found')) throw error
    return agent(prompt, options)
  }
}

for (const key of ['wave', 'plan', 'base', 'lanes']) if (!args || !args[key]) throw new Error(`args.${key} is missing`)
if (!Array.isArray(args.lanes) || !args.lanes.length) throw new Error('args.lanes must be a non-empty array')
for (const l of args.lanes) {
  for (const key of ['key', 'wt', 'br', 'lens']) if (!l[key]) throw new Error(`lane ${l.key || '?'}: ${key} is missing`)
  if (!Array.isArray(l.stages) || !(l.stages.length + (l.built || []).length)) throw new Error(`lane ${l.key}: stages must be a non-empty array`)
}
for (const key of ['key', 'wt', 'br']) {
  if (new Set(args.lanes.map(l => l[key])).size !== args.lanes.length) throw new Error(`two lanes share the same ${key}`)
}

async function runLane(l) {
  const intro = `Read ${l.wt}/.claude/skills/wave-build/RULES.md first and follow it.
Plan: ${args.plan} in your worktree. Wave ${args.wave}, package ${l.key}. Worktree: ${l.wt}. Branch: ${l.br}, started at ${args.base}.
${args.lanes.length} lanes share this machine.${args.index ? `\nIndex of the code on main for codegraph_explore: projectPath ${args.index}.` : ''}${args.note ? `\n${args.note}` : ''}`
  const reports = l.reports ? [...l.reports] : []
  const rounds = []
  const result = stopped => ({ key: l.key, branch: l.br, stopped, reports, rounds })

  for (const [i, stage] of l.stages.entries()) {
    const before = reports.length ? `\n\nReport of the previous stage: ${JSON.stringify(reports[reports.length - 1])}` : ''
    const label = `build:${l.key}${l.stages.length > 1 ? `.${i + 1}` : ''}`
    const report = await run(`${intro}\n\n${stage}${before}`, { ...CODER, label, phase: 'Build', schema: REPORT })
    reports.push(report)
    if (!report || report.status === 'blocked') return result('build')
  }

  for (let n = 1; n <= MAX_ROUNDS; n++) {
    const earlier = rounds.length ? `\nEarlier rounds: ${JSON.stringify(rounds)}` : ''
    const review = await run(`${intro}\n\nReview this branch (git diff ${args.base}...HEAD) by the section "Review" of the rules. Read only: change no tracked file and commit nothing. Run the tests that you need to confirm a finding.
The task was: ${[...(l.built || []), ...l.stages].join(' THEN ')}
Lens: ${l.lens}
Reports of the builder: ${JSON.stringify(reports)}${earlier}`, { ...READER, label: `review:${l.key}.${n}`, phase: 'Review', schema: REVIEW })
    rounds.push(review)
    if (!review) return result('review')
    log(`${l.key} round ${n}: ${review.verdict}, ${review.findings.length} findings`)
    const approved = review.verdict === 'approve'
    if (approved && (!review.findings.length || n > 1)) return result(null)
    if (n === MAX_ROUNDS) return result('rounds')
    const fix = await run(`${intro}\n\nFix the review findings below, test-first where behaviour changes. If a finding is wrong, prove it and leave the code. Then run the affected suites and gate jobs again.\n\n${JSON.stringify(review.findings)}`, { ...CODER, label: `fix:${l.key}.${n}`, phase: 'Fix', schema: REPORT })
    reports.push(fix)
    if (!fix || fix.status === 'blocked') return result('fix')
    if (approved) return result(null)
  }
}

const results = await parallel(args.lanes.map(l => () => runLane(l)))
return results.map((r, i) => r || { key: args.lanes[i].key, branch: args.lanes[i].br, stopped: 'error', reports: [], rounds: [] })
