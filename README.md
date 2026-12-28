# Edition · Gift auctions

Browse scheduled and live lots, place or raise a bid and watch the round
countdown. Every edition has an illustration generated locally from its ID.
This is a practice market. Deposits are simulated and there is no payment processor.

## Start locally

```sh
export ADMIN_TOKEN=$(openssl rand -hex 32)
export INTERNAL_TOKEN=$(openssl rand -hex 32)
docker compose up -d --build
```

Open http://localhost:8080. Choose **Sign in** to create a bidder, save the
returned API key and add practice funds. Keys stay in page memory. Reloading
signs you out. The web client displays dollars and sends integer cents.
The account view shows available and locked amounts. See individual auctions
for bid history and winners.

For a fresh database, create an admin from the same shell, then sign in
with the returned API key and choose **New auction**.

```sh
curl -s http://localhost:8081/users -H "X-Admin-Token: $ADMIN_TOKEN" \
 -H 'Content-Type: application/json' -d '{"username":"Curator","role":"admin"}'
```

The user service handles registration, API keys and deposits. Both services
must use the **same MongoDB replica set**. The auction service needs read
and write access to the user database (`USERS_DB`, default `usersvc`) so a
bid, its wallet movement and round settlement can share transactions.
Set this variable to the user service's `MONGO_DB` when customizing names.
The web client is embedded in the auction server. No Node build is needed.

```sh
go test -race ./services/auctionsvc/... ./services/usersvc/... ./pkg/shared/...
```

### API highlights
**usersvc**
- `POST /users` `{username, role?, initialBalance?}` (role=admin requires `X-Admin-Token`)
- `POST /auth/validate` (Bearer token) -> user context
- `POST /users/{id}/deposit` (auth: self/admin)
- `GET /users/{id}/portfolio` (auth: self/admin)
- Internal (requires `X-Internal-Token`): `/internal/wallet/lock|unlock|consume`, `/internal/users/{id}`

**auctionsvc**
- `GET /auctions` list; `GET /auctions/{id}` detail + active bids
- `POST /auctions` (admin) create auction
- `POST /auctions/{id}/start` (admin) force start
- `POST /auctions/{id}/bids` (Bearer user) `{amount, bidId?}` bid/raise
- `GET /auctions/{id}/events` event feed (also `/events?auctionId=...`)
- Scheduler auto-starts due auctions and closes rounds; anti-sniping window/extension supported.

Auth model:
- Each user has an API key (returned on create). Clients send `Authorization: Bearer <apiKey>`.
- Admin-only endpoints require admin role (validated via usersvc) and an admin account created using `ADMIN_TOKEN`.
- Service-to-service wallet calls require `X-Internal-Token`.

### Local development (without Docker)
1) Start Mongo in replica-set mode:
   ```
   mongod --replSet rs0 --dbpath /tmp/mongo-rs
   mongosh --eval "rs.initiate({_id:'rs0',members:[{_id:0,host:'localhost:27017'}]})"
   ```
2) Usersvc:
   ```
   cd services/usersvc
   MONGO_URI=mongodb://localhost:27017 MONGO_DB=usersvc go run .
   ```
3) Auctionsvc:
   ```
   cd services/auctionsvc
   MONGO_URI=mongodb://localhost:27017 MONGO_DB=auctionsvc USERSVC_URL=http://localhost:8081 go run .
   ```

### Notes
- Money values are stored as integer cents to avoid float issues.
- Auctions enforce anti-sniping by extending the round when bids land inside the window.
- Event feed is stored per auction for UI/activity streams.
- Scheduler interval configurable via `SCHEDULER_INTERVAL_MS`.

For the optional settlement regression, set `AUCTION_TEST_URI` to a local
test replica set before running the tests. It creates and drops two randomly
named databases, exercises late and unaffordable bids, and checks the final
balances after repeated settlement.
