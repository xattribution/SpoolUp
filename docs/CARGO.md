# SpoolUp Cargo: how it works

SpoolUp Cargo is the hauling and contract module of SpoolUp 3: contracts and
their cargo lines, the run's stops, payouts, learned travel times, the fleet,
preferences, and a plan for the run. This is the contributor's map. The
protocol side (state root, messages, commands, MCP) is in
[PROTOCOL.md §9](PROTOCOL.md#9-spoolup-cargo). There are no screens yet.

It reads and plans; it never presses. Nothing in `internal/cargo`,
`internal/store` or `internal/mcp` imports the press path (`dispatch`,
`keys`, `hub`, `telemetry`'s client), and `internal/mcp`'s tests check the
import graph.

## Packages

| package | what |
|---|---|
| `internal/store` | the shared local store for every module: event log, snapshots, migrations, bundles |
| `internal/cargo` | the domain: evidence, Game.log notices, objectives, tracking, places, fleet, preferences, the view |
| `internal/cargo/plan` | the planner: pure, no store, no I/O |
| `internal/cargo/uex` | optional community data (UEX API 2.0), off by default |
| `internal/mcp` | the assistant's MCP server and its fixed tool list |
| `internal/gamelog` | the shape of one Game.log entry, shared by the reader and cargo |
| `internal/app/cargo.go` | the wiring in the core: feeder, routes, messages, the assistant's token |
| `internal/mockgame/haul.go` | the simulated hauling run (`--demo haul`) |
| `data/cargo/` | wordings (`patterns.en.json` and its vectors), a starter gazetteer, ships |

## The store

One folder (`data\` in the SpoolUp folder), two kinds of file:

- `events.jsonl`: one event per line, append-only:
  `{"seq":1042,"at":<game ms>,"v":1,"k":"contract","op":"set","id":"01JF…","f":"scu","val":64,"t":"seen","src":"telemetry"}`.
  Ops: `add` and `merge` (fields), `set`, `unset`, `append` (a list field,
  kept to its kind's limit), `del`. (The plan's sketch used `v` for both the
  schema version and the value; here `v` is the version and `val` the value.)
- `snapshot-<seq>.json`: every entity at `seq`, written every 500 events and
  at quit; the newest three are kept.

Loading takes the newest snapshot that reads cleanly and replays the events
after it. A line cut short by a crash is the last one: it is dropped and cut
from the file; an unreadable line elsewhere is skipped and counted. One
goroutine writes; `Apply` only queues the line, and the batch is synced at
most 250 ms later. Compaction (after a snapshot, for a log over 256 KiB)
drops events that every kept snapshot already holds and that are older than
30 days, so falling back to the oldest snapshot still loses nothing.

Every kind has a cap (ships 500, contracts 5000, legs 20000…): past it the
oldest entity goes, deterministically, so replay agrees. Text is cut to the
kind's limit, list fields to theirs (leg samples 32), each entity's trail of
replaced values to 8. Data written by a newer SpoolUp opens read-only.

Versions: each event and snapshot carries `v`. Migrations are pure functions
on the raw JSON (`migrate.go`), applied on read; a migrated store is written
back once as a snapshot. Version 0 (the concept builds) and its migration are
there with a fixture (`internal/store/testdata/v0`).

Kinds: `ship`, `place`, `leg`, `contract`, `line`, `run`, `stop`, `payout`,
`pref`, `note`, `proposal`, `meta`. Fields are evidence-tagged values
(`{v, t, src, at}`); typed views (`store.Contract`, `store.Line`…) are read
with `Entity.Decode`. Other modules register their own kinds.

Blobs (`blobs\`) are whole files for caches (community data), outside the log.

Bundles: see PROTOCOL §9.5. Field-level merge by tag rank; ties keep mine
unless chosen; leg samples united; ships matched by class and nickname;
changed preferences listed for the player; every change one `merge` event
with `src "import:<sha>"` and the values it replaced, so `UndoImport` puts
them back.

## Evidence

Every field: value, tag (`seen` telemetry, `logged` Game.log, `told` the
player, `est` inference, `unknown`), source, time. `cargo.Decide`:

- no value yet: take anything;
- stronger tag replaces weaker: told > seen > logged > est;
- equal tag: the newer value (telemetry updating itself);
- weaker never replaces stronger; `seen` against `told` raises one question
  (`conflict`) and keeps the player's value;
- the same value with a stronger tag upgrades the tag.

Two fields are progressions, not opinions: a line's state (waiting → aboard
→ delivered/lost/withdrawn/failed) and its delivered SCU only move forward
on the game's word, whatever the tags (`tracker.advance`).

## What the game gives (Star Citizen 5.0, checked 2026-12-19)

Telemetry: `me.contract` (the tracked contract only: definition id, title,
giver, current objective text, objectives done/total, end time, revision),
`me.loc` (hierarchy of names with the deepest level's id, jurisdiction,
armistice), `me.uec`, ship class and quantum state, ETA and distance. Seen
working on 5.0 (`me.loc` path like `["Nyx System","Nyx","Levski"]`, id
`Nyx_Levski`; `me.contract` null with nothing tracked).

Game.log (`<install>\Game.log`, written live). Two 5.0 sessions were
checked (about 2.7 MB together), plus older 4.x backups, counting line
formats only:

| line | 5.0 | 4.x backups |
|---|---|---|
| `<SHUDEvent_OnNotification> Added notification "…" [n] to queue. New queue size: n, MissionId: [uuid], ObjectiveId: [id] [Team_CoreGameplayFeatures][Missions][Comms]` | present (7; jurisdiction and channel notices) | 1000s |
| `<UpdateNotificationItem> Notification "…" [n], Action: Next \| StartFade \| Remove` | present | 1000s |
| `Contract Accepted: <title>` | none in these sessions | 615 |
| `New Objective: <text>` | none | 728 (285 of them `Deliver n/m SCU of <cargo> to <place>`) |
| `Objective Complete: <text>` | none | 260 |
| `Objective Withdrawn: <text>` | none | 12 |
| `Contract Complete: <title>` | none | 339 |
| `Contract Failed: <title>` | none | 9 |
| `Awarded N aUEC` | none | 143 (MissionId all zeros; 127 of them 0.1–1 s after a `Contract Complete`) |
| `Contract Shared`, `Contract Available`, `You've Earned`, `Transaction Complete` | none | present (not used) |
| `RequestLocationInventory … Location[…]` | none | 2685 |
| `<Actor Death>`, `<Vehicle Destruction>`, `<Jump Drive …>` | none | present |
| loading-platform (freight elevator) state lines | present | present (no player or contract in them: not used) |

So on 5.0 the notification line itself is confirmed, with its MissionId and
ObjectiveId fields, but no contract notice has been seen yet (the sessions
had no contracts). The contract wordings come from 4.x logs and are
**unverified on 5.0**. When the log says nothing, cargo runs on the tracked
contract's telemetry plus the player's input, which is the designed
fallback: a tracked contract opens a contract by itself, its objective text
makes the line, and the player tells the rest.

Formats worth knowing:

- A notification whose text has a line break is written as several lines;
  each further line has the timestamp and nothing else:
  `<ts> : " [85] to queue. …`. The reader (`scfiles.GameLog.OnLine`) joins
  them with `\n`; cargo reads the first line of the text.
- `ObjectiveId` of a delivery objective is `dropoff_<MissionId>_<n>_<n>`:
  a stable line key.
- No pickup objective wording appears in the 4.x logs: delivery objectives
  read `Deliver 0/64 SCU of …` from the start. A pickup comes from where the
  contract was accepted (EST) until a pickup objective or the player says
  otherwise. Pickup wordings in `patterns.en.json` are marked `planned`.
- Real game lines are never copied into the repository: fixtures and vectors
  have the real shapes with invented names, ids and amounts.

## Inference rules

| input | example | result |
|---|---|---|
| log accept | `Added notification "Contract Accepted: Kestrel Freight - Medical Haul" … MissionId: [0d1f…]` | contract A: title, MissionId `logged`; pickup `est` = where the player is; a run opens if none is |
| log objective | `New Objective: Deliver 0/32 SCU of Medical Supplies to Baijini Point` (ObjectiveId `dropoff_0d1f…_0_0`) | line A: cargo, SCU 32, drop BJP `logged`, waiting |
| tracked contract | `me.contract {id "KestrelFreight_Haul_Local", title, giver, obj, ends}` | linked to A by title and accept time (`link "time"`, conf 90): title, giver, due `seen`; objective parsed `seen` |
| depart | location stops holding the pickup for 3 s, or quantum spools | waiting lines there aboard `est`, stowed in the plan's order; question `A,B LOADED?` |
| quantum | `ship.q.state travel`, `dist 2.95e8` | the leg's distance |
| arrive | location stable 3 s outside quantum at a line's place, or landed / on foot | stop BJP; leg sample (RMS, BJP, DRAK_Cutlass_Black) 31 s, 2.95 Gm |
| log objective done | `Objective Complete: Deliver 32/32 SCU of Medical Supplies to Baijini Point` | line delivered, moved 32 `logged` |
| log complete | `Contract Complete: Kestrel Freight - Medical Haul` | contract complete; 8 s payout window |
| log reward | `Awarded 41,500 aUEC` | promised pay 41500 `logged` |
| balance | `me.uec` +41500 within the window | payout 41500 `seen`; paid. +25000 against 30000 promised: SHORT |
| log failed | `Contract Failed: …` | contract and open lines failed `logged` |
| death | `me.dead` with lines aboard | lines at risk `est`; run in recovery; `CARGO ABOARD?` |
| quantum ends far out | travel → cool with ETA > 20 s and > 1 Gm left | `INTERDICTED?` (speculative) |
| unknown wording | `Find the last known location of the courier` | the text stays on the contract; nothing guessed |

Linking a tracked contract: the contract tracked before; else by definition
id (one open: conf 95; several, repeat accepts share it: the newest, conf
60); else by title (70, +10 same giver, +10 accepted within two minutes);
else a new contract. A log accept with a title telemetry showed first,
within two minutes and no MissionId yet, is the same contract.

Restarts: the store keeps the run; a cursor (time and count of the last
notice taken) skips what an earlier run already read, so the log read again
adds nothing.

## Places

A place's id is the game's location id once telemetry has shown it, before
that `name:<normalized name>`; the two meet by name (`gazetteer`). Places
the player visits are learned (`seen`: name, body, system, jurisdiction).
`data/cargo/places.json` is a small starter list (names, codes, bodies). Stop
codes: the list's, else initials filled from the first word (Baijini Point
→ BJP, Everus Harbor → EVH, Area18 → A18). A location is "in" a place when
its id matches or any level of its path has the place's name or an alias.

## Leg book

Samples per (from, to, ship class), from depart to arrive. Estimate: the
median of the last 7, shrunk toward a prior, `(2·prior + n·median)/(2+n)`;
P75 likewise (slack uses it). The prior is a line fitted to the player's
quantum samples (seconds against Gm) once there are three, else 240 s
(same body), 600 s (same system) or 1800 s (another system). No samples for
this class: another class's, then the way back, tagged `est`.

## Fleet

Imports keep model, maker and nickname only. Field names from the tools'
own code: Hangar XPLORer `shiplist.json` (`name`, `manufacturer_name`,
`ship_name` = the nickname or the model's export name, `entity_type`; pledge
fields dropped) and `shiplist.csv` (`Manufacturer, Ship, Lti, Warbond, ID,
Pledge, Cost, Date`; its Ship is the nickname when there is one); FleetYards
export (`name`, `slug`, `shipCode`/`ship_code`, `manufacturerName`,
`shipName`/`customName`; `wanted` entries skipped); a pasted list (one per
line, `"nickname"` optional); the RSI hangar window (`internal/hangar`, source
`rsi`): `read.js` reads every page of the pledges list in the signed-in page
(`.list-items > li`, items `.item` with `.kind` "Ship", `.title`, `.liner`,
`.custom-name-text`) and returns model, maker and custom name only; a read
replaces the last read's ships (ids kept for ships listed again) as one
undoable `import:rsi-…` group, and a read with no ships changes nothing. Matching: makers and class prefixes dropped,
exact on name, class or alias, else token similarity ≥ 0.85, else kept
unmatched with an unknown capacity. Importing the same file twice adds
nothing. The ship the player sits in joins the fleet and selects itself.
Capacities from `ships.json` are `est`.

## Preferences

PREFER / AVOID / NEVER on `place`, `leg` (ends sorted), `giver`, `type`,
`ship`, `commodity`, `juris`. NEVER: a contract touching it is HELD with the
reason, a NEVER leg is flown around (transit places show as `via`), a NEVER
ship is hidden; offers touching one PASS. AVOID: +300 s per stop, flight or
contract; listed as a BREAK when the plan still uses it. PREFER: −60 s.

## The planner

`plan.Solve(*Problem) *Plan`. The model, stated once so the solvers and the
tests agree:

- A plan is a sequence of stops. Arriving drops every line aboard bound for
  that place, then loads lines there one at a time.
- Moving takes `T[a][b]`: the leg book's estimate, closed over allowed legs
  (shortest paths, so a NEVER leg is flown around).
- A stop takes 60 s plus 1.1 s per SCU handled. A line is on time when its
  stop's drops are done by its due time.
- Cost = time + 6 × seconds late + 300 per line dug out (dropped from under
  a line loaded later that stays aboard) + preference costs + 0.1 × seconds
  flown empty. With the lines fixed, the pay is fixed, so the least cost is
  the best aUEC per hour.
- The hold never holds more than the ship's SCU; a line bigger than the hold,
  or at a place no allowed leg reaches, is HELD.

Up to 9 lines (`ExactMax`): exact depth-first branch and bound over stop
decisions (load a line here, or go to a place with something to do), with a
heuristic answer as the first bound, a lower bound from the handling left,
the cheapest way into each place still needed and the lateness already
certain, and dominance on (place, what is aboard in which order, what is
delivered) by (time, cost). States come from a pool. Above that: cheapest
insertion (tightest due first) and large-neighborhood search: 2–4 related
lines out, back in by regret-2, simulated annealing, a fixed seed and a fixed
work budget (events decoded, not wall time), so the same input gives the same
plan on any machine. `Plan.Stops` carry drops, loads (stow order: deepest
first), hold, `est` legs, transit, late and dug lines, and one reason as
labels (`DROP A · slack 12m · LOAD B,C deepest first · hold 42/46`).

Measured (Ryzen 9 9950X3D, `go test -bench . ./internal/cargo/plan/`,
random 7-place instances, one line per contract): exact, 6 lines 1.5 ms and
8 lines 8.4 ms on average (worst of ten: 5 ms and 26 ms); the heuristic, 12
lines 33 ms and 24 lines 26 ms.
Exact equals brute force (every pickup/drop order through the same decoder)
on 160 random instances of 1–5 lines, with preferences on some; the
heuristic matched the exact optimum on all 24 instances of 8–10 lines
tested.

Offer check: plan with and without the offer; TAKE when it fits, adds no
late line and keeps the rate at 98 % or better. Recovery: up to three plans
from where the player is: keep the cargo, write off what was aboard (or the
lines named), cut the lines that would be late. A plan the player keeps from
the assistant (`propose_plan`) is pinned until the lines change.

## Wiring in the core

`setupCargo` opens the store (in memory for `--demo`) and the engine. The
engine runs on its own goroutine. The state store's `Watch` hook (no
encoding) nudges a feeder, which reads the tree at most every 250 ms into an
`Obs` with the frame's game time; Game.log entries come from the game
watcher's tailer, which follows the running game's log (or the haul demo's).
Inputs never block: the newest observation replaces an older one, and a full
log queue drops (counted). The view goes into the state tree
(`SetCargo`) and, when a list changed, out as `cargo.*` messages.

## Tests

- `internal/store`: replay of random event sequences (25 seeds, snapshots,
  clean restarts and crashes anywhere) equals the in-memory store; a cut at
  every byte of the last line loads and keeps working; a corrupt middle line
  is skipped; the v0 fixture migrates once; newer data is read-only;
  compaction and a damaged newest snapshot lose nothing; eviction and caps;
  concurrent writers and readers; bundles: export → import into an empty store
  equals the source minus private fields, evidence-ranked merge, ties,
  leg-sample union, ship matching, preference diffs, undo, refusals (newer
  format, damaged checksum), a v0 bundle.
- `internal/cargo/plan`: exact == brute force; heuristic gap; determinism;
  adversarial cases (LIFO trap, dig vs detour, capacity forcing two trips,
  too big, an impossible deadline, deadlines reordering drops, NEVER legs
  routed around, unreachable drops, AVOID costs, a drop at the start, empty,
  20 lines on one pair); time budgets; benchmarks.
- `internal/cargo`: the vectors in `data/cargo/patterns.tests.json`; codes;
  the evidence rules; fleet imports per format; a scripted run (intake,
  linking, offers, NEVER, departure, quantum, legs, payouts in full and SHORT,
  death, restart, the log read twice); commands; community data filling gaps
  only; the whole pipeline on the simulated haul (mock game → state tree →
  observations, its Game.log → the tailer), then export → import into a fresh
  store.
- `internal/mcp`: the exact tool list; nothing that acts; no import path to
  the press path; switches filter fields and tools; off; protocol errors;
  HTTP (token, origin, sessions) and the stdio bridge.
- `internal/app`: the core in `--demo haul` six times faster: the `cargo`
  root and messages over the WebSocket, a command answered, the death
  question answered, payouts (one SHORT), the leg book, a fleet upload with
  and without a token, the assistant off and on over `/mcp` (wallet left
  out), its token refused on the WebSocket, export → import, a dry import.

## Not yet

Screens, the Stream Deck keys, lights, sounds, voice, the board list, fuel,
crew splits and manifest codes are later phases (`.audit/concept/PLAN.md`
§15). Preferences' imported hot-spot weights and fill-the-hold trades need
the community data turned on and aren't built.
