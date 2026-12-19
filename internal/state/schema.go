// Package state is the PROTOCOL §4 state tree: the game's telemetry frames
// normalized into one fixed set of leaves, the link and assumed toggles the
// core adds, and the dotted-path patches decks are sent as it changes.
//
// The tree is a flat table of leaves in a fixed schema rather than nested
// maps: a frame overwrites the table in place, and a patch is a comparison of
// two tables, so 20 frames a second cost no garbage. Lists (a location path,
// the shield faces, the guns) are leaves of their own and travel whole.
package state

import (
	"fmt"
	"strings"
)

// Leaf indexes. The order is the tree's: every subtree's leaves are
// contiguous, which init checks, so a subtree is a range of indexes.
const (
	LinkGame = iota
	LinkTelemetry
	LinkActions
	LinkActionsOff
	LinkKeys
	LinkFocus
	LinkChannel
	LinkVersion

	GameMode
	GameMenu
	GameFPS
	GamePing
	GameLoss
	GameSFPS
	GameShard

	MeName
	MeLoco
	MeRole
	MeSeat
	MeOp
	MeUEC
	MeCrime
	MeDead
	MeDowned
	MeHP
	MeO2
	MeFood
	MeWater
	MeTemp
	MeBPM
	MeGrav
	MePres
	MeTox
	MeEnvTemp
	MeEnvRad
	MeEnvAir
	MeLocPath
	MeLocID
	MeLocJuris
	MeLocArmistice
	MeContractTitle
	MeContractGiver
	MeContractObj
	MeContractDone
	MeContractTotal
	MeContractEnds
	MeContractID
	MeContractRev

	ShipName
	ShipCls
	ShipMfr
	ShipType
	ShipLights
	ShipDoorsOpen
	ShipDoorsLocked
	ShipLanded
	ShipGear
	ShipVTOL
	ShipXform
	ShipSpeed
	ShipH2
	ShipQT
	ShipG
	ShipGMax
	ShipAlt
	ShipRAlt
	ShipVS
	ShipAtm
	ShipHdg
	ShipBoostOn
	ShipBoostOut
	ShipBoostRes
	ShipBoostCrit
	ShipPowerPlants
	ShipPowerEngines
	ShipPowerWeapons
	ShipPowerCoolers
	ShipPowerLife
	ShipPowerGrav
	ShipPowerSensors
	ShipPowerShGen
	ShipPowerShEmit
	ShipShieldsLevel
	ShipShieldsFaces
	ShipHull
	ShipMM
	ShipMMReady
	ShipQState
	ShipQSpool
	ShipQCal
	ShipQDest
	ShipQETA
	ShipQDist
	ShipAnnPwr
	ShipAnnWpn
	ShipAnnThr
	ShipAnnShld
	ShipAnnCool
	ShipAnnQdrv
	ShipAnnRadr
	ShipAnnProx
	ShipAnnHit
	ShipAnnMisl
	ShipIfcsCoupled
	ShipIfcsESP
	ShipIfcsGComp
	ShipIfcsGSafe
	ShipIfcsCruise
	ShipIfcsLimiter
	ShipIfcsProx
	ShipIfcsProxLand
	ShipIfcsStability
	ShipIfcsCore
	ShipIfcsWind
	ShipIfcsCommand
	ShipIfcsLamp

	WeaponsPreset
	WeaponsPresetName
	WeaponsGimbals
	WeaponsStaggered
	WeaponsList
	WeaponsCMDecoy
	WeaponsCMNoise

	// The cargo root: SpoolUp Cargo's view, each leaf a JSON value the core
	// encodes whole (not telemetry; see SetCargo).
	CargoOn
	CargoRun
	CargoNow
	CargoLines
	CargoPlan
	CargoOffer
	CargoFleet
	CargoPrefs
	CargoAsk
	CargoProposals

	NumLeaves
)

// field describes one leaf. Analog leaves (continuous readings) are rounded to
// dec decimals before they are compared or sent, and sent at most 10 times a
// second; discrete leaves (states, flags, counts) go out at once.
type field struct {
	path   string
	analog bool
	dec    int
	// band: a change smaller than this from what was sent isn't sent (a shield
	// charging reports 0.003 steps many times a second); reaching 0 or 1 always is.
	band float64
}

func discrete(path string) field        { return field{path: path, dec: -1} }
func analog(path string, dec int) field { return field{path: path, analog: true, dec: dec} }

// ratio is a 0..1 reading: three decimals, sent when it moved at least a hundredth.
func ratio(path string) field { return field{path: path, analog: true, dec: 3, band: 0.01} }

var fields = [NumLeaves]field{
	LinkGame:       discrete("link.game"),
	LinkTelemetry:  discrete("link.telemetry"),
	LinkActions:    discrete("link.actions"),
	LinkActionsOff: discrete("link.actionsOff"),
	LinkKeys:       discrete("link.keys"),
	LinkFocus:      discrete("link.focus"),
	LinkChannel:    discrete("link.channel"),
	LinkVersion:    discrete("link.version"),

	GameMode:  discrete("game.mode"),
	GameMenu:  discrete("game.menu"),
	GameFPS:   analog("game.fps", 0),
	GamePing:  analog("game.ping", 0),
	GameLoss:  analog("game.loss", 1),
	GameSFPS:  analog("game.sfps", 1),
	GameShard: discrete("game.shard"),

	MeName:          discrete("me.name"),
	MeLoco:          discrete("me.loco"),
	MeRole:          discrete("me.role"),
	MeSeat:          discrete("me.seat"),
	MeOp:            discrete("me.op"),
	MeUEC:           discrete("me.uec"),
	MeCrime:         discrete("me.crime"),
	MeDead:          discrete("me.dead"),
	MeDowned:        discrete("me.downed"),
	MeHP:            ratio("me.hp"),
	MeO2:            ratio("me.o2"),
	MeFood:          ratio("me.food"),
	MeWater:         ratio("me.water"),
	MeTemp:          analog("me.temp", 1),
	MeBPM:           analog("me.bpm", 0),
	MeGrav:          analog("me.grav", 2),
	MePres:          analog("me.pres", 2),
	MeTox:           discrete("me.tox"),
	MeEnvTemp:       analog("me.env.temp", 1),
	MeEnvRad:        analog("me.env.rad", 3),
	MeEnvAir:        discrete("me.env.air"),
	MeLocPath:       discrete("me.loc.path"),
	MeLocID:         discrete("me.loc.id"),
	MeLocJuris:      discrete("me.loc.juris"),
	MeLocArmistice:  discrete("me.loc.armistice"),
	MeContractTitle: discrete("me.contract.title"),
	MeContractGiver: discrete("me.contract.giver"),
	MeContractObj:   discrete("me.contract.obj"),
	MeContractDone:  discrete("me.contract.done"),
	MeContractTotal: discrete("me.contract.total"),
	MeContractEnds:  discrete("me.contract.ends"),
	MeContractID:    discrete("me.contract.id"),
	MeContractRev:   discrete("me.contract.rev"),

	ShipName:          discrete("ship.name"),
	ShipCls:           discrete("ship.cls"),
	ShipMfr:           discrete("ship.mfr"),
	ShipType:          discrete("ship.type"),
	ShipLights:        discrete("ship.lights"),
	ShipDoorsOpen:     discrete("ship.doors.open"),
	ShipDoorsLocked:   discrete("ship.doors.locked"),
	ShipLanded:        discrete("ship.landed"),
	ShipGear:          discrete("ship.gear"),
	ShipVTOL:          discrete("ship.vtol"),
	ShipXform:         discrete("ship.xform"),
	ShipSpeed:         analog("ship.speed", 1),
	ShipH2:            ratio("ship.h2"),
	ShipQT:            ratio("ship.qt"),
	ShipG:             analog("ship.g", 2),
	ShipGMax:          analog("ship.gmax", 2),
	ShipAlt:           analog("ship.alt", 1),
	ShipRAlt:          analog("ship.ralt", 1),
	ShipVS:            analog("ship.vs", 2),
	ShipAtm:           analog("ship.atm", 3),
	ShipHdg:           analog("ship.hdg", 1),
	ShipBoostOn:       discrete("ship.boost.on"),
	ShipBoostOut:      analog("ship.boost.out", 2),
	ShipBoostRes:      ratio("ship.boost.res"),
	ShipBoostCrit:     discrete("ship.boost.crit"),
	ShipPowerPlants:   discrete("ship.power.plants"),
	ShipPowerEngines:  discrete("ship.power.engines"),
	ShipPowerWeapons:  discrete("ship.power.weapons"),
	ShipPowerCoolers:  discrete("ship.power.coolers"),
	ShipPowerLife:     discrete("ship.power.life"),
	ShipPowerGrav:     discrete("ship.power.grav"),
	ShipPowerSensors:  discrete("ship.power.sensors"),
	ShipPowerShGen:    discrete("ship.power.shgen"),
	ShipPowerShEmit:   discrete("ship.power.shemit"),
	ShipShieldsLevel:  ratio("ship.shields.level"),
	ShipShieldsFaces:  ratio("ship.shields.faces"),
	ShipHull:          ratio("ship.hull"),
	ShipMM:            discrete("ship.mm"),
	ShipMMReady:       discrete("ship.mmReady"),
	ShipQState:        discrete("ship.q.state"),
	ShipQSpool:        ratio("ship.q.spool"),
	ShipQCal:          ratio("ship.q.cal"),
	ShipQDest:         discrete("ship.q.dest"),
	ShipQETA:          analog("ship.q.eta", 1),
	ShipQDist:         analog("ship.q.dist", 0),
	ShipAnnPwr:        discrete("ship.ann.pwr"),
	ShipAnnWpn:        discrete("ship.ann.wpn"),
	ShipAnnThr:        discrete("ship.ann.thr"),
	ShipAnnShld:       discrete("ship.ann.shld"),
	ShipAnnCool:       discrete("ship.ann.cool"),
	ShipAnnQdrv:       discrete("ship.ann.qdrv"),
	ShipAnnRadr:       discrete("ship.ann.radr"),
	ShipAnnProx:       discrete("ship.ann.prox"),
	ShipAnnHit:        discrete("ship.ann.hit"),
	ShipAnnMisl:       discrete("ship.ann.misl"),
	ShipIfcsCoupled:   discrete("ship.ifcs.coupled"),
	ShipIfcsESP:       discrete("ship.ifcs.esp"),
	ShipIfcsGComp:     discrete("ship.ifcs.gcomp"),
	ShipIfcsGSafe:     discrete("ship.ifcs.gsafe"),
	ShipIfcsCruise:    discrete("ship.ifcs.cruise"),
	ShipIfcsLimiter:   discrete("ship.ifcs.limiter"),
	ShipIfcsProx:      discrete("ship.ifcs.prox"),
	ShipIfcsProxLand:  discrete("ship.ifcs.proxland"),
	ShipIfcsStability: discrete("ship.ifcs.stability"),
	ShipIfcsCore:      discrete("ship.ifcs.core"),
	ShipIfcsWind:      discrete("ship.ifcs.wind"),
	ShipIfcsCommand:   discrete("ship.ifcs.command"),
	ShipIfcsLamp:      discrete("ship.ifcs.lamp"),

	WeaponsPreset:     discrete("weapons.preset"),
	WeaponsPresetName: discrete("weapons.presetName"),
	WeaponsGimbals:    discrete("weapons.gimbalsLocked"),
	WeaponsStaggered:  discrete("weapons.staggered"),
	WeaponsList:       discrete("weapons.list"),
	WeaponsCMDecoy:    discrete("weapons.cm.decoy"),
	WeaponsCMNoise:    discrete("weapons.cm.noise"),

	CargoOn:        discrete("cargo.on"),
	CargoRun:       discrete("cargo.run"),
	CargoNow:       discrete("cargo.now"),
	CargoLines:     discrete("cargo.lines"),
	CargoPlan:      discrete("cargo.plan"),
	CargoOffer:     discrete("cargo.offer"),
	CargoFleet:     discrete("cargo.fleet"),
	CargoPrefs:     discrete("cargo.prefs"),
	CargoAsk:       discrete("cargo.ask"),
	CargoProposals: discrete("cargo.proposals"),
}

// Roots of the tree, for a client's `want` list. Assumed is not in the leaf
// table: its keys are the catalog's toggle groups.
const (
	RootLink = 1 << iota
	RootGame
	RootMe
	RootShip
	RootWeapons
	RootAssumed
	RootCargo

	// AllRoots is what a client gets when it names none: every root but
	// cargo, which is asked for by name (want: ["cargo"]) so decks that
	// don't show it never receive it.
	AllRoots = RootLink | RootGame | RootMe | RootShip | RootWeapons | RootAssumed
	// EveryRoot includes cargo (snapshots for the Bridge and tests).
	EveryRoot = AllRoots | RootCargo
)

var rootNames = []struct {
	name string
	bit  int
}{{"link", RootLink}, {"game", RootGame}, {"me", RootMe}, {"ship", RootShip}, {"weapons", RootWeapons}, {"assumed", RootAssumed}, {"cargo", RootCargo}}

// RootMask turns a hello's `want` list into a mask; an empty list is all.
func RootMask(want []string) int {
	if len(want) == 0 {
		return AllRoots
	}
	m := 0
	for _, w := range want {
		for _, r := range rootNames {
			if r.name == w {
				m |= r.bit
			}
		}
	}
	if m == 0 {
		return AllRoots
	}
	return m
}

// node is an object or a leaf of the tree. Objects cover leaves [lo, hi).
type node struct {
	name, path string
	leaf       int // -1 for an object
	lo, hi     int
	root       int // RootLink...
	parent     int // index in nodes, -1 for a root
	children   []int
}

var (
	nodes     []node         // roots first in schema order, then depth-first
	roots     []int          // node indexes of link, game, me, ship, weapons
	leafNode  [NumLeaves]int // node of each leaf
	ancestors [NumLeaves][]int
	byPath    map[string]int // path -> node index, for Lookup
)

func init() {
	byPath = map[string]int{}
	var add func(path string, leaf, parent int) int
	add = func(path string, leaf, parent int) int {
		if i, ok := byPath[path]; ok {
			return i
		}
		name := path
		if j := strings.LastIndexByte(path, '.'); j >= 0 {
			name = path[j+1:]
		}
		nodes = append(nodes, node{name: name, path: path, leaf: leaf, lo: NumLeaves, hi: -1, parent: parent})
		i := len(nodes) - 1
		byPath[path] = i
		if parent >= 0 {
			nodes[parent].children = append(nodes[parent].children, i)
		} else {
			roots = append(roots, i)
		}
		return i
	}
	for leaf := 0; leaf < NumLeaves; leaf++ {
		f := fields[leaf]
		if f.path == "" {
			panic(fmt.Sprintf("state: leaf %d has no field", leaf))
		}
		parts := strings.Split(f.path, ".")
		parent := -1
		for depth := 1; depth < len(parts); depth++ {
			parent = add(strings.Join(parts[:depth], "."), -1, parent)
		}
		n := add(f.path, leaf, parent)
		leafNode[leaf] = n
		for p := nodes[n].parent; p >= 0; p = nodes[p].parent {
			ancestors[leaf] = append(ancestors[leaf], p)
		}
		for _, i := range append([]int{n}, ancestors[leaf]...) {
			nodes[i].lo = min(nodes[i].lo, leaf)
			nodes[i].hi = max(nodes[i].hi, leaf+1)
		}
	}
	for i := range nodes {
		n := &nodes[i]
		count := 0
		for leaf := n.lo; leaf < n.hi; leaf++ {
			if strings.HasPrefix(fields[leaf].path+".", n.path+".") {
				count++
			}
		}
		if count != n.hi-n.lo {
			panic("state: the leaves of " + n.path + " are not contiguous")
		}
		top := n.path
		if j := strings.IndexByte(top, '.'); j >= 0 {
			top = top[:j]
		}
		for _, r := range rootNames {
			if r.name == top {
				n.root = r.bit
			}
		}
	}
}

// Paths lists every leaf path, in schema order (for tests and docs).
func Paths() []string {
	out := make([]string, NumLeaves)
	for i := range out {
		out[i] = fields[i].path
	}
	return out
}
