import { afterEach, describe, expect, it } from 'vitest'
import router from './index'

describe('application addresses', () => {
  afterEach(async () => {
    await router.replace('/')
  })

  it.each([
    ['/connexion', '/login'],
    ['/mot-de-passe', '/set-password'],
    ['/listes', '/lists'],
    ['/espaces/maison', '/spaces/maison'],
    ['/espaces/maison/achats/courses', '/spaces/maison/achats/courses'],
    ['/archives', '/archive'],
    ['/tableaux-de-bord', '/dashboards'],
    ['/options', '/settings'],
    ['/parametres', '/settings'],
    ['/parametres/compte', '/settings/account'],
    ['/parametres/automatisations', '/settings/automations'],
    ['/parametres/connecteurs', '/settings/connectors'],
    ['/parametres/connecteurs/github', '/apps/github/connector'],
    ['/parametres/types', '/settings/types'],
    ['/parametres/foyer', '/settings/members'],
    ['/parametres/utilisateurs', '/settings/members'],
    ['/parametres/applications', '/settings/applications'],
    ['/parametres/modeles', '/settings/templates'],
    ['/apps/github/connecteur', '/apps/github/connector'],
    ['/apps/github/journal', '/apps/github/log'],
    ['/apps/calendrier', '/apps/calendar'],
    ['/hs/12', '/items/HS-12'],
    ['/hs/TASK-7', '/items/TASK-7'],
    ['/github/pull-requests', '/apps/github/pull-requests'],
  ])('redirects the former address %s and keeps its query and hash', (former, current) => {
    // `resolve` does not follow redirects: the navigation does.
    return router.push(`${former}?item=HS-12&view=board#comments`).then(() => {
      expect(router.currentRoute.value.fullPath).toBe(`${current}?item=HS-12&view=board#comments`)
    })
  })

  it('keeps the token of a password link sent with the former address', async () => {
    await router.push('/mot-de-passe#secret-token')

    expect(router.currentRoute.value.fullPath).toBe('/set-password#secret-token')
    expect(router.currentRoute.value.meta.public).toBe(true)
  })

  it('finishes a GitHub authorization started with the former address', async () => {
    await router.push('/parametres/connecteurs?github=choose&githubValue=c1')

    expect(router.currentRoute.value.fullPath).toBe(
      '/apps/github/connector?github=choose&githubValue=c1',
    )
  })

  it('opens GitHub in its app', async () => {
    await router.push('/apps/github')
    expect(router.currentRoute.value.path).toBe('/apps/github/pull-requests')
  })

  it('goes home for an unknown address', async () => {
    await router.push('/unknown/page')
    expect(router.currentRoute.value.fullPath).toBe('/')
  })
})
