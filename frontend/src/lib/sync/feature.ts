const REPLICA_FLAG = '__GIRDRA_SYNC_REPLICA__'

export function isSyncReplicaEnabled() {
  const testFlag = (globalThis as typeof globalThis & { [REPLICA_FLAG]?: boolean })[REPLICA_FLAG]
  return import.meta.env.VITE_SYNC_REPLICA_ENABLED === 'true' || testFlag === true
}
