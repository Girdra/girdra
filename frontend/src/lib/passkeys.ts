import type {
  PasskeyLoginOptions,
  PasskeyRegistrationOptions,
  PublicKeyCredentialAssertionJSON,
  PublicKeyCredentialJSON,
} from '@/lib/api'

function decodeBase64Url(value: string): ArrayBuffer {
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/')
  const binary = atob(base64.padEnd(Math.ceil(base64.length / 4) * 4, '='))
  const bytes = Uint8Array.from(binary, (character) => character.charCodeAt(0))
  return bytes.buffer
}

function encodeBase64Url(value: ArrayBuffer): string {
  const bytes = new Uint8Array(value)
  let binary = ''
  for (const byte of bytes) binary += String.fromCharCode(byte)
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '')
}

export function browserCreationOptions(
  options: PasskeyRegistrationOptions,
): PublicKeyCredentialCreationOptions {
  const { challengeId: _challengeId, challenge, user, excludeCredentials, ...rest } = options
  return {
    ...rest,
    challenge: decodeBase64Url(challenge),
    user: { ...user, id: decodeBase64Url(user.id) },
    excludeCredentials: (
      excludeCredentials as PublicKeyCredentialDescriptorJSON[] | undefined
    )?.map((descriptor) => ({ ...descriptor, id: decodeBase64Url(descriptor.id) })),
  } as PublicKeyCredentialCreationOptions
}

export function browserRequestOptions(
  options: PasskeyLoginOptions,
): PublicKeyCredentialRequestOptions {
  const { challengeId: _challengeId, challenge, allowCredentials, ...rest } = options
  return {
    ...rest,
    challenge: decodeBase64Url(challenge),
    allowCredentials: allowCredentials?.map((descriptor) => ({
      ...descriptor,
      id: decodeBase64Url(descriptor.id),
    })),
  } as PublicKeyCredentialRequestOptions
}

type PublicKeyCredentialDescriptorJSON = {
  id: string
  type: PublicKeyCredentialType
  transports?: AuthenticatorTransport[]
}

function toJSONValue(value: unknown): unknown {
  if (value instanceof ArrayBuffer) return encodeBase64Url(value)
  if (ArrayBuffer.isView(value)) {
    return encodeBase64Url(
      Uint8Array.from(new Uint8Array(value.buffer, value.byteOffset, value.byteLength)).buffer,
    )
  }
  if (Array.isArray(value)) return value.map(toJSONValue)
  if (value && typeof value === 'object') {
    return Object.fromEntries(
      Object.entries(value).map(([key, nestedValue]) => [key, toJSONValue(nestedValue)]),
    )
  }
  return value
}

export function serializeRegistrationCredential(
  credential: PublicKeyCredential,
): PublicKeyCredentialJSON {
  const response = credential.response as AuthenticatorAttestationResponse
  if (!response.clientDataJSON || !response.attestationObject) {
    throw new Error('Unexpected WebAuthn response.')
  }
  return {
    id: credential.id,
    rawId: encodeBase64Url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment,
    response: {
      clientDataJSON: encodeBase64Url(response.clientDataJSON),
      attestationObject: encodeBase64Url(response.attestationObject),
      ...(response.getTransports
        ? { transports: response.getTransports() as AuthenticatorTransport[] }
        : {}),
    },
    clientExtensionResults: toJSONValue(
      credential.getClientExtensionResults(),
    ) as AuthenticationExtensionsClientOutputs,
  }
}

export function serializeAssertionCredential(
  credential: PublicKeyCredential,
): PublicKeyCredentialAssertionJSON {
  const response = credential.response as AuthenticatorAssertionResponse
  if (!response.clientDataJSON || !response.authenticatorData || !response.signature) {
    throw new Error('Unexpected WebAuthn response.')
  }
  return {
    id: credential.id,
    rawId: encodeBase64Url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment,
    response: {
      clientDataJSON: encodeBase64Url(response.clientDataJSON),
      authenticatorData: encodeBase64Url(response.authenticatorData),
      signature: encodeBase64Url(response.signature),
      userHandle: response.userHandle ? encodeBase64Url(response.userHandle) : null,
    },
    clientExtensionResults: toJSONValue(
      credential.getClientExtensionResults(),
    ) as AuthenticationExtensionsClientOutputs,
  }
}
