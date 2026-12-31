import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { initials } from '@/lib/people'
import { statusKind } from '@/lib/statusKind'
import { toneOf } from '@/lib/tones'
import EmptyState from '@/components/ui/EmptyState.vue'
import AvatarStack from './AvatarStack.vue'
import CountBadge from './CountBadge.vue'
import InlineAlert from './InlineAlert.vue'
import PriorityFlag from './PriorityFlag.vue'
import PropertyRow from './PropertyRow.vue'
import SkeletonRow from './SkeletonRow.vue'
import StatusIcon from './StatusIcon.vue'
import TypeChip from './TypeChip.vue'

describe('TypeChip', () => {
  it('reste lisible pour un lecteur d’écran en mode compact', () => {
    const wrapper = mount(TypeChip, { props: { name: 'Tâche', compact: true } })
    expect(wrapper.get('.sr-only').text()).toBe('Tâche')
  })
})

describe('StatusIcon', () => {
  const kinds = ['todo', 'doing', 'review', 'done', 'blocked', 'later'] as const

  it('dessine une forme différente pour chaque statut', () => {
    const shapes = kinds.map((kind) => {
      const svg = mount(StatusIcon, { props: { kind } }).get('svg')
      return svg.element.innerHTML
    })
    expect(new Set(shapes).size).toBe(kinds.length)
  })

  it('porte un nom accessible, sauf quand il est décoratif', () => {
    expect(
      mount(StatusIcon, { props: { kind: 'blocked' } })
        .get('svg')
        .attributes('aria-label'),
    ).toBe('Bloqué')
    const decorative = mount(StatusIcon, { props: { kind: 'blocked', decorative: true } }).get(
      'svg',
    )
    expect(decorative.attributes('aria-label')).toBeUndefined()
    expect(decorative.attributes('aria-hidden')).toBe('true')
  })
})

describe('statusKind', () => {
  it('suit le groupe du statut', () => {
    expect(statusKind('done')).toBe('done')
    expect(statusKind('closed')).toBe('later')
  })

  it('affine les statuts actifs par leur nom', () => {
    expect(statusKind('active', 'À faire')).toBe('todo')
    expect(statusKind('active', 'En cours')).toBe('doing')
    expect(statusKind('active', 'En revue')).toBe('review')
    expect(statusKind('active', 'Bloqué par le syndic')).toBe('blocked')
    expect(statusKind('active', 'Plus tard')).toBe('later')
    expect(statusKind('unknown')).toBe('todo')
  })
})

describe('toneOf', () => {
  it('reconnaît les teintes et les anciens noms de palette', () => {
    expect(toneOf('green')).toBe('green')
    expect(toneOf('gray')).toBe('slate')
    expect(toneOf('yellow')).toBe('amber')
    expect(toneOf('purple')).toBe('brand')
    expect(toneOf('#ff0000')).toBeUndefined()
    expect(toneOf()).toBeUndefined()
  })
})

describe('PriorityFlag', () => {
  it('écrit le niveau en toutes lettres', () => {
    const urgent = mount(PriorityFlag, { props: { level: 'urgent' } })
    expect(urgent.text()).toBe('Urgente')
    const low = mount(PriorityFlag, { props: { level: 'low' } })
    expect(low.text()).toBe('Basse')
  })

  it('garde un nom accessible en mode compact', () => {
    const wrapper = mount(PriorityFlag, { props: { level: 'high', compact: true } })
    expect(wrapper.get('.sr-only').text()).toBe('Priorité haute')
  })
})

describe('AvatarStack', () => {
  it('limite les avatars et compte les autres', () => {
    const people = [
      'Ada Lovelace',
      'Alan Turing',
      'Grace Hopper',
      'Linus Torvalds',
      'Margaret H',
    ].map((name) => ({ name }))
    const wrapper = mount(AvatarStack, { props: { people, max: 3 } })
    expect(wrapper.text()).toContain('+2')
    expect(wrapper.attributes('aria-label')).toBe(people.map((p) => p.name).join(', '))
  })

  it('ne rend rien sans personne', () => {
    expect(mount(AvatarStack, { props: { people: [] } }).html()).toBe('<!--v-if-->')
  })

  it('calcule les initiales', () => {
    expect(initials('Ada Lovelace')).toBe('AL')
    expect(initials('  grace ')).toBe('G')
    expect(initials('')).toBe('?')
  })
})

describe('CountBadge', () => {
  it('plafonne l’affichage et masque zéro par défaut', () => {
    expect(mount(CountBadge, { props: { count: 250 } }).text()).toBe('99+')
    expect(mount(CountBadge, { props: { count: 7 } }).text()).toBe('7')
    expect(mount(CountBadge, { props: { count: 0 } }).html()).toBe('<!--v-if-->')
    expect(mount(CountBadge, { props: { count: 0, showZero: true } }).text()).toBe('0')
  })
})

describe('InlineAlert', () => {
  it.each([
    ['info', 'status'],
    ['success', 'status'],
    ['warning', 'status'],
    ['error', 'alert'],
    ['conflict', 'alert'],
  ] as const)('annonce la variante %s avec le rôle %s', (variant, role) => {
    const wrapper = mount(InlineAlert, {
      props: { variant, title: 'Titre' },
      slots: { default: 'Texte' },
    })
    expect(wrapper.attributes('role')).toBe(role)
    expect(wrapper.text()).toContain('Titre')
  })

  it('propose une action et se ferme', async () => {
    const wrapper = mount(InlineAlert, {
      props: { variant: 'conflict', dismissible: true },
      slots: { default: 'Modifié ailleurs', action: '<button>Recharger</button>' },
    })
    expect(wrapper.text()).toContain('Recharger')
    await wrapper.get('button[aria-label="Fermer le message"]').trigger('click')
    expect(wrapper.emitted('dismiss')).toHaveLength(1)
  })
})

describe('EmptyState', () => {
  it('annonce l’erreur, pas les autres cas', () => {
    expect(
      mount(EmptyState, { props: { kind: 'error', title: 'T', description: 'D' } }).attributes(
        'role',
      ),
    ).toBe('alert')
    expect(
      mount(EmptyState, { props: { title: 'T', description: 'D' } }).attributes('role'),
    ).toBeUndefined()
  })
})

describe('SkeletonRow', () => {
  it('annonce le chargement et masque les formes', () => {
    const wrapper = mount(SkeletonRow, { props: { count: 3 } })
    expect(wrapper.attributes('aria-busy')).toBe('true')
    expect(wrapper.text()).toContain('Chargement…')
    expect(wrapper.findAll('[aria-hidden="true"]')).toHaveLength(3)
  })
})

describe('PropertyRow', () => {
  it('affiche la valeur, ou le texte de remplacement quand elle est vide', () => {
    const filled = mount(PropertyRow, {
      props: { label: 'Échéance' },
      slots: { default: '12 mars' },
    })
    expect(filled.text()).toContain('12 mars')
    const empty = mount(PropertyRow, {
      props: { label: 'Échéance', empty: true, placeholder: 'Aucune' },
    })
    expect(empty.text()).toContain('Aucune')
  })

  it('passe en édition au clic et revient avec Échap', async () => {
    const wrapper = mount(PropertyRow, {
      props: { label: 'Titre' },
      slots: { default: 'Avant', editor: '<input aria-label="Titre" value="Avant" />' },
    })
    await wrapper.get('button[aria-label="Modifier Titre"]').trigger('click')
    expect(wrapper.find('input').exists()).toBe(true)
    await wrapper.get('input').trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('input').exists()).toBe(false)
    expect(wrapper.emitted('cancel')).toHaveLength(1)
  })

  it('n’est pas modifiable en lecture seule', async () => {
    const wrapper = mount(PropertyRow, {
      props: { label: 'Titre', readonly: true },
      slots: { default: 'Valeur' },
    })
    expect(wrapper.find('button').exists()).toBe(false)
    await wrapper.get('div div div').trigger('click')
    expect(wrapper.emitted('update:editing')).toBeUndefined()
  })

  it('signale l’erreur de façon textuelle et accessible', () => {
    const wrapper = mount(PropertyRow, {
      props: { label: 'Montant', error: 'Montant invalide' },
      slots: { default: 'abc' },
    })
    expect(wrapper.get('[role="alert"]').text()).toBe('Montant invalide')
    const button = wrapper.get('button')
    expect(button.attributes('aria-invalid')).toBe('true')
    expect(button.attributes('aria-describedby')).toBe(
      wrapper.get('[role="alert"]').attributes('id'),
    )
  })
})

vi.mock('vue-sonner', () => ({
  toast: {
    loading: vi.fn(() => 'id-1'),
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

describe('useToast', () => {
  it('suit un enregistrement réussi puis en échec', async () => {
    const { toast } = await import('vue-sonner')
    const { useToast } = await import('@/composables/useToast')
    const { trackSave } = useToast()

    await expect(trackSave(Promise.resolve(42))).resolves.toBe(42)
    expect(toast.loading).toHaveBeenCalledWith('Enregistrement…')
    expect(toast.success).toHaveBeenCalledWith('Enregistré', { id: 'id-1' })

    await expect(
      trackSave(Promise.reject(new Error('non')), { error: 'Raté' }),
    ).resolves.toBeUndefined()
    expect(toast.error).toHaveBeenCalledWith('Raté', { id: 'id-1', duration: 8000 })
  })
})
