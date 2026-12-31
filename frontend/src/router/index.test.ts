import { afterEach, describe, expect, it } from 'vitest'
import router from './index'

describe('route legacy des options', () => {
  afterEach(() => {
    router.replace('/')
  })

  it('redirige /options vers les paramètres', async () => {
    await router.push('/options')

    expect(router.currentRoute.value.fullPath).toBe('/parametres')
  })

  it('redirige l’ancienne adresse du foyer vers Utilisateurs', async () => {
    await router.push('/parametres/foyer')

    expect(router.currentRoute.value.fullPath).toBe('/parametres/utilisateurs')
  })

  it('ouvre la page des automatisations depuis les paramètres', async () => {
    await router.push('/parametres/automatisations')

    expect(router.currentRoute.value.name).toBe('parametres-automatisations')
  })

  it('ouvre GitHub dans son app, anciennes adresses comprises', async () => {
    await router.push('/apps/github')
    expect(router.currentRoute.value.path).toBe('/apps/github/pull-requests')

    await router.push('/github/pull-requests')
    expect(router.currentRoute.value.path).toBe('/apps/github/pull-requests')

    await router.push('/apps/github/journal')
    expect(router.currentRoute.value.name).toBe('app-github-journal')

    await router.push('/parametres/connecteurs/github?github=choose&githubValue=c1')
    expect(router.currentRoute.value.fullPath).toBe(
      '/apps/github/connecteur?github=choose&githubValue=c1',
    )
  })
})
