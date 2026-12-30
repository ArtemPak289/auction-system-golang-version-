# Edition · Gift auctions

Browse scheduled and live lots, place or raise a bid and watch the round
countdown. Every edition has an illustration generated locally from its ID.
This is a practice market. Deposits are simulated and there is no payment processor.

[Русская версия](READMERU.md)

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

## 🏗️ Architecture & Component Design

The system is structured as two decoupled microservices that communicate over internal REST interfaces and interact with a shared MongoDB replica set cluster.

```mermaid
flowchart TD
    subgraph Clients
        U_Client[User API Client]
        A_Client[Admin API Client]
    end

    subgraph Service Layer
        subgraph auctionsvc [auctionsvc: Port 8080]
            AuctionController[Auction Controller]
            BidController[Bid Controller]
            Scheduler[Background Scheduler / Go Loop]
        end

        subgraph usersvc [usersvc: Port 8081]
            UserController[User Controller]
            WalletController[Internal Wallet Controller]
        end
    end

    subgraph Storage
        MongoDB[(MongoDB Replica Set)]
    end

    %% Client Queries
    U_Client -->|Bids & Queries| auctionsvc
    A_Client -->|Manage Auctions| auctionsvc
    U_Client -->|Register & Balance| usersvc

    %% Service to Service Communication
    auctionsvc -->|API key validation| UserController

    %% DB Connections
    auctionsvc ==>|Auction and wallet transactions| MongoDB
    usersvc ==>|Auction and wallet transactions| MongoDB
```


A bid, its wallet change and its event share a MongoDB transaction. The same
applies to round settlement and refunds. The auction service writes directly
to both databases. It uses the user service for API key validation.

## 📁 API Endpoints Map

### Users Service (`usersvc` - Port 8081)
| Endpoint | Method | Auth | Description |
| :--- | :--- | :--- | :--- |
| `/users` | `POST` | Public / Admin | Create user account. Returns API token. |
| `/auth/validate` | `POST` | Public | Validate Bearer token and return user metadata. |
| `/users/:id/deposit` | `POST` | Self / Admin | Fund user balance. |
| `/users/:id/portfolio` | `GET` | Self / Admin | Return user balance, active bids, and wins list. |
| `/internal/wallet/lock` | `POST` | `X-Internal-Token` | Lock funds from balance. |
| `/internal/wallet/unlock` | `POST` | `X-Internal-Token` | Release locked funds. |
| `/internal/wallet/consume` | `POST` | `X-Internal-Token` | Deduct locked funds permanently (win). |

### Auctions Service (`auctionsvc` - Port 8080)
| Endpoint | Method | Auth | Description |
| :--- | :--- | :--- | :--- |
| `/auctions` | `GET` | Public | List all scheduled, running, and ended auctions. |
| `/auctions` | `POST` | Admin | Create a new multi-round auction parameters. |
| `/auctions/:id` | `GET` | Public | Fetch auction detail and active bids ranking. |
| `/auctions/:id/start` | `POST` | Admin | Manually initiate a scheduled auction. |
| `/auctions/:id/bids` | `POST` | Bearer Token | Place or raise a bid on an active auction. |
| `/auctions/:id/events` | `GET` | Public | Retrieve real-time activity event logs. |
| `/events` | `GET` | Public | Read event history, optionally filtered by `auctionId`. |
| `/events/stream` | `GET` | Public | Subscribe to committed events over SSE. |

Run `curl -N http://localhost:8080/events/stream` to watch live updates.
The stream is local to one auction server. Slow subscribers can miss updates.
Use the event history to catch up after a disconnect.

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
