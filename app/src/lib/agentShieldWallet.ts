import {
  CurveType,
  derivePublicKey,
  decryptEntry,
  importFromGoKeystore,
} from '@canopynetwork/canopy-ts/crypto'

export type UnlockedWallet = {
  address: string
  publicKey: string
  privateKeyHex: string
  curveType: CurveType
  nickname?: string
}

export async function unlockGoKeystore(
  json: string,
  password: string,
): Promise<UnlockedWallet> {
  if (!password) {
    throw new Error('Enter the keystore password.')
  }

  let raw: unknown

  try {
    raw = JSON.parse(json)
  } catch {
    throw new Error('The selected file is not valid JSON.')
  }

  if (!raw || typeof raw !== 'object') {
    throw new Error('Invalid Canopy keystore file.')
  }

  const entry = raw as Record<string, unknown>

  if (
    typeof entry.publicKey !== 'string' ||
    typeof entry.salt !== 'string' ||
    typeof entry.encrypted !== 'string' ||
    typeof entry.keyAddress !== 'string'
  ) {
    throw new Error('This file does not contain a supported Canopy keystore entry.')
  }

  const parsed = importFromGoKeystore({
    publicKey: entry.publicKey,
    salt: entry.salt,
    encrypted: entry.encrypted,
    keyAddress: entry.keyAddress,
    ...(typeof entry.keyNickname === 'string'
      ? { keyNickname: entry.keyNickname }
      : {}),
  })

  const privateKeyHex = await decryptEntry(parsed, password)

  if (!/^[0-9a-fA-F]{64}$/.test(privateKeyHex)) {
    throw new Error('The decrypted key has an invalid format.')
  }

  const derivedPublicKey = derivePublicKey(privateKeyHex, parsed.curveType)

  if (derivedPublicKey.toLowerCase() !== parsed.publicKey.toLowerCase()) {
    throw new Error('Private key verification failed. The keystore may be invalid.')
  }

  return {
    address: parsed.address,
    publicKey: parsed.publicKey,
    privateKeyHex,
    curveType: parsed.curveType,
    nickname: parsed.nickname,
  }
}
