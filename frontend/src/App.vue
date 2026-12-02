<script setup>
import { onMounted, onUnmounted, ref, computed, nextTick } from 'vue'
import {
  GetUIState,
  DetectSteamGameExe,
  PickGameExe,
  SetGameExe,
  ListMods,
  SaveModEdit,
  PickImportArchive,
  ImportModArchive,
  DeleteModEntry,
  DisableMod,
  OpenModsFolder,
  OpenModFolder,
  ExportModFolderZip,
  ActivateModVersion,
  CurrentVersion,
  AboutMarkdown,
  StartBackgroundUpdate,
  GetUpdateDownloadState,
  InstallUpdate,
} from '../wailsjs/go/app/App'

const gameExePath = ref('')
const pathDraft = ref('')
const pathModalOpen = ref(false)
const modsRoot = ref('')
const configOK = ref(false)
const overview = ref(null)
const loadError = ref('')
const actionError = ref('')
const editError = ref('')
const currentVersion = ref('')

const updateInfo = ref(null)
const updateStatus = ref('')
const updateError = ref('')
const checkingUpdate = ref(false)
const installingUpdate = ref(false)
const updateDownloadState = ref(null)
const updateReadyPromptShown = ref(false)
const settingsOpen = ref(false)
const aboutOpen = ref(false)
const aboutMarkdown = ref('')
const updatePromptOpen = ref(false)

const importModalOpen = ref(false)
const importError = ref('')
const importPath = ref('')
const importSuccess = ref(null)

const saving = ref(false)
const statusFilter = ref('all')
const searchQuery = ref('')
const selectedKey = ref('')
const highlightedKey = ref('')
const editing = ref(null)
const deleteConfirmOpen = ref(false)

const toastText = ref('')
const listPaneRef = ref(null)
let highlightTimer = null
let toastTimer = null
let updatePollTimer = null

const duplicateBanner = computed(() => {
  if (!overview.value?.duplicateIDs?.length) return ''
  return `以下 mod id 重复出现：${overview.value.duplicateIDs.join('、')}（请手动调整相关 JSON 中的 id）`
})

const renderedAboutHtml = computed(() => renderMarkdown(aboutMarkdown.value))
const updateReady = computed(() => !!updateDownloadState.value?.ready)
const updateDownloading = computed(() => !!updateDownloadState.value?.downloading)

function showToast(msg) {
  toastText.value = msg
  if (toastTimer) clearTimeout(toastTimer)
  toastTimer = setTimeout(() => {
    toastText.value = ''
  }, 2600)
}

function folderGroupKey(m) {
  if (m.layoutNormalized && m.folderName) {
    const parts = String(m.folderName).replace(/\\/g, '/').split('/')
    return parts[0] || m.folderName
  }
  return m.folderName
}

function displayFolderLabel(m) {
  if (m.layoutNormalized && m.folderName) {
    const parts = String(m.folderName).replace(/\\/g, '/').split('/')
    return parts[0] || m.folderName
  }
  return m.folderName
}

function openFolderTargetPath(m) {
  return displayFolderLabel(m)
}

function tryParseUintPrefix(s) {
  s = String(s || '').trim()
  let j = 0
  while (j < s.length && s[j] >= '0' && s[j] <= '9') j++
  if (j === 0) return { ok: false, val: 0 }
  const val = parseInt(s.slice(0, j), 10)
  return { ok: true, val: Number.isFinite(val) ? val : 0 }
}

function compareModVersionStrings(a, b) {
  a = String(a || '')
    .trim()
    .replace(/^v/i, '')
  b = String(b || '')
    .trim()
    .replace(/^v/i, '')
  if (a === b) return 0
  const partsA = a.split('.')
  const partsB = b.split('.')
  const n = Math.max(partsA.length, partsB.length)
  for (let i = 0; i < n; i++) {
    const sa = partsA[i] ?? ''
    const sb = partsB[i] ?? ''
    const ia = tryParseUintPrefix(sa)
    const ib = tryParseUintPrefix(sb)
    if (ia.ok && ib.ok) {
      if (ia.val !== ib.val) return ia.val > ib.val ? 1 : -1
      continue
    }
    if (sa < sb) return -1
    if (sa > sb) return 1
  }
  if (a < b) return -1
  if (a > b) return 1
  return 0
}

function escapeHtml(s) {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function renderInlineMarkdown(s) {
  return escapeHtml(s)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\*([^*]+)\*/g, '<em>$1</em>')
    .replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, '<a href="$2" target="_blank" rel="noreferrer">$1</a>')
}

function renderMarkdown(markdown) {
  const lines = String(markdown || '').replace(/\r\n/g, '\n').split('\n')
  const out = []
  let listOpen = false

  function closeList() {
    if (listOpen) {
      out.push('</ul>')
      listOpen = false
    }
  }

  for (const raw of lines) {
    const line = raw.trim()
    if (!line) {
      closeList()
      continue
    }
    const heading = /^(#{1,3})\s+(.+)$/.exec(line)
    if (heading) {
      closeList()
      const level = heading[1].length
      out.push(`<h${level}>${renderInlineMarkdown(heading[2])}</h${level}>`)
      continue
    }
    const li = /^[-*]\s+(.+)$/.exec(line)
    if (li) {
      if (!listOpen) {
        out.push('<ul>')
        listOpen = true
      }
      out.push(`<li>${renderInlineMarkdown(li[1])}</li>`)
      continue
    }
    closeList()
    out.push(`<p>${renderInlineMarkdown(line)}</p>`)
  }
  closeList()
  return out.join('')
}

function pickRepresentativeMod(group) {
  const on = group.find((x) => !x.disabled)
  if (on) return on
  const sorted = [...group].sort((a, b) =>
    compareModVersionStrings(b.manifest?.version, a.manifest?.version)
  )
  return sorted[0] || group[0]
}

const collapsedTableRows = computed(() => {
  const mods = overview.value?.mods ?? []
  const out = []
  let i = 0
  while (i < mods.length) {
    const m = mods[i]
    if (!m.layoutNormalized) {
      out.push({ mod: m, groupMods: [m], normalizedGroup: false })
      i++
      continue
    }
    const key = folderGroupKey(m)
    let j = i + 1
    while (j < mods.length && folderGroupKey(mods[j]) === key) {
      j++
    }
    const group = mods.slice(i, j)
    out.push({
      mod: pickRepresentativeMod(group),
      groupMods: group,
      normalizedGroup: true,
    })
    i = j
  }
  return out
})

function rowKey(m) {
  return `${m.folderName}\u0000${m.manifestFile}`
}

function collapsedRowKey(item) {
  return item.normalizedGroup ? folderGroupKey(item.mod) : rowKey(item.mod)
}

function modHasIssue(mod) {
  return !mod.available || !mod.idUnique || (mod.missingDependencies && mod.missingDependencies.length > 0)
}

const filterCounts = computed(() => {
  const rows = collapsedTableRows.value
  let enabled = 0
  let disabled = 0
  let issue = 0
  for (const item of rows) {
    if (item.mod.disabled) disabled++
    else enabled++
    if (modHasIssue(item.mod)) issue++
  }
  return {
    all: rows.length,
    enabled,
    disabled,
    issue,
  }
})

function modMatchesTokens(mod, tokens) {
  const fields = [
    displayFolderLabel(mod),
    mod.folderName,
    mod.manifest?.id,
    mod.manifest?.name,
    mod.manifest?.author,
    mod.manifest?.version,
    mod.manifest?.description,
  ].map((v) => String(v || '').toLowerCase())
  return tokens.every((tok) => fields.some((f) => f.includes(tok)))
}

const filteredTableRows = computed(() => {
  const raw = searchQuery.value.trim().toLowerCase()
  const tokens = raw ? raw.split(/\s+/).filter(Boolean) : []
  return collapsedTableRows.value.filter((item) => {
    if (statusFilter.value === 'enabled' && item.mod.disabled) return false
    if (statusFilter.value === 'disabled' && !item.mod.disabled) return false
    if (statusFilter.value === 'issue' && !modHasIssue(item.mod)) return false
    if (!tokens.length) return true
    return item.groupMods.some((m) => modMatchesTokens(m, tokens))
  })
})

const selectedItem = computed(() => {
  if (!selectedKey.value) return null
  return collapsedTableRows.value.find((item) => collapsedRowKey(item) === selectedKey.value) || null
})

function modMonogram(m) {
  const raw = String(m?.manifest?.name || m?.manifest?.id || displayFolderLabel(m) || 'M').trim()
  if (/^[\u4e00-\u9fa5]/.test(raw)) {
    return raw.slice(0, 2)
  }
  const words = raw.split(/[\s_-]+/).filter(Boolean)
  if (words.length >= 2) {
    return (words[0][0] + words[1][0]).toUpperCase()
  }
  return (words[0] || 'M').slice(0, 2).toUpperCase()
}

function avatarToneClass(m) {
  if (!m.idUnique && m.conflictWith?.length) return 'tone-danger'
  if (modHasIssue(m)) return 'tone-warn'
  const seed = String(m?.manifest?.id || m?.manifest?.name || '')
  let hash = 0
  for (let i = 0; i < seed.length; i++) {
    hash = (hash * 31 + seed.charCodeAt(i)) | 0
  }
  return Math.abs(hash) % 2 === 0 ? 'tone-gold' : 'tone-teal'
}

function avatarDotClass(m) {
  if (!m.idUnique && m.conflictWith?.length) return 'is-danger'
  if (modHasIssue(m)) return 'is-warn'
  if (m.disabled) return 'is-off'
  return ''
}

function versionOptionsForGroup(anchorMod) {
  const mods = overview.value?.mods ?? []
  const key = folderGroupKey(anchorMod)
  const g = mods.filter((x) => folderGroupKey(x) === key)
  g.sort((a, b) => {
    const c = compareModVersionStrings(a.manifest?.version, b.manifest?.version)
    if (c !== 0) return -c
    return rowKey(a).localeCompare(rowKey(b))
  })
  return g.map((mod) => ({
    k: rowKey(mod),
    label: mod.manifest?.version || versionFolderFallback(mod.folderName),
    folderName: mod.folderName,
    manifestFile: mod.manifestFile,
    disabled: mod.disabled,
  }))
}

function versionFolderFallback(folderName) {
  const p = String(folderName).replace(/\\/g, '/').split('/')
  return p.length >= 2 ? p[p.length - 1] : folderName
}

function selectedVersionKeyForGroup(anchorMod) {
  const opts = versionOptionsForGroup(anchorMod)
  const on = opts.find((o) => !o.disabled)
  return (on || opts[0])?.k ?? ''
}

async function onVersionSelectFromGroup(ev, anchorMod) {
  const sel = ev.target.value
  if (!sel || saving.value) return
  const cur = selectedVersionKeyForGroup(anchorMod)
  if (sel === cur) return
  const z = sel.indexOf('\u0000')
  if (z < 0) return
  const folderName = sel.slice(0, z)
  const manifestFile = sel.slice(z + 1)
  actionError.value = ''
  saving.value = true
  try {
    await ActivateModVersion(folderName, manifestFile)
    await refreshMods()
    showToast(`已切换 ${anchorMod.manifest?.name || anchorMod.manifest?.id} 版本`)
  } catch (e) {
    actionError.value = String(e)
    ev.target.value = cur
  } finally {
    saving.value = false
  }
}

function manifestJSON(m) {
  if (!m?.manifest) return ''
  return JSON.stringify(m.manifest, null, 2)
}

async function onToggleMod(row) {
  if (saving.value) return
  actionError.value = ''
  saving.value = true
  const willEnable = !!row.disabled
  try {
    if (row.disabled) {
      await ActivateModVersion(row.folderName, row.manifestFile)
    } else {
      await DisableMod(row.folderName, row.manifestFile)
    }
    await refreshMods()
    const label = row.manifest?.name || row.manifest?.id || displayFolderLabel(row)
    showToast(`${willEnable ? '已启用' : '已禁用'} ${label}`)
  } catch (e) {
    actionError.value = String(e)
  } finally {
    saving.value = false
  }
}

function selectRowItem(item) {
  selectedKey.value = collapsedRowKey(item)
  editing.value = null
  editError.value = ''
  deleteConfirmOpen.value = false
}

function closeInspector() {
  selectedKey.value = ''
  editing.value = null
  editError.value = ''
  deleteConfirmOpen.value = false
}

async function refreshState() {
  loadError.value = ''
  try {
    const st = await GetUIState()
    gameExePath.value = st.gameExePath || ''
    pathDraft.value = gameExePath.value
    modsRoot.value = st.modsRoot || ''
    configOK.value = !!st.configOK
    if (st.configOK) {
      await refreshMods()
      if (!selectedKey.value && collapsedTableRows.value.length > 0) {
        selectedKey.value = collapsedRowKey(collapsedTableRows.value[0])
      }
    } else {
      overview.value = null
      selectedKey.value = ''
    }
  } catch (e) {
    loadError.value = String(e)
  }
}

async function refreshMods({ notify = false } = {}) {
  loadError.value = ''
  try {
    overview.value = await ListMods()
    if (selectedKey.value && !selectedItem.value) {
      selectedKey.value = collapsedTableRows.value[0] ? collapsedRowKey(collapsedTableRows.value[0]) : ''
    }
    if (notify) {
      showToast('Mod 列表已刷新')
    }
  } catch (e) {
    overview.value = { mods: [], duplicateIDs: [], modsDir: '' }
    loadError.value = String(e)
  }
}

async function loadCurrentVersion() {
  try {
    currentVersion.value = await CurrentVersion()
  } catch {
    currentVersion.value = ''
  }
}

function stopUpdatePolling() {
  if (updatePollTimer) {
    clearInterval(updatePollTimer)
    updatePollTimer = null
  }
}

function applyUpdateDownloadState(st, { showNoUpdate = false } = {}) {
  updateDownloadState.value = st
  checkingUpdate.value = !!st?.checking
  if (st?.info) {
    updateInfo.value = st.info
  }
  if (st?.error) {
    updateError.value = st.error
    return
  }
  if (st?.downloading) {
    updateStatus.value = `发现新版本 v${st.info?.latestVersion}，正在后台下载更新包…`
    return
  }
  if (st?.ready) {
    updateStatus.value = `更新包 v${st.info?.latestVersion} 已下载完成`
    if (!updateReadyPromptShown.value) {
      updateReadyPromptShown.value = true
      updatePromptOpen.value = true
    }
    return
  }
  if (st?.hasUpdate) {
    updateStatus.value = `发现新版本 v${st.info?.latestVersion}`
    return
  }
  if (showNoUpdate) {
    updateStatus.value = '当前已是最新版本'
  }
}

async function pollUpdateDownloadState() {
  try {
    const st = await GetUpdateDownloadState()
    applyUpdateDownloadState(st)
    if (!st.checking && !st.downloading) {
      stopUpdatePolling()
    }
  } catch (e) {
    updateError.value = String(e)
    stopUpdatePolling()
  }
}

function startUpdatePolling() {
  if (updatePollTimer) return
  updatePollTimer = setInterval(pollUpdateDownloadState, 2000)
}

async function startBackgroundUpdate({ manual = false } = {}) {
  if (manual) {
    updateError.value = ''
    updateStatus.value = ''
  }
  try {
    const st = await StartBackgroundUpdate()
    applyUpdateDownloadState(st, { showNoUpdate: manual })
    if (st.checking || st.downloading) {
      startUpdatePolling()
    }
  } catch (e) {
    updateError.value = String(e)
  }
}

async function installUpdate() {
  updateError.value = ''
  installingUpdate.value = true
  updateStatus.value = '正在安装更新，完成后会自动重启…'
  try {
    await InstallUpdate()
  } catch (e) {
    updateError.value = String(e)
    installingUpdate.value = false
  }
}

function openPathModal() {
  actionError.value = ''
  pathDraft.value = gameExePath.value
  pathModalOpen.value = true
}

function closePathModal() {
  pathModalOpen.value = false
}

function openSettings() {
  settingsOpen.value = true
}

function closeSettings() {
  settingsOpen.value = false
}

async function openAbout() {
  updateError.value = ''
  try {
    aboutMarkdown.value = await AboutMarkdown()
    aboutOpen.value = true
  } catch (e) {
    updateError.value = String(e)
  }
}

function closeAbout() {
  aboutOpen.value = false
}

async function onDetectSteam() {
  actionError.value = ''
  try {
    const p = await DetectSteamGameExe()
    if (p) {
      pathDraft.value = p
      showToast('已从 Steam 库检测到游戏路径')
    } else {
      actionError.value = '未在 Steam 库中找到游戏（可手动选择主程序）'
    }
  } catch (e) {
    actionError.value = String(e)
  }
}

async function onBrowseExe() {
  actionError.value = ''
  try {
    const p = await PickGameExe()
    if (p) pathDraft.value = p
  } catch (e) {
    actionError.value = String(e)
  }
}

async function applyGamePath() {
  actionError.value = ''
  saving.value = true
  try {
    await SetGameExe(pathDraft.value.trim())
    pathModalOpen.value = false
    await refreshState()
    showToast('游戏路径已保存并初始化 mods 目录')
  } catch (e) {
    actionError.value = String(e)
  } finally {
    saving.value = false
  }
}

async function openModsDirectory() {
  actionError.value = ''
  try {
    await OpenModsFolder()
  } catch (e) {
    actionError.value = String(e)
  }
}

async function onOpenModFolder(folderName) {
  actionError.value = ''
  try {
    await OpenModFolder(folderName)
  } catch (e) {
    actionError.value = String(e)
  }
}

async function onExportModFolderZip(folderName) {
  actionError.value = ''
  try {
    await ExportModFolderZip(folderName)
  } catch (e) {
    actionError.value = String(e)
  }
}

function folderOuterForEdit(m) {
  if (m.layoutNormalized && m.folderName) {
    const parts = String(m.folderName).replace(/\\/g, '/').split('/')
    return parts[0] || m.folderName
  }
  return m.folderName
}

function innerSegmentForFolder(folderName, layoutNormalized) {
  if (!layoutNormalized || !folderName) return ''
  const p = String(folderName).replace(/\\/g, '/').split('/')
  return p.length >= 2 ? p.slice(1).join('/') : ''
}

function openEdit(row) {
  actionError.value = ''
  editError.value = ''
  deleteConfirmOpen.value = false
  editing.value = {
    folderName: row.folderName,
    newFolderName: folderOuterForEdit(row),
    manifestFile: row.manifestFile,
    layoutNormalized: !!row.layoutNormalized,
    id: row.manifest.id,
    name: row.manifest.name,
    description: row.manifest.description,
    affects_gameplay: row.manifest.affects_gameplay,
  }
}

function closeEdit() {
  editing.value = null
  editError.value = ''
}

async function submitEdit() {
  if (!editing.value) return
  actionError.value = ''
  editError.value = ''
  saving.value = true
  try {
    const inner = innerSegmentForFolder(editing.value.folderName, editing.value.layoutNormalized)
    const newOuter = editing.value.newFolderName.trim()
    const newFull = inner ? `${newOuter}/${inner}` : newOuter
    const editedNormalized = editing.value.layoutNormalized
    const editedManifestFile = editing.value.manifestFile
    await SaveModEdit({
      folderName: editing.value.folderName,
      manifestFile: editing.value.manifestFile,
      newFolderName: newFull,
      layoutNormalized: editing.value.layoutNormalized,
      id: editing.value.id,
      name: editing.value.name,
      description: editing.value.description,
      affects_gameplay: editing.value.affects_gameplay,
    })
    closeEdit()
    await refreshMods()
    if (editedNormalized) {
      selectedKey.value = newOuter
    } else {
      selectedKey.value = `${newFull}\u0000${editedManifestFile}`
    }
    showToast('已保存 Mod 修改')
  } catch (e) {
    editError.value = String(e)
  } finally {
    saving.value = false
  }
}

async function runDelete(row, deleteEntireSlug) {
  if (!row || saving.value) return
  actionError.value = ''
  saving.value = true
  try {
    await DeleteModEntry(row.folderName, row.manifestFile, deleteEntireSlug)
    deleteConfirmOpen.value = false
    editing.value = null
    await refreshMods()
    showToast(deleteEntireSlug ? '已删除全部版本' : '已删除当前版本')
  } catch (e) {
    actionError.value = String(e)
  } finally {
    saving.value = false
  }
}

function openImportModal() {
  importError.value = ''
  importModalOpen.value = true
}

function closeImportModal() {
  importModalOpen.value = false
  importError.value = ''
}

async function onBrowseImport() {
  importError.value = ''
  try {
    const p = await PickImportArchive()
    if (p) importPath.value = p
  } catch (e) {
    importError.value = String(e)
  }
}

async function doImport() {
  importError.value = ''
  if (!importPath.value.trim()) {
    importError.value = '请先选择压缩包'
    return
  }
  saving.value = true
  try {
    const res = await ImportModArchive(importPath.value.trim())
    importPath.value = ''
    importModalOpen.value = false
    await refreshMods()
    if (res?.mods?.length) {
      importSuccess.value = res
    } else {
      showToast('导入完成')
    }
  } catch (e) {
    importError.value = String(e)
  } finally {
    saving.value = false
  }
}

function closeImportSuccess() {
  importSuccess.value = null
}

function locateImportedMod(mod) {
  const query = (mod?.manifest?.id || mod?.manifest?.name || displayFolderLabel(mod) || '').trim()
  statusFilter.value = 'all'
  searchQuery.value = query
  const key = mod?.layoutNormalized ? folderGroupKey(mod) : rowKey(mod)
  selectedKey.value = key
  highlightedKey.value = key
  editing.value = null
  deleteConfirmOpen.value = false
  if (highlightTimer) clearTimeout(highlightTimer)
  highlightTimer = setTimeout(() => {
    highlightedKey.value = ''
  }, 3500)
  importSuccess.value = null
  nextTick(() => {
    const card = listPaneRef.value?.querySelector(`[data-mod-key="${CSS.escape(key)}"]`)
    if (card) {
      card.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
    }
  })
}

onMounted(async () => {
  await loadCurrentVersion()
  await refreshState()
  startBackgroundUpdate()
})

onUnmounted(() => {
  stopUpdatePolling()
  if (highlightTimer) clearTimeout(highlightTimer)
  if (toastTimer) clearTimeout(toastTimer)
})
</script>

<template>
  <div class="mm-shell">
    <header class="mm-topbar">
      <div class="mm-brand">
        <div class="mm-logo" aria-hidden="true">
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <polygon points="12 2 19 21 12 17 5 21 12 2" />
          </svg>
        </div>
        <div class="mm-title-stack">
          <div class="mm-title-row">
            <h1 class="mm-title">杀戮尖塔 2 Mod 管理器</h1>
            <span class="mm-ver-tag">v{{ currentVersion || 'dev' }}</span>
          </div>
          <button
            type="button"
            class="mm-path-chip"
            :title="gameExePath ? `当前游戏路径：${gameExePath}（点击更改）` : '尚未配置游戏路径，点击配置'"
            @click="openPathModal"
          >
            <span class="mm-status-dot" :class="{ 'is-off': !configOK }" aria-hidden="true" />
            <span class="mm-path-chip-text">
              {{ gameExePath || '尚未设置 SlayTheSpire2.exe 路径' }}
            </span>
            <span class="mm-path-edit-hint">{{ configOK ? '更改路径' : '立即配置' }}</span>
          </button>
        </div>
      </div>

      <div class="mm-top-actions">
        <button type="button" class="mm-btn mm-btn-primary" :disabled="!configOK || saving" @click="openImportModal">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <polyline points="17 8 12 3 7 8" />
            <line x1="12" y1="3" x2="12" y2="15" />
          </svg>
          <span>导入 Mod</span>
        </button>
        <button type="button" class="mm-btn" :disabled="!configOK" @click="openModsDirectory">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z" />
          </svg>
          <span>mods 目录</span>
        </button>
        <button type="button" class="mm-btn mm-btn-icon" title="设置与更新" aria-label="设置与更新" @click="openSettings">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="3" />
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z" />
          </svg>
        </button>
      </div>
    </header>

    <div v-if="loadError || actionError" class="mm-banner mm-banner-err">
      <span>{{ actionError || loadError }}</span>
      <button type="button" class="mm-btn mm-btn-sm" @click="actionError = ''; loadError = ''">忽略</button>
    </div>

    <div v-if="duplicateBanner || filterCounts.issue > 0" class="mm-banner mm-banner-warn">
      <span>
        {{ duplicateBanner || `检测到 ${filterCounts.issue} 个 Mod 存在缺少依赖或 ID 冲突异常` }}
      </span>
      <button type="button" class="mm-btn mm-btn-sm" @click="statusFilter = 'issue'">仅看异常</button>
    </div>

    <div v-if="configOK" class="mm-toolbar">
      <div class="mm-tabs" role="tablist" aria-label="Mod 状态筛选">
        <button
          type="button"
          class="mm-tab"
          role="tab"
          :aria-selected="statusFilter === 'all'"
          @click="statusFilter = 'all'"
        >
          <span>全部</span>
          <span class="mm-tab-count">{{ filterCounts.all }}</span>
        </button>
        <button
          type="button"
          class="mm-tab"
          role="tab"
          :aria-selected="statusFilter === 'enabled'"
          @click="statusFilter = 'enabled'"
        >
          <span>已启用</span>
          <span class="mm-tab-count">{{ filterCounts.enabled }}</span>
        </button>
        <button
          type="button"
          class="mm-tab"
          role="tab"
          :aria-selected="statusFilter === 'disabled'"
          @click="statusFilter = 'disabled'"
        >
          <span>已禁用</span>
          <span class="mm-tab-count">{{ filterCounts.disabled }}</span>
        </button>
        <button
          type="button"
          class="mm-tab"
          role="tab"
          :aria-selected="statusFilter === 'issue'"
          @click="statusFilter = 'issue'"
        >
          <span>异常</span>
          <span class="mm-tab-count">{{ filterCounts.issue }}</span>
        </button>
      </div>

      <div class="mm-toolbar-right">
        <div class="mm-search-wrap">
          <span class="mm-search-icon" aria-hidden="true">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="11" cy="11" r="8" />
              <line x1="21" y1="21" x2="16.65" y2="16.65" />
            </svg>
          </span>
          <input
            v-model="searchQuery"
            type="text"
            class="mm-input mm-search-input"
            placeholder="搜索名称、ID、作者、文件夹、版本或描述…"
            aria-label="搜索 Mod"
            @keydown.esc="searchQuery = ''"
          />
          <button
            v-if="searchQuery"
            type="button"
            class="mm-search-clear"
            title="清空搜索"
            aria-label="清空搜索"
            @click="searchQuery = ''"
          >
            ×
          </button>
        </div>

        <button
          type="button"
          class="mm-btn"
          :disabled="saving"
          title="重新扫描 mods 目录"
          @click="refreshMods({ notify: true })"
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="23 4 23 10 17 10" />
            <polyline points="1 20 1 14 7 14" />
            <path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" />
          </svg>
          <span>刷新</span>
        </button>
      </div>
    </div>

    <main v-if="!configOK" class="mm-onboard-wrap">
      <div class="mm-onboard-card">
        <h2>欢迎使用杀戮尖塔 2 Mod 管理器</h2>
        <p class="mm-muted">
          请先指定游戏主程序 <code>SlayTheSpire2.exe</code> 的路径，之后会自动初始化同级目录下的
          <code>mods</code> 文件夹并扫描所有已安装 Mod。
        </p>
        <div class="mm-field">
          <label class="mm-field-label" for="onboard-exe-path">SlayTheSpire2.exe 完整路径</label>
          <input
            id="onboard-exe-path"
            v-model="pathDraft"
            type="text"
            class="mm-input mm-mono"
            placeholder="例如：D:\SteamLibrary\steamapps\common\Slay the Spire 2\SlayTheSpire2.exe"
          />
        </div>
        <div class="mm-row-between">
          <div class="mm-row-gap">
            <button type="button" class="mm-btn" :disabled="saving" @click="onDetectSteam">从 Steam 检测</button>
            <button type="button" class="mm-btn" :disabled="saving" @click="onBrowseExe">浏览…</button>
          </div>
          <button type="button" class="mm-btn mm-btn-primary" :disabled="saving" @click="applyGamePath">
            保存并初始化 mods
          </button>
        </div>
      </div>
    </main>

    <main v-else class="mm-workspace" :class="{ 'has-inspector': !!selectedItem }">
      <div ref="listPaneRef" class="mm-list-pane">
        <div v-if="overview && overview.mods.length === 0" class="mm-empty-card">
          <div class="mm-empty-title">暂无已安装的 Mod</div>
          <p class="mm-muted">
            未找到符合 manifest 格式的 mod（需包含 <code>id</code>、<code>has_pck</code>、<code>has_dll</code>、<code>affects_gameplay</code> 等字段的 JSON；已禁用的 <code>*.json.bak</code> 也会被识别）。
          </p>
          <button type="button" class="mm-btn mm-btn-primary" @click="openImportModal">立即导入 Mod</button>
        </div>

        <div v-else-if="overview && filteredTableRows.length === 0" class="mm-empty-card">
          <div class="mm-empty-title">没有找到匹配的 Mod</div>
          <p class="mm-muted">
            当前筛选条件下没有符合「{{ searchQuery.trim() || statusFilter }}」的 Mod。
          </p>
          <button
            type="button"
            class="mm-btn"
            @click="searchQuery = ''; statusFilter = 'all'"
          >
            重置筛选条件
          </button>
        </div>

        <div v-else-if="overview" class="mm-list" role="list" aria-label="已安装 Mod 列表">
          <div
            v-for="item in filteredTableRows"
            :key="collapsedRowKey(item)"
            :data-mod-key="collapsedRowKey(item)"
            class="mm-mod-card"
            :class="{
              'is-disabled': item.mod.disabled,
              'is-selected': selectedItem && collapsedRowKey(selectedItem) === collapsedRowKey(item),
              'is-highlight': highlightedKey && collapsedRowKey(item) === highlightedKey,
            }"
            role="listitem"
            @click="selectRowItem(item)"
          >
            <div class="mm-mod-left">
              <div class="mm-avatar" :class="avatarToneClass(item.mod)">
                <span>{{ modMonogram(item.mod) }}</span>
                <span class="mm-avatar-dot" :class="avatarDotClass(item.mod)" aria-hidden="true" />
              </div>

              <div class="mm-mod-main">
                <div class="mm-mod-head">
                  <span class="mm-mod-name">{{ item.mod.manifest.name || item.mod.manifest.id }}</span>

                  <select
                    v-if="item.normalizedGroup && versionOptionsForGroup(item.mod).length > 1"
                    class="mm-ver-inline"
                    :value="selectedVersionKeyForGroup(item.mod)"
                    :disabled="saving"
                    aria-label="切换版本"
                    @click.stop
                    @change="onVersionSelectFromGroup($event, item.mod)"
                  >
                    <option v-for="opt in versionOptionsForGroup(item.mod)" :key="opt.k" :value="opt.k">
                      {{ opt.label }}
                    </option>
                  </select>
                  <span v-else-if="item.mod.manifest.version" class="mm-mod-ver-pill">
                    {{ item.mod.manifest.version }}
                  </span>

                  <span v-if="item.mod.disabled" class="mm-pill mm-pill-neutral">已禁用</span>
                  <span v-if="!item.mod.idUnique" class="mm-pill mm-pill-danger">ID 冲突</span>
                  <span
                    v-else-if="item.mod.missingDependencies && item.mod.missingDependencies.length"
                    class="mm-pill mm-pill-warn"
                  >
                    缺依赖
                  </span>
                </div>

                <div class="mm-mod-desc">
                  {{ item.mod.manifest.description || '暂无简介' }}
                </div>

                <div class="mm-mod-meta">
                  <span class="mm-mod-id-mini">{{ item.mod.manifest.id }}</span>
                  <span v-if="item.mod.manifest.author" class="mm-mod-author">· {{ item.mod.manifest.author }}</span>
                </div>
              </div>
            </div>

            <label
              class="mm-switch"
              :title="item.mod.disabled ? '已关闭，点击启用' : '运行中，点击关闭'"
              @click.stop
            >
              <input
                type="checkbox"
                role="switch"
                :checked="!item.mod.disabled"
                :disabled="saving"
                :aria-label="`启用或禁用 ${item.mod.manifest.name || item.mod.manifest.id}`"
                @click.prevent="onToggleMod(item.mod)"
              />
              <span class="mm-switch-track" aria-hidden="true" />
            </label>
          </div>
        </div>
      </div>

      <aside v-if="selectedItem" class="mm-inspector-pane" aria-label="Mod 详情与编辑">
        <div class="mm-inspector">
          <div class="mm-inspector-head">
            <div class="mm-inspector-identity">
              <div class="mm-avatar" :class="avatarToneClass(selectedItem.mod)">
                <span>{{ modMonogram(selectedItem.mod) }}</span>
              </div>
              <div class="mm-inspector-titles">
                <div class="mm-inspector-title">
                  {{ selectedItem.mod.manifest.name || selectedItem.mod.manifest.id }}
                </div>
                <div class="mm-inspector-sub">{{ selectedItem.mod.manifest.id }}</div>
              </div>
            </div>
            <button
              type="button"
              class="mm-btn mm-btn-ghost mm-btn-sm mm-btn-icon-sm"
              aria-label="关闭详情面板"
              @click="closeInspector"
            >
              ×
            </button>
          </div>

          <template v-if="!editing">
            <div class="mm-badge-row">
              <span class="mm-pill" :class="selectedItem.mod.disabled ? 'mm-pill-neutral' : 'mm-pill-ok'">
                {{ selectedItem.mod.disabled ? '已禁用' : '运行中' }}
              </span>
              <span v-if="selectedItem.groupMods.length > 1" class="mm-pill mm-pill-gold">
                {{ selectedItem.groupMods.length }} 个版本
              </span>
              <span class="mm-pill mm-pill-neutral">
                {{ selectedItem.mod.layoutNormalized ? '标准目录' : '非标准目录' }}
              </span>
            </div>

            <div class="mm-stat-grid">
              <div class="mm-stat-tile">
                <span class="mm-stat-k">当前版本</span>
                <select
                  v-if="selectedItem.normalizedGroup && versionOptionsForGroup(selectedItem.mod).length > 1"
                  class="mm-ver-select-tile"
                  :value="selectedVersionKeyForGroup(selectedItem.mod)"
                  :disabled="saving"
                  @change="onVersionSelectFromGroup($event, selectedItem.mod)"
                >
                  <option v-for="opt in versionOptionsForGroup(selectedItem.mod)" :key="opt.k" :value="opt.k">
                    {{ opt.label }}
                  </option>
                </select>
                <span v-else class="mm-stat-v mm-mono">
                  {{ selectedItem.mod.manifest.version || '-' }}
                </span>
              </div>

              <div class="mm-stat-tile">
                <span class="mm-stat-k">作者</span>
                <span class="mm-stat-v">{{ selectedItem.mod.manifest.author || '-' }}</span>
              </div>

              <div class="mm-stat-tile">
                <span class="mm-stat-k">文件夹</span>
                <span class="mm-stat-v mm-mono" :title="selectedItem.mod.folderName">
                  {{ displayFolderLabel(selectedItem.mod) }}
                </span>
              </div>

              <div class="mm-stat-tile">
                <span class="mm-stat-k">影响玩法</span>
                <span class="mm-stat-v">
                  {{ selectedItem.mod.manifest.affects_gameplay ? '是' : '否' }}
                </span>
              </div>
            </div>

            <div class="mm-desc-well">
              {{ selectedItem.mod.manifest.description || '该 Mod 未填写简介。' }}
            </div>

            <div v-if="!selectedItem.mod.available" class="mm-issue-box">
              <div v-if="!selectedItem.mod.idUnique && selectedItem.mod.conflictWith?.length">
                id 与 {{ selectedItem.mod.conflictWith.join('、') }} 重复
              </div>
              <div v-if="selectedItem.mod.missingDependencies?.length">
                缺少前置依赖：{{ selectedItem.mod.missingDependencies.join('、') }}
              </div>
            </div>

            <div class="mm-inspector-actions">
              <button
                type="button"
                class="mm-btn mm-btn-sm"
                @click="onOpenModFolder(openFolderTargetPath(selectedItem.mod))"
              >
                打开文件夹
              </button>
              <button
                type="button"
                class="mm-btn mm-btn-sm"
                @click="onExportModFolderZip(openFolderTargetPath(selectedItem.mod))"
              >
                导出 Zip…
              </button>
              <button type="button" class="mm-btn mm-btn-sm" @click="openEdit(selectedItem.mod)">
                编辑信息
              </button>
              <button
                type="button"
                class="mm-btn mm-btn-sm mm-btn-danger"
                :disabled="saving"
                @click="deleteConfirmOpen = !deleteConfirmOpen"
              >
                删除 Mod
              </button>
            </div>

            <div v-if="deleteConfirmOpen" class="mm-confirm-box">
              <div>请选择删除范围（此操作不可撤销）：</div>
              <div class="mm-confirm-btns">
                <button type="button" class="mm-btn mm-btn-sm" :disabled="saving" @click="deleteConfirmOpen = false">
                  取消
                </button>
                <button
                  type="button"
                  class="mm-btn mm-btn-sm mm-btn-danger"
                  :disabled="saving"
                  @click="runDelete(selectedItem.mod, false)"
                >
                  仅删当前版本
                </button>
                <button
                  type="button"
                  class="mm-btn mm-btn-sm mm-btn-danger"
                  :disabled="saving"
                  @click="runDelete(selectedItem.mod, true)"
                >
                  删全部版本
                </button>
              </div>
            </div>

            <details class="mm-json-details">
              <summary>查看完整 Manifest 与路径信息</summary>
              <div class="mm-json-meta">
                <div><span>路径：</span><code>{{ selectedItem.mod.folderName }}</code></div>
                <div><span>文件：</span><code>{{ selectedItem.mod.manifestFile }}</code></div>
              </div>
              <pre class="mm-json-block">{{ manifestJSON(selectedItem.mod) }}</pre>
            </details>
          </template>

          <template v-else>
            <div class="mm-edit-form">
              <div class="mm-field">
                <label class="mm-field-label" for="edit-id">id（唯一）</label>
                <input id="edit-id" v-model="editing.id" class="mm-input mm-mono" type="text" />
              </div>
              <div class="mm-field">
                <label class="mm-field-label" for="edit-name">name</label>
                <input id="edit-name" v-model="editing.name" class="mm-input" type="text" />
              </div>
              <div class="mm-field">
                <label class="mm-field-label" for="edit-folder">文件夹名</label>
                <input
                  id="edit-folder"
                  v-model="editing.newFolderName"
                  class="mm-input mm-mono"
                  type="text"
                  placeholder="最外层目录名（不含版本子文件夹）"
                />
              </div>
              <div class="mm-field">
                <label class="mm-field-label" for="edit-desc">description</label>
                <textarea id="edit-desc" v-model="editing.description" class="mm-textarea" rows="4" />
              </div>
              <label class="mm-check-row">
                <input v-model="editing.affects_gameplay" type="checkbox" />
                <span>affects_gameplay（影响游戏玩法）</span>
              </label>

              <div v-if="editError" class="mm-msg mm-msg-err">{{ editError }}</div>

              <div class="mm-row-end">
                <button type="button" class="mm-btn mm-btn-sm" :disabled="saving" @click="closeEdit">取消</button>
                <button type="button" class="mm-btn mm-btn-sm mm-btn-primary" :disabled="saving" @click="submitEdit">
                  保存修改
                </button>
              </div>
            </div>
          </template>
        </div>
      </aside>
    </main>

    <footer class="mm-footer-bar">
      <span v-if="configOK && overview">
        共 {{ filterCounts.all }} 个 Mod · {{ filterCounts.enabled }} 个已启用 · {{ filterCounts.disabled }} 个已禁用
        <template v-if="modsRoot"> · 目录 <code>{{ modsRoot }}</code></template>
      </span>
      <span v-else>请先配置 SlayTheSpire2.exe 游戏路径</span>
      <span class="mm-footer-hint">点击任意卡片可在右侧查看详情与编辑</span>
    </footer>

    <div v-if="toastText" class="mm-toast" role="status" aria-live="polite">{{ toastText }}</div>

    <div v-if="pathModalOpen" class="mm-overlay" @click.self="closePathModal">
      <div class="mm-dialog" role="dialog" aria-modal="true" aria-labelledby="path-modal-title">
        <div class="mm-dialog-head">
          <h3 id="path-modal-title">游戏路径配置</h3>
          <button type="button" class="mm-btn mm-btn-ghost mm-btn-sm" aria-label="关闭" @click="closePathModal">×</button>
        </div>
        <p class="mm-muted">
          选择游戏主程序 <code>SlayTheSpire2.exe</code>，管理器将自动读取同级 <code>mods</code> 目录。
        </p>
        <div class="mm-field">
          <label class="mm-field-label" for="modal-exe-path">SlayTheSpire2.exe 完整路径</label>
          <input id="modal-exe-path" v-model="pathDraft" class="mm-input mm-mono" type="text" placeholder="SlayTheSpire2.exe 完整路径" />
        </div>
        <div v-if="modsRoot" class="mm-muted small">
          当前 mods 目录：<code>{{ modsRoot }}</code>
        </div>
        <div v-if="actionError" class="mm-msg mm-msg-err">{{ actionError }}</div>
        <div class="mm-row-between">
          <div class="mm-row-gap">
            <button type="button" class="mm-btn mm-btn-sm" :disabled="saving" @click="onDetectSteam">从 Steam 检测</button>
            <button type="button" class="mm-btn mm-btn-sm" :disabled="saving" @click="onBrowseExe">浏览…</button>
          </div>
          <div class="mm-row-gap">
            <button type="button" class="mm-btn" :disabled="saving" @click="closePathModal">取消</button>
            <button type="button" class="mm-btn mm-btn-primary" :disabled="saving" @click="applyGamePath">
              保存并初始化
            </button>
          </div>
        </div>
      </div>
    </div>

    <div v-if="importModalOpen" class="mm-overlay" @click.self="closeImportModal">
      <div class="mm-dialog mm-dialog-wide" role="dialog" aria-modal="true" aria-labelledby="import-modal-title">
        <div class="mm-dialog-head">
          <h3 id="import-modal-title">导入 Mod 压缩包</h3>
          <button type="button" class="mm-btn mm-btn-ghost mm-btn-sm" aria-label="关闭" @click="closeImportModal">×</button>
        </div>
        <div class="mm-dropzone">
          <div class="mm-dropzone-title">支持 .zip / .rar 压缩包</div>
          <p class="mm-muted">
            ZIP 自动识别 UTF-8 与国内常见 GBK 中文文件名；按 manifest 的 <strong>id</strong> 自动归并版本目录，支持单层/多层嵌套及多 Mod 并列打包。
          </p>
          <button type="button" class="mm-btn" :disabled="saving" @click="onBrowseImport">选择压缩包…</button>
        </div>
        <div class="mm-field">
          <label class="mm-field-label" for="import-archive-path">已选择的压缩包路径</label>
          <input
            id="import-archive-path"
            v-model="importPath"
            class="mm-input mm-mono"
            type="text"
            placeholder="请点击上方「选择压缩包…」选择 .zip 或 .rar 文件"
            readonly
          />
        </div>
        <div v-if="importError" class="mm-msg mm-msg-err">{{ importError }}</div>
        <div class="mm-row-end">
          <button type="button" class="mm-btn" :disabled="saving" @click="closeImportModal">取消</button>
          <button type="button" class="mm-btn mm-btn-primary" :disabled="saving" @click="doImport">
            {{ saving ? '导入中…' : '导入到 mods' }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="importSuccess" class="mm-overlay mm-overlay-front" @click.self="closeImportSuccess">
      <div class="mm-dialog mm-dialog-wide" role="dialog" aria-modal="true" aria-labelledby="import-success-title">
        <div class="mm-dialog-head">
          <h3 id="import-success-title">Mod 导入成功</h3>
          <button type="button" class="mm-btn mm-btn-ghost mm-btn-sm" aria-label="关闭" @click="closeImportSuccess">×</button>
        </div>
        <p class="mm-muted">
          压缩包 <code v-if="importSuccess.archiveName">{{ importSuccess.archiveName }}</code> 已完成导入，共导入
          <strong>{{ importSuccess.mods.length }}</strong> 个 Mod：
        </p>
        <div class="mm-import-result-list">
          <div
            v-for="(mod, idx) in importSuccess.mods"
            :key="`${mod.folderName}-${mod.manifest?.id}-${idx}`"
            class="mm-import-result-item"
          >
            <div class="mm-import-result-head">
              <div class="mm-import-title-wrap">
                <span class="mm-import-result-name">{{ mod.manifest?.name || mod.manifest?.id || '未命名 Mod' }}</span>
                <span v-if="mod.manifest?.version" class="mm-mod-ver-pill">v{{ mod.manifest.version }}</span>
              </div>
              <div class="mm-badge-row">
                <span class="mm-pill" :class="mod.mergedIntoExisting ? 'mm-pill-gold' : 'mm-pill-neutral'">
                  {{ mod.mergedIntoExisting ? '并入已有目录' : '新建目录' }}
                </span>
                <span class="mm-pill" :class="mod.disabled ? 'mm-pill-neutral' : 'mm-pill-ok'">
                  {{ mod.disabled ? '未启用（已有更高版本启用）' : '已启用' }}
                </span>
              </div>
            </div>

            <div class="mm-stat-grid">
              <div class="mm-stat-tile">
                <span class="mm-stat-k">Mod ID</span>
                <span class="mm-stat-v mm-mono">{{ mod.manifest?.id || '-' }}</span>
              </div>
              <div class="mm-stat-tile">
                <span class="mm-stat-k">作者</span>
                <span class="mm-stat-v">{{ mod.manifest?.author || '-' }}</span>
              </div>
            </div>
            <div class="mm-stat-tile">
              <span class="mm-stat-k">安装目录</span>
              <span class="mm-stat-v mm-mono">{{ mod.folderName || mod.slugDir || '-' }}</span>
            </div>
            <div v-if="mod.manifest?.description" class="mm-desc-well">
              {{ mod.manifest.description }}
            </div>

            <div v-if="!mod.available" class="mm-issue-box">
              <div v-if="!mod.idUnique && mod.conflictWith?.length">
                id 与 {{ mod.conflictWith.join('、') }} 重复
              </div>
              <div v-if="mod.missingDependencies?.length">
                缺少依赖：{{ mod.missingDependencies.join('、') }}
              </div>
            </div>

            <div class="mm-row-end">
              <button type="button" class="mm-btn mm-btn-sm" @click="onOpenModFolder(openFolderTargetPath(mod))">
                打开文件夹
              </button>
              <button type="button" class="mm-btn mm-btn-sm mm-btn-primary" @click="locateImportedMod(mod)">
                在列表中定位
              </button>
            </div>
          </div>
        </div>
        <div class="mm-row-end">
          <button type="button" class="mm-btn" @click="closeImportSuccess">关闭</button>
        </div>
      </div>
    </div>

    <div v-if="settingsOpen" class="mm-overlay" @click.self="closeSettings">
      <div class="mm-dialog" role="dialog" aria-modal="true" aria-labelledby="settings-title">
        <div class="mm-dialog-head">
          <h3 id="settings-title">设置</h3>
          <button type="button" class="mm-btn mm-btn-ghost mm-btn-sm" aria-label="关闭" @click="closeSettings">×</button>
        </div>
        <div class="mm-settings-list">
          <button
            type="button"
            class="mm-btn"
            :disabled="checkingUpdate || updateDownloading || installingUpdate"
            @click="startBackgroundUpdate({ manual: true })"
          >
            {{ checkingUpdate ? '检查中…' : updateDownloading ? '下载中…' : '检查更新' }}
          </button>
          <button type="button" class="mm-btn" @click="openAbout">关于</button>
        </div>
        <div v-if="updateStatus" class="mm-msg mm-msg-ok">{{ updateStatus }}</div>
        <div v-if="updateError" class="mm-msg mm-msg-err">{{ updateError }}</div>
        <div v-if="updateInfo?.hasUpdate" class="mm-update-box">
          <p class="mm-muted small">
            当前版本 v{{ updateInfo.currentVersion }}，最新版本 v{{ updateInfo.latestVersion }}。
          </p>
          <div class="mm-row-end">
            <button
              type="button"
              class="mm-btn mm-btn-primary"
              :disabled="!updateReady || installingUpdate"
              @click="installUpdate"
            >
              {{
                installingUpdate
                  ? '安装中…'
                  : updateReady
                    ? '安装并重启'
                    : updateDownloading
                      ? '后台下载中…'
                      : '等待下载完成'
              }}
            </button>
          </div>
        </div>
        <div class="mm-row-end">
          <button type="button" class="mm-btn" @click="closeSettings">关闭</button>
        </div>
      </div>
    </div>

    <div v-if="aboutOpen" class="mm-overlay mm-overlay-front" @click.self="closeAbout">
      <div class="mm-dialog mm-dialog-wide" role="dialog" aria-modal="true" aria-labelledby="about-title">
        <div class="mm-dialog-head">
          <h3 id="about-title">关于</h3>
          <button type="button" class="mm-btn mm-btn-ghost mm-btn-sm" aria-label="关闭" @click="closeAbout">×</button>
        </div>
        <div class="mm-about-markdown" v-html="renderedAboutHtml" />
        <div class="mm-row-end">
          <button type="button" class="mm-btn" @click="closeAbout">关闭</button>
        </div>
      </div>
    </div>

    <div v-if="updatePromptOpen" class="mm-overlay mm-overlay-front" @click.self="updatePromptOpen = false">
      <div class="mm-dialog" role="dialog" aria-modal="true" aria-labelledby="update-prompt-title">
        <div class="mm-dialog-head">
          <h3 id="update-prompt-title">更新包已下载完成</h3>
          <button
            type="button"
            class="mm-btn mm-btn-ghost mm-btn-sm"
            aria-label="关闭"
            @click="updatePromptOpen = false"
          >
            ×
          </button>
        </div>
        <p class="mm-muted">
          当前版本 v{{ updateInfo?.currentVersion }}，最新版本 v{{ updateInfo?.latestVersion }}。是否立即安装并重启？
        </p>
        <div v-if="updateError" class="mm-msg mm-msg-err">{{ updateError }}</div>
        <div class="mm-row-end">
          <button type="button" class="mm-btn" :disabled="installingUpdate" @click="updatePromptOpen = false">
            稍后再说
          </button>
          <button type="button" class="mm-btn mm-btn-primary" :disabled="installingUpdate" @click="installUpdate">
            {{ installingUpdate ? '安装中…' : '安装并重启' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.mm-shell {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100vh;
  width: 100%;
  overflow: hidden;
  background-color: var(--mm-bg);
  background-image:
    radial-gradient(960px 280px at 12% 0%, rgba(229, 169, 60, 0.11), transparent 65%),
    radial-gradient(760px 240px at 88% 0%, rgba(98, 191, 208, 0.08), transparent 60%);
  color: var(--mm-text);
}

.mm-topbar {
  flex-shrink: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px 16px;
  padding: 13px 22px 11px;
  border-bottom: 1px solid var(--mm-border);
  background: rgba(20, 23, 31, 0.86);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

.mm-brand {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.mm-logo {
  width: 36px;
  height: 36px;
  border-radius: 10px;
  background: linear-gradient(145deg, var(--mm-accent-bg), transparent);
  color: var(--mm-accent-text);
  border: 1px solid var(--mm-accent-border);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  box-shadow: var(--mm-shadow-card);
}

.mm-title-stack {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.mm-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.mm-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: var(--mm-text);
}

.mm-ver-tag {
  font-family: var(--mm-mono);
  font-size: 11px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: 6px;
  background: var(--mm-teal-bg);
  color: var(--mm-teal);
}

.mm-path-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--mm-text-muted);
  font-size: 12px;
  cursor: pointer;
  text-align: left;
  box-shadow: none;
}

.mm-path-chip:hover {
  color: var(--mm-text);
}

.mm-path-chip-text {
  font-family: var(--mm-mono);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 520px;
}

.mm-path-edit-hint {
  color: var(--mm-accent-text);
  font-weight: 600;
  flex-shrink: 0;
}

.mm-status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--mm-ok);
  box-shadow: 0 0 0 3px var(--mm-ok-bg);
  flex-shrink: 0;
}

.mm-status-dot.is-off {
  background: var(--mm-warn);
  box-shadow: 0 0 0 3px var(--mm-warn-bg);
}

.mm-top-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.mm-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 34px;
  padding: 0 14px;
  border-radius: 9px;
  border: 1px solid var(--mm-border-strong);
  background: var(--mm-card);
  color: var(--mm-text);
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
  user-select: none;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.14);
  transition:
    transform 0.14s ease,
    background 0.15s ease,
    border-color 0.15s ease,
    box-shadow 0.15s ease,
    opacity 0.15s ease;
}

.mm-btn:hover:not(:disabled) {
  background: var(--mm-card-hover);
  border-color: var(--mm-accent-border);
}

.mm-btn:active:not(:disabled) {
  transform: scale(0.98);
}

.mm-btn:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}

.mm-btn:focus-visible,
.mm-input:focus-visible,
.mm-textarea:focus-visible,
.mm-ver-inline:focus-visible,
.mm-ver-select-tile:focus-visible {
  outline: 2px solid var(--mm-accent);
  outline-offset: 2px;
}

.mm-btn-primary {
  background: linear-gradient(180deg, var(--mm-accent-hover), var(--mm-accent));
  border-color: transparent;
  color: var(--mm-accent-fg);
  box-shadow: 0 2px 10px rgba(229, 169, 60, 0.28);
}

.mm-btn-primary:hover:not(:disabled) {
  background: var(--mm-accent-hover);
  border-color: transparent;
  box-shadow: 0 4px 14px rgba(229, 169, 60, 0.36);
}

.mm-btn-ghost {
  background: transparent;
  border-color: transparent;
  box-shadow: none;
  color: var(--mm-text-muted);
}

.mm-btn-ghost:hover:not(:disabled) {
  background: var(--mm-well);
  border-color: var(--mm-border);
  color: var(--mm-text);
}

.mm-btn-danger {
  background: var(--mm-danger-bg);
  border-color: rgba(243, 107, 107, 0.28);
  color: var(--mm-danger);
  box-shadow: none;
}

.mm-btn-danger:hover:not(:disabled) {
  border-color: var(--mm-danger);
  background: rgba(243, 107, 107, 0.22);
}

.mm-btn-sm {
  height: 29px;
  padding: 0 11px;
  font-size: 12px;
  border-radius: 8px;
}

.mm-btn-icon {
  width: 34px;
  padding: 0;
}

.mm-btn-icon-sm {
  width: 28px;
  padding: 0;
  font-size: 16px;
}

.mm-banner {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin: 10px 22px 0;
  padding: 8px 13px;
  border-radius: 10px;
  font-size: 12.5px;
  font-weight: 600;
}

.mm-banner-warn {
  background: var(--mm-warn-bg);
  border: 1px solid rgba(245, 165, 36, 0.28);
  color: var(--mm-warn);
}

.mm-banner-err {
  background: var(--mm-danger-bg);
  border: 1px solid rgba(243, 107, 107, 0.32);
  color: var(--mm-danger);
}

.mm-toolbar {
  flex-shrink: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 14px;
  padding: 11px 22px;
  border-bottom: 1px solid var(--mm-border);
}

.mm-tabs {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 3px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  border-radius: 10px;
}

.mm-tab {
  height: 28px;
  padding: 0 11px;
  border: 1px solid transparent;
  border-radius: 7px;
  background: transparent;
  color: var(--mm-text-muted);
  font-family: inherit;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  transition: background 0.14s ease, color 0.14s ease;
}

.mm-tab:hover {
  color: var(--mm-text);
}

.mm-tab[aria-selected='true'] {
  background: var(--mm-card);
  color: var(--mm-text);
  border-color: var(--mm-border);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.16);
}

.mm-tab-count {
  font-family: var(--mm-mono);
  font-size: 11px;
  padding: 0 6px;
  border-radius: 999px;
  background: var(--mm-well);
  color: var(--mm-text-muted);
}

.mm-tab[aria-selected='true'] .mm-tab-count {
  background: var(--mm-accent-bg);
  color: var(--mm-accent-text);
}

.mm-toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1 1 260px;
  justify-content: flex-end;
}

.mm-search-wrap {
  position: relative;
  flex: 1 1 240px;
  max-width: 380px;
  display: flex;
  align-items: center;
}

.mm-search-icon {
  position: absolute;
  left: 11px;
  color: var(--mm-text-subtle);
  pointer-events: none;
  display: inline-flex;
}

.mm-input,
.mm-textarea {
  width: 100%;
  border: 1px solid var(--mm-border-strong);
  border-radius: 9px;
  background: var(--mm-card);
  color: var(--mm-text);
  padding: 7px 11px;
  font-family: inherit;
  font-size: 13px;
  box-sizing: border-box;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.mm-input {
  height: 34px;
}

.mm-search-input {
  padding-left: 34px;
  padding-right: 32px;
  background: var(--mm-well);
}

.mm-search-input:focus {
  background: var(--mm-card);
}

.mm-search-clear {
  position: absolute;
  right: 6px;
  width: 22px;
  height: 22px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--mm-text-muted);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  font-size: 16px;
  line-height: 1;
}

.mm-search-clear:hover {
  background: var(--mm-card-hover);
  color: var(--mm-text);
}

.mm-onboard-wrap {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  overflow-y: auto;
}

.mm-onboard-card {
  width: min(620px, 100%);
  background: var(--mm-card);
  border: 1px solid var(--mm-border-strong);
  border-radius: 16px;
  padding: 24px 26px;
  box-shadow: var(--mm-shadow-card);
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.mm-onboard-card h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}

.mm-workspace {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}

.mm-workspace.has-inspector {
  grid-template-columns: minmax(0, 1fr) 360px;
}

@media (max-width: 820px) {
  .mm-workspace.has-inspector {
    grid-template-columns: minmax(0, 1fr) 300px;
  }
}

.mm-list-pane {
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
  overflow-y: auto;
  padding: 14px 18px 20px 22px;
  scrollbar-width: thin;
  scrollbar-color: var(--mm-border-strong) transparent;
}

.mm-inspector-pane {
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
  overflow-y: auto;
  padding: 14px 22px 20px 0;
  scrollbar-width: thin;
  scrollbar-color: var(--mm-border-strong) transparent;
}

.mm-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  gap: 10px;
  align-content: start;
}

.mm-mod-card {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--mm-card);
  border: 1px solid var(--mm-border);
  box-shadow: var(--mm-shadow-card);
  cursor: pointer;
  min-width: 0;
  transition:
    transform 0.14s ease,
    background 0.15s ease,
    border-color 0.15s ease,
    box-shadow 0.15s ease;
}

.mm-mod-card:hover {
  background: var(--mm-card-hover);
  border-color: var(--mm-border-strong);
  box-shadow: var(--mm-shadow-hover);
  transform: translateY(-1px);
}

.mm-mod-card.is-selected {
  background: var(--mm-card-selected);
  border-color: var(--mm-accent-border);
  box-shadow: 0 0 0 1px var(--mm-accent-bg), var(--mm-shadow-hover);
}

.mm-mod-card.is-highlight {
  background: var(--mm-teal-bg);
  border-color: var(--mm-teal);
}

.mm-mod-card.is-disabled .mm-mod-left {
  opacity: 0.58;
}

.mm-mod-left {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  min-width: 0;
  flex: 1;
}

.mm-avatar {
  position: relative;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-family: var(--mm-mono);
  font-size: 12px;
  font-weight: 700;
  letter-spacing: -0.02em;
  flex-shrink: 0;
  border: 1px solid var(--mm-border);
  background: var(--mm-well);
  color: var(--mm-text);
  margin-top: 1px;
}

.mm-avatar.tone-gold {
  background: var(--mm-accent-bg);
  border-color: var(--mm-accent-border);
  color: var(--mm-accent-text);
}

.mm-avatar.tone-teal {
  background: var(--mm-teal-bg);
  border-color: rgba(98, 191, 208, 0.28);
  color: var(--mm-teal);
}

.mm-avatar.tone-warn {
  background: var(--mm-warn-bg);
  border-color: rgba(245, 165, 36, 0.32);
  color: var(--mm-warn);
}

.mm-avatar.tone-danger {
  background: var(--mm-danger-bg);
  border-color: rgba(243, 107, 107, 0.32);
  color: var(--mm-danger);
}

.mm-avatar-dot {
  position: absolute;
  right: -2px;
  bottom: -2px;
  width: 9px;
  height: 9px;
  border-radius: 50%;
  border: 2px solid var(--mm-card);
  background: var(--mm-ok);
}

.mm-avatar-dot.is-off {
  background: var(--mm-text-subtle);
}

.mm-avatar-dot.is-warn {
  background: var(--mm-warn);
}

.mm-avatar-dot.is-danger {
  background: var(--mm-danger);
}

.mm-mod-main {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.mm-mod-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px 7px;
}

.mm-mod-name {
  font-size: 13.5px;
  font-weight: 700;
  letter-spacing: -0.01em;
  color: var(--mm-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 100%;
}

.mm-mod-ver-pill {
  font-family: var(--mm-mono);
  font-size: 11px;
  font-weight: 600;
  padding: 0 6px;
  height: 20px;
  display: inline-flex;
  align-items: center;
  border-radius: 5px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  color: var(--mm-teal);
}

.mm-ver-inline {
  height: 21px;
  width: auto;
  padding: 0 6px;
  font-family: var(--mm-mono);
  font-size: 11px;
  font-weight: 600;
  border-radius: 5px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  color: var(--mm-teal);
  cursor: pointer;
}

.mm-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  font-weight: 600;
  padding: 1px 8px;
  border-radius: 999px;
}

.mm-pill-warn {
  background: var(--mm-warn-bg);
  color: var(--mm-warn);
}

.mm-pill-danger {
  background: var(--mm-danger-bg);
  color: var(--mm-danger);
}

.mm-pill-ok {
  background: var(--mm-ok-bg);
  color: var(--mm-ok);
}

.mm-pill-neutral {
  background: var(--mm-well);
  color: var(--mm-text-muted);
}

.mm-pill-gold {
  background: var(--mm-accent-bg);
  color: var(--mm-accent-text);
}

.mm-mod-desc {
  font-size: 12px;
  color: var(--mm-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mm-mod-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--mm-text-subtle);
}

.mm-mod-id-mini {
  font-family: var(--mm-mono);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

.mm-mod-author {
  flex-shrink: 0;
}

.mm-mono {
  font-family: var(--mm-mono);
}

.mm-switch {
  position: relative;
  display: inline-block;
  width: 40px;
  height: 22px;
  cursor: pointer;
  flex-shrink: 0;
}

.mm-switch input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}

.mm-switch-track {
  position: absolute;
  inset: 0;
  border-radius: 999px;
  background: var(--mm-border-strong);
  box-shadow: inset 0 1px 3px rgba(0, 0, 0, 0.28);
  transition: background 0.18s ease, box-shadow 0.18s ease;
}

.mm-switch-track::before {
  content: '';
  position: absolute;
  width: 16px;
  height: 16px;
  left: 3px;
  top: 3px;
  border-radius: 50%;
  background: #ffffff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.3);
  transition: transform 0.18s cubic-bezier(0.33, 1, 0.68, 1);
}

.mm-switch input:checked + .mm-switch-track {
  background: var(--mm-ok);
  box-shadow: 0 0 10px rgba(52, 195, 123, 0.25);
}

.mm-switch input:checked + .mm-switch-track::before {
  transform: translateX(18px);
}

.mm-switch input:disabled + .mm-switch-track {
  opacity: 0.55;
  cursor: not-allowed;
}

.mm-inspector {
  background: var(--mm-card);
  border: 1px solid var(--mm-border-strong);
  border-radius: 14px;
  padding: 16px;
  box-shadow: var(--mm-shadow-card);
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.mm-inspector-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.mm-inspector-identity {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.mm-inspector-titles {
  min-width: 0;
}

.mm-inspector-title {
  font-size: 14.5px;
  font-weight: 700;
  letter-spacing: -0.01em;
  color: var(--mm-text);
  word-break: break-word;
}

.mm-inspector-sub {
  font-family: var(--mm-mono);
  font-size: 11px;
  color: var(--mm-accent-text);
  margin-top: 2px;
  word-break: break-all;
}

.mm-badge-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.mm-stat-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.mm-stat-tile {
  padding: 8px 10px;
  border-radius: 9px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.mm-stat-k {
  font-size: 11px;
  color: var(--mm-text-subtle);
  font-weight: 600;
}

.mm-stat-v {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--mm-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mm-ver-select-tile {
  width: 100%;
  min-width: 0;
  background: var(--mm-card);
  color: var(--mm-teal);
  border: 1px solid var(--mm-border);
  border-radius: 6px;
  padding: 2px 6px;
  font-family: var(--mm-mono);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.mm-desc-well {
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  font-size: 12.5px;
  color: var(--mm-text-muted);
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 180px;
  overflow-y: auto;
  scrollbar-width: thin;
}

.mm-issue-box {
  padding: 9px 12px;
  border-radius: 9px;
  background: var(--mm-warn-bg);
  border: 1px solid rgba(245, 165, 36, 0.28);
  color: var(--mm-warn);
  font-size: 12px;
  font-weight: 500;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.mm-inspector-actions {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 7px;
}

.mm-confirm-box {
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--mm-danger-bg);
  border: 1px solid rgba(243, 107, 107, 0.28);
  color: var(--mm-danger);
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 12px;
}

.mm-confirm-btns {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 6px;
}

.mm-json-details {
  border-top: 1px solid var(--mm-border);
  padding-top: 10px;
  font-size: 12px;
}

.mm-json-details summary {
  cursor: pointer;
  color: var(--mm-text-muted);
  font-weight: 600;
  user-select: none;
}

.mm-json-details summary:hover {
  color: var(--mm-text);
}

.mm-json-meta {
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: var(--mm-text-muted);
  font-size: 11.5px;
  word-break: break-all;
}

.mm-json-block {
  margin: 8px 0 0;
  padding: 10px 12px;
  border-radius: 9px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  font-family: var(--mm-mono);
  font-size: 11px;
  line-height: 1.45;
  overflow: auto;
  max-height: 220px;
  white-space: pre;
  color: var(--mm-text);
}

.mm-edit-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.mm-field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.mm-field-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--mm-text-muted);
}

.mm-check-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--mm-text);
  cursor: pointer;
}

.mm-empty-card {
  padding: 44px 20px;
  border-radius: 14px;
  background: var(--mm-card);
  border: 1px dashed var(--mm-border-strong);
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.mm-empty-title {
  font-size: 15px;
  font-weight: 700;
  color: var(--mm-text);
}

.mm-footer-bar {
  position: relative;
  z-index: 2;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 22px 10px;
  font-size: 12px;
  color: var(--mm-text-subtle);
  border-top: 1px solid var(--mm-border);
  background: #10131a;
}

.mm-footer-hint {
  flex-shrink: 0;
}

.mm-toast {
  position: fixed;
  right: 22px;
  bottom: 46px;
  background: var(--mm-card);
  border: 1px solid var(--mm-accent-border);
  border-radius: 10px;
  padding: 9px 14px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--mm-text);
  box-shadow: var(--mm-shadow-modal);
  z-index: 70;
}

.mm-overlay {
  position: fixed;
  inset: 0;
  background: rgba(8, 10, 14, 0.68);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  z-index: 50;
}

.mm-overlay-front {
  z-index: 60;
}

.mm-dialog {
  width: min(500px, 100%);
  max-height: min(88vh, 840px);
  overflow-y: auto;
  background: var(--mm-card);
  border: 1px solid var(--mm-border-strong);
  border-radius: 16px;
  padding: 20px 22px;
  box-shadow: var(--mm-shadow-modal);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mm-dialog-wide {
  width: min(600px, 100%);
}

.mm-dialog-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.mm-dialog-head h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  color: var(--mm-text);
}

.mm-dropzone {
  border: 1.5px dashed var(--mm-accent-border);
  border-radius: 12px;
  background: var(--mm-well);
  padding: 20px 16px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.mm-dropzone-title {
  font-size: 14px;
  font-weight: 700;
  color: var(--mm-text);
}

.mm-import-result-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mm-import-result-item {
  border: 1px solid var(--mm-border);
  border-radius: 12px;
  background: var(--mm-well);
  padding: 13px 15px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.mm-import-result-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.mm-import-title-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.mm-import-result-name {
  font-size: 14.5px;
  font-weight: 700;
  color: var(--mm-text);
}

.mm-settings-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}

.mm-settings-list .mm-btn {
  height: 40px;
}

.mm-update-box {
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--mm-accent-bg);
  border: 1px solid var(--mm-accent-border);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.mm-about-markdown {
  padding: 14px 16px;
  border-radius: 12px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  color: var(--mm-text);
  font-size: 13px;
  line-height: 1.65;
  word-break: break-word;
}

.mm-about-markdown :deep(h1),
.mm-about-markdown :deep(h2),
.mm-about-markdown :deep(h3) {
  margin: 0 0 10px;
  color: var(--mm-text);
}

.mm-about-markdown :deep(p) {
  margin: 0 0 10px;
}

.mm-about-markdown :deep(ul) {
  margin: 0 0 10px;
  padding-left: 1.25rem;
}

.mm-about-markdown :deep(a) {
  color: var(--mm-accent-text);
}

.mm-msg {
  padding: 10px 12px;
  border-radius: 9px;
  font-size: 12.5px;
  line-height: 1.45;
}

.mm-msg-err {
  background: var(--mm-danger-bg);
  border: 1px solid rgba(243, 107, 107, 0.35);
  color: var(--mm-danger);
}

.mm-msg-ok {
  background: var(--mm-ok-bg);
  border: 1px solid rgba(52, 195, 123, 0.32);
  color: var(--mm-ok);
}

.mm-muted {
  margin: 0;
  color: var(--mm-text-muted);
  font-size: 12.5px;
  line-height: 1.55;
}

.mm-muted.small {
  font-size: 12px;
}

.mm-row-end {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: wrap;
}

.mm-row-between {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.mm-row-gap {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

code {
  font-family: var(--mm-mono);
  font-size: 0.88em;
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--mm-well);
  border: 1px solid var(--mm-border);
  color: var(--mm-teal);
}
</style>
