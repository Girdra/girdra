import { t } from '@/i18n'

export type OIDCAuthorizeConfiguration = {
  key: string
  clientId: string
  redirectUri: string
  responseType: 'code'
  scopes: string[]
  codeChallengeMethod: 'S256'
  name: string
  ignoredParameters: string[]
}

const clientKeyPattern = /^[a-z][a-z0-9-]{1,62}$/
const ephemeralParameters = new Set([
  'state',
  'nonce',
  'code_challenge',
  'code_challenge_method',
  'code_verifier',
  'code',
  'access_token',
  'id_token',
  'request',
  'request_uri',
])
const supportedParameters = new Set([
  'client_id',
  'client_name',
  'redirect_uri',
  'response_type',
  'scope',
  ...ephemeralParameters,
])

function singleParameter(params: URLSearchParams, name: string): string {
  const values = params.getAll(name)
  if (values.length !== 1 || !values[0]?.trim()) {
    throw new Error(t('oidcImport.parameterOnce', { name }))
  }
  return values[0]
}

function isLoopback(hostname: string): boolean {
  const host = hostname.toLowerCase()
  return host === 'localhost' || host === '127.0.0.1' || host === '[::1]' || host === '::1'
}

function validateRedirectUri(value: string): void {
  let redirect: URL
  try {
    redirect = new URL(value)
  } catch {
    throw new Error(t('oidcImport.callbackInvalid'))
  }

  if (
    redirect.username ||
    redirect.password ||
    redirect.hash ||
    redirect.hostname === '' ||
    redirect.hostname.includes('*') ||
    redirect.hostname.includes('\\') ||
    (redirect.protocol !== 'https:' &&
      !(redirect.protocol === 'http:' && isLoopback(redirect.hostname)))
  ) {
    throw new Error(t('oidcImport.callbackHttps'))
  }
}

export function parseOIDCAuthorizeRequest(raw: string): OIDCAuthorizeConfiguration {
  let requestUrl: URL
  try {
    requestUrl = new URL(raw)
  } catch {
    throw new Error(t('oidcImport.urlInvalid'))
  }

  if (
    requestUrl.protocol !== 'https:' ||
    !requestUrl.hostname ||
    requestUrl.username ||
    requestUrl.password ||
    requestUrl.hash
  ) {
    throw new Error(t('oidcImport.endpointInvalid'))
  }

  const params = requestUrl.searchParams
  const clientId = singleParameter(params, 'client_id')
  const key = clientId.startsWith('app:') ? clientId.slice('app:'.length) : ''
  if (!clientKeyPattern.test(key) || ['girdra', 'google', 'mcp'].includes(key)) {
    throw new Error(t('oidcImport.clientIdInvalid'))
  }

  const redirectUri = singleParameter(params, 'redirect_uri')
  validateRedirectUri(redirectUri)

  const responseType = singleParameter(params, 'response_type')
  if (responseType !== 'code') {
    throw new Error(t('oidcImport.codeOnly'))
  }

  singleParameter(params, 'code_challenge')
  const scopes = singleParameter(params, 'scope').split(/\s+/).filter(Boolean)
  if (!scopes.includes('openid') || new Set(scopes).size !== scopes.length) {
    throw new Error(t('oidcImport.scopeInvalid'))
  }

  const challengeMethods = params.getAll('code_challenge_method')
  if (challengeMethods.length !== 1 || challengeMethods[0] !== 'S256') {
    throw new Error(t('oidcImport.pkceRequired'))
  }

  const clientNames = params.getAll('client_name')
  if (clientNames.length > 1) {
    throw new Error(t('oidcImport.clientNameOnce'))
  }
  const name = clientNames[0]?.trim() || key
  if (name.length > 120) {
    throw new Error(t('oidcImport.nameTooLong'))
  }

  const ignoredParameters = [...new Set([...params.keys()])]
    .filter((name) => !supportedParameters.has(name))
    .sort()

  return {
    key,
    clientId,
    redirectUri,
    responseType: 'code',
    scopes,
    codeChallengeMethod: 'S256',
    name,
    ignoredParameters,
  }
}
