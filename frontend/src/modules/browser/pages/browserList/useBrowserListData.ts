import { useEffect, useRef, useState } from 'react'
import type { BrowserGroupWithCount, BrowserProfile, BrowserProxy } from '../../types'
import { fetchBrowserProfiles, fetchBrowserProxies, fetchGroups } from '../../api'
import { EventsOn } from '../../../../wailsjs/runtime/runtime'

const PROFILE_LIST_FALLBACK_REFRESH_MS = 15_000
const FOCUS_RESYNC_MIN_INTERVAL_MS = 300
const APP_READY_EVENT = 'app:ready'

// Module-level stale-while-revalidate snapshot so navigating back to the
// environment matrix renders cards immediately without a blank loading flash.
let cachedProfiles: BrowserProfile[] | null = null
let cachedProxies: BrowserProxy[] | null = null
let cachedGroups: BrowserGroupWithCount[] | null = null

interface UseBrowserListDataOptions {
  loadCores: () => Promise<void>
}

function extractProfileId(payload: any): string {
  if (typeof payload === 'string') return payload
  return typeof payload?.profileId === 'string' ? payload.profileId : ''
}

export function useBrowserListData({ loadCores }: UseBrowserListDataOptions) {
  const [profiles, setProfiles] = useState<BrowserProfile[]>(() => cachedProfiles ?? [])
  const [loading, setLoading] = useState(() => cachedProfiles === null)
  const [proxies, setProxies] = useState<BrowserProxy[]>(() => cachedProxies ?? [])
  const [groups, setGroups] = useState<BrowserGroupWithCount[]>(() => cachedGroups ?? [])
  const [startingIds, setStartingIds] = useState<Set<string>>(new Set())
  const [stoppingIds, setStoppingIds] = useState<Set<string>>(new Set())
  const profilesRef = useRef<BrowserProfile[]>(cachedProfiles ?? [])
  const silentRefreshInFlightRef = useRef(false)
  const silentRefreshQueuedRef = useRef(false)
  const silentRefreshSyncRuntimeRef = useRef(false)
  const initialLoadInFlightRef = useRef(false)
  const initialLoadQueuedRef = useRef(false)
  const runtimeMutationSeqRef = useRef(0)
  const lastFocusSyncAtRef = useRef(0)

  const updatePendingIds = (
    setter: React.Dispatch<React.SetStateAction<Set<string>>>,
    profileId: string,
    active: boolean
  ) => {
    setter(prev => {
      const next = new Set(prev)
      if (active) {
        next.add(profileId)
      } else {
        next.delete(profileId)
      }
      return next
    })
  }

  const replaceProfilesState = (items: BrowserProfile[]) => {
    cachedProfiles = items
    profilesRef.current = items
    setProfiles(items)
  }

  const updateProfilesState = (updater: (items: BrowserProfile[]) => BrowserProfile[]) => {
    const next = updater(profilesRef.current)
    cachedProfiles = next
    profilesRef.current = next
    setProfiles(next)
  }

  const mergeProfileState = (profile: BrowserProfile | null | undefined) => {
    if (!profile) return
    runtimeMutationSeqRef.current += 1
    updateProfilesState(prev => prev.map(item => (
      item.profileId === profile.profileId ? { ...item, ...profile } : item
    )))
  }

  const applyRuntimeEventPatch = (
    eventType: 'started' | 'updated' | 'stopped' | 'crashed' | 'failed',
    payload: any,
  ) => {
    const profileId = extractProfileId(payload)
    if (!profileId) return
    runtimeMutationSeqRef.current += 1
    updateProfilesState(prev => prev.map(item => {
      if (item.profileId !== profileId) return item
      if (eventType === 'stopped') {
        return {
          ...item,
          runtimeState: 'stopped',
          running: false,
          debugReady: false,
          pid: 0,
          debugPort: 0,
          runtimeWarning: '',
        }
      }
      if (eventType === 'crashed' || eventType === 'failed') {
        const nextState = typeof payload?.runtimeState === 'string' && payload.runtimeState
          ? payload.runtimeState
          : (eventType === 'crashed' ? 'stopped' : 'failed')
        return {
          ...item,
          runtimeState: nextState,
          running: false,
          debugReady: false,
          pid: 0,
          debugPort: 0,
          lastError: typeof payload?.error === 'string' ? payload.error : item.lastError,
        }
      }
      if (payload && typeof payload === 'object') {
        const patch: Partial<BrowserProfile> = {}
        if (typeof payload.runtimeState === 'string') patch.runtimeState = payload.runtimeState
        if (typeof payload.running === 'boolean') patch.running = payload.running
        if (typeof payload.debugReady === 'boolean') patch.debugReady = payload.debugReady
        if (typeof payload.pid === 'number') patch.pid = payload.pid
        if (typeof payload.debugPort === 'number') patch.debugPort = payload.debugPort
        if (typeof payload.runtimeWarning === 'string') patch.runtimeWarning = payload.runtimeWarning
        if (typeof payload.lastError === 'string') patch.lastError = payload.lastError
        return { ...item, ...patch }
      }
      return item
    }))
  }

  const syncProfiles = (items: BrowserProfile[], syncRuntimeState: boolean) => {
    if (syncRuntimeState) {
      const previousById = new Map(profilesRef.current.map(item => [item.profileId, item]))
      const newlyRunning = items.find(item => item.running && !previousById.get(item.profileId)?.running)
      if (newlyRunning) {
        updatePendingIds(setStartingIds, newlyRunning.profileId, false)
        updatePendingIds(setStoppingIds, newlyRunning.profileId, false)
      }
      items.forEach(item => {
        if (!item.running && previousById.get(item.profileId)?.running) {
          updatePendingIds(setStartingIds, item.profileId, false)
          updatePendingIds(setStoppingIds, item.profileId, false)
        }
      })
    }
    replaceProfilesState(items)
  }

  const loadProfiles = async ({ silent = false, syncRuntimeState = false }: { silent?: boolean; syncRuntimeState?: boolean } = {}) => {
    if (silent && silentRefreshInFlightRef.current) {
      silentRefreshQueuedRef.current = true
      silentRefreshSyncRuntimeRef.current = silentRefreshSyncRuntimeRef.current || syncRuntimeState
      return profilesRef.current
    }
    const seqBeforeFetch = runtimeMutationSeqRef.current
    if (!silent) {
      if (profilesRef.current.length === 0) {
        setLoading(true)
      }
    } else {
      silentRefreshInFlightRef.current = true
      silentRefreshQueuedRef.current = false
      silentRefreshSyncRuntimeRef.current = false
    }
    try {
      const items = await fetchBrowserProfiles()
      if (runtimeMutationSeqRef.current !== seqBeforeFetch && profilesRef.current.length > 0) {
        silentRefreshQueuedRef.current = true
        silentRefreshSyncRuntimeRef.current = true
        return profilesRef.current
      }
      syncProfiles(items, syncRuntimeState)
      return items
    } finally {
      if (silent) {
        silentRefreshInFlightRef.current = false
        if (silentRefreshQueuedRef.current) {
          const nextSync = silentRefreshSyncRuntimeRef.current
          silentRefreshQueuedRef.current = false
          silentRefreshSyncRuntimeRef.current = false
          void loadProfiles({ silent: true, syncRuntimeState: nextSync })
        }
      } else {
        setLoading(false)
        if (silentRefreshQueuedRef.current && !silentRefreshInFlightRef.current) {
          const nextSync = silentRefreshSyncRuntimeRef.current
          silentRefreshQueuedRef.current = false
          silentRefreshSyncRuntimeRef.current = false
          void loadProfiles({ silent: true, syncRuntimeState: nextSync })
        }
      }
    }
  }

  const loadGroups = async () => {
    const items = await fetchGroups()
    cachedGroups = items
    setGroups(items)
  }

  const updateProxiesState = (items: BrowserProxy[]) => {
    cachedProxies = items
    setProxies(items)
  }

  useEffect(() => {
    let disposed = false
    let runtimeRetryTimer: number | null = null
    let runtimeSubscriptionFailed = false
    const runtimeUnsubscribers: Array<() => void> = []

    const loadInitialData = () => {
      if (disposed) return
      if (initialLoadInFlightRef.current) {
        initialLoadQueuedRef.current = true
        return
      }

      initialLoadQueuedRef.current = false
      initialLoadInFlightRef.current = true
      const hasWarmCache = profilesRef.current.length > 0
      void Promise.allSettled([
        loadProfiles({ silent: hasWarmCache, syncRuntimeState: hasWarmCache }),
        loadGroups(),
        fetchBrowserProxies().then(items => {
          cachedProxies = items
          setProxies(items)
        }),
        loadCores(),
      ]).finally(() => {
        initialLoadInFlightRef.current = false
        if (!disposed && initialLoadQueuedRef.current) {
          initialLoadQueuedRef.current = false
          loadInitialData()
        }
      })
    }

    const clearPending = (payload: any) => {
      const profileId = extractProfileId(payload)
      if (profileId) {
        updatePendingIds(setStartingIds, profileId, false)
        updatePendingIds(setStoppingIds, profileId, false)
      }
    }

    const subscribeRuntimeEvents = () => {
      if (disposed) return
      const subscriptions: Array<() => void> = []
      try {
        const subscribe = (eventName: string, handler: (...data: any[]) => void) => {
          const unsubscribe = EventsOn(eventName, handler)
          if (typeof unsubscribe !== 'function') {
            throw new Error('runtime event subscription unavailable')
          }
          subscriptions.push(unsubscribe)
        }

        subscribe('browser:instance:started', (payload: any) => {
          clearPending(payload)
          applyRuntimeEventPatch('started', payload)
          void loadProfiles({ silent: true, syncRuntimeState: true })
        })
        subscribe('browser:instance:updated', (payload: any) => {
          clearPending(payload)
          applyRuntimeEventPatch('updated', payload)
          void loadProfiles({ silent: true, syncRuntimeState: true })
        })
        subscribe('browser:instance:stopped', (payload: any) => {
          clearPending(payload)
          applyRuntimeEventPatch('stopped', payload)
          void loadProfiles({ silent: true, syncRuntimeState: true })
        })
        subscribe('browser:instance:crashed', (payload: any) => {
          clearPending(payload)
          applyRuntimeEventPatch('crashed', payload)
          void loadProfiles({ silent: true, syncRuntimeState: true })
        })
        subscribe('browser:instance:failed', (payload: any) => {
          clearPending(payload)
          applyRuntimeEventPatch('failed', payload)
          void loadProfiles({ silent: true, syncRuntimeState: true })
        })
        subscribe(APP_READY_EVENT, () => {
          loadInitialData()
        })

        runtimeUnsubscribers.push(...subscriptions)
        if (runtimeSubscriptionFailed) {
          runtimeSubscriptionFailed = false
          loadInitialData()
        }
      } catch {
        subscriptions.forEach(unsubscribe => unsubscribe())
        runtimeSubscriptionFailed = true
        if (runtimeRetryTimer === null) {
          runtimeRetryTimer = window.setTimeout(() => {
            runtimeRetryTimer = null
            subscribeRuntimeEvents()
          }, 250)
        }
      }
    }

    subscribeRuntimeEvents()
    loadInitialData()

    const handleWindowReturn = () => {
      if (disposed || document.visibilityState !== 'visible') return
      const now = Date.now()
      if (now - lastFocusSyncAtRef.current < FOCUS_RESYNC_MIN_INTERVAL_MS) return
      lastFocusSyncAtRef.current = now
      void loadProfiles({ silent: true, syncRuntimeState: true })
    }

    window.addEventListener('focus', handleWindowReturn)
    document.addEventListener('visibilitychange', handleWindowReturn)

    const timer = window.setInterval(() => {
      if (document.visibilityState !== 'visible') return
      void loadProfiles({ silent: true, syncRuntimeState: true })
    }, PROFILE_LIST_FALLBACK_REFRESH_MS)

    return () => {
      disposed = true
      window.clearInterval(timer)
      window.removeEventListener('focus', handleWindowReturn)
      document.removeEventListener('visibilitychange', handleWindowReturn)
      if (runtimeRetryTimer !== null) {
        window.clearTimeout(runtimeRetryTimer)
      }
      runtimeUnsubscribers.forEach(unsubscribe => unsubscribe())
    }
  }, [])

  return {
    profiles,
    loading,
    proxies,
    groups,
    startingIds,
    stoppingIds,
    setStartingIds,
    setStoppingIds,
    updatePendingIds,
    updateProfilesState,
    mergeProfileState,
    updateProxiesState,
    loadProfiles,
  }
}
