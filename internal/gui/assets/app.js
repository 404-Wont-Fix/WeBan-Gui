import { Events, Window } from '/wails/runtime.js'

const state = {
  accounts: [],
  running: false,
  stopping: false,
  filter: '',
  logs: [],
  prompt: null,
  hasRun: false,
  startedAt: 0,
  elapsed: 0,
  summary: '',
  lastError: '',
  ticker: null,
}

const el = (id) => document.getElementById(id)

function isWindows() {
  return navigator.userAgent.includes('Windows')
}

function initPlatform() {
  if (isWindows()) {
    document.body.classList.add('win')
    el('win-controls').hidden = false
  }
  for (const btn of document.querySelectorAll('.win-btn')) {
    btn.addEventListener('click', async () => {
      const act = btn.dataset.act
      try {
        if (act === 'min') await Window.Minimise()
        else if (act === 'max') await Window.ToggleMaximise()
        else if (act === 'close') await Window.Close()
      } catch (err) {
        console.error(err)
      }
    })
  }
}

function initTheme() {
  const saved = localStorage.getItem('weban-theme')
  if (saved === 'light' || saved === 'dark') {
    document.documentElement.dataset.theme = saved
  }
  el('btn-theme').addEventListener('click', () => {
    const current =
      document.documentElement.dataset.theme ||
      (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
    const next = current === 'dark' ? 'light' : 'dark'
    document.documentElement.dataset.theme = next
    localStorage.setItem('weban-theme', next)
  })
}

function badgeClass(stateText) {
  switch (stateText) {
    case '完成':
      return 'badge ok'
    case '失败':
      return 'badge err'
    case '已停止':
      return 'badge warn'
    case '登录中':
    case '学习中':
    case '考试中':
      return 'badge busy'
    default:
      return 'badge'
  }
}

function renderAccounts() {
  const list = el('acc-list')
  el('acc-count').textContent = String(state.accounts.length)
  list.innerHTML = ''
  if (state.accounts.length === 0) {
    const li = document.createElement('li')
    li.className = 'empty'
    li.textContent = '配置里还没有账号'
    list.appendChild(li)
    renderSummary()
    return
  }
  for (const acc of state.accounts) {
    const li = document.createElement('li')
    li.className = 'acc-item'
    const initial = (acc.name || '?').slice(0, 1).toUpperCase()

    const avatar = document.createElement('div')
    avatar.className = 'avatar'
    avatar.textContent = initial

    const meta = document.createElement('div')
    meta.className = 'acc-meta'
    const name = document.createElement('div')
    name.className = 'acc-name'
    name.textContent = acc.name || '未知账号'
    const detail = document.createElement('div')
    detail.className = 'acc-detail'
    detail.textContent = acc.need > 0 ? `进度 ${acc.done}/${acc.need}` : acc.detail || ''
    meta.append(name, detail)

    const badge = document.createElement('span')
    badge.className = badgeClass(acc.state)
    badge.textContent = acc.state || '排队'

    li.append(avatar, meta, badge)
    list.appendChild(li)
  }
  renderSummary()
}

function formatDuration(ms) {
  const total = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const pad = (n) => String(n).padStart(2, '0')
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`
}

function totalProgress() {
  let done = 0
  let need = 0
  for (const acc of state.accounts) {
    if (acc.need > 0) {
      done += acc.done
      need += acc.need
    }
  }
  return { done, need }
}

// 底部状态条只在跑过任务后出现：运行中显示用时与进度，结束后显示本次汇总。
function renderSummary() {
  const card = el('summary-card')
  if (!state.hasRun) {
    card.hidden = true
    return
  }
  card.hidden = false
  const elapsed = state.running ? Date.now() - state.startedAt : state.elapsed
  const parts = []
  if (state.running) {
    parts.push(state.stopping ? '停止中' : '运行中')
  } else {
    parts.push(state.lastError ? '已结束（有错误）' : '已结束')
  }
  parts.push(`用时 ${formatDuration(elapsed)}`)
  const p = totalProgress()
  if (p.need > 0) {
    parts.push(`进度 ${p.done}/${p.need}`)
  }
  if (state.summary) {
    parts.push(state.summary)
  }
  if (state.lastError) {
    parts.push(state.lastError)
  }
  el('summary').textContent = parts.join(' · ')

  const dot = el('summary-dot')
  dot.classList.toggle('run', state.running && !state.stopping)
  dot.classList.toggle('stop', state.running && state.stopping)
  dot.classList.toggle('err', !state.running && !!state.lastError)
}

function startTicker() {
  if (state.ticker) return
  state.ticker = setInterval(renderSummary, 1000)
}

function stopTicker() {
  if (state.ticker) {
    clearInterval(state.ticker)
    state.ticker = null
  }
}

function renderRun(data) {
  const wasRunning = state.running
  state.running = !!data.running
  state.stopping = !!data.stopping
  state.lastError = data.error || ''
  if (!wasRunning && state.running) {
    state.hasRun = true
    state.startedAt = Date.now()
    state.elapsed = 0
    state.summary = ''
    state.logs = []
    renderLogs()
    startTicker()
  }
  if (data.summary) {
    state.summary = data.summary
  }
  if (wasRunning && !state.running) {
    state.elapsed = Date.now() - state.startedAt
    stopTicker()
  }

  const pill = el('status-pill')
  const text = el('status-text')
  pill.classList.toggle('running', state.running && !state.stopping)
  pill.classList.toggle('stopping', state.running && state.stopping)
  pill.classList.toggle('error', !state.running && !!data.error)
  if (state.running) {
    text.textContent = state.stopping ? '停止中' : '运行中'
  } else {
    text.textContent = data.error || '空闲'
  }
  el('btn-start').disabled = state.running || state.stopping
  el('btn-stop').disabled = !state.running || state.stopping
  renderSummary()
}

function matchFilter(entry) {
  if (!state.filter) return true
  const haystack = `${entry.account || ''} ${entry.message || ''}`.toLowerCase()
  return haystack.includes(state.filter)
}

function buildLogLine(entry) {
  const line = document.createElement('div')
  line.className = 'log-line ' + (entry.level || '').toLowerCase()

  const time = document.createElement('span')
  time.className = 'log-time'
  time.textContent = entry.time

  const parts = [time]
  if (entry.account && entry.account !== '系统') {
    const acc = document.createElement('span')
    acc.className = 'log-acc'
    acc.textContent = entry.account
    parts.push(acc)
  }
  const msg = document.createElement('span')
  msg.className = 'log-msg'
  msg.textContent = entry.message
  parts.push(msg)

  line.append(...parts)
  return line
}

function renderLogs() {
  const box = el('logs')
  box.innerHTML = ''
  const visible = state.logs.filter(matchFilter)
  if (visible.length === 0) {
    const empty = document.createElement('div')
    empty.className = 'log-empty'
    empty.textContent = state.logs.length === 0 ? '等待运行…' : '没有匹配的日志'
    box.appendChild(empty)
    return
  }
  const frag = document.createDocumentFragment()
  for (const entry of visible) {
    frag.appendChild(buildLogLine(entry))
  }
  box.appendChild(frag)
  box.scrollTop = box.scrollHeight
}

function appendLog(entry) {
  state.logs.push(entry)
  if (state.logs.length > 2000) {
    state.logs.splice(0, state.logs.length - 2000)
  }
  if (!matchFilter(entry)) return
  const box = el('logs')
  const empty = box.querySelector('.log-empty')
  if (empty) empty.remove()
  const atBottom = box.scrollTop + box.clientHeight >= box.scrollHeight - 24
  box.appendChild(buildLogLine(entry))
  while (box.childElementCount > 2000) {
    box.removeChild(box.firstElementChild)
  }
  if (atBottom) {
    box.scrollTop = box.scrollHeight
  }
}

function toast(data) {
  const node = document.createElement('div')
  node.className = 'toast ' + (data.level || '')
  node.textContent = data.message
  el('toasts').appendChild(node)
  setTimeout(() => node.remove(), 4000)
}

function showPrompt(data) {
  const backdrop = el('prompt')
  if (!data || !data.id) {
    backdrop.hidden = true
    state.prompt = null
    return
  }
  state.prompt = data
  el('prompt-msg').textContent = data.message || ''
  const img = el('prompt-image')
  if (data.image) {
    img.src = data.image
    img.hidden = false
  } else {
    img.hidden = true
    img.removeAttribute('src')
  }
  const input = el('prompt-input')
  input.value = ''
  backdrop.hidden = false
  input.focus()
}

async function answerPrompt(value) {
  if (!state.prompt) return
  const id = state.prompt.id
  state.prompt = null
  el('prompt').hidden = true
  await Events.Emit('ui:prompt-answer', { id, value })
}

function bindActions() {
  el('btn-start').addEventListener('click', () => Events.Emit('ui:start'))
  el('btn-stop').addEventListener('click', () => Events.Emit('ui:stop'))
  el('btn-logs').addEventListener('click', () => Events.Emit('ui:open-logs'))
  el('btn-settings').addEventListener('click', () => {
    el('drawer').hidden = !el('drawer').hidden
  })
  el('btn-drawer-close').addEventListener('click', () => {
    el('drawer').hidden = true
  })
  el('btn-config-reload').addEventListener('click', () => {
    Events.Emit('ui:ready')
  })
  el('btn-config-save').addEventListener('click', async () => {
    await Events.Emit('ui:config-save', { text: el('config-text').value })
  })

  el('log-filter').addEventListener('input', (e) => {
    state.filter = e.target.value.trim().toLowerCase()
    renderLogs()
  })

  el('btn-prompt-ok').addEventListener('click', () => answerPrompt(el('prompt-input').value))
  el('btn-prompt-skip').addEventListener('click', () => answerPrompt(''))
  el('prompt-input').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      answerPrompt(el('prompt-input').value)
    }
  })

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !el('prompt').hidden) {
      answerPrompt('')
    }
  })
}

function bindEvents() {
  Events.On('state:accounts', (e) => {
    state.accounts = Array.isArray(e.data) ? e.data : []
    renderAccounts()
  })
  Events.On('state:log', (e) => appendLog(e.data || {}))
  Events.On('state:run', (e) => renderRun(e.data || {}))
  Events.On('state:prompt', (e) => showPrompt(e.data))
  Events.On('data:config', (e) => {
    const data = e.data || {}
    el('config-path').textContent = data.path || ''
    el('config-text').value = data.text || ''
  })
  Events.On('toast', (e) => toast(e.data || {}))
}

function boot() {
  initPlatform()
  initTheme()
  bindActions()
  bindEvents()
  renderAccounts()
  renderRun({ running: false })
  renderLogs()
  Events.Emit('ui:ready')
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', boot)
} else {
  boot()
}
