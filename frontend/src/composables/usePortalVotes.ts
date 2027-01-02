import { ref } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { api } from '@/lib/api'

/**
 * The votes that visitors gave on the portal, by item id. They are counted on the server and only
 * read here, by the team that can manage the portal: a view sorts or filters by them, and nothing
 * edits them. Nothing is requested until a view asks.
 */
const votes = ref<Record<string, number>>({})
let loading: Promise<void> | undefined

export function usePortalVotes() {
  const { isAdmin } = useAuth()

  async function load(force = false) {
    if (!isAdmin.value) return
    if (!loading || force) {
      loading = api
        .portalVoteTotals()
        .then((totals) => {
          votes.value = totals.votes
        })
        .catch(() => {
          votes.value = {}
        })
    }
    await loading
  }

  return { votes, load }
}

/** Forgets what was read, for the tests and for a change of session. */
export function resetPortalVotes() {
  votes.value = {}
  loading = undefined
}
