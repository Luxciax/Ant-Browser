import type { DirectImportForm, ImportCandidate } from './helpers.types'

function normalizeDirectProxyConfig(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return ''
  if (/^socket:\/\//i.test(trimmed)) {
    return trimmed.replace(/^socket:\/\//i, 'socks5://')
  }
  if (/^socks5h:\/\//i.test(trimmed)) {
    return trimmed.replace(/^socks5h:\/\//i, 'socks5://')
  }
  if (/^socks:\/\//i.test(trimmed)) {
    return trimmed.replace(/^socks:\/\//i, 'socks5://')
  }
  return trimmed
}

function resolveDirectProxyName(
  rawName: string,
  scheme: string,
  server: string,
  port: number,
  index: number,
  prefix: string,
): string {
  const name = rawName.trim()
  const fallbackName = server
    ? `${scheme.toUpperCase()}-${server}${port > 0 ? `:${port}` : ''}`
    : `导入代理 ${index + 1}`
  const finalName = name || fallbackName
  return prefix ? `${prefix}-${finalName}` : finalName
}

function formatDirectProxyHost(raw: string): string {
  const host = raw.trim()
  if (!host) return ''
  if (host.startsWith('[') && host.endsWith(']')) {
    return host
  }
  return host.includes(':') ? `[${host}]` : host
}

function normalizeDirectProtocol(raw: unknown): DirectImportForm['protocol'] {
  const protocol = String(raw || '').trim().toLowerCase()
  if (protocol === 'http' || protocol === 'https' || protocol === 'socks5') {
    return protocol
  }
  if (protocol === 'socks' || protocol === 'socket') {
    return 'socks5'
  }
  throw new Error('protocol 仅支持 http / https / socks5')
}

function parsePortNumber(rawPort: string): number | null {
  if (!/^\d+$/.test(rawPort)) return null
  const port = Number(rawPort)
  if (!Number.isInteger(port) || port < 1 || port > 65535) return null
  return port
}

function splitHostAndRest(raw: string): { host: string; rest: string } | null {
  const text = raw.trim()
  if (!text) return null
  if (text.startsWith('[')) {
    const end = text.indexOf(']')
    if (end <= 1) return null
    const host = text.slice(1, end).trim()
    const after = text.slice(end + 1)
    if (!after.startsWith(':')) return null
    return { host, rest: after.slice(1) }
  }
  const idx = text.indexOf(':')
  if (idx <= 0) return null
  return { host: text.slice(0, idx).trim(), rest: text.slice(idx + 1) }
}

function parseColonDelimitedDirectProxy(
  rawBody: string,
  protocol: DirectImportForm['protocol'],
  remarkName: string,
): DirectImportForm | null {
  const split = splitHostAndRest(rawBody)
  if (!split || !split.host || /\s/.test(split.host)) return null

  const firstColon = split.rest.indexOf(':')
  if (firstColon < 0) {
    const port = parsePortNumber(split.rest.trim())
    if (!port) return null
    return {
      proxyName: remarkName,
      protocol,
      server: split.host,
      port: String(port),
      username: '',
      password: '',
    }
  }

  const portStr = split.rest.slice(0, firstColon).trim()
  const port = parsePortNumber(portStr)
  if (!port) return null

  const credRest = split.rest.slice(firstColon + 1)
  const credColon = credRest.indexOf(':')
  if (credColon < 0) {
    const username = credRest.trim()
    if (!username) return null
    return {
      proxyName: remarkName,
      protocol,
      server: split.host,
      port: String(port),
      username,
      password: '',
    }
  }

  const username = credRest.slice(0, credColon).trim()
  const password = credRest.slice(credColon + 1)
  if (!username) return null

  return {
    proxyName: remarkName,
    protocol,
    server: split.host,
    port: String(port),
    username,
    password,
  }
}

export function parseDirectProxyURL(
  raw: string,
  defaultProtocol: DirectImportForm['protocol'] = 'socks5',
): DirectImportForm {
  const normalized = normalizeDirectProxyConfig(raw)
  if (!normalized) {
    throw new Error('请输入标准代理地址')
  }

  const safeDecode = (value: string): string => {
    try {
      return decodeURIComponent(value)
    } catch {
      return value
    }
  }
  const defaultPortFor = (proto: DirectImportForm['protocol']): number | null => {
    if (proto === 'http') return 80
    if (proto === 'https') return 443
    return null
  }

  let remarkName = ''
  let working = normalized
  // 仅在主机/端口段之后切分 #remark，避免破坏密码中的 #
  const atIdx = working.lastIndexOf('@')
  const schemeSepIdx = working.indexOf('://')
  const searchStart = atIdx >= 0 ? atIdx + 1 : (schemeSepIdx >= 0 ? schemeSepIdx + 3 : 0)
  const hashIdx = working.indexOf('#', searchStart)
  if (hashIdx >= 0) {
    const rawHash = working.slice(hashIdx + 1).trim()
    if (rawHash) {
      remarkName = safeDecode(rawHash)
    }
    working = working.slice(0, hashIdx).trim()
  }

  const schemeMatch = working.match(/^([a-zA-Z][a-zA-Z0-9+.-]*):\/\/(.*)$/)
  if (schemeMatch) {
    const protocol = normalizeDirectProtocol(schemeMatch[1])
    const body = schemeMatch[2].replace(/\/+$/, '')

    // 支持 scheme://host:port:user:pass 写法（无 @ 时）
    if (!body.includes('@')) {
      const colonParsed = parseColonDelimitedDirectProxy(body, protocol, remarkName)
      if (colonParsed) {
        return colonParsed
      }
    }

    let parsedURL: URL
    try {
      parsedURL = new URL(`${protocol}://${body}`)
    } catch {
      throw new Error('单行代理文本格式无效')
    }

    const server = parsedURL.hostname.replace(/^\[(.*)\]$/, '$1').trim()
    if (!server) {
      throw new Error('代理地址缺少主机名')
    }

    const port = parsedURL.port ? Number(parsedURL.port) : (defaultPortFor(protocol) ?? NaN)
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      throw new Error('代理地址缺少有效端口')
    }

    return {
      proxyName: remarkName,
      protocol,
      server,
      port: String(port),
      username: parsedURL.username ? safeDecode(parsedURL.username) : '',
      password: parsedURL.password ? safeDecode(parsedURL.password) : '',
    }
  }

  // 无协议头：支持 user:pass@host:port
  if (working.includes('@')) {
    let parsedURL: URL
    try {
      parsedURL = new URL(`${defaultProtocol}://${working}`)
    } catch {
      throw new Error('单行代理文本格式无效')
    }
    const server = parsedURL.hostname.replace(/^\[(.*)\]$/, '$1').trim()
    const port = parsedURL.port ? Number(parsedURL.port) : (defaultPortFor(defaultProtocol) ?? NaN)
    if (!server || !Number.isInteger(port) || port < 1 || port > 65535) {
      throw new Error('代理地址缺少有效主机名或端口')
    }
    return {
      proxyName: remarkName,
      protocol: defaultProtocol,
      server,
      port: String(port),
      username: parsedURL.username ? safeDecode(parsedURL.username) : '',
      password: parsedURL.password ? safeDecode(parsedURL.password) : '',
    }
  }

  // 无协议头：支持 host:port:user:pass 或 host:port
  const colonParsed = parseColonDelimitedDirectProxy(working, defaultProtocol, remarkName)
  if (colonParsed) {
    return colonParsed
  }

  throw new Error('无法识别该代理格式，支持 http(s)/socks5://URL、host:port:user:pass、user:pass@host:port 或 host:port')
}

export function tryParseDirectProxyLine(
  raw: string,
  defaultProtocol: DirectImportForm['protocol'] = 'socks5',
): DirectImportForm | null {
  try {
    return parseDirectProxyURL(raw, defaultProtocol)
  } catch {
    return null
  }
}

export function toDirectImportForm(proxyName: string, proxyConfig: string): DirectImportForm | null {
  try {
    const form = parseDirectProxyURL(proxyConfig)
    return {
      ...form,
      proxyName,
    }
  } catch {
    return null
  }
}

export function buildDirectImportCandidate(form: DirectImportForm): ImportCandidate {
  const serverInput = form.server.trim()
  if (!serverInput) {
    throw new Error('请输入代理地址')
  }
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(serverInput)) {
    throw new Error('代理地址只需要填写主机名或 IP，不需要协议头')
  }

  const portInput = form.port.trim()
  if (!portInput) {
    throw new Error('请输入代理端口')
  }
  if (!/^\d+$/.test(portInput)) {
    throw new Error('代理端口必须为数字')
  }

  const port = Number(portInput)
  if (port < 1 || port > 65535) {
    throw new Error('代理端口必须在 1-65535 之间')
  }

  const username = form.username.trim()
  const password = form.password
  if (password && !username) {
    throw new Error('填写密码时请同时填写账号')
  }

  const auth = username
    ? `${encodeURIComponent(username)}${password ? `:${encodeURIComponent(password)}` : ''}@`
    : ''
  const rawConfig = `${form.protocol}://${auth}${formatDirectProxyHost(serverInput)}:${port}`

  let parsedURL: URL
  try {
    parsedURL = new URL(rawConfig)
  } catch {
    throw new Error('请输入有效的代理地址')
  }

  if (!parsedURL.hostname) {
    throw new Error('请输入有效的代理地址')
  }

  const normalizedServer = parsedURL.hostname.replace(/^\[(.*)\]$/, '$1')
  const normalizedConfig = normalizeDirectProxyConfig(
    `${form.protocol}://${auth}${formatDirectProxyHost(normalizedServer)}:${port}`,
  ).replace(/\/$/, '')

  return {
    proxyName: resolveDirectProxyName(form.proxyName, form.protocol, normalizedServer, port, 0, ''),
    proxyConfig: normalizedConfig,
  }
}

interface ParsedDirectImportItem {
  form: DirectImportForm
  groupName: string
}

function parseDirectImportObject(
  payload: Record<string, unknown>,
  fallbackGroupName: string,
  defaultProtocol: DirectImportForm['protocol'],
): ParsedDirectImportItem {
  const proxyName = String(payload.name ?? payload.proxyName ?? '').trim()
  const groupName = String(payload.group ?? payload.groupName ?? fallbackGroupName).trim()
  const proxyURL = String(payload.url ?? payload.proxyUrl ?? payload.proxy ?? payload.proxyConfig ?? '').trim()
  if (proxyURL) {
    const parsedForm = parseDirectProxyURL(proxyURL, defaultProtocol)
    return {
      form: {
        ...parsedForm,
        proxyName: proxyName || parsedForm.proxyName,
      },
      groupName,
    }
  }

  const rawProtocol = payload.protocol ?? payload.scheme
  const protocol = rawProtocol ? normalizeDirectProtocol(rawProtocol) : defaultProtocol
  const server = String(payload.server ?? payload.host ?? '').trim()
  if (!server) {
    throw new Error('JSON 缺少 server')
  }

  const portValue = Number(payload.port)
  if (!Number.isInteger(portValue) || portValue < 1 || portValue > 65535) {
    throw new Error('JSON 缺少有效 port')
  }

  const username = String(payload.username ?? payload.user ?? '').trim()
  const password = payload.password === undefined || payload.password === null ? '' : String(payload.password)
  if (password && !username) {
    throw new Error('填写 password 时请同时填写 username')
  }

  return {
    form: {
      proxyName,
      protocol,
      server,
      port: String(portValue),
      username,
      password,
    },
    groupName,
  }
}

function parseDirectImportItems(
  raw: string,
  defaultProtocol: DirectImportForm['protocol'] = 'socks5',
): { items: ParsedDirectImportItem[]; defaultGroupName: string } {
  const text = raw.trim()
  if (!text) {
    throw new Error('请输入 HTTP / SOCKS5 文本')
  }

  if (text.startsWith('{') || text.startsWith('[')) {
    let payload: unknown
    try {
      payload = JSON.parse(text)
    } catch {
      throw new Error('JSON 格式无效')
    }

    let defaultGroupName = ''
    let sources: unknown[] = []
    if (Array.isArray(payload)) {
      sources = payload
    } else if (payload && typeof payload === 'object') {
      const record = payload as Record<string, unknown>
      defaultGroupName = String(record.group ?? record.groupName ?? '').trim()
      if (Array.isArray(record.proxies)) {
        sources = record.proxies
      } else if (Array.isArray(record.items)) {
        sources = record.items
      } else if (Array.isArray(record.list)) {
        sources = record.list
      } else {
        sources = [record]
      }
    } else {
      throw new Error('JSON 根节点必须是对象或数组')
    }

    const items = sources.map((item, index) => {
      if (typeof item === 'string') {
        return {
          form: parseDirectProxyURL(item, defaultProtocol),
          groupName: defaultGroupName,
        }
      }
      if (!item || typeof item !== 'object' || Array.isArray(item)) {
        throw new Error(`第 ${index + 1} 项格式无效`)
      }
      return parseDirectImportObject(item as Record<string, unknown>, defaultGroupName, defaultProtocol)
    })

    if (items.length === 0) {
      throw new Error('JSON 未解析到可导入代理')
    }
    return { items, defaultGroupName }
  }

  const lines = text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#') && !line.startsWith('//'))
  if (lines.length === 0) {
    throw new Error('请输入标准代理地址')
  }

  return {
    items: lines.map((line) => ({
      form: parseDirectProxyURL(line, defaultProtocol),
      groupName: '',
    })),
    defaultGroupName: '',
  }
}

export function parseDirectImportText(
  raw: string,
  defaultProtocol: DirectImportForm['protocol'] = 'socks5',
): { form: DirectImportForm; groupName: string } {
  const { items } = parseDirectImportItems(raw, defaultProtocol)
  if (items.length !== 1) {
    throw new Error('检测到多条代理，请直接点击解析进行批量导入')
  }
  return items[0]
}

export function buildDirectImportCandidatesFromText(
  raw: string,
  defaultProtocol: DirectImportForm['protocol'] = 'socks5',
  prefix = '',
): { candidates: ImportCandidate[]; defaultGroupName: string } {
  const { items, defaultGroupName } = parseDirectImportItems(raw, defaultProtocol)
  return {
    candidates: items.map((item) => {
      const candidate = buildDirectImportCandidate(item.form)
      return {
        ...candidate,
        proxyName: prefix ? `${prefix}-${candidate.proxyName}` : candidate.proxyName,
        groupName: item.groupName,
      }
    }),
    defaultGroupName,
  }
}
