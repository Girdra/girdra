/**
 * The list and the status a visitor chose on the portal. They are kept in the
 * address, so that a link shows the same filter, and in this browser, so that
 * the next visit opens where the visitor left. The address wins when both exist.
 * The storage of a browser is already bound to the host of the portal.
 */
export interface PortalFilter {
  list: string
  status: string
  /** The shared view of the list, or empty for the plain list. */
  view?: string
}

const STORAGE_KEY = 'girdra-portal-filter'

function fromStorage(): PortalFilter {
  try {
    const value = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}') as Partial<PortalFilter>
    return {
      list: typeof value.list === 'string' ? value.list : '',
      status: typeof value.status === 'string' ? value.status : '',
      view: typeof value.view === 'string' ? value.view : '',
    }
  } catch {
    return { list: '', status: '', view: '' }
  }
}

/** Reads the filter from the address, then from the browser. */
export function readPortalFilter(search: string): PortalFilter {
  const params = new URLSearchParams(search)
  const list = params.get('list')
  if (list) return { list, status: params.get('status') ?? '', view: params.get('view') ?? '' }
  return fromStorage()
}

/** Keeps the filter in the browser and in the address, without adding a history entry. */
export function writePortalFilter(filter: PortalFilter): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(filter))
  } catch {
    // Storage refused: the filter is just not remembered.
  }
  const params = new URLSearchParams(window.location.search)
  params.delete('list')
  params.delete('status')
  params.delete('view')
  if (filter.list) params.set('list', filter.list)
  if (filter.status) params.set('status', filter.status)
  if (filter.view) params.set('view', filter.view)
  const query = params.toString()
  window.history.replaceState(null, '', window.location.pathname + (query ? `?${query}` : ''))
}
