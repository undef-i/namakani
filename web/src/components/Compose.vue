<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useDisplay } from 'vuetify'
import { intlLocale, t } from '../i18n'
import { useEditor, EditorContent } from '@tiptap/vue-3'
import { avatarColorFor, avatarLetterFor } from '../avatar.js'
import StarterKit from '@tiptap/starter-kit'
import Underline from '@tiptap/extension-underline'
import TextAlign from '@tiptap/extension-text-align'
import { TextStyle } from '@tiptap/extension-text-style'
import Color from '@tiptap/extension-color'
import Link from '@tiptap/extension-link'
import Image from '@tiptap/extension-image'
import * as api from '../api.js'

const maxAttachTotal = computed(() => props.maxAttachmentMB * 1024 * 1024)

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  accounts: { type: Array, default: () => [] },
  initial: { type: Object, default: () => ({}) },
  undoSeconds: { type: Number, default: 5 },
  maxAttachmentMB: { type: Number, default: 20 },
  zIndex: { type: Number, default: 2500 },
  opEvent: { type: Object, default: null },
  resumeSend: { type: Object, default: null },
})
const emit = defineEmits(['update:modelValue', 'done', 'discarded'])

const display = useDisplay()
const lgAndUp = computed(() => display.lgAndUp.value)

const open = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const rootEl = ref(null)
let vvAttached = false
function syncVV() {
  const el = rootEl.value
  const vv = window.visualViewport
  if (!el || !vv) return
  el.style.top = vv.offsetTop + 'px'
  el.style.height = vv.height + 'px'
}
function attachVV() {
  if (vvAttached || !window.visualViewport) return
  vvAttached = true
  window.visualViewport.addEventListener('resize', syncVV)
  window.visualViewport.addEventListener('scroll', syncVV)
  syncVV()
}
function detachVV() {
  if (!vvAttached || !window.visualViewport) return
  vvAttached = false
  window.visualViewport.removeEventListener('resize', syncVV)
  window.visualViewport.removeEventListener('scroll', syncVV)
  const el = rootEl.value
  if (el) {
    el.style.top = ''
    el.style.height = ''
  }
}
const shown = ref(false)
const draftLoading = ref(false)
const leaving = ref(false)
let leaveTimer = null
watch(
  open,
  (v) => {
    if (v) {
      if (leaveTimer) {
        clearTimeout(leaveTimer)
        leaveTimer = null
      }
      leaving.value = false
      shown.value = true
    } else if (shown.value) {
      leaving.value = true
      leaveTimer = setTimeout(() => {
        shown.value = false
        leaving.value = false
        leaveTimer = null
      }, 200)
    }
  },
  { immediate: true },
)

watch([open, lgAndUp], ([isOpen, up]) => {
  if (isOpen && !up) attachVV()
  else detachVV()
}, { immediate: true })
onBeforeUnmount(detachVV)

const accountId = ref('')
const boxKeys = reactive({ to: 0, cc: 0, bcc: 0 })
const toBox = ref(null)
const ccBox = ref(null)
const bccBox = ref(null)
const toChips = ref([])
const ccChips = ref([])
const bccChips = ref([])
const toSearch = ref('')
const ccSearch = ref('')
const bccSearch = ref('')

function chipEnter(field) {
  return (e) => {
    if (e.ctrlKey || e.metaKey) return
    const input = e.target
    if (
      input.getAttribute &&
      input.getAttribute('aria-expanded') === 'true' &&
      input.getAttribute('aria-activedescendant')
    ) {
      return
    }
    e.preventDefault()
    e.stopPropagation()
    const { chips, search, box } = fieldRefs[field]
    const s = search.value.trim()
    if (s) {
      if (!chips.value.includes(s)) chips.value = [...chips.value, s]
      search.value = ''
      boxKeys[field]++
      nextTick(() => {
        box.value?.focus()
      })
    }
  }
}
const onToEnter = chipEnter('to')
const onCcEnter = chipEnter('cc')
const onBccEnter = chipEnter('bcc')

const toMenu = ref(false)
const ccMenu = ref(false)
const bccMenu = ref(false)
function menuGate(store) {
  return computed({
    get: () => store.value,
    set: (v) => {
      store.value = lgAndUp.value ? v : false
    },
  })
}
const toMenuGate = menuGate(toMenu)
const ccMenuGate = menuGate(ccMenu)
const bccMenuGate = menuGate(bccMenu)
const focusedField = ref('')
const fieldRefs = {
  to: { chips: toChips, search: toSearch, box: toBox },
  cc: { chips: ccChips, search: ccSearch, box: ccBox },
  bcc: { chips: bccChips, search: bccSearch, box: bccBox },
}
function suggestFor(field) {
  if (lgAndUp.value) return []
  const { chips, search } = fieldRefs[field]
  const q = (search.value || '').trim().toLowerCase()
  if (!q) return []
  return contactItems.value
    .filter((c) => c.toLowerCase().includes(q) && !chips.value.includes(c))
    .slice(0, 50)
}
function pickSuggest(field, item) {
  const { chips, search, box } = fieldRefs[field]
  if (!chips.value.includes(item)) chips.value = [...chips.value, item]
  search.value = ''
  boxKeys[field]++
  nextTick(() => {
    box.value?.focus()
  })
}
function contactParts(item) {
  const m = /^(.*)<([^>]+)>$/.exec(item)
  if (m) return { name: m[1].trim(), email: m[2].trim() }
  return { name: '', email: item }
}
const suggItems = computed(() =>
  suggestFor(focusedField.value).map((raw) => ({ raw, ...contactParts(raw) })),
)
const suggActive = computed(
  () => !lgAndUp.value && focusedField.value !== '' && suggItems.value.length > 0,
)
let rowTouch = null
function onRowTouchStart(e) {
  const t = e.touches[0]
  rowTouch = { x: t.clientX, y: t.clientY }
}
function onRowTouchEnd(e, it) {
  if (!rowTouch) return
  const t = e.changedTouches[0]
  const moved = Math.abs(t.clientX - rowTouch.x) > 10 || Math.abs(t.clientY - rowTouch.y) > 10
  rowTouch = null
  if (moved) return
  e.preventDefault()
  pickSuggest(focusedField.value, it.raw)
}

const subject = ref('')
const html = ref('')
const plainText = ref('')
const plainTextMode = ref(false)
const attachments = ref([])
const draftId = ref(0)
const schedId = ref(0)
const schedAt = ref(null)
const busy = ref(false)
const sending = ref(false)
const error = ref('')
const attachError = ref('')
const warning = ref('')
const done = ref(false)
const savedAt = ref('')
const fileInput = ref(null)
const imageInput = ref(null)
const maximized = ref(false)
const minimized = ref(false)
const dragOver = ref(false)
const linkMenu = ref(false)
const linkUrl = ref('')
const schedMenu = ref(false)
const schedCustom = ref(false)
const schedWhen = ref('')
const schedInfo = ref('')
const schedInfoShow = ref(false)
const undoShow = ref(false)
const undoLeft = ref(0)
const sendBar = ref('')
const showCc = ref(false)
const contacts = ref([])
const contactsError = ref(false)
let saveTimer = null
let savePromise = null
let savePending = null
let saveSession = 0
let lastSavedJSON = ''
let lastSigHTML = ''
let initializing = false
let restoring = false
let undoTimer = null
let sentTimer = null
let schedClientKey = ''
let pendingOpId = 0
let pendingNotBefore = 0

function stopUndoTimer() {
  if (undoTimer) {
    clearInterval(undoTimer)
    undoTimer = null
  }
}
function stopSentTimer() {
  if (sentTimer) {
    clearTimeout(sentTimer)
    sentTimer = null
  }
}
function hideSendBar() {
  stopUndoTimer()
  stopSentTimer()
  undoShow.value = false
  sendBar.value = ''
}
function showFailedBar() {
  stopUndoTimer()
  stopSentTimer()
  sendBar.value = 'failed'
  undoShow.value = true
  sentTimer = setTimeout(() => {
    sentTimer = null
    if (sendBar.value === 'failed') {
      undoShow.value = false
      sendBar.value = ''
    }
  }, 3500)
}

watch(
  () => props.opEvent,
  (ev) => {
    if (!ev || !pendingOpId || ev.op_id !== pendingOpId) return
    if (ev.undo_failed) {
      pendingOpId = 0
      showFailedBar()
      return
    }
    if (ev.status === 'sealed') {
      stopUndoTimer()
      sendBar.value = 'sealed'
    } else if (ev.status === 'done' && ev.sent) {
      pendingOpId = 0
      hideSendBar()
    } else if (ev.status === 'cancelled') {
      pendingOpId = 0
      hideSendBar()
      restoreOpen()
    } else if (ev.status === 'needs_attention') {
      pendingOpId = 0
      if (ev.sent) hideSendBar()
      else showFailedBar()
    }
  },
)

const title = computed(() =>
  props.initial.reply_to_id ? t('回复邮件') : t('写信'),
)

const contactItems = computed(() =>
  contacts.value.map((c) => (c.name ? c.name + ' <' + c.email + '>' : c.email)),
)

watch(draftLoading, (v) => {
  editor.value?.setEditable(!v)
})

const editor = useEditor({
  extensions: [
    StarterKit,
    Underline,
    TextStyle,
    Color,
    TextAlign.configure({ types: ['heading', 'paragraph'] }),
    Link.configure({ openOnClick: false }),
    Image.configure({ allowBase64: true }),
  ],
  content: '',
  onUpdate: ({ editor: ed }) => {
    html.value = ed.getHTML()
    plainText.value = ed.getText()
  },
})

onBeforeUnmount(() => {
  editor.value?.destroy()
  stopUndoTimer()
  stopSentTimer()
})

let layerPushed = false
function onPopState() {
  if (open.value && layerPushed) {
    layerPushed = false
    closeCompose()
  }
}
onMounted(() => window.addEventListener('popstate', onPopState))
onBeforeUnmount(() => window.removeEventListener('popstate', onPopState))

function escHTML(s) {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

function textToHTML(t) {
  return escHTML(t)
    .split(/\n{2,}/)
    .map((p) => '<p>' + p.replace(/\n/g, '<br>') + '</p>')
    .join('')
}

function sigHTML(sig) {
  if (!sig || !sig.trim()) return ''
  return '<p>' + escHTML(sig).replace(/\n/g, '<br>') + '</p>'
}

function currentSigHTML() {
  const a = props.accounts.find((x) => String(x.id) === String(accountId.value))
  return a ? sigHTML(a.signature || '') : ''
}

function splitAddrStr(s) {
  if (!s) return []
  return s
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)
}

function allChips(chips, search) {
  const extra = (search || '').trim()
  return extra ? [...chips, extra] : [...chips]
}

function chipEmail(s) {
  const m = /<([^<>]+)>/.exec(s)
  return (m ? m[1] : s).trim()
}

function chipValid(s) {
  return /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/.test(chipEmail(s))
}

function invalidOf(arr) {
  return arr.filter((c) => !chipValid(c))
}

const toInvalid = computed(() => invalidOf(toChips.value))
const ccInvalid = computed(() => invalidOf(ccChips.value))
const bccInvalid = computed(() => invalidOf(bccChips.value))

function snapshot() {
  return JSON.stringify({
    account_id: Number(accountId.value),
    to: allChips(toChips.value, toSearch.value).join(', '),
    cc: allChips(ccChips.value, ccSearch.value).join(', '),
    bcc: allChips(bccChips.value, bccSearch.value).join(', '),
    subject: subject.value,
    text: plainText.value,
    html: html.value,
    plain: plainTextMode.value,
    atts: attachments.value.map((a) => a.filename + ':' + a.size),
  })
}

function payload() {
  const ed = editor.value
  const h = ed ? ed.getHTML() : html.value
  const t = plainTextMode.value ? plainText.value : ed ? ed.getText() : plainText.value
  return {
    account_id: Number(accountId.value),
    to: allChips(toChips.value, toSearch.value).join(', '),
    cc: allChips(ccChips.value, ccSearch.value).join(', '),
    bcc: allChips(bccChips.value, bccSearch.value).join(', '),
    subject: subject.value,
    text: t,
    html: plainTextMode.value ? '' : t.trim() === '' && !/<img/i.test(h) ? '' : h,
    reply_to_id: props.initial.reply_to_id ?? 0,
    draft_id: draftId.value,
    attachments: attachments.value.map((a) => ({
      filename: a.filename,
      content_type: a.content_type,
      data_b64: a.data_b64,
    })),
  }
}

function setPlainTextMode(v) {
  if (v && /<img/i.test(editor.value?.getHTML() || html.value)) {
    error.value = t('正文含内嵌图片，先删除图片再打开纯文本')
    return
  }
  if (error.value === t('正文含内嵌图片，先删除图片再打开纯文本')) error.value = ''
  if (!v && plainTextMode.value && editor.value) {
    editor.value.commands.setContent(plainText.value ? textToHTML(plainText.value) : '<p></p>')
  }
  plainTextMode.value = !!v
}

function fmtSize(n) {
  if (n < 1024) return n + ' B'
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB'
  return (n / 1024 / 1024).toFixed(1) + ' MB'
}

function fmtClock(d) {
  const pad = (n) => String(n).padStart(2, '0')
  return pad(d.getHours()) + ':' + pad(d.getMinutes())
}

function fmtDateTime(d) {
  return new Intl.DateTimeFormat(intlLocale(), {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(d)
}

async function loadContacts() {
  contactsError.value = false
  try {
    contacts.value = await api.getContacts()
  } catch {
    contactsError.value = true
  }
}

watch(open, (isOpen) => {
  if (!isOpen) {
    clearTimeout(saveTimer)
    if (layerPushed) {
      layerPushed = false
      history.back()
    }
    return
  }
  history.pushState({ wmCompose: 1 }, '', location.href)
  layerPushed = true
  if (restoring) {
    restoring = false
    return
  }
  if (undoTimer || undoShow.value) {
    hideSendBar()
  }
  if (pendingOpId) {
    const opId = pendingOpId
    pendingOpId = 0
    api.sendNowOp(opId).catch(() => {})
  }
  applyInit(props.initial)
})

function applyInit(init) {
  initializing = true
  saveSession++
  accountId.value = String(init.account_id ?? props.accounts[0]?.id ?? '')
  toChips.value = splitAddrStr(init.to ?? '')
  ccChips.value = splitAddrStr(init.cc ?? '')
  bccChips.value = splitAddrStr(init.bcc ?? '')
  showCc.value = ccChips.value.length > 0 || bccChips.value.length > 0
  toSearch.value = ''
  ccSearch.value = ''
  bccSearch.value = ''
  subject.value = init.subject ?? ''
  attachments.value = (init.attachments ?? []).map((a) => ({
    filename: a.filename,
    content_type: a.content_type,
    size: a.size ?? 0,
    existing: a.file,
  }))
  draftId.value = init.draft_id ?? 0
  plainTextMode.value = !!((init.draft_id || init.sched_id) && !init.html && (init.text || '').trim())
  schedClientKey = ''
  schedId.value = init.sched_id ?? 0
  schedAt.value = init.sched_send_at ? new Date(init.sched_send_at * 1000) : null
  error.value = init.load_error || ''
  draftLoading.value = !!init.draft_loading
  attachError.value = ''
  warning.value = ''
  done.value = false
  busy.value = false
  sending.value = false
  savedAt.value = ''
  maximized.value = false
  minimized.value = false
  schedCustom.value = false
  let content = ''
  if (init.html) content = init.html
  else if (init.text) content = textToHTML(init.text)
  const sg = currentSigHTML()
  if (init.draft_id) {
    lastSigHTML = sg && content.endsWith(sg) ? sg : ''
  } else if (init.reply_to_id) {
    content = '<p></p>' + sg + content
    lastSigHTML = ''
  } else if (sg) {
    content = content + sg
    lastSigHTML = sg
  } else {
    lastSigHTML = ''
  }
  const ed = editor.value
  if (ed) {
    ed.commands.setContent(content || '<p></p>')
    html.value = ed.getHTML()
    plainText.value = ed.getText()
  } else {
    html.value = content
    plainText.value = ''
  }
  if (plainTextMode.value) plainText.value = init.text ?? ''
  lastSavedJSON = snapshot()
  initializing = false
  loadContacts()
}

watch(
  () => props.initial,
  (init) => {
    if (!open.value || !init?.fill_nonce) return
    if (Number(init.draft_id ?? 0) !== draftId.value) return
    if (Number(init.sched_id ?? 0) !== schedId.value) return
    applyInit(init)
  },
)

watch(accountId, () => {
  if (!open.value || initializing) return
  const ed = editor.value
  if (!ed) return
  const sg = currentSigHTML()
  let content = ed.getHTML()
  if (lastSigHTML) {
    if (content.endsWith(lastSigHTML)) {
      content = content.slice(0, content.length - lastSigHTML.length)
      ed.commands.setContent(content + sg)
      lastSigHTML = sg
    } else {
      lastSigHTML = ''
    }
  } else if (sg && !props.initial.reply_to_id && !props.initial.draft_id) {
    ed.commands.setContent(content + sg)
    lastSigHTML = sg
  }
})

async function addFiles(files) {
  attachError.value = ''
  let total = attachments.value.reduce((s, a) => s + a.size, 0)
  for (const f of files) {
    if (total + f.size > maxAttachTotal.value) {
      attachError.value = t('附件总大小超过 {mb} MB 上限，已跳过 {name}', { mb: props.maxAttachmentMB, name: f.name })
      continue
    }
    const dataUrl = await new Promise((resolve, reject) => {
      const rd = new FileReader()
      rd.onload = () => resolve(rd.result)
      rd.onerror = reject
      rd.readAsDataURL(f)
    })
    attachments.value = [
      ...attachments.value,
      {
        filename: f.name,
        size: f.size,
        content_type: f.type || 'application/octet-stream',
        data_b64: String(dataUrl).split(',')[1] ?? '',
      },
    ]
    total += f.size
  }
}

async function onFilesChosen(e) {
  const files = [...(e.target.files ?? [])]
  e.target.value = ''
  await addFiles(files)
}

function onDrop(e) {
  dragOver.value = false
  const files = [...(e.dataTransfer?.files ?? [])]
  if (files.length > 0) addFiles(files)
}

function onPaste(e) {
  const files = [...(e.clipboardData?.files ?? [])]
  if (files.length > 0) {
    e.preventDefault()
    addFiles(files)
  }
}

function removeAttachment(i) {
  attachments.value = attachments.value.filter((_, j) => j !== i)
}

function onImageChosen(e) {
  const f = e.target.files?.[0]
  e.target.value = ''
  if (!f) return
  const rd = new FileReader()
  rd.onload = () => {
    editor.value?.chain().focus().setImage({ src: String(rd.result) }).run()
  }
  rd.readAsDataURL(f)
}

function setColor(v) {
  editor.value?.chain().focus().setColor(v).run()
}

watch(linkMenu, (v) => {
  if (v) linkUrl.value = editor.value?.getAttributes('link').href || ''
})

function applyLink() {
  const ed = editor.value
  if (!ed) return
  const url = linkUrl.value.trim()
  if (url === '') {
    ed.chain().focus().unsetLink().run()
  } else {
    ed.chain().focus().setLink({ href: url }).run()
  }
  linkMenu.value = false
}

function removeLink() {
  editor.value?.chain().focus().unsetLink().run()
  linkMenu.value = false
}

function requestSave() {
  if (draftLoading.value) return
  if (schedId.value) return
  const entry = { data: payload(), snap: snapshot(), sess: saveSession }
  if (savePromise) {
    savePending = entry
    return
  }
  savePromise = (async () => {
    let current = entry
    while (current) {
      try {
        const res = await api.saveDraft(current.data)
        if (savePending && savePending.sess === current.sess) {
          savePending.data.draft_id = res.id
        }
        if (current.sess === saveSession) {
          draftId.value = res.id
          lastSavedJSON = current.snap
          savedAt.value = fmtClock(new Date())
          if (res.warning) warning.value = t(res.warning)
        }
      } catch {
      }
      current = savePending
      savePending = null
    }
    savePromise = null
  })()
}

async function drainSaves() {
  savePending = null
  if (savePromise) await savePromise
}

function autosave() {
  if (!open.value || done.value || sending.value) return
  if (!accountId.value) return
  if (
    toChips.value.length === 0 &&
    ccChips.value.length === 0 &&
    bccChips.value.length === 0 &&
    !subject.value &&
    !plainText.value.trim() &&
    attachments.value.length === 0
  ) {
    return
  }
  if (snapshot() === lastSavedJSON) return
  requestSave()
}

watch([accountId, toChips, ccChips, bccChips, subject, html, plainText, plainTextMode, attachments], () => {
  if (!open.value) return
  clearTimeout(saveTimer)
  saveTimer = setTimeout(autosave, 2000)
}, { deep: true })

function validateRecipients() {
  const bad = [
    ...invalidOf(allChips(toChips.value, toSearch.value)),
    ...invalidOf(allChips(ccChips.value, ccSearch.value)),
    ...invalidOf(allChips(bccChips.value, bccSearch.value)),
  ]
  if (bad.length > 0) {
    error.value = t('地址格式不对：{list}', { list: bad.join(t('，')) })
    return false
  }
  if (
    toChips.value.length === 0 &&
    ccChips.value.length === 0 &&
    bccChips.value.length === 0 &&
    !toSearch.value.trim() &&
    !ccSearch.value.trim() &&
    !bccSearch.value.trim()
  ) {
    error.value = t('至少填写一个收件人')
    return false
  }
  return true
}

function restoreOpen() {
  restoring = true
  open.value = true
}

async function doSend() {
  error.value = ''
  if (!validateRecipients()) return
  sending.value = true
  clearTimeout(saveTimer)
  await drainSaves()
  const p = payload()
  p.undo_seconds = props.undoSeconds || 0
  p.client_key = api.newClientKey()
  let res
  try {
    res = await api.sendMail(p)
  } catch (e) {
    error.value = t(e.message)
    sending.value = false
    return
  }
  sending.value = false
  pendingOpId = res.op_id
  pendingNotBefore = res.not_before
  open.value = false
  emit('done', { op_id: res.op_id, not_before: res.not_before })
  if (!props.undoSeconds || props.undoSeconds <= 0) {
    pendingOpId = 0
    return
  }
  sendBar.value = 'countdown'
  undoShow.value = true
  startUndoTick()
}

function startUndoTick() {
  const tick = () => {
    undoLeft.value = Math.max(0, pendingNotBefore - Math.floor(Date.now() / 1000))
    if (undoLeft.value <= 0) {
      stopUndoTimer()
      if (sendBar.value === 'countdown') sendBar.value = 'sending'
    }
  }
  tick()
  stopUndoTimer()
  undoTimer = setInterval(tick, 250)
}

watch(
  () => props.resumeSend,
  (v) => {
    if (!v || !v.op_id || v.op_id === pendingOpId) return
    pendingOpId = v.op_id
    pendingNotBefore = v.not_before
    undoShow.value = true
    if (Math.floor(Date.now() / 1000) >= v.not_before) {
      stopUndoTimer()
      sendBar.value = 'sending'
      return
    }
    sendBar.value = 'countdown'
    startUndoTick()
  },
)

async function undoSend() {
  const opId = pendingOpId
  if (!opId) return
  stopUndoTimer()
  sendBar.value = 'awaiting'
  let res
  try {
    res = await api.undoOp(opId)
  } catch (e) {
    pendingOpId = 0
    hideSendBar()
    error.value = t(e.message)
    restoreOpen()
    return
  }
  if (res && res.mode === 'already_sent') {
    pendingOpId = 0
    hideSendBar()
    return
  }
  if (res && res.mode === 'deferred') {
    if (res.sealed) sendBar.value = 'sealed'
    return
  }
  pendingOpId = 0
  hideSendBar()
  restoreOpen()
}

async function scheduleAt(date) {
  schedMenu.value = false
  schedCustom.value = false
  if (schedId.value) {
    if (!(date.getTime() > Date.now())) {
      error.value = t('定时发送时间必须在将来')
      return
    }
    error.value = ''
    schedAt.value = date
    return
  }
  error.value = ''
  if (!validateRecipients()) return
  if (!(date.getTime() > Date.now())) {
    error.value = t('定时发送时间必须在将来')
    return
  }
  busy.value = true
  clearTimeout(saveTimer)
  await drainSaves()
  try {
    if (!schedClientKey) schedClientKey = api.newClientKey()
    await api.scheduleSend({ ...payload(), send_at: Math.floor(date.getTime() / 1000), client_key: schedClientKey })
    open.value = false
    schedInfo.value = t('已安排在 {time} 发送', { time: fmtDateTime(date) })
    schedInfoShow.value = true
    emit('done')
  } catch (e) {
    error.value = t(e.message)
  } finally {
    busy.value = false
  }
}

async function persistSchedEdit() {
  error.value = ''
  if (!validateRecipients()) return false
  if (!schedAt.value || !(schedAt.value.getTime() > Date.now())) {
    error.value = t('定时发送时间必须在将来')
    return false
  }
  busy.value = true
  try {
    const p = payload()
    p.send_at = Math.floor(schedAt.value.getTime() / 1000)
    p.attachments = attachments.value
      .filter((a) => !a.existing)
      .map((a) => ({ filename: a.filename, content_type: a.content_type, data_b64: a.data_b64 }))
    p.keep_files = attachments.value.filter((a) => a.existing).map((a) => a.existing)
    await api.updateScheduled(schedId.value, p)
    lastSavedJSON = snapshot()
    return true
  } catch (e) {
    error.value = t(e.message)
    return false
  } finally {
    busy.value = false
  }
}

async function sendSchedNow() {
  error.value = ''
  if (!validateRecipients()) return
  busy.value = true
  try {
    await api.cancelScheduled(schedId.value)
  } catch (e) {
    error.value = t(e.message)
    busy.value = false
    return
  }
  busy.value = false
  schedId.value = ''
  schedAt.value = null
  doSend()
}

function onSendClick() {
  if (schedId.value) sendSchedNow()
  else doSend()
}

function scheduleOption(kind) {
  const now = new Date()
  if (kind === 'h1') {
    scheduleAt(new Date(now.getTime() + 3600 * 1000))
  } else if (kind === 'tonight') {
    const d = new Date(now)
    d.setHours(20, 0, 0, 0)
    if (d <= now) d.setDate(d.getDate() + 1)
    scheduleAt(d)
  } else if (kind === 'tomorrow') {
    const d = new Date(now)
    d.setDate(d.getDate() + 1)
    d.setHours(8, 0, 0, 0)
    scheduleAt(d)
  }
}

function scheduleCustomGo() {
  if (!schedWhen.value) return
  scheduleAt(new Date(schedWhen.value))
}

async function discardCompose() {
  clearTimeout(saveTimer)
  await drainSaves()
  if (schedId.value) {
    busy.value = true
    error.value = ''
    try {
      await api.cancelScheduled(schedId.value)
    } catch (e) {
      error.value = t(e.message)
      busy.value = false
      return
    }
    busy.value = false
    open.value = false
    emit('discarded', { row_id: schedId.value, kind: 'cancel' })
    emit('done')
    return
  }
  if (draftId.value) {
    busy.value = true
    error.value = ''
    let dres = null
    try {
      dres = await api.deleteMessage(draftId.value)
    } catch (e) {
      error.value = t('删除草稿失败：{error}', { error: t(e.message) })
      busy.value = false
      return
    }
    busy.value = false
    open.value = false
    emit('discarded', { row_id: draftId.value, kind: 'draft', op_id: dres?.op_id })
    emit('done')
    return
  }
  open.value = false
  emit('done')
}

function closeAfterDone() {
  open.value = false
  emit('done')
}

function composeBlank() {
  return (
    toChips.value.length === 0 &&
    ccChips.value.length === 0 &&
    bccChips.value.length === 0 &&
    !subject.value.trim() &&
    !plainText.value.trim() &&
    attachments.value.length === 0
  )
}

async function closeCompose() {
  if (done.value) {
    closeAfterDone()
    return
  }
  clearTimeout(saveTimer)
  if (schedId.value) {
    if (!composeBlank() && snapshot() !== lastSavedJSON) {
      const ok = await persistSchedEdit()
      if (!ok) return
    }
    open.value = false
    emit('done')
    return
  }
  if (!composeBlank() && accountId.value && snapshot() !== lastSavedJSON) {
    requestSave()
  }
  open.value = false
  emit('done')
}

function onKeydown(e) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
    e.preventDefault()
    if (!done.value && !busy.value) onSendClick()
  }
}
</script>

<template>
  <div
    ref="rootEl"
    v-show="shown"
    class="compose-root"
    :style="{ zIndex: props.zIndex }"
    :class="{
      'compose-root-mobile': !lgAndUp,
      'compose-max': maximized && lgAndUp,
      'compose-min': minimized && lgAndUp,
      'compose-leaving': leaving,
    }"
    @keydown="onKeydown"
    @dragover.prevent="dragOver = true"
    @dragleave.prevent="dragOver = false"
    @drop.prevent="onDrop"
    @paste="onPaste"
  >
    <v-card class="compose-card">
      <v-toolbar color="transparent" class="compose-headbar">
        <v-btn icon="mdi-close" variant="text" :aria-label="t('关闭')" :disabled="sending" @click.stop="closeCompose" />
        <v-toolbar-title>{{ title }}</v-toolbar-title>
        <span v-if="savedAt" class="text-caption text-medium-emphasis ml-2 compose-saved">
          {{ t('草稿已保存 {time}', { time: savedAt }) }}
        </span>
        <v-spacer />
        <v-btn
          v-if="lgAndUp"
          icon
          variant="text"
          :aria-label="t('最小化')"
          @click.stop="minimized = !minimized"
        >
          <v-icon :icon="minimized ? 'mdi-chevron-up' : 'mdi-minus'" />
        </v-btn>
        <v-btn
          v-if="lgAndUp"
          icon
          variant="text"
          :aria-label="maximized ? t('还原') : t('全屏')"
          @click.stop="maximized = !maximized"
        >
          <v-icon :icon="maximized ? 'mdi-arrow-collapse' : 'mdi-arrow-expand'" />
        </v-btn>
        <v-btn icon="mdi-send" variant="text" :disabled="busy || draftLoading" :loading="sending" :aria-label="t('发送')" @click="onSendClick" />
        <v-menu v-model="schedMenu" :close-on-content-click="false" location="bottom end" z-index="2600">
          <template #activator="{ props: mp }">
            <v-btn v-bind="mp" icon="mdi-chevron-down" variant="text" :disabled="busy || draftLoading" :aria-label="t('定时发送')" />
          </template>
          <v-card class="pa-2">
            <v-list density="compact">
              <v-list-item :title="t('1 小时后')" @click="scheduleOption('h1')" />
              <v-list-item :title="t('今晚 20:00')" @click="scheduleOption('tonight')" />
              <v-list-item :title="t('明早 08:00')" @click="scheduleOption('tomorrow')" />
              <v-list-item :title="t('自定义时间')" @click="schedCustom = true" />
            </v-list>
            <template v-if="schedCustom">
              <v-text-field
                v-model="schedWhen"
                type="datetime-local"
                density="compact"
                variant="filled"
                hide-details
                class="ma-2"
              />
              <v-btn block color="primary" size="small" class="mb-1" @click="scheduleCustomGo">
                {{ t('安排发送') }}
              </v-btn>
            </template>
          </v-card>
        </v-menu>
      </v-toolbar>
      <v-progress-linear v-if="draftLoading" indeterminate color="primary" />

      <v-card-text v-if="done && !minimized">
        <p class="text-body-2" style="overflow-wrap: anywhere">{{ warning }}</p>
      </v-card-text>

      <div v-show="!done && !minimized" class="compose-main">
        <div v-if="draftLoading" class="compose-lock" />
        <div class="compose-body">
          <div data-overlayscrollbars-viewport class="compose-vp">
            <div data-overlayscrollbars-content class="compose-content" :class="{ 'compose-content-lock': suggActive }">
          <div class="cform" :class="{ 'cform-sugg': suggActive }">
            <div class="crow">
              <span class="clabel">{{ t('发件人') }}</span>
              <v-select
                :disabled="draftLoading"
                v-model="accountId"
                variant="plain"
                density="compact"
                hide-details
                :menu-props="{ zIndex: 2600, maxHeight: 240 }"
                :items="accounts.map((a) => ({ title: (a.from_name || a.label) + ' <' + a.email + '>', value: String(a.id) }))"
                class="cfield"
              />
            </div>
            <div class="crow">
              <span class="clabel">{{ t('收件人') }}</span>
              <v-combobox
                :disabled="draftLoading"
                @keydown.capture.enter="onToEnter"
                ref="toBox" :key="boxKeys.to"
                v-model:menu="toMenuGate"
                @focus="focusedField = 'to'"
                @blur="focusedField = ''"
                v-model="toChips"
                v-model:search="toSearch"
                :items="contactItems"
                menu-icon=""
                hide-no-data
                :menu-props="{ zIndex: 2600, maxHeight: 240 }"
                variant="plain"
                density="compact"
                hide-details
                multiple
                chips
                closable-chips
                :delimiters="[',']"
                :error="toInvalid.length > 0"
                class="cfield"
              >
                <template #chip="{ props: chipProps, item }">
                  <v-chip
                    v-bind="chipProps"
                    :color="chipValid(item.value) ? undefined : 'error'"
                    :class="{ 'chip-bad': !chipValid(item.value) }"
                  >
                    {{ item.value }}
                  </v-chip>
                </template>
              </v-combobox>
              <v-btn
                icon="mdi-chevron-down"
                size="x-small"
                variant="text"
                :aria-label="t('抄送和密送')"
                class="chev-btn"
                :class="{ 'chev-open': showCc }"
                @click="showCc = !showCc"
              />
            </div>
            <div v-if="suggActive && focusedField === 'to'" class="csuggest-full">
              <button
                v-for="it in suggItems"
                :key="it.raw"
                type="button"
                class="csuggest-full-item"
                @touchstart="onRowTouchStart"
                @touchend="onRowTouchEnd($event, it)"
                @mousedown.prevent="pickSuggest(focusedField, it.raw)"
              >
                <v-avatar :color="avatarColorFor(it.email)" size="36" class="flex-none mr-3">
                  <span class="avatar-letter">{{ avatarLetterFor(it.name, it.email) }}</span>
                </v-avatar>
                <span class="csuggest-full-text">
                  <span class="csuggest-full-name">{{ it.name || it.email }}</span>
                  <span v-if="it.name" class="csuggest-full-mail">{{ it.email }}</span>
                </span>
              </button>
              </div>
            <div v-if="contactsError" class="crow">
              <span class="clabel"></span>
              <span class="text-caption text-error">{{ t('联系人加载失败，输入时不会有建议') }}</span>
            </div>
            <div v-if="showCc" v-show="!(suggActive && focusedField === 'to')" class="crow">
              <span class="clabel">{{ t('抄送') }}</span>
              <v-combobox
                :disabled="draftLoading"
                @keydown.capture.enter="onCcEnter"
                ref="ccBox" :key="boxKeys.cc"
                v-model:menu="ccMenuGate"
                @focus="focusedField = 'cc'"
                @blur="focusedField = ''"
                v-model="ccChips"
                v-model:search="ccSearch"
                :items="contactItems"
                menu-icon=""
                hide-no-data
                :menu-props="{ zIndex: 2600, maxHeight: 240 }"
                variant="plain"
                density="compact"
                hide-details
                multiple
                chips
                closable-chips
                :delimiters="[',']"
                :error="ccInvalid.length > 0"
                class="cfield"
              >
                <template #chip="{ props: chipProps, item }">
                  <v-chip
                    v-bind="chipProps"
                    :color="chipValid(item.value) ? undefined : 'error'"
                    :class="{ 'chip-bad': !chipValid(item.value) }"
                  >
                    {{ item.value }}
                  </v-chip>
                </template>
              </v-combobox>
            </div>
            <div v-if="suggActive && focusedField === 'cc'" class="csuggest-full">
              <button
                v-for="it in suggItems"
                :key="it.raw"
                type="button"
                class="csuggest-full-item"
                @touchstart="onRowTouchStart"
                @touchend="onRowTouchEnd($event, it)"
                @mousedown.prevent="pickSuggest(focusedField, it.raw)"
              >
                <v-avatar :color="avatarColorFor(it.email)" size="36" class="flex-none mr-3">
                  <span class="avatar-letter">{{ avatarLetterFor(it.name, it.email) }}</span>
                </v-avatar>
                <span class="csuggest-full-text">
                  <span class="csuggest-full-name">{{ it.name || it.email }}</span>
                  <span v-if="it.name" class="csuggest-full-mail">{{ it.email }}</span>
                </span>
              </button>
              </div>
            <div v-if="showCc" v-show="!(suggActive && focusedField !== 'bcc')" class="crow">
              <span class="clabel">{{ t('密送') }}</span>
              <v-combobox
                :disabled="draftLoading"
                @keydown.capture.enter="onBccEnter"
                ref="bccBox" :key="boxKeys.bcc"
                v-model:menu="bccMenuGate"
                @focus="focusedField = 'bcc'"
                @blur="focusedField = ''"
                v-model="bccChips"
                v-model:search="bccSearch"
                :items="contactItems"
                menu-icon=""
                hide-no-data
                :menu-props="{ zIndex: 2600, maxHeight: 240 }"
                variant="plain"
                density="compact"
                hide-details
                multiple
                chips
                closable-chips
                :delimiters="[',']"
                :error="bccInvalid.length > 0"
                class="cfield"
              >
                <template #chip="{ props: chipProps, item }">
                  <v-chip
                    v-bind="chipProps"
                    :color="chipValid(item.value) ? undefined : 'error'"
                    :class="{ 'chip-bad': !chipValid(item.value) }"
                  >
                    {{ item.value }}
                  </v-chip>
                </template>
              </v-combobox>
            </div>
            <div v-if="suggActive && focusedField === 'bcc'" class="csuggest-full">
              <button
                v-for="it in suggItems"
                :key="it.raw"
                type="button"
                class="csuggest-full-item"
                @touchstart="onRowTouchStart"
                @touchend="onRowTouchEnd($event, it)"
                @mousedown.prevent="pickSuggest(focusedField, it.raw)"
              >
                <v-avatar :color="avatarColorFor(it.email)" size="36" class="flex-none mr-3">
                  <span class="avatar-letter">{{ avatarLetterFor(it.name, it.email) }}</span>
                </v-avatar>
                <span class="csuggest-full-text">
                  <span class="csuggest-full-name">{{ it.name || it.email }}</span>
                  <span v-if="it.name" class="csuggest-full-mail">{{ it.email }}</span>
                </span>
              </button>
              </div>
            <div v-show="!suggActive" class="crow">
              <v-text-field
                :disabled="draftLoading"
                v-model="subject"
                :placeholder="t('主题')"
                variant="plain"
                density="compact"
                hide-details
                class="cfield"
              />
            </div>
          </div>

          <div v-if="attachments.length > 0" v-show="!suggActive" class="compose-attach-chips">
            <v-chip
              v-for="(a, i) in attachments"
              :key="a.filename + ':' + i"
              closable
              variant="outlined"
              size="small"
              :disabled="busy"
              @click:close="removeAttachment(i)"
            >
              <span class="text-truncate" style="max-width: 40vw">{{ a.filename }}</span>
              <span class="text-medium-emphasis ml-1">{{ fmtSize(a.size) }}</span>
            </v-chip>
          </div>

          <div v-show="!suggActive" class="compose-editor">
            <div v-if="!plainTextMode" class="compose-toolbar">
              <v-btn
                icon="mdi-undo"
                size="small"
                variant="text"
                :aria-label="t('撤销')"
                :disabled="!editor?.can().undo()"
                @click="editor?.chain().focus().undo().run()"
              />
              <v-btn
                icon="mdi-redo"
                size="small"
                variant="text"
                :aria-label="t('重做')"
                :disabled="!editor?.can().redo()"
                @click="editor?.chain().focus().redo().run()"
              />
              <v-divider vertical class="mx-1" />
              <v-btn
                icon="mdi-format-bold"
                size="small"
                :variant="editor?.isActive('bold') ? 'tonal' : 'text'"
                :aria-label="t('加粗')"
                @click="editor?.chain().focus().toggleBold().run()"
              />
              <v-btn
                icon="mdi-format-italic"
                size="small"
                :variant="editor?.isActive('italic') ? 'tonal' : 'text'"
                :aria-label="t('斜体')"
                @click="editor?.chain().focus().toggleItalic().run()"
              />
              <v-btn
                icon="mdi-format-underline"
                size="small"
                :variant="editor?.isActive('underline') ? 'tonal' : 'text'"
                :aria-label="t('下划线')"
                @click="editor?.chain().focus().toggleUnderline().run()"
              />
              <v-btn
                icon="mdi-format-strikethrough"
                size="small"
                :variant="editor?.isActive('strike') ? 'tonal' : 'text'"
                :aria-label="t('删除线')"
                @click="editor?.chain().focus().toggleStrike().run()"
              />
              <label class="color-pick" :aria-label="t('文字颜色')">
                <v-icon icon="mdi-format-color-text" size="20" />
                <input type="color" @input="setColor($event.target.value)" />
              </label>
              <v-divider vertical class="mx-1" />
              <v-btn
                icon="mdi-format-align-left"
                size="small"
                :variant="editor?.isActive({ textAlign: 'left' }) ? 'tonal' : 'text'"
                :aria-label="t('左对齐')"
                @click="editor?.chain().focus().setTextAlign('left').run()"
              />
              <v-btn
                icon="mdi-format-align-center"
                size="small"
                :variant="editor?.isActive({ textAlign: 'center' }) ? 'tonal' : 'text'"
                :aria-label="t('居中')"
                @click="editor?.chain().focus().setTextAlign('center').run()"
              />
              <v-btn
                icon="mdi-format-align-right"
                size="small"
                :variant="editor?.isActive({ textAlign: 'right' }) ? 'tonal' : 'text'"
                :aria-label="t('右对齐')"
                @click="editor?.chain().focus().setTextAlign('right').run()"
              />
              <v-divider vertical class="mx-1" />
              <v-btn
                icon="mdi-format-list-bulleted"
                size="small"
                :variant="editor?.isActive('bulletList') ? 'tonal' : 'text'"
                :aria-label="t('无序列表')"
                @click="editor?.chain().focus().toggleBulletList().run()"
              />
              <v-btn
                icon="mdi-format-list-numbered"
                size="small"
                :variant="editor?.isActive('orderedList') ? 'tonal' : 'text'"
                :aria-label="t('有序列表')"
                @click="editor?.chain().focus().toggleOrderedList().run()"
              />
              <v-btn
                icon="mdi-format-quote-close"
                size="small"
                :variant="editor?.isActive('blockquote') ? 'tonal' : 'text'"
                :aria-label="t('引用')"
                @click="editor?.chain().focus().toggleBlockquote().run()"
              />
              <v-menu v-model="linkMenu" :close-on-content-click="false" location="bottom start" z-index="2600">
                <template #activator="{ props: mp }">
                  <v-btn
                    v-bind="mp"
                    icon="mdi-link"
                    size="small"
                    :variant="editor?.isActive('link') ? 'tonal' : 'text'"
                    :aria-label="t('插入链接')"
                  />
                </template>
                <v-card width="300" class="pa-3">
                  <v-text-field
                    v-model="linkUrl"
                    :label="t('链接地址')"
                    density="compact"
                    variant="filled"
                    hide-details
                    class="mb-2"
                    @keydown.enter.prevent="applyLink"
                  />
                  <div class="d-flex ga-2">
                    <v-btn size="small" color="primary" @click="applyLink">{{ t('确定') }}</v-btn>
                    <v-btn size="small" variant="text" @click="removeLink">{{ t('移除链接') }}</v-btn>
                  </div>
                </v-card>
              </v-menu>
              <v-btn
                icon="mdi-image"
                size="small"
                variant="text"
                :aria-label="t('插入图片')"
                @click="imageInput?.click()"
              />
              <input ref="imageInput" type="file" accept="image/*" class="d-none" @change="onImageChosen" />
              <v-btn
                icon="mdi-format-clear"
                size="small"
                variant="text"
                :aria-label="t('清除格式')"
                @click="editor?.chain().focus().unsetAllMarks().clearNodes().run()"
              />
            </div>
            <EditorContent v-show="!plainTextMode" :editor="editor" class="compose-editarea" />
            <textarea
              v-if="plainTextMode"
              v-model="plainText"
              class="compose-plainarea"
              :disabled="busy || draftLoading"
              spellcheck="false"
            />
          </div>

          <div v-show="!suggActive" class="compose-pad">
            <v-alert v-if="attachError" type="error" variant="tonal" density="compact" class="mb-2">
              {{ attachError }}
            </v-alert>
            <v-alert v-if="error" type="error" variant="tonal" density="compact">
              {{ error }}
            </v-alert>
          </div>
        
            </div>
          </div>
        </div>

        <v-card-actions class="compose-actions">
          <v-btn variant="text" prepend-icon="mdi-paperclip" :disabled="busy" @click="fileInput?.click()">
            {{ t('添加附件') }}
          </v-btn>
          <input ref="fileInput" type="file" multiple class="d-none" @change="onFilesChosen" />
          <v-switch
            :model-value="plainTextMode"
            :label="t('纯文本')"
            color="primary"
            density="compact"
            hide-details
            :disabled="busy || draftLoading"
            class="ml-2 compose-plain-switch"
            @update:model-value="setPlainTextMode"
          />
          <v-spacer />
          <v-btn
            icon="mdi-trash-can-outline"
            variant="text"
            color="error"
            :aria-label="t('删除草稿')"
            :disabled="busy || sending || undoShow"
            @click="discardCompose"
          >
            <v-icon icon="mdi-trash-can-outline" />
            <v-tooltip activator="parent" location="top">{{ t('删除草稿') }}</v-tooltip>
          </v-btn>
        </v-card-actions>
      </div>

      <v-card-actions v-if="done && !minimized">
        <v-spacer />
        <v-btn color="primary" @click="closeAfterDone">{{ t('关闭') }}</v-btn>
      </v-card-actions>

      <div v-if="dragOver" class="compose-drop">{{ t('松开鼠标添加附件') }}</div>
    </v-card>
  </div>

  <v-snackbar v-model="undoShow" :timeout="-1" location="bottom">
    <template v-if="sendBar === 'countdown'">{{ t('正在发送，{n} 秒后发出', { n: undoLeft }) }}</template>
    <template v-else-if="sendBar === 'failed'">{{ t('发送失败') }}</template>
    <template v-else>{{ t('正在发送') }}</template>
    <template v-if="sendBar === 'countdown'" #actions>
      <v-btn color="warning" variant="text" @click="undoSend">{{ t('撤销') }}</v-btn>
    </template>
  </v-snackbar>

  <v-snackbar v-model="schedInfoShow" :timeout="4000" location="bottom left">
    {{ schedInfo }}
  </v-snackbar>
</template>

<style>
.compose-root {
  position: fixed;
  right: 24px;
  bottom: 24px;
  width: 600px;
  max-width: calc(100vw - 48px);
  z-index: 2500;
  animation: compose-in 0.22s cubic-bezier(0.32, 0.72, 0, 1);
  transition: opacity 0.2s cubic-bezier(0.32, 0.72, 0, 1), transform 0.2s cubic-bezier(0.32, 0.72, 0, 1);
}
@keyframes compose-in {
  from {
    opacity: 0;
    transform: translateY(10px) scale(0.98);
  }
}
.compose-root.compose-leaving {
  opacity: 0;
  transform: translateY(6px);
}
.compose-root-mobile {
  inset: 0;
  height: 100dvh;
  width: auto;
  max-width: none;
  animation: compose-in-m 0.28s cubic-bezier(0.32, 0.72, 0, 1);
  transition: transform 0.22s cubic-bezier(0.32, 0.72, 0, 1), opacity 0.22s cubic-bezier(0.32, 0.72, 0, 1), height 0.25s cubic-bezier(0.32, 0.72, 0, 1), top 0.25s cubic-bezier(0.32, 0.72, 0, 1);
}
@keyframes compose-in-m {
  from {
    transform: translateY(100%);
  }
}
.compose-root-mobile.compose-leaving {
  transform: translateY(100%);
  opacity: 1;
}
.compose-max {
  inset: 0;
  width: auto;
  max-width: none;
}
.compose-min {
  inset: auto;
  right: 24px;
  bottom: 24px;
  width: 320px;
}
.compose-min .compose-card {
  height: 48px;
}
.compose-card {
  position: relative;
  display: flex;
  flex-direction: column;
  height: min(640px, calc(100dvh - 96px));
  box-shadow:
    0 4px 8px rgba(0, 0, 0, 0.14),
    0 12px 28px rgba(0, 0, 0, 0.18);
}
.compose-attach-chips {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-height: 32dvh;
  overflow-y: auto;
  padding: 8px 16px 0;
}
.compose-root-mobile .compose-card {
  height: 100%;
  border-radius: 0;
  box-shadow: none;
}
.compose-max .compose-card {
  height: 100%;
  border-radius: 0;
  box-shadow: none;
}
.compose-headbar {
  flex: none;
  background: rgba(var(--v-theme-on-surface), 0.06);
  border-radius: inherit;
}
.compose-main {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}
.compose-lock {
  position: absolute;
  inset: 0;
  z-index: 30;
  background: rgba(var(--v-theme-surface), 0.55);
}
.compose-vp {
  width: 100%;
  height: 100%;
}
.compose-body .compose-content {
  display: flex;
  flex-direction: column;
  min-height: 100%;
}
.compose-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  overflow: hidden;
  min-height: 0;
  padding: 12px 0;
}
.compose-pad {
  flex: none;
  padding-left: 16px;
  padding-right: 16px;
}
.compose-body .compose-content-lock {
  height: 100%;
}
.cform-sugg {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.cform {
  flex: none;
  padding: 0 16px;
}
.crow {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 42px;
  border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.clabel {
  flex: none;
  width: 44px;
  font-size: 13px;
  color: rgba(var(--v-theme-on-surface), 0.6);
}
.chev-btn {
  flex: none;
  transition: transform 0.2s ease;
}
.chev-btn.chev-open {
  transform: rotate(180deg);
}
.cfield {
  flex: 1;
  min-width: 0;
}
.cfield .v-field__input {
  min-height: 30px;
  padding-top: 3px;
  padding-bottom: 3px;
  font-size: 14px;
}
.cfield .v-chip {
  height: 24px;
  max-width: 100%;
  min-width: 0;
  font-size: 12.5px;
}
.cfield .v-field--variant-plain .v-field__append-inner,
.cfield .v-field--variant-plain .v-field__clearable {
  padding-top: 4px;
}
.cfield .v-chip__content {
  display: block;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.chip-bad {
  font-weight: 700;
}
.csuggest-full {
  scrollbar-gutter: stable;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}
.csuggest-full-item {
  display: flex;
  align-items: center;
  width: 100%;
  text-align: left;
  padding: 10px 16px;
  color: rgb(var(--v-theme-on-surface));
}
.csuggest-full-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.csuggest-full-name {
  font-size: 14px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.csuggest-full-mail {
  font-size: 12.5px;
  color: rgb(var(--v-theme-on-surface), 0.6);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.compose-actions {
  flex: none;
  border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.compose-plain-switch {
  flex: none;
}
.compose-plain-switch .v-label {
  white-space: nowrap;
}
.compose-saved {
  white-space: nowrap;
}
.compose-editor {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  margin: 0;
  border: none;
}
.compose-root-mobile .compose-pad {
  padding-left: 12px;
  padding-right: 12px;
}
.compose-root-mobile .compose-attach-chips {
  padding-left: 12px;
  padding-right: 12px;
}
.compose-root-mobile .cform {
  padding: 0 12px;
}
.compose-root-mobile .csuggest-full {
  margin: 0 -12px;
}
.compose-root-mobile .compose-editor {
  margin: 0;
  border-left: none;
  border-right: none;
  border-radius: 0;
  flex: none;
}
.compose-root-mobile .compose-body {
  overflow-y: auto;
  overflow-anchor: none;
  padding-top: 0;
}
.compose-root-mobile .compose-editarea {
  flex: none;
}
.compose-root-mobile .compose-editarea .ProseMirror {
  flex: none;
  min-height: 180px;
  overflow-y: visible;
}
.compose-toolbar {
  display: flex;
  flex: none;
  flex-wrap: wrap;
  align-items: center;
  padding: 4px 10px;
  border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.compose-root-mobile .compose-toolbar {
  flex-wrap: nowrap;
  overflow-x: auto;
}
.compose-root-mobile .compose-toolbar > * {
  flex: none;
}
.compose-editarea {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}
.compose-plainarea {
  flex: 1;
  min-height: 0;
  width: 100%;
  border: 0;
  outline: none;
  resize: none;
  padding: 12px 16px;
  background: transparent;
  color: inherit;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 14px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-y: auto;
}
.compose-root-mobile .compose-plainarea {
  flex: none;
  min-height: 180px;
  overflow-y: visible;
}
.compose-editarea .ProseMirror {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 12px 16px;
  outline: none;
  font-size: 14px;
  line-height: 1.55;
}
.compose-editarea .ProseMirror p {
  margin: 0 0 8px;
}
.compose-editarea .ProseMirror ul,
.compose-editarea .ProseMirror ol {
  padding-left: 22px;
  margin: 0 0 8px;
}
.compose-editarea .ProseMirror blockquote {
  margin: 0 0 8px;
  padding-left: 12px;
  border-left: 3px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.compose-editarea .ProseMirror img {
  max-width: 100%;
  height: auto;
}
.color-pick {
  position: relative;
  width: 34px;
  height: 34px;
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  cursor: pointer;
}
.color-pick:hover {
  background: rgba(var(--v-theme-on-surface), 0.08);
}
.color-pick input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
.compose-drop {
  position: absolute;
  inset: 10px;
  z-index: 5;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 2px dashed rgb(var(--v-theme-primary));
  border-radius: 12px;
  background: rgba(var(--v-theme-surface), 0.92);
  color: rgb(var(--v-theme-primary));
  font-weight: 600;
  pointer-events: none;
}
</style>
