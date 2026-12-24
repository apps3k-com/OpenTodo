// End-to-end check of task keys on two devices (OpenSpec task-keys): one account signed
// in on two browsers, both offline, each adds a task to a project with a key. Back
// online the tasks get two different numbers and both devices show the same keys. A task
// moved to another project opens by its old key and its new one, and a link with a key
// opens without a network. See scripts/README.md.
import { untilOfflineReady } from './e2e-sw.mjs'
import { launch, loadPlaywright, serverFromEnv } from './lib/harness.mjs'
const pw = await loadPlaywright()

const { base } = await serverFromEnv({ output: 'on-failure' })
const browser = await launch(pw)
const errors = []
const step = (s) => console.log('·', s)
const device = async (storageState) => {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 }, storageState })
  const page = await ctx.newPage()
  page.on('pageerror', (e) => errors.push('pageerror: ' + e.message))
  page.on('console', (m) => { if (m.type() === 'error' && !/Failed to load resource|ERR_INTERNET_DISCONNECTED|net::/.test(m.text())) errors.push('console: ' + m.text()) })
  return { ctx, page }
}

step('one account, a project with the key OT')
const a = await device()
await a.page.goto(base)
await a.page.getByText('Create the owner account').waitFor()
await a.page.getByLabel('Name').fill('Ada')
await a.page.getByLabel('Email').fill('ada@example.com')
await a.page.getByLabel(/Password/).fill('correct horse battery staple')
await a.page.getByRole('button', { name: 'Create owner account' }).click()
const setup = a.page.locator('[data-setup]')
await setup.locator('[data-setup-skip]').click()
await setup.waitFor({ state: 'detached' })
const api = async (method, path, body) => {
  const r = await a.ctx.request.fetch(base + path, { method, headers: { Origin: base, 'Content-Type': 'application/json' }, data: body && JSON.stringify(body) })
  if (!r.ok()) throw new Error(`${method} ${path}: ${r.status()} ${await r.text()}`)
  return r.json()
}
const app = await api('POST', '/api/v1/projects', { name: 'App', key_prefix: 'ot' })
const web = await api('POST', '/api/v1/projects', { name: 'Website', key_prefix: 'WEB' })
const first = await api('POST', '/api/v1/tasks', { title: 'Known everywhere', project_id: app.id })
if (first.key !== 'OT-1') throw new Error(`the first task's key is ${first.key}, not OT-1`)

const b = await device(await a.ctx.storageState())
const row = (page, title) => page.locator('li').filter({ hasText: title }).first()
for (const { page } of [a, b]) {
  await page.goto(`${base}/project/${app.id}`)
  await row(page, 'Known everywhere').waitFor()
  await untilOfflineReady(page)
  await page.reload()
  await page.waitForFunction(() => !!navigator.serviceWorker.controller, null, { timeout: 15000 })
  await row(page, 'OT-1').waitFor()
}

step('both offline: each adds a task, which has no key yet')
for (const [d, title] of [[a, 'From the laptop'], [b, 'From the phone']]) {
  await d.ctx.setOffline(true)
  const quick = d.page.getByRole('combobox', { name: /^Add a task/ })
  await quick.fill(title)
  await quick.press('Enter')
  await row(d.page, title).waitFor()
  if (/OT-\d/.test(await row(d.page, title).innerText())) throw new Error(`"${title}" shows a key while offline`)
}

step('a link with a key opens offline')
await a.page.goto(`${base}/task/ot-1`)
await a.page.waitForURL(`**/task/${first.id}`, { timeout: 15000 })
await a.page.locator('[data-task-key]', { hasText: 'OT-1' }).waitFor()
await a.page.goto(`${base}/project/${app.id}`)

step('back online: two numbers, the same on both devices')
await a.ctx.setOffline(false)
await b.ctx.setOffline(false)
const keyOf = async (page, title) => {
  await row(page, title).filter({ hasText: /OT-\d+/ }).waitFor({ timeout: 30000 })
  return (await row(page, title).innerText()).match(/OT-\d+/)[0]
}
const seen = []
for (const { page } of [a, b]) seen.push(`${await keyOf(page, 'From the laptop')} ${await keyOf(page, 'From the phone')}`)
if (seen[0] !== seen[1]) throw new Error(`the devices disagree: ${seen.join(' / ')}`)
if (seen[0].split(' ').sort().join() !== 'OT-2,OT-3') throw new Error(`the offline tasks got ${seen[0]}, not OT-2 and OT-3`)

step('a moved task opens by both keys')
await api('PATCH', `/api/v1/tasks/${first.id}`, { project_id: web.id })
for (const key of ['OT-1', 'WEB-1']) {
  await b.page.goto(`${base}/task/${key}`)
  await b.page.waitForURL(`**/task/${first.id}`, { timeout: 15000 })
  await b.page.locator('[data-task-key]', { hasText: 'WEB-1' }).waitFor()
}

await browser.close()
if (errors.length) throw new Error(errors.join('\n'))
console.log('task keys ok')
