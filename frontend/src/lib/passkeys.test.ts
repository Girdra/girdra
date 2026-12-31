import { describe, expect, it } from 'vitest'
import {
  browserCreationOptions,
  browserRequestOptions,
  serializeAssertionCredential,
  serializeRegistrationCredential,
} from './passkeys'

function bytes(value: BufferSource): number[] {
  return value instanceof ArrayBuffer
    ? [...new Uint8Array(value)]
    : [...new Uint8Array(value.buffer, value.byteOffset, value.byteLength)]
}

describe('WebAuthn conversion of the passkeys', () => {
  it('converts the JSON options to buffers for navigator.credentials.create', () => {
    const options = browserCreationOptions({
      challengeId: 'challenge-1',
      challenge: 'AQID',
      user: { id: 'BAUG', name: 'personne@example.test', displayName: 'Nobody' },
      rp: { id: 'girdra.test', name: 'Girdra' },
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
      excludeCredentials: [{ id: 'BwgJ', type: 'public-key', transports: ['internal'] }],
    })

    expect(bytes(options.challenge)).toEqual([1, 2, 3])
    expect(bytes(options.user.id)).toEqual([4, 5, 6])
    expect(bytes(options.excludeCredentials?.[0]?.id ?? new ArrayBuffer(0))).toEqual([7, 8, 9])
    expect(options.rp.id).toBe('girdra.test')
  })

  it('converts the JSON options for a discoverable assertion', () => {
    const options = browserRequestOptions({
      challengeId: 'challenge-login',
      challenge: 'AQID',
      rpId: 'girdra.test',
      userVerification: 'required',
    })
    expect(bytes(options.challenge)).toEqual([1, 2, 3])
    expect(options.rpId).toBe('girdra.test')
    expect(options.userVerification).toBe('required')
  })

  it('serializes the attestation, the ids and the extension outputs in Base64URL', () => {
    const bytes = (...values: number[]) => Uint8Array.from(values).buffer
    const credential = {
      id: 'credential-id',
      rawId: bytes(1, 2, 3),
      type: 'public-key',
      authenticatorAttachment: 'platform',
      response: {
        clientDataJSON: bytes(4, 5),
        attestationObject: bytes(6, 7),
        getTransports: () => ['internal'],
      },
      getClientExtensionResults: () => ({ example: bytes(8, 9) }),
    } as unknown as PublicKeyCredential

    expect(serializeRegistrationCredential(credential)).toEqual({
      id: 'credential-id',
      rawId: 'AQID',
      type: 'public-key',
      authenticatorAttachment: 'platform',
      response: {
        clientDataJSON: 'BAU',
        attestationObject: 'Bgc',
        transports: ['internal'],
      },
      clientExtensionResults: { example: 'CAk' },
    })
  })

  it('serializes an assertion in Base64URL, including the user handle', () => {
    const bytes = (...values: number[]) => Uint8Array.from(values).buffer
    const credential = {
      id: 'credential-id',
      rawId: bytes(1, 2, 3),
      type: 'public-key',
      authenticatorAttachment: 'platform',
      response: {
        clientDataJSON: bytes(4, 5),
        authenticatorData: bytes(6, 7),
        signature: bytes(8, 9),
        userHandle: bytes(10, 11),
      },
      getClientExtensionResults: () => ({}),
    } as unknown as PublicKeyCredential

    expect(serializeAssertionCredential(credential)).toEqual({
      id: 'credential-id',
      rawId: 'AQID',
      type: 'public-key',
      authenticatorAttachment: 'platform',
      response: {
        clientDataJSON: 'BAU',
        authenticatorData: 'Bgc',
        signature: 'CAk',
        userHandle: 'Cgs',
      },
      clientExtensionResults: {},
    })
  })
})
