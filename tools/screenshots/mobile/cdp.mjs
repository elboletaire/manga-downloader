// A minimal Chrome DevTools client: headless Chrome, one page, screenshots.
// No dependency: Node 22's WebSocket and Chrome's own PNG and WebP encoders.
import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'

/** Starts headless Chrome (`chrome` is the binary's path) and returns a session on a blank page. */
export async function launch(chrome) {
  const profile = mkdtempSync(path.join(tmpdir(), 'mobile-shots-'))
  const proc = spawn(
    chrome,
    ['--headless=new', '--disable-gpu', '--hide-scrollbars', '--no-first-run', '--remote-debugging-port=0',
      '--allow-file-access-from-files', `--user-data-dir=${profile}`, 'about:blank'],
    { stdio: ['ignore', 'ignore', 'pipe'] },
  )
  const waiters = new Map()
  // Chrome is ours from the spawn on: any failure below stops it and removes its profile.
  const discard = async () => {
    if (proc.pid !== undefined && proc.exitCode === null && proc.signalCode === null) {
      proc.kill()
      await new Promise((resolve) => proc.once('exit', resolve))
    }
    rmSync(profile, { recursive: true, force: true })
  }
  let ws, send
  try {
    const browserUrl = await new Promise((resolve, reject) => {
      let err = ''
      proc.stderr.on('data', (chunk) => {
        err += chunk
        const found = err.match(/DevTools listening on (ws:\/\/\S+)/)
        if (found) resolve(found[1])
      })
      proc.on('error', reject)
      proc.on('exit', () => reject(new Error(`Chrome exited before DevTools was up:\n${err}`)))
    })
    const port = new URL(browserUrl).port
    const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()
    const page = targets.find((target) => target.type === 'page')
    ws = new WebSocket(page.webSocketDebuggerUrl)
    await new Promise((resolve, reject) => {
      ws.addEventListener('open', resolve, { once: true })
      ws.addEventListener('error', reject, { once: true })
    })

    let nextId = 0
    const pending = new Map()
    ws.addEventListener('message', (message) => {
      const data = JSON.parse(message.data)
      if (data.id !== undefined) {
        const call = pending.get(data.id)
        pending.delete(data.id)
        if (data.error) call.reject(new Error(`${call.method}: ${data.error.message}`))
        else call.resolve(data.result)
      } else if (waiters.has(data.method)) {
        waiters.get(data.method).resolve(data.params)
        waiters.delete(data.method)
      }
    })
    // A Chrome that crashes answers nothing: fail what is waiting, and every later call.
    let lost = null
    const drop = () => {
      lost = new Error('Chrome went away (the DevTools connection closed)')
      for (const call of [...pending.values(), ...waiters.values()]) call.reject(lost)
      pending.clear()
      waiters.clear()
    }
    ws.addEventListener('close', drop)
    ws.addEventListener('error', drop)
    send = (method, params = {}) =>
      new Promise((resolve, reject) => {
        if (lost) return reject(lost)
        const id = ++nextId
        pending.set(id, { resolve, reject, method })
        ws.send(JSON.stringify({ id, method, params }))
      })
    await send('Page.enable')
    await send('Runtime.enable')
  } catch (err) {
    await discard()
    throw err
  }
  const once = (event) => new Promise((resolve, reject) => waiters.set(event, { resolve, reject }))

  return {
    send,
    /** Loads `url` and waits for its load event, its fonts and `settle` ms more. */
    async open(url, settle = 600) {
      const loaded = once('Page.loadEventFired')
      await send('Page.navigate', { url })
      await loaded
      await this.eval('document.fonts.ready.then(() => true)')
      await new Promise((resolve) => setTimeout(resolve, settle))
    },
    async eval(expression) {
      const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })
      if (exceptionDetails) throw new Error(`eval: ${exceptionDetails.text}`)
      return result.value
    },
    /** A viewport of `width`x`height` CSS px at `scale` device px each, in the `theme` colour scheme. */
    async viewport(width, height, scale, theme) {
      await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile: false })
      await send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: theme }] })
    },
    /** The viewport as an image: lossless PNG, or WebP at `quality`. The page's own background is kept transparent. */
    async shot(format = 'png', quality) {
      await send('Emulation.setDefaultBackgroundColorOverride', { color: { r: 0, g: 0, b: 0, a: 0 } })
      const { data } = await send('Page.captureScreenshot', { format, quality, captureBeyondViewport: false })
      return Buffer.from(data, 'base64')
    },
    async close() {
      try {
        await send('Browser.close')
      } catch {
        // already gone, or not answering: discard kills it
      }
      await Promise.race([
        new Promise((resolve) => (proc.exitCode === null && proc.signalCode === null ? proc.once('exit', resolve) : resolve())),
        new Promise((resolve) => setTimeout(resolve, 5000)),
      ])
      await discard()
    },
  }
}
