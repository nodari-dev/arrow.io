# arrow.io: 1v1 PvP Arena (first version)

Date: 2026-12-24
Status: approved by the user on 2026-12-24. Everything in Design is binding, including the libraries and the tick rate.

## Intent

A 2D top-down PvP arena shooter that runs in desktop browsers. It is inspired by
the Archero genre, but players fight each other instead of waves of monsters.
Players move with the keyboard and fire at the mouse cursor, whether they are
moving or standing still. Everything is written in Go: a Go server and a Go
client compiled to WebAssembly, connected by WebSockets.

This first version is the smallest playable thing: one arena, two players,
fighting until one wins the match. It is the base for later features
(rooms, skill picks, more players).

## Goals

- Two people open the same URL in desktop browsers and play a 1v1 duel.
- Your own movement responds instantly, even with 100 ms of network latency.
- The server decides everything (movement, hits, damage, rounds), so a
  modified client cannot cheat.
- Game rules (movement, collision, arrows) are written once, in a shared Go
  package used by both server and client.

## Non-goals (this version)

- Lobbies, rooms, matchmaking, shareable room links.
- Accounts, persistence, leaderboards.
- Mobile browsers and touch controls (the user explicitly skipped these).
- Skills, upgrades, progression, power-ups.
- Sound, sprites, art assets. Simple shapes only.
- Lag compensation (rewinding time for hit checks), spectators.
- Deployment, TLS, scaling. Local development is enough.

## Anti-goals (failure even if it works)

- The client decides hits or damage.
- Your own movement waits for a server round trip.
- Movement or collision rules are written twice (once for the server, once
  for the client) and drift apart.

## Constraints

- Language: Go only (go1.27 is installed). Client built with
  `GOOS=js GOARCH=wasm`.
- Transport: WebSockets, binary messages encoded with Protocol Buffers
  (proto3, `google.golang.org/protobuf`). Changed by the user on 2026-12-24
  after Task 5; it replaced the earlier hand-written little-endian layout.
- Targets: current desktop Chrome, Firefox and Safari.
- Code naming must follow `/home/danchyk/.claude/rules/naming.md`. Every
  subagent that writes or reviews code must read it. Example names in this
  document follow it.

## Approaches considered

1. **Server decides everything, client predicts its own movement (chosen).**
   Server simulates at a fixed tick rate from client inputs and broadcasts
   snapshots. Client predicts its own movement and corrects itself against
   snapshots. Opponent is drawn slightly in the past, interpolated between
   snapshots. Hard to cheat, feels responsive. Costs the reconciliation code.
2. **Server decides everything, no prediction.** Simpler, but every key press
   waits a round trip. Rejected: sticky movement ruins a dodge-heavy game.
3. **Lockstep / peer relay.** Rejected: cheatable, requires bit-identical
   floating point across machines, one player's lag stalls both.

The user picked approach 1.

## Decided by the user

- Desktop browsers only, keyboard and mouse.
- Fire while moving and while standing still.
- Start with one simple arena and two players, no lobbies.
- Approach 1 above.
- Go, WebAssembly, WebSockets.

## Design (proposed by Claude; the user accepted the match shape)

### Match flow

The server runs exactly one match. There are two player slots.

- The first two WebSocket connections take slot 0 and slot 1.
- A third connection receives a `Rejected` message (reason: full) and is
  closed. The client shows "Arena is full".
- Phases:
  1. `Waiting`: fewer than two players. A connected player can move but
     cannot fire. Screen shows "Waiting for opponent".
  2. `Countdown`: 3 seconds. Players are placed at their spawn points with
     full health. No movement, no firing.
  3. `Round`: play. A round ends when a player's health reaches 0. That
     player's opponent wins the round. If both hit 0 on the same tick, the
     round is a draw and nobody scores.
  4. `RoundOver`: 2 seconds, shows who won the round. Then `Countdown` again,
     unless someone has 3 round wins.
  5. `MatchOver`: 5 seconds, shows the winner. Round wins reset to 0, then
     `Countdown` starts a new match (automatic rematch).
- If a player disconnects in any phase, the match resets: round wins go to
  0, arrows are cleared, phase becomes `Waiting`. The remaining player keeps
  their slot. The next connection takes the free slot.

### Arena

- Fixed world size: 1280 x 720 world units. The canvas scales to fit the
  browser window and keeps the 16:9 aspect ratio (letterboxed).
- Outer boundary blocks players and removes arrows.
- A few rectangular walls, placed mirror-symmetric around the center, so
  neither spawn has an advantage. Walls block players and destroy arrows.
  The exact layout is the builder's call (suggestion: one pillar in the
  center and two cover blocks on each side).
- Spawn points: slot 0 at the left middle, slot 1 at the right middle.
- The arena layout lives in the shared simulation package as Go data, not
  sent over the network.

### Player

- Circle, radius 20.
- Speed 240 units per second. Diagonal movement is normalized (not faster).
- Movement keys: WASD and arrow keys.
- Aim: angle from the player's center toward the mouse cursor, in world
  coordinates.
- Fire: hold the left mouse button for automatic fire. Cooldown 400 ms
  between arrows. Works while moving and while standing.
- Health 100. Each arrow hit deals 20 damage (5 hits to kill).
- Collision with walls: the player slides along walls rather than stopping
  dead. Players do not collide with each other (builder may change this if
  it plays badly).

### Arrow

- Spawns at the edge of the shooter's circle, along the aim angle.
- Speed 720 units per second, collision radius 4, lifetime 2 seconds.
- Hits the opponent (circle vs circle), deals damage and disappears.
- Never hits its own shooter.
- Disappears on hitting a wall or the arena boundary.
- Collision check must not let a fast arrow pass through a thin wall or a
  player between ticks (24 units per tick at 30 ticks per second: use a
  swept check or sub-steps).

### Tuning values

All numbers above (speeds, radius, cooldown, damage, health, phase
durations, rounds to win) live as named constants in one place in the
simulation package, so they can be tuned without hunting. Names follow the
naming rules, for example `PlayerSpeedUnitsPerSecond`,
`ArrowCooldownMilliseconds`, `MaximumHealthPointCount`,
`RoundWinCountToWinMatch`.

### Architecture

```
cmd/server/            Go server: serves web/ files and the /ws endpoint
cmd/client/            Go client, built to web/game.wasm
internal/simulation/   shared game rules: pure, no I/O, no time.Now()
internal/protocol/     protobuf schema, generated code, encode/decode wrappers
web/                   index.html, wasm_exec.js, game.wasm (built)
```

- **Simulation package.** Holds arena data, constants, game state types and
  a step function: given the current state, each player's input and a fixed
  tick duration, produce the next state. No goroutines, no clocks, no
  network. The server runs the full step. The client uses the same movement
  function to predict its own player.
- **Server.** `net/http` serving `web/` at `/` and the WebSocket endpoint at
  `/ws` (`github.com/coder/websocket`). Listen address from a `-address` flag,
  default `:8080`. One goroutine per connection reads input messages into
  that player's input queue. One match goroutine ticks at 30 ticks per
  second: take one queued input per player (reuse the last input if none
  arrived), step the simulation, send a snapshot to both players. Limit
  incoming message size (a few hundred bytes is plenty). Ignore malformed
  input rather than crashing.
- **Client.** Ebitengine for the game loop, drawing (vector shapes) and
  input. Network runs in its own goroutine (`coder/websocket` works under
  `GOOS=js`) and hands decoded messages to the game loop over a channel.
  The WebSocket URL is derived from the page location (`ws://` or `wss://`,
  same host, path `/ws`).

### Netcode

- **Tick rate.** Server simulates and sends snapshots at 30 ticks per
  second. The client renders at the display rate.
- **Input.** The client samples input on its own 30-per-second schedule and
  sends one `Input` message per input tick: sequence number, movement
  direction (bit flags), aim angle, fire held.
- **Prediction.** The client applies each input to its own player locally
  with the shared movement function, and keeps the inputs the server has
  not yet acknowledged.
- **Reconciliation.** Each snapshot carries, per player, the sequence number
  of the last input the server applied. On a snapshot, the client resets
  its own player to the server's position, drops acknowledged inputs, and
  replays the rest. Small corrections should be smoothed visually rather
  than snapping.
- **Latency target (Claude's call).** "Instant" means your own movement
  shows on the next rendered frame at 100 ms round trip with up to ±30 ms
  jitter. To survive jitter, the server keeps a per-player input queue
  capped at 4 inputs (drop the oldest on overflow). When the queue is empty
  it reuses the last input but does not mark that input acknowledged, so the
  client replays correctly. When the queue backs up past 2, the server
  applies 2 inputs in one tick to catch up, but only to repay a tick that
  was reused or idled for lack of input (at most 4 owed ticks are kept), so
  a client that sends faster than 30 inputs per second gains no speed.
- **Latency testing (Claude's call).** Browser devtools throttling may not
  delay WebSocket traffic, so the server has a development flag
  `-simulated-latency-milliseconds` (plus `-simulated-jitter-milliseconds`)
  that delays outgoing and incoming messages per connection.
- **Opponent and arrows.** Drawn about 100 ms in the past, interpolated
  between the two snapshots around that time.
- **Firing.** Arrows are not predicted in this version: they appear when
  the server's snapshot shows them. Hits are judged against the server's
  current state (no rewind). Both are known limitations that later versions
  may improve.

### Messages

Protocol Buffers (proto3), schema in `internal/protocol/arrowio.proto`, Go
code generated with `protoc-gen-go` and committed. Every WebSocket binary
frame holds exactly one envelope message: `ClientMessage` (client to
server) or `ServerMessage` (server to client), each a `oneof` of the
messages below. The envelope replaces the old type byte.

Client to server:
- `Input`: sequence number, movement flags (up, down, left, right bits),
  aim angle in radians (float), fire held (bool).

Server to client:
- `Welcome`: your slot, tick count per second.
- `Rejected`: reason (enum; only "full" for now). Server then closes.
- `Snapshot`: tick number, phase (enum), phase remaining milliseconds, the
  2 players (present, position, aim angle, health, round win count, last
  applied input sequence), and the arrows (id, owner slot, position,
  velocity).

Protobuf has no 8- or 16-bit integers, so those fields are `uint32` on the
wire and the decoder rejects out-of-range values. The protocol package
owns both encode and decode for each message, used by both sides, and
keeps the rest of the code unaware of the generated types.

### Screen

- Background, arena boundary, walls as filled rectangles.
- Players as filled circles: your player blue, opponent red, each with a
  short line showing aim direction.
- Arrows as short lines along their velocity.
- HUD: a health bar above each player, round score at the top center
  ("2 : 1"), phase text in the center (waiting, countdown number, round
  winner, match winner), "Arena is full" or "Disconnected" when relevant.
- Mouse cursor shown as a crosshair (builder's call on how).

### Debug and testing aids (added by the user on 2026-12-24)

- **F3 debug overlay** in the client: ping (round-trip time estimated from
  input acknowledgements, no protocol change), server tick number, FPS,
  size of the last prediction correction, pending (unacknowledged) input
  count, own slot and phase. Off by default; F3 toggles it.
- **Status hook for automation:** the client writes its current status
  (`connecting`, `waiting`, `countdown`, `round`, `round-over`,
  `match-over`, `full`, `disconnected`) to `globalThis.arrowioStatus`, so a
  browser test can read what the canvas shows.
- **Headless browser smoke test** (Go, `chromedp`, build tag `smoke`, not
  part of plain `go test`): starts the server, opens the page in headless
  Chromium, fails on page or console errors, checks the status goes to
  `waiting` with one tab and `countdown` after a second tab, saves a
  screenshot. Run with `make smoke`.

### Testing

- Simulation: unit tests for normalized diagonal movement, sliding along
  walls, arena bounds, arrow spawn and travel, arrow vs wall, arrow vs
  player (including no tunneling at full speed), no self-hit, cooldown,
  damage, every phase transition, draw on the same tick, reset on
  disconnect.
- Protocol: encode/decode round-trip tests for every message, and rejection
  of truncated or malformed messages.
- Server: integration test with `httptest` and two real WebSocket clients:
  both get `Welcome`, a third gets `Rejected`, inputs move a player in the
  snapshots.
- Client prediction and reconciliation logic kept out of Ebitengine types
  so it can be unit tested (replay after a snapshot gives the expected
  position).
- Manual: two browser windows on one machine; then one window with
  artificial latency to check that movement still feels instant.

## Left to the builder

- Exact wall layout (mirror-symmetric).
- Go module path, build tooling (Makefile, script or `go generate`) for
  building `game.wasm` and copying `wasm_exec.js` from
  `$(go env GOROOT)/lib/wasm/`.
- Library versions (use current stable Ebitengine and `coder/websocket`).
- How correction smoothing and the interpolation buffer are implemented.
- Whether players collide with each other.
- Crosshair style, colors, fonts.
