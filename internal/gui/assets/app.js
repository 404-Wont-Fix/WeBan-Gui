import { Events, Window } from '/wails/runtime.js'

const state = {
  accounts: [],
  unselected: new Set(),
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
  firstRun: false,
  form: null,
  wizardStep: 0,
  saveTarget: '',
  busy: false,
}

const el = (id) => document.getElementById(id)

const tenantChecks = new Map()
let tenantSeq = 0

function defaultForm() {
  return {
    accounts: [],
    studyMode: 'true',
    examMode: 'true',
    randomAnswer: true,
    studyTime: '20,10',
    videoSpeed: 2,
    examQuestionTime: '3,3',
    examSubmitMatchRate: 90,
    maxWorkers: 5,
    browserPath: '',
    cdpHost: '',
    cdpPort: 0,
    debug: false,
    captchaUrl: '',
    captchaToken: '',
    jupiterFallback: false,
    ai: {
      enable: false,
      baseUrl: 'https://opencode.ai/zen/v1',
      apiKey: '',
      model: 'nemotron-3-ultra-free',
      timeout: 60,
      maxRetries: 2,
    },
  }
}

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

function isAccountSelected(acc) {
  return !state.unselected.has(acc.name)
}

function selectedAccounts() {
  return state.accounts.filter(isAccountSelected).map((acc) => acc.name)
}

function renderAccounts() {
  const list = el('acc-list')
  const selected = state.accounts.filter(isAccountSelected).length
  el('acc-count').textContent = state.accounts.length
    ? `${selected}/${state.accounts.length}`
    : '0'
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

    const check = document.createElement('input')
    check.type = 'checkbox'
    check.className = 'acc-check'
    check.checked = isAccountSelected(acc)
    check.disabled = state.running
    check.title = check.checked ? '已勾选，点击取消' : '点击加入运行'
    check.addEventListener('change', () => {
      if (state.running) return
      if (check.checked) {
        state.unselected.delete(acc.name)
      } else {
        state.unselected.add(acc.name)
      }
      renderAccounts()
      updateStartDisabled()
    })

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
    if (!check.checked) {
      detail.textContent = '未勾选，不参与运行'
    } else {
      detail.textContent = acc.need > 0 ? `进度 ${acc.done}/${acc.need}` : acc.detail || ''
    }
    meta.append(name, detail)

    const badge = document.createElement('span')
    if (check.checked) {
      badge.className = badgeClass(acc.state)
      badge.textContent = acc.state || '排队'
    } else {
      badge.className = 'badge'
      badge.textContent = '未选'
    }

    li.append(check, avatar, meta, badge)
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

function updateStartDisabled() {
  el('btn-start').disabled =
    state.running ||
    state.stopping ||
    !el('wizard').hidden ||
    selectedAccounts().length === 0
}

function renderRun(data) {
  const wasRunning = state.running
  state.running = !!data.running
  state.stopping = !!data.stopping
  state.lastError = data.error || ''
  if (wasRunning !== state.running) {
    renderAccounts()
  }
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
  el('btn-stop').disabled = !state.running || state.stopping
  updateStartDisabled()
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

/* ---------- 设置表单 ---------- */

function setVal(id, value) {
  const node = el(id)
  if (!node) return
  node.value = value == null ? '' : String(value)
  if (node.dataset.enhanced === '1') syncSelect(node)
}

function syncSelect(select) {
  const wrap = select.closest('.select')
  if (!wrap) return
  const label = wrap.querySelector('.select-label')
  const current = select.options[select.selectedIndex]
  if (label) {
    label.textContent = current ? current.textContent : select.value || ''
  }
  wrap.querySelectorAll('.select-option').forEach((item) => {
    const on = item.dataset.value === select.value
    item.classList.toggle('active', on)
    item.setAttribute('aria-selected', on ? 'true' : 'false')
  })
}

function closeSelect(wrap) {
  if (!wrap) return
  const menu = wrap.querySelector('.select-menu')
  const trigger = wrap.querySelector('.select-trigger')
  if (menu) menu.hidden = true
  wrap.classList.remove('open')
  if (trigger) trigger.setAttribute('aria-expanded', 'false')
}

function closeAllSelects() {
  document.querySelectorAll('.select.open').forEach(closeSelect)
}

function openSelect(wrap) {
  closeAllSelects()
  const menu = wrap.querySelector('.select-menu')
  const trigger = wrap.querySelector('.select-trigger')
  if (!menu) return
  menu.hidden = false
  wrap.classList.add('open')
  if (trigger) trigger.setAttribute('aria-expanded', 'true')
  const active = menu.querySelector('.select-option.active') || menu.firstElementChild
  if (active) active.focus()
}

// 把原生 select 包装成跟随主题的自定义下拉，原生 select 仅保留取值。
function enhanceSelects() {
  for (const select of document.querySelectorAll('select')) {
    if (select.dataset.enhanced === '1') continue
    select.dataset.enhanced = '1'

    // 下拉触发按钮不适合放在 label 里，保留 .field 样式改成 div。
    const fieldLabel = select.closest('label.field')
    if (fieldLabel) {
      const div = document.createElement('div')
      div.className = fieldLabel.className
      while (fieldLabel.firstChild) div.appendChild(fieldLabel.firstChild)
      fieldLabel.replaceWith(div)
    }

    const wrap = document.createElement('div')
    wrap.className = 'select'
    select.parentNode.insertBefore(wrap, select)
    wrap.appendChild(select)
    select.classList.add('select-native')

    const trigger = document.createElement('button')
    trigger.type = 'button'
    trigger.className = 'select-trigger'
    trigger.setAttribute('aria-haspopup', 'listbox')
    trigger.setAttribute('aria-expanded', 'false')

    const label = document.createElement('span')
    label.className = 'select-label'
    const caret = document.createElement('span')
    caret.className = 'select-caret'
    caret.textContent = '▾'
    trigger.append(label, caret)

    const menu = document.createElement('div')
    menu.className = 'select-menu'
    menu.setAttribute('role', 'listbox')
    menu.hidden = true

    for (const opt of Array.from(select.options)) {
      const item = document.createElement('button')
      item.type = 'button'
      item.className = 'select-option'
      item.setAttribute('role', 'option')
      item.dataset.value = opt.value
      item.textContent = opt.textContent
      item.addEventListener('click', (ev) => {
        ev.stopPropagation()
        select.value = opt.value
        syncSelect(select)
        closeSelect(wrap)
        select.dispatchEvent(new Event('change', { bubbles: true }))
        select.dispatchEvent(new Event('input', { bubbles: true }))
      })
      menu.appendChild(item)
    }

    trigger.addEventListener('click', (ev) => {
      ev.stopPropagation()
      if (menu.hidden) {
        openSelect(wrap)
      } else {
        closeSelect(wrap)
      }
    })
    trigger.addEventListener('keydown', (ev) => {
      if (ev.key === 'ArrowDown' || ev.key === 'Enter' || ev.key === ' ') {
        ev.preventDefault()
        openSelect(wrap)
      }
    })
    menu.addEventListener('keydown', (ev) => {
      if (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp') return
      ev.preventDefault()
      const items = Array.from(menu.querySelectorAll('.select-option'))
      const index = items.indexOf(document.activeElement)
      const next =
        ev.key === 'ArrowDown'
          ? (index + 1 + items.length) % items.length
          : (index - 1 + items.length) % items.length
      items[next].focus()
    })
    select.addEventListener('change', () => syncSelect(select))

    wrap.append(trigger, menu)
    syncSelect(select)
  }

  document.addEventListener('click', () => closeAllSelects())
  document.addEventListener('keydown', (ev) => {
    if (ev.key === 'Escape') closeAllSelects()
  })
}

function setCheck(id, value) {
  const node = el(id)
  if (node) node.checked = !!value
}

function setTenantCheck(node, ok, message) {
  if (!node) return
  node.textContent = message || ''
  node.classList.toggle('ok', ok === true)
  node.classList.toggle('err', ok === false)
}

function verifyTenant(name, button, check) {
  const tenant = (name || '').trim()
  if (!tenant) {
    setTenantCheck(check, false, '请先填写学校全称')
    return
  }
  if (button.disabled) return
  const id = `t${++tenantSeq}`
  const label = button.textContent
  button.disabled = true
  button.textContent = '验证中…'
  setTenantCheck(check, null, '正在查询学校代码…')
  const done = (data) => {
    button.disabled = false
    button.textContent = label
    const ok = !!data.ok
    const message = data.message || (ok ? '学校验证通过' : '未找到该学校')
    setTenantCheck(check, ok, message)
  }
  tenantChecks.set(id, done)
  Events.Emit('ui:tenant-verify', { id, tenantName: tenant })
  setTimeout(() => {
    if (tenantChecks.has(id)) {
      tenantChecks.delete(id)
      done({ ok: false, message: '验证超时，请检查网络后重试' })
    }
  }, 20000)
}

function addAccountRow(acc) {
  const data = acc || {}
  const row = document.createElement('div')
  row.className = 'account-row'
  row.innerHTML = `
    <div class="field school">
      <span>学校全称</span>
      <div class="verify-row">
        <input data-field="tenantName" placeholder="与登录页一致" />
        <button type="button" class="btn secondary row-verify">验证</button>
      </div>
      <span class="tenant-check"></span>
    </div>
    <label class="field"><span>用户名</span><input data-field="username" /></label>
    <label class="field"><span>密码</span><input type="password" data-field="password" /></label>
    <label class="field"><span>用户 ID（可选）</span><input data-field="userId" /></label>
    <label class="field"><span>Token（可选）</span><input type="password" data-field="token" /></label>
    <button type="button" class="ghost row-remove">删除</button>`
  const set = (key, value) => {
    const input = row.querySelector(`[data-field="${key}"]`)
    if (input) input.value = value || ''
  }
  set('tenantName', data.tenantName)
  set('username', data.username)
  set('password', data.password)
  set('userId', data.userId)
  set('token', data.token)

  const input = row.querySelector('[data-field="tenantName"]')
  const check = row.querySelector('.tenant-check')
  const verify = row.querySelector('.row-verify')
  verify.addEventListener('click', () => verifyTenant(input.value, verify, check))
  row.querySelector('.row-remove').addEventListener('click', () => {
    row.remove()
    if (el('account-rows').children.length === 0) addAccountRow({})
  })
  el('account-rows').appendChild(row)
}

function renderAccountRows(accounts) {
  const box = el('account-rows')
  box.innerHTML = ''
  const list = Array.isArray(accounts) ? accounts.filter(Boolean) : []
  if (list.length === 0) {
    addAccountRow({})
    return
  }
  for (const acc of list) addAccountRow(acc)
}

function syncWizardFromForm(force) {
  if (!force && !el('wizard').hidden && state.wizardStep > 0) return
  const f = state.form || defaultForm()
  setVal('wz-study-mode', f.studyMode)
  setVal('wz-exam-mode', f.examMode)
  setCheck('wz-random', f.randomAnswer)
  const ai = f.ai || defaultForm().ai
  setCheck('wz-ai', ai.enable)
  setVal('wz-ai-base-url', ai.baseUrl)
  setVal('wz-ai-api-key', ai.apiKey)
  setVal('wz-ai-model', ai.model)
  setVal('wz-ai-timeout', ai.timeout)
  setVal('wz-ai-max-retries', ai.maxRetries)
}

function applyForm(form) {
  state.form = form || defaultForm()
  const f = state.form
  setVal('studyMode', f.studyMode)
  setCheck('randomAnswer', f.randomAnswer)
  setVal('studyTime', f.studyTime)
  setVal('maxWorkers', f.maxWorkers)
  setVal('examMode', f.examMode)
  setVal('examQuestionTime', f.examQuestionTime)
  setVal('examSubmitMatchRate', f.examSubmitMatchRate)
  setVal('videoSpeed', f.videoSpeed)
  setVal('browserPath', f.browserPath)
  setVal('cdpHost', f.cdpHost)
  setVal('cdpPort', f.cdpPort)
  setVal('captchaUrl', f.captchaUrl)
  setVal('captchaToken', f.captchaToken)
  setCheck('jupiterFallback', f.jupiterFallback)
  setCheck('debug', f.debug)
  const ai = f.ai || defaultForm().ai
  setCheck('aiEnable', ai.enable)
  setVal('aiBaseUrl', ai.baseUrl)
  setVal('aiApiKey', ai.apiKey)
  setVal('aiModel', ai.model)
  setVal('aiTimeout', ai.timeout)
  setVal('aiMaxRetries', ai.maxRetries)
  renderAccountRows(f.accounts)
  syncWizardFromForm()
}

function collectForm() {
  const base = state.form || defaultForm()
  const accounts = []
  for (const row of el('account-rows').querySelectorAll('.account-row')) {
    const get = (key) => (row.querySelector(`[data-field="${key}"]`)?.value || '').trim()
    const acc = {
      tenantName: get('tenantName'),
      username: get('username'),
      password: get('password'),
      userId: get('userId'),
      token: get('token'),
    }
    if (acc.tenantName || acc.username || acc.password || acc.userId || acc.token) {
      accounts.push(acc)
    }
  }
  return {
    ...base,
    accounts,
    studyMode: el('studyMode').value,
    examMode: el('examMode').value,
    randomAnswer: el('randomAnswer').checked,
    studyTime: el('studyTime').value.trim(),
    videoSpeed: Number(el('videoSpeed').value || 0),
    examQuestionTime: el('examQuestionTime').value.trim(),
    examSubmitMatchRate: Number(el('examSubmitMatchRate').value || 0),
    maxWorkers: Number(el('maxWorkers').value || 0),
    browserPath: el('browserPath').value.trim(),
    cdpHost: el('cdpHost').value.trim(),
    cdpPort: Number(el('cdpPort').value || 0),
    debug: el('debug').checked,
    captchaUrl: el('captchaUrl').value.trim(),
    captchaToken: el('captchaToken').value.trim(),
    jupiterFallback: el('jupiterFallback').checked,
    ai: {
      enable: el('aiEnable').checked,
      baseUrl: el('aiBaseUrl').value.trim(),
      apiKey: el('aiApiKey').value.trim(),
      model: el('aiModel').value.trim(),
      timeout: Number(el('aiTimeout').value || 0),
      maxRetries: Number(el('aiMaxRetries').value || 0),
    },
  }
}

function setBusy(busy) {
  state.busy = busy
  el('btn-settings-save').disabled = busy
  el('btn-settings-cancel').disabled = busy
  el('btn-settings-close').disabled = busy
  el('btn-wizard-next').disabled = busy
  el('btn-wizard-skip').disabled = busy
  if (!busy) setWizardStep(state.wizardStep)
  else el('btn-wizard-prev').disabled = true
}

function requestSave(form) {
  if (state.busy) return
  setBusy(true)
  el('settings-hint').textContent = '正在保存…'
  Events.Emit('ui:settings-save', { form })
}

function openSettings() {
  applyForm(state.form)
  el('settings').hidden = false
}

function closeSettings() {
  el('settings').hidden = true
  el('settings-hint').textContent = ''
}

function switchTab(tab) {
  document.querySelectorAll('#settings-nav .nav-item').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.tab === tab)
  })
  document.querySelectorAll('#settings-content .tab-panel').forEach((panel) => {
    panel.classList.toggle('active', panel.dataset.tab === tab)
  })
}

function setWizardStep(step) {
  state.wizardStep = step
  document.querySelectorAll('#wizard .wizard-step').forEach((panel) => {
    panel.classList.toggle('active', Number(panel.dataset.step) === step)
  })
  document.querySelectorAll('#wizard .wizard-dot').forEach((dot, index) => {
    dot.classList.toggle('active', index <= step)
  })
  el('btn-wizard-prev').disabled = state.busy || step === 0
  const aiOn = el('wz-ai').checked
  const last = step === 3 || (step === 2 && !aiOn)
  el('btn-wizard-next').textContent = last ? '完成' : '下一步'
}

function openWizard() {
  setWizardStep(0)
  syncWizardFromForm(true)
  el('wizard').hidden = false
  updateStartDisabled()
  setTimeout(() => el('wz-tenant').focus(), 60)
}

function closeWizard() {
  el('wizard').hidden = true
  state.firstRun = false
  updateStartDisabled()
}

function wizardForm() {
  const base = state.form || defaultForm()
  const username = el('wz-username').value.trim()
  const password = el('wz-password').value || username
  return {
    ...base,
    accounts: [
      {
        tenantName: el('wz-tenant').value.trim(),
        username,
        password,
        userId: '',
        token: '',
      },
    ],
    studyMode: el('wz-study-mode').value,
    examMode: el('wz-exam-mode').value,
    randomAnswer: el('wz-random').checked,
    ai: {
      ...base.ai,
      enable: el('wz-ai').checked,
      baseUrl: el('wz-ai-base-url').value.trim(),
      apiKey: el('wz-ai-api-key').value.trim(),
      model: el('wz-ai-model').value.trim(),
      timeout: Number(el('wz-ai-timeout').value || 0),
      maxRetries: Number(el('wz-ai-max-retries').value || 0),
    },
  }
}

function finishWizard() {
  const tenant = el('wz-tenant').value.trim()
  const username = el('wz-username').value.trim()
  if (!tenant || !username) {
    toast({ level: 'warning', message: '请填写学校全称和用户名' })
    return
  }
  if (el('wz-ai').checked) {
    const baseUrl = el('wz-ai-base-url').value.trim()
    const model = el('wz-ai-model').value.trim()
    if (!baseUrl || !model) {
      setWizardStep(3)
      toast({ level: 'warning', message: '请填写 AI 接口地址和模型名称' })
      return
    }
  }
  state.saveTarget = 'wizard'
  requestSave(wizardForm())
}

function skipWizard() {
  state.saveTarget = 'wizard-skip'
  const base = state.form || defaultForm()
  requestSave({ ...base, accounts: [] })
}

/* ---------- 事件绑定 ---------- */

function bindActions() {
  el('btn-start').addEventListener('click', () =>
    Events.Emit('ui:start', { accounts: selectedAccounts() }),
  )
  el('btn-stop').addEventListener('click', () => Events.Emit('ui:stop'))
  el('btn-logs').addEventListener('click', () => Events.Emit('ui:open-logs'))

  el('btn-settings').addEventListener('click', openSettings)
  el('btn-settings-close').addEventListener('click', closeSettings)
  el('btn-settings-cancel').addEventListener('click', closeSettings)
  el('btn-settings-save').addEventListener('click', () => {
    state.saveTarget = 'settings'
    requestSave(collectForm())
  })
  el('btn-add-account').addEventListener('click', () => addAccountRow({}))
  for (const btn of document.querySelectorAll('#settings-nav .nav-item')) {
    btn.addEventListener('click', () => switchTab(btn.dataset.tab))
  }
  el('btn-config-reload').addEventListener('click', () => Events.Emit('ui:ready'))
  el('btn-config-save').addEventListener('click', async () => {
    await Events.Emit('ui:config-save', { text: el('config-text').value })
  })

  el('btn-wizard-prev').addEventListener('click', () => {
    if (state.wizardStep > 0) setWizardStep(state.wizardStep - 1)
  })
  el('btn-wizard-next').addEventListener('click', () => {
    if (state.wizardStep === 2 && !el('wz-ai').checked) {
      finishWizard()
      return
    }
    if (state.wizardStep < 3) {
      setWizardStep(state.wizardStep + 1)
      return
    }
    finishWizard()
  })
  el('btn-wizard-skip').addEventListener('click', skipWizard)
  el('wz-ai').addEventListener('change', () => setWizardStep(state.wizardStep))
  el('btn-wz-verify').addEventListener('click', () => {
    verifyTenant(el('wz-tenant').value, el('btn-wz-verify'), el('wz-tenant-check'))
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
    if (e.key !== 'Escape') return
    if (!el('prompt').hidden) {
      answerPrompt('')
      return
    }
    if (!el('settings').hidden) closeSettings()
  })
}

function bindEvents() {
  Events.On('state:accounts', (e) => {
    state.accounts = Array.isArray(e.data) ? e.data : []
    const names = new Set(state.accounts.map((acc) => acc.name))
    for (const name of state.unselected) {
      if (!names.has(name)) state.unselected.delete(name)
    }
    renderAccounts()
    updateStartDisabled()
  })
  Events.On('state:log', (e) => appendLog(e.data || {}))
  Events.On('state:run', (e) => renderRun(e.data || {}))
  Events.On('state:prompt', (e) => showPrompt(e.data))
  Events.On('state:firstrun', (e) => {
    const data = e.data || {}
    state.firstRun = !!data.firstRun
    if (state.firstRun) openWizard()
    updateStartDisabled()
  })
  Events.On('data:settings', (e) => {
    applyForm(e.data || defaultForm())
  })
  Events.On('state:settings-saved', (e) => {
    const data = e.data || {}
    setBusy(false)
    if (!data.ok) {
      el('settings-hint').textContent = data.message || '保存失败'
      return
    }
    el('settings-hint').textContent = ''
    if (state.saveTarget === 'settings') closeSettings()
    if (state.saveTarget === 'wizard' || state.saveTarget === 'wizard-skip') closeWizard()
    state.saveTarget = ''
  })
  Events.On('state:tenant-verified', (e) => {
    const data = e.data || {}
    const done = tenantChecks.get(data.id)
    if (!done) return
    tenantChecks.delete(data.id)
    done(data)
  })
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
  enhanceSelects()
  bindActions()
  bindEvents()
  renderAccounts()
  renderRun({ running: false })
  renderLogs()
  setWizardStep(0)
  Events.Emit('ui:ready')
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', boot)
} else {
  boot()
}
