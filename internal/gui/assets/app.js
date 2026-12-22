import { Events, Window } from '/wails/runtime.js'

const state = {
  accounts: [],
  running: false,
  filter: '',
  prompt: null,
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
}

function renderRun(data) {
  state.running = !!data.running
  const pill = el('status-pill')
  const text = el('status-text')
  if (state.running) {
    pill.classList.add('running')
    pill.classList.remove('error')
    text.textContent = '运行中'
  } else {
    pill.classList.remove('running')
    pill.classList.toggle('error', !!data.error)
    text.textContent = data.error || '空闲'
  }
  el('btn-start').disabled = state.running
  el('btn-stop').disabled = !state.running
  el('summary').textContent = data.summary || (state.running ? '正在执行…' : '尚未运行')
}

function appendLog(entry) {
  if (state.filter && !entry.message.toLowerCase().includes(state.filter)) {
    return
  }
  const box = el('logs')
  const atBottom = box.scrollTop + box.clientHeight >= box.scrollHeight - 24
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
  box.appendChild(line)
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
    const box = el('logs')
    box.innerHTML = ''
    // 过滤变化后由后续日志重建，简单起见只清空当前视图。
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
  Events.Emit('ui:ready')
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', boot)
} else {
  boot()
}
