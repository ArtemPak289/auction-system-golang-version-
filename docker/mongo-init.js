// Run after mongod has started with --replSet (including on existing volumes).
try {
  rs.status()
} catch (err) {
  if (err.code !== 94) throw err
  rs.initiate({_id: "rs0", members: [{_id: 0, host: "mongo:27017"}]})
}
quit(db.hello().isWritablePrimary ? 0 : 1)
