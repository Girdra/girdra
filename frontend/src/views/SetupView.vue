<script setup lang="ts">
import { computed, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import PublicPageLayout from '@/components/layout/PublicPageLayout.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { ApiError, api } from '@/lib/api'
import { MIN_PASSWORD_LENGTH, rememberSignInMethod } from '@/lib/signIn'

/** First screen of an empty instance. The code from the API log proves access to the server. */
const TEXT = {
  title: 'Set up Girdra',
  description: 'Create the owner account of this new instance.',
  code: 'Setup code',
  codeHelp: 'Girdra wrote it in the log of the API container when it started:',
  codeCommand: 'docker logs <api container>',
  email: 'E-mail address',
  password: 'Password',
  passwordHelp: `At least ${MIN_PASSWORD_LENGTH} characters.`,
  confirmation: 'Confirm the password',
  address: 'Public address',
  addressHelp: 'The address people open to use Girdra. Sign-in only works there.',
  sampleData: 'Add example items',
  sampleDataHelp: 'Useful to discover Girdra. You can remove them later in the settings.',
  submit: 'Create the owner account',
  submitting: 'Setting up…',
  done: 'Girdra is ready. Sign in with the account you just created.',
  signIn: 'Go to sign-in',
  otherAddress: (address: string) =>
    `You are using Girdra at ${address}. After the setup, you will only be able to sign in at the address above.`,
  errors: {
    code: 'Enter the setup code from the API log.',
    email: 'Enter a valid e-mail address.',
    passwordLength: `The password must have at least ${MIN_PASSWORD_LENGTH} characters.`,
    passwordMatch: 'The two passwords are different.',
    address: 'Enter a full address, such as https://girdra.example.com.',
    wrongCode: 'This code is not the one in the API log. It changes each time the API starts.',
    closed: 'Girdra is already set up. Reload the page to sign in.',
    tooMany: 'Too many attempts. Wait 15 minutes, or restart the API and use its new code.',
    unavailable: 'Girdra cannot be reached or cannot save the setup. Try again in a moment.',
  },
}

const currentOrigin = window.location.origin
const code = ref('')
const email = ref('')
const password = ref('')
const confirmation = ref('')
const address = ref(currentOrigin)
const sampleData = ref(false)
const error = ref('')
const busy = ref(false)
const signInAddress = ref('')

/** Origin as browsers send it, or an empty string for anything but a plain web address. */
const publicAddress = computed(() => {
  try {
    const url = new URL(address.value.trim())
    const plain = !url.username && !url.password && url.pathname === '/' && !url.search && !url.hash
    return plain && /^https?:$/.test(url.protocol) ? url.origin : ''
  } catch {
    return ''
  }
})
const movesAway = computed(
  () => publicAddress.value !== '' && publicAddress.value !== currentOrigin,
)

function problem(): string {
  if (!code.value.trim()) return TEXT.errors.code
  if (!/^[^\s@]+@[^\s@]+$/.test(email.value.trim())) return TEXT.errors.email
  if ([...password.value].length < MIN_PASSWORD_LENGTH) return TEXT.errors.passwordLength
  if (password.value !== confirmation.value) return TEXT.errors.passwordMatch
  if (!publicAddress.value) return TEXT.errors.address
  return ''
}

function failure(cause: unknown): string {
  if (!(cause instanceof ApiError)) return TEXT.errors.unavailable
  if (cause.status === 403) return TEXT.errors.wrongCode
  if (cause.status === 410) return TEXT.errors.closed
  if (cause.status === 429) return TEXT.errors.tooMany
  return cause.status === 422 ? cause.message : TEXT.errors.unavailable
}

const openSignIn = () => window.location.assign(signInAddress.value)

async function submit() {
  if (busy.value) return
  error.value = problem()
  if (error.value) return

  busy.value = true
  try {
    await api.completeSetup({
      code: code.value.trim(),
      email: email.value.trim(),
      password: password.value,
      publicAddress: publicAddress.value,
      sampleData: sampleData.value,
    })
  } catch (cause) {
    error.value = failure(cause)
    busy.value = false
    return
  }

  try {
    if (movesAway.value) throw new Error('sign-in happens at another address')
    await api.passwordLogin({ email: email.value.trim(), password: password.value })
    rememberSignInMethod('password')
    window.location.assign('/')
  } catch {
    // The account exists: the sign-in page is enough to go on.
    signInAddress.value = `${publicAddress.value}/connexion`
    password.value = ''
    confirmation.value = ''
  }
}
</script>

<template>
  <PublicPageLayout :title="TEXT.title" :description="TEXT.description">
    <div v-if="signInAddress" class="grid gap-4" data-testid="setup-done">
      <InlineAlert variant="success">{{ TEXT.done }}</InlineAlert>
      <Button @click="openSignIn">{{ TEXT.signIn }}</Button>
    </div>

    <form v-else class="grid gap-4" novalidate @submit.prevent="submit">
      <div class="grid gap-1.5">
        <label class="text-sm font-medium" for="setup-code">{{ TEXT.code }}</label>
        <Input
          id="setup-code"
          v-model="code"
          class="font-mono"
          autocomplete="off"
          autocapitalize="characters"
          spellcheck="false"
          aria-describedby="setup-code-help"
          :disabled="busy"
        />
        <p id="setup-code-help" class="text-sm text-muted-foreground">
          {{ TEXT.codeHelp }}
          <code class="whitespace-nowrap">{{ TEXT.codeCommand }}</code>
        </p>
      </div>
      <label class="grid gap-1.5 text-sm font-medium" for="setup-email">
        {{ TEXT.email }}
        <Input
          id="setup-email"
          v-model="email"
          type="email"
          autocomplete="username"
          :disabled="busy"
        />
      </label>
      <div class="grid gap-1.5">
        <label class="text-sm font-medium" for="setup-password">{{ TEXT.password }}</label>
        <Input
          id="setup-password"
          v-model="password"
          type="password"
          autocomplete="new-password"
          aria-describedby="setup-password-help"
          :disabled="busy"
        />
        <p id="setup-password-help" class="text-sm text-muted-foreground">
          {{ TEXT.passwordHelp }}
        </p>
      </div>
      <label class="grid gap-1.5 text-sm font-medium" for="setup-confirmation">
        {{ TEXT.confirmation }}
        <Input
          id="setup-confirmation"
          v-model="confirmation"
          type="password"
          autocomplete="new-password"
          :disabled="busy"
        />
      </label>
      <div class="grid gap-1.5">
        <label class="text-sm font-medium" for="setup-address">{{ TEXT.address }}</label>
        <Input
          id="setup-address"
          v-model="address"
          type="url"
          inputmode="url"
          autocomplete="off"
          aria-describedby="setup-address-help"
          :disabled="busy"
        />
        <p id="setup-address-help" class="text-sm text-muted-foreground">{{ TEXT.addressHelp }}</p>
        <InlineAlert v-if="movesAway" variant="warning" data-testid="setup-other-address">
          {{ TEXT.otherAddress(currentOrigin) }}
        </InlineAlert>
      </div>
      <div class="flex items-start gap-3">
        <Checkbox
          id="setup-sample-data"
          v-model="sampleData"
          class="mt-0.5"
          aria-describedby="setup-sample-data-help"
          :disabled="busy"
        />
        <div class="grid gap-1">
          <label class="text-sm font-medium" for="setup-sample-data">{{ TEXT.sampleData }}</label>
          <p id="setup-sample-data-help" class="text-sm text-muted-foreground">
            {{ TEXT.sampleDataHelp }}
          </p>
        </div>
      </div>
      <InlineAlert v-if="error" variant="error" data-testid="setup-error">{{ error }}</InlineAlert>
      <Button type="submit" class="w-full" :disabled="busy">
        {{ busy ? TEXT.submitting : TEXT.submit }}
      </Button>
    </form>
  </PublicPageLayout>
</template>
