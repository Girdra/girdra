import { ref, watch, type Ref } from 'vue'
import type { LocationQueryRaw, RouteLocationNormalizedLoaded, Router } from 'vue-router'
import type { useListViews } from '@/composables/useListViews'
import { locateList } from '@/composables/useListLocation'
import { viewParam } from '@/lib/locations'
import { t } from '@/i18n'

/** Actions of the view bar: new view, save under another name, link, address. */
export function useListViewBar(deps: {
  views: ReturnType<typeof useListViews>
  route: RouteLocationNormalizedLoaded
  router: Router
  selectedListId: Ref<string>
}) {
  const { views, route, router, selectedListId } = deps
  const { activeId: activeViewId, notice: viewNotice } = views
  const addViewOpen = ref(false)
  const saveAsNewOpen = ref(false)
  const locate = (query: LocationQueryRaw) => locateList(selectedListId.value, query)
  async function createViewFromBar(
    name: string,
    kind: Parameters<typeof views.createView>[1],
    pinned: boolean,
  ) {
    await views.createView(name, kind, pinned)
    addViewOpen.value = false
  }
  async function saveAsNewView(name: string) {
    await views.saveAsNew(name)
    saveAsNewOpen.value = false
  }
  async function copyViewLink(id: string) {
    const link = new URL(
      router.resolve(locate({ view: id })).href,
      window.location.origin,
    ).toString()
    try {
      await navigator.clipboard.writeText(link)
      viewNotice.value = t('common.linkCopied')
    } catch {
      viewNotice.value = link
    }
  }
  watch(
    activeViewId,
    (id) => {
      if (!id || String(route.query.view ?? '') === viewParam(id, selectedListId.value)) return
      void router.replace(locate({ ...route.query, view: id }))
    },
    { immediate: true },
  )

  return { addViewOpen, saveAsNewOpen, createViewFromBar, saveAsNewView, copyViewLink }
}
