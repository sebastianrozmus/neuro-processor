package combat

// ActionKind is what a unit does with its turn.
type ActionKind int

const (
	// Wait passes the turn; on the board the unit first walks up to its
	// target, if it names one.
	Wait ActionKind = iota
	// Strike is a plain blow at the target. A monster's strike with no
	// target (-1) picks one at random, as monsters always did.
	Strike
	// Cast uses the power at index Power, aimed at the target.
	Cast
	// Drink uses the potion at index Item.
	Drink
	// Flee tries to leave the fight.
	Flee
	// Step walks one cell by Dir on the board.
	Step
	// Announce declares a heavy blow at the target for the next turn.
	Announce
	// Spare and Execute decide the fate of a monster that surrendered.
	Spare
	Execute
)

// Stance is how a unit holds itself: it changes the damage it deals and
// takes until it changes stance again.
type Stance int

const (
	StanceNone Stance = iota
	// StanceAttack deals a quarter more and takes a quarter more.
	StanceAttack
	// StanceDefend takes half and deals a quarter less.
	StanceDefend
	// StanceDodge lets a nimble unit slip a blow now and then.
	StanceDodge
)

// Action is one decision of a unit.
type Action struct {
	Kind   ActionKind
	Actor  int
	Target int
	// Second is a swarm's second target, -1 for a random one.
	Second int
	Power  int
	Item   int
	// Stance, when set, is taken before the action, free.
	Stance Stance
	// Dir is the step of a Step.
	Dir [2]int
	// Approach, on the board, is the ID of whoever the unit walks up to
	// before it acts; 0 is nobody.
	Approach int
}

// Target-less actions aim at nobody.
const NoTarget = -1
