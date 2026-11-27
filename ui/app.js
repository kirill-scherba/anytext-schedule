// Copyright 2026 Kirill Scherba. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be found in the LICENSE file.

// app.js — the screen of the tasks module. No framework and no build step: the module is a binary
// with its page inside it.
//
// The module's own API is the only thing this page talks to; the module asks the installation's
// schedule (/api/mcp/scheduler) and nothing else.

'use strict'

// --- language and theme ------------------------------------------------------------------------

const LANGS = ['ru', 'en']

function storedLang() {
  try {
    const value = localStorage.getItem('anytext.lang')
    if (LANGS.includes(value)) return value
  } catch (e) { /* private mode: the system language is enough */ }
  const system = (navigator.language || '').toLowerCase()
  return system.startsWith('ru') ? 'ru' : 'en'
}

let lang = storedLang()

const STRINGS = {
  ru: {
    tasks: 'Расписание агента', journal: 'Журнал', all: 'Все', active: 'Активные', paused: 'На паузе',
    refresh: 'Обновить',
    failed: 'С ошибкой', newTask: '+ Задание', newTaskTitle: 'Новое задание', editTaskTitle: 'Задание',
    title: 'Название', action: 'Что делать', when: 'Когда', every: 'Повтор',
    once: 'однократно', week: 'неделя', custom: 'свой', everyCustom: 'Свой повтор',
    agent: 'Агент', model: 'Модель', enabled: 'Включена',
    delete: 'Удалить', cancel: 'Отмена', save: 'Сохранить',
    run: 'Запустить', pause: 'Пауза', resume: 'Продолжить', edit: 'Изменить',
    statusPending: 'ждёт', statusRunning: 'выполняется', statusDone: 'готово', statusFailed: 'ошибка',
    statusOff: 'на паузе',
    next: 'запуск', noNext: 'время не задано', runsCount: 'запусков',
    noTasks: 'Заданий пока нет. Агент создаёт их сам, а вы — кнопкой «+ Задание».',
    noRuns: 'Журнал пуст', nothingPaused: 'На паузе ничего нет',
    noFailed: 'Ошибок нет', noActive: 'Активных задач нет',
    reach: 'Установка не отвечает', needAction: 'Нужно, что именно делать',
    needWhen: 'Нужно время первого запуска', badWhen: 'Проверьте дату и время',
    deleteQuestion: 'Удалить задачу?',
    started: 'Запущена', refreshed: 'обновлено',
    every4: 'каждый', owner: 'установка', task: 'задача',
  },
  en: {
    tasks: 'Agent schedule', journal: 'Journal', all: 'All', active: 'Active', paused: 'Paused',
    refresh: 'Refresh',
    failed: 'Failed', newTask: '+ Task', newTaskTitle: 'New task', editTaskTitle: 'Task',
    title: 'Title', action: 'What to do', when: 'When', every: 'Repeat',
    once: 'once', week: 'week', custom: 'custom', everyCustom: 'Custom repeat',
    agent: 'Agent', model: 'Model', enabled: 'Enabled',
    delete: 'Delete', cancel: 'Cancel', save: 'Save',
    run: 'Run now', pause: 'Pause', resume: 'Resume', edit: 'Edit',
    statusPending: 'waiting', statusRunning: 'running', statusDone: 'done', statusFailed: 'failed',
    statusOff: 'paused',
    next: 'next run', noNext: 'no time set', runsCount: 'runs',
    noTasks: 'No tasks yet. An agent creates them itself, you — with "+ Task".',
    noRuns: 'The journal is empty', nothingPaused: 'Nothing is paused',
    noFailed: 'No failures', noActive: 'No active tasks',
    reach: 'The installation does not answer', needAction: 'Say what to do',
    needWhen: 'The first run needs a time', badWhen: 'Check the date and the time',
    deleteQuestion: 'Delete this task?',
    started: 'Started', refreshed: 'refreshed',
    every4: 'every', owner: 'installation', task: 'task',
  },
}

function t(key) {
  const table = STRINGS[lang] || STRINGS.en
  return table[key] !== undefined ? table[key] : key
}

function locale() {
  return lang === 'ru' ? 'ru-RU' : 'en-GB'
}

function applyTheme() {
  let theme = 'dark'
  try {
    theme = localStorage.getItem('anytext-theme') || 'dark'
  } catch (e) { /* private mode */ }
  document.documentElement.classList.toggle('dark', theme !== 'light')
}

// --- helpers ------------------------------------------------------------------------------------

const $ = (id) => document.getElementById(id)

function esc(value) {
  return String(value === undefined || value === null ? '' : value)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;')
}

const pad = (n) => String(n).padStart(2, '0')

/** rfc3339 writes a Date with its local offset. */
function rfc3339(d) {
  const offset = -d.getTimezoneOffset()
  const sign = offset >= 0 ? '+' : '-'
  const abs = Math.abs(offset)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:00` +
    `${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`
}

/** localInput is a Date as the value of <input type="datetime-local">. */
function localInput(d) {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** fromLocalInput reads a datetime-local value as a Date in this time zone. */
function fromLocalInput(value) {
  const [date, time] = String(value).split('T')
  if (!date) return null
  const [y, m, d] = date.split('-').map(Number)
  const [hh, mm] = (time || '00:00').split(':').map(Number)
  return new Date(y, m - 1, d, hh || 0, mm || 0)
}

/** rel says "in 3 hours", "5 minutes ago" in the person's language. */
function rel(iso) {
  const t0 = new Date(iso).getTime()
  if (!isFinite(t0)) return ''
  const diff = t0 - Date.now()
  const abs = Math.abs(diff)
  const rtf = new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' })
  if (abs < 60e3) return rtf.format(Math.round(diff / 1000), 'second')
  if (abs < 3600e3) return rtf.format(Math.round(diff / 60e3), 'minute')
  if (abs < 86400e3) return rtf.format(Math.round(diff / 3600e3), 'hour')
  return rtf.format(Math.round(diff / 86400e3), 'day')
}

/** absolute is the same moment written out, for a tooltip. */
function absolute(iso) {
  if (!iso) return ''
  return new Date(iso).toLocaleString(locale(), {
    day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
  })
}

/** duration is how long a run took. */
function duration(run) {
  if (!run.finished) return ''
  const sec = (new Date(run.finished) - new Date(run.started)) / 1000
  if (!isFinite(sec) || sec < 0) return ''
  if (sec < 60) return `${Math.round(sec)} ${lang === 'ru' ? 'с' : 's'}`
  return `${Math.round(sec / 60)} ${lang === 'ru' ? 'мин' : 'min'}`
}

/** everyLabel turns "24h0m0s" into something a person reads. */
function everyLabel(every) {
  if (!every) return t('once')
  const match = /^(\d+(?:\.\d+)?)(h|m|s)/.exec(every)
  if (!match) return every
  const value = Number(match[1])
  if (match[2] === 'h') {
    if (value % 24 === 0) {
      const days = value / 24
      return `${t('every4')} ${days === 7 ? (lang === 'ru' ? 'неделю' : 'week') : days + (lang === 'ru' ? ' дн.' : ' d')}`
    }
    return `${t('every4')} ${value} ${lang === 'ru' ? 'ч' : 'h'}`
  }
  return `${t('every4')} ${value} ${match[2] === 'm' ? (lang === 'ru' ? 'мин' : 'min') : (lang === 'ru' ? 'с' : 's')}`
}

// --- the state ----------------------------------------------------------------------------------

const state = {
  tasks: [],
  runs: [],
  owner: '',
  filter: 'all',
  ready: true,
  error: '',
  version: '',
  install: '',
  editing: null,
}

// --- the API ------------------------------------------------------------------------------------

class ApiError extends Error {}

async function api(path, options) {
  const res = await fetch(path, options)
  let data = null
  try {
    data = await res.json()
  } catch (e) {
    throw new ApiError(`${res.status} ${res.statusText}`)
  }
  if (!res.ok) throw new ApiError((data && data.error) || `${res.status} ${res.statusText}`)
  return data
}

async function loadStatus() {
  try {
    const st = await api('api/status')
    state.ready = !!st.ready
    state.error = st.error || ''
    state.version = st.version || ''
    state.install = st.install || ''
    $('footInfo').textContent = `v${state.version} · ${t('owner')} ${state.install}`
    if (!st.ready) showNotice(`${t('reach')}: ${state.error}`)
    else hideNotice()
  } catch (e) {
    state.ready = false
    showNotice(`${t('reach')}: ${e.message}`)
  }
}

async function loadTasks() {
  const snap = await api('api/tasks')
  state.tasks = snap.tasks || []
  state.runs = snap.runs || []
  state.owner = snap.owner || ''
  $('owner').textContent = state.owner ? `${t('owner')} ${state.owner}` : ''
}

let refreshTimer = null

async function refresh(quiet) {
  if (refreshTimer) {
    clearTimeout(refreshTimer)
    refreshTimer = null
  }
  try {
    await loadTasks()
    render()
    if (!quiet) hideNotice()
  } catch (e) {
    showNotice(`${t('reach')}: ${e.message}`)
  } finally {
    scheduleRefresh()
  }
}

/** scheduleRefresh asks again in a while: the clock moves, and a screen that never updates is a
 *  screen that lies. Paused while the person is editing and while the tab is hidden. */
function scheduleRefresh() {
  refreshTimer = setTimeout(() => {
    if (document.hidden || state.editing) {
      scheduleRefresh()
      return
    }
    refresh(true)
  }, 20000)
}

// --- rendering ----------------------------------------------------------------------------------

function visibleTasks() {
  const now = Date.now()
  return state.tasks.filter((task) => {
    if (state.filter === 'active') return task.enabled && task.status !== 'failed'
    if (state.filter === 'paused') return !task.enabled
    if (state.filter === 'failed') return task.status === 'failed'
    return true
  }).sort((a, b) => {
    // Soonest first; a task without a time (paused one-off) goes to the end.
    const at = a.when ? new Date(a.when).getTime() : Infinity
    const bt = b.when ? new Date(b.when).getTime() : Infinity
    return at - bt || 0
  })
}

function statusOf(task) {
  if (!task.enabled) return { key: 'off', label: t('statusOff') }
  const map = {
    pending: { key: 'pending', label: t('statusPending') },
    running: { key: 'running', label: t('statusRunning') },
    done: { key: 'done', label: t('statusDone') },
    failed: { key: 'failed', label: t('statusFailed') },
  }
  return map[task.status] || { key: 'pending', label: task.status || t('statusPending') }
}

function render() {
  const tasks = visibleTasks()
  const box = $('tasks')
  if (!state.tasks.length) {
    box.innerHTML = `<div class="empty">${esc(t('noTasks'))}</div>`
  } else if (!tasks.length) {
    const empty = state.filter === 'paused' ? t('nothingPaused')
      : state.filter === 'failed' ? t('noFailed') : t('noActive')
    box.innerHTML = `<div class="empty">${esc(empty)}</div>`
  } else {
    box.innerHTML = tasks.map(taskHTML).join('')
  }
  renderRuns()
  for (const button of document.querySelectorAll('[data-filter]')) {
    button.classList.toggle('active', button.dataset.filter === state.filter)
  }
}

function taskHTML(task) {
  const status = statusOf(task)
  const when = task.when
    ? `<span title="${esc(absolute(task.when))}">${esc(rel(task.when))} · ${esc(absolute(task.when))}</span>`
    : `<span>${esc(t('noNext'))}</span>`
  const every = task.enabled && task.every ? `<span>${esc(everyLabel(task.every))}</span>` : ''
  const agent = task.agent ? `<span>${esc(task.agent)}</span>` : ''
  const model = task.model ? `<span>${esc(task.model)}</span>` : ''
  const runs = `<span>${esc(t('runsCount'))}: ${task.runs}</span>`
  const result = task.result
    ? `<div class="result" title="${esc(task.result)}">${esc(task.result)}</div>`
    : ''
  return `
    <article class="task ${task.enabled ? '' : 'off'}" data-id="${esc(task.id)}">
      <div class="head">
        <span class="name">${esc(task.title || task.action.split('\n')[0].slice(0, 60))}</span>
        <span class="badge ${status.key}">${esc(status.label)}</span>
      </div>
      <div class="meta">${when}${every}${runs}${agent}${model}</div>
      <div class="action" title="${esc(task.action)}">${esc(task.action)}</div>
      ${result}
      <div class="buttons">
        <button type="button" class="text" data-act="run" data-id="${esc(task.id)}" data-act-title="${esc(t('run'))}">${esc(t('run'))}</button>
        <button type="button" class="text" data-act="toggle" data-id="${esc(task.id)}" data-next="${task.enabled ? 'false' : 'true'}">
          ${task.enabled ? esc(t('pause')) : esc(t('resume'))}
        </button>
        <button type="button" class="text" data-act="edit" data-id="${esc(task.id)}">${esc(t('edit'))}</button>
        <button type="button" class="text danger" data-act="delete" data-id="${esc(task.id)}" data-act-title="${esc(t('delete'))}" title="${esc(t('delete'))}">×</button>
      </div>
    </article>`
}

function renderRuns() {
  const box = $('runs')
  if (!state.runs.length) {
    box.innerHTML = `<div class="empty">${esc(t('noRuns'))}</div>`
    return
  }
  box.innerHTML = state.runs.map((run) => {
    const took = duration(run)
    const status = ['done', 'failed', 'running'].includes(run.status) ? run.status : 'pending'
    return `
      <div class="run" title="${esc(absolute(run.started))}">
        <div class="head">
          <span class="when">${esc(rel(run.started))}</span>
          <span class="name">${esc(run.title || run.task_id)}</span>
          <span class="badge ${status}">${esc(t('status' + status[0].toUpperCase() + status.slice(1)))}</span>
        </div>
        ${run.result ? `<div class="result" title="${esc(run.result)}">${esc(run.result)}</div>` : ''}
        ${took ? `<div class="meta muted">${esc(took)}</div>` : ''}
      </div>`
  }).join('')
}

function showNotice(text) {
  const notice = $('notice')
  notice.textContent = text
  notice.hidden = false
}

function hideNotice() {
  $('notice').hidden = true
}

// --- the editor ---------------------------------------------------------------------------------

const REPEATS = ['', '15m', '30m', '1h', '3h', '6h', '12h', '24h', '168h']

function openEditor(task) {
  state.editing = task || {}
  $('editorError').hidden = true
  $('editorTitle').textContent = task ? t('editTaskTitle') : t('newTaskTitle')
  $('delete').hidden = !task

  const when = task ? new Date(task.when) : new Date(Date.now() + 5 * 60e3)
  $('fTitle').value = task ? task.title || '' : ''
  $('fAction').value = task ? task.action || '' : ''
  $('fWhen').value = localInput(when)
  $('fAgent').value = task ? task.agent || '' : ''
  $('fModel').value = task ? task.model || '' : ''
  $('fEnabled').checked = task ? task.enabled : true

  const every = task ? task.every || '' : ''
  const select = $('fEvery')
  if (REPEATS.includes(every)) {
    select.value = every
    $('fEveryCustom').value = ''
  } else if (every) {
    select.value = 'custom'
    $('fEveryCustom').value = every
  } else {
    select.value = ''
    $('fEveryCustom').value = ''
  }
  toggleCustom()

  $('editor').showModal()
  $('fAction').focus()
}

function toggleCustom() {
  $('everyCustomRow').hidden = $('fEvery').value !== 'custom'
}

function everyValue() {
  const select = $('fEvery').value
  if (select === 'custom') return $('fEveryCustom').value.trim()
  return select
}

async function saveEditor(event) {
  event.preventDefault()
  const error = $('editorError')
  error.hidden = true
  const fail = (message) => {
    error.textContent = message
    error.hidden = false
  }

  const action = $('fAction').value.trim()
  if (!action) return fail(t('needAction'))
  const whenDate = fromLocalInput($('fWhen').value)
  if (!whenDate || !isFinite(whenDate.getTime())) return fail(t('badWhen'))

  const payload = {
    title: $('fTitle').value.trim(),
    action,
    when: rfc3339(whenDate),
    every: everyValue(),
    agent: $('fAgent').value.trim(),
    model: $('fModel').value.trim(),
  }

  const save = $('save')
  save.disabled = true
  try {
    if (state.editing && state.editing.id) {
      await api('api/tasks?id=' + encodeURIComponent(state.editing.id), {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      })
    } else {
      payload.enabled = $('fEnabled').checked
      await api('api/tasks', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      })
    }
    $('editor').close()
    await refresh()
  } catch (e) {
    fail(e.message)
  } finally {
    save.disabled = false
  }
}

async function deleteTask() {
  const task = state.editing
  if (!task || !task.id) return
  if (!window.confirm(t('deleteQuestion'))) return
  try {
    await api('api/tasks?id=' + encodeURIComponent(task.id), { method: 'DELETE' })
    $('editor').close()
    await refresh()
  } catch (e) {
    const error = $('editorError')
    error.textContent = e.message
    error.hidden = false
  }
}

// --- the bar ------------------------------------------------------------------------------------

function setFilter(filter) {
  state.filter = filter
  render()
}

async function action(act, id, button) {
  button.disabled = true
  try {
    if (act === 'run') {
      await api('api/tasks/run?id=' + encodeURIComponent(id), { method: 'POST' })
    } else if (act === 'toggle') {
      const enabled = button.dataset.next === 'true'
      await api(`api/tasks/toggle?id=${encodeURIComponent(id)}&enabled=${enabled}`, { method: 'POST' })
    } else if (act === 'delete') {
      if (!window.confirm(t('deleteQuestion'))) return
      await api('api/tasks?id=' + encodeURIComponent(id), { method: 'DELETE' })
    } else if (act === 'edit') {
      openEditor(state.tasks.find((x) => x.id === id))
      return
    }
    await refresh(true)
  } catch (e) {
    showNotice(e.message)
  } finally {
    button.disabled = false
  }
}

function applyTexts() {
  document.documentElement.lang = lang
  document.title = t('tasks')
  for (const el of document.querySelectorAll('[data-i18n]')) {
    el.textContent = t(el.dataset.i18n)
  }
  for (const el of document.querySelectorAll('[data-i18n-title]')) {
    el.title = t(el.dataset.i18nTitle)
  }
  $('owner').textContent = state.owner ? `${t('owner')} ${state.owner}` : ''
  $('footInfo').textContent = `v${state.version} · ${t('owner')} ${state.install}`
}

function bind() {
  for (const button of document.querySelectorAll('[data-filter]')) {
    button.addEventListener('click', () => setFilter(button.dataset.filter))
  }
  $('refresh').addEventListener('click', () => refresh())
  $('new').addEventListener('click', () => openEditor(null))
  $('cancel').addEventListener('click', () => $('editor').close())
  $('delete').addEventListener('click', deleteTask)
  $('fEvery').addEventListener('change', toggleCustom)
  $('form').addEventListener('submit', saveEditor)
  $('editor').addEventListener('close', () => { state.editing = null })

  // A click on a task's buttons, and a click on a long text to unfold it.
  $('tasks').addEventListener('click', (event) => {
    const button = event.target.closest('button[data-act]')
    if (button) {
      event.preventDefault()
      action(button.dataset.act, button.dataset.id, button)
      return
    }
    const clampable = event.target.closest('.action, .result')
    if (clampable) clampable.classList.toggle('open')
  })
  $('runs').addEventListener('click', (event) => {
    const clampable = event.target.closest('.result')
    if (clampable) clampable.classList.toggle('open')
  })

  window.addEventListener('storage', (event) => {
    if (event.key === 'anytext-theme') applyTheme()
    if (event.key === 'anytext.lang') {
      lang = storedLang()
      applyTexts()
      render()
    }
  })
}

async function start() {
  const inFrame = window.self !== window.top
  if (!inFrame) {
    const params = new URLSearchParams(window.location.search)
    const qLang = params.get('lang')
    if (LANGS.includes(qLang)) lang = qLang
  }
  applyTheme()
  applyTexts()
  bind()
  await loadStatus()
  await refresh()
}

start()
