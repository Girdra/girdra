// Healthy when the application can sign in. Every step can run again after an interruption.
const secret = (name) => require('fs').readFileSync('/run/girdra/' + name, 'utf8').trim()
const admin = db.getSiblingDB('admin')
const girdra = db.getSiblingDB('girdra')
const signIn = (database, user) => {
  try {
    return database.auth(user, secret(user === 'root' ? 'root-password' : 'app-password')).ok === 1
  } catch {
    return false
  }
}
if (!signIn(girdra, 'girdra')) {
  if (!db.hello().setName) {
    rs.initiate({ _id: 'rs0', members: [{ _id: 0, host: 'mongo:27017' }] })
  }
  for (let i = 0; i < 20 && !db.hello().isWritablePrimary; i++) sleep(500)
  if (!signIn(admin, 'root')) {
    // MongoDB accepts this from the container itself, for the first user only.
    admin.createUser({ user: 'root', pwd: secret('root-password'), roles: ['root'] })
    signIn(admin, 'root')
  }
  const account = { pwd: secret('app-password'), roles: ['readWrite', 'dbAdmin'] }
  if (girdra.getUser('girdra')) girdra.updateUser('girdra', account)
  else girdra.createUser({ user: 'girdra', ...account })
}
quit(db.hello().isWritablePrimary ? 0 : 1)

