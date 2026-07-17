# Rules

## Unit

A Unit is a group of one ore more "mini", also known as a "miniature".

## Base
Units have a "base size" in mm.

- 25x25mm
  - standard "human" size for minis
  - max unit size 20 minis
  - form in rows of 5, leftover in back rank, left flushed
- 25x50mm
  - cavalry, 4 legged beasts
  - max unit size 10 minis
  - form in rows of 5 as 25x25mm
- 50x50mm
  - large monsters such as trolls or ogres
  - max unit size 3
  - 1 row
- 50x100mm
  - largest monsters, such as dragons
  - always a unit of 1
- 100x50mm
  - artillery and other wide crews
  - always a unit of 1

All units designate one mini as the *officer*.  The officer must be placed in one of the two center positions of the first rank.  As minis are removed due to damage, the officer is never selected
until it is the last one remaining.  The officer should use a different marking or something to indicate which one it is.

## Facing

Units have facing.  This is a simple "X" quadrant with the center of the X being the middle point of the unit, disregarding any incomplete final rows if there are more than one row.  
The front facing quadrant is called "front", the others proceding clockwise are "right", "rear", and "left".

## Terrain

The arena is a battlemap measured in millimeters. Each battlemap defines its own width, height, and terrain zones.

- Rough terrain doubles movement cost only for the portion of a move where the unit overlaps it.
- Water terrain doubles movement cost in the same way unless the unit has Waterwalk.
- Impassable terrain blocks placement, movement, pivot, about face, combat alignment, and pushback or withdraw movement.
- Path terrain is currently visual only.
- Passable obstacles do not block movement, but a unit moving into combat across or into contact with one counts as attacking an enemy behind fortifications.
- Units must remain within the active battlemap bounds. Pushback and withdraw movement stop at the edge of the map.

## Activating

During play, players alternate activating units.  Each unit is activated once before the next turn.

When activated, unless special rules apply, each unit gets 2 actions.  They can use these actions in any order.

- Move, up to the unit's movement limit in a straight line forward, or backwards up to half of the unit's movement.  If this is done a second time in one activation, the movement rate is halved.  A unit with an `M` stat moves `M * 25mm`; otherwise it uses the default `100mm`.
- Pivot, done by pivoting about the officer to any new direction
- About Face - which reorganizes the back line with a full line and moves the officer
- Shoot at one enemy unit with a listed shooting weapon
- Skip - end the current activation's remaining actions

A unit that fails its activation roll may only take one *simple* action during its activation: move, pivot, about face, or skip.

## Move into Combat

When a unit moves into contact with any part of an enemy unit, it initiates a "move into combat".  When this occurs, the attacking unit is reoriented flush, within a small geometry tolerance for angled contact, with the face of the unit they are attacking, centered on the officer of the attacking unit.

When units are "In combat" due to movement, or due to an activation of one of the enemy units already moved into combat with the unit, a "round of combat" is played.

### Round of Combat

- Determine Combat Dice
- Calculate Target Number
- Roll Combat Dice
- Determine Hits
- Apply Hits / Remove Casualties
- Morale Test
- Pushback

#### Determine Combat Dice

Each side has their own set of dice, calculated by taking the CD value from the unit, rolled X times, where X is:
- if the unit is facing forward and the enemy is contacted forward, then X = the number of units in the front rank.
- if the unit is being attacked by an enemy to any other face (left, right, rear), then X = the number of full ranks in the unit

The final CD is always adjusted to be at least 1, regardless of the prior calculation

#### Calculate Target Number

The target number is the number that needs to be met or exceeded on a D10 roll.

Calculation is: Defending unit's Defense stat (D) - Attacking Unit's Attack stat (A) + modifiers.

Modifiers are:
- ranks, only if fighting an enemy in the front facing: -(1 * number-of-full-ranks-in-unit -1)
- attacking left, right or rear: -1
- unit is defending its rear face: +1
- attacking unit is Disordered (a morale effect): +1
- unit is fighting from a lower elevation: +1 <-- this is a no-op for now, since we don't have elevations, but put in a hook for it with a comment
- unit moved into combat with an enemy behind fortifications: +1, detected when the move crosses or contacts a passable obstacle.

#### Roll Combat Dice

- Roll the sets of combat dice for each unit in the fight

#### Determine Hits

Count up the number of hits, which is:
- 1 for each roll that meets or exceeds the target number
- +1 if it meets or exceeds by 5
- +2 (total) if it meets or exceeds by 10

#### Apply hits / Remove Casualties

Each hit removes one point from the "H" value of the minis in a unit.  Most minis have only 1.  Track hits, starting at the highest numbered mini, and removing that mini when its H value hits 0.  A mini with at least 1 H left is fully-functional, but do track it for future calculations.

Always remove the officer last.

#### Morale test

If a unit loses figures, it must make a "Morale Test".

#### Pushback

If a combat round ends without either unit being entirely removed, compare total hits delivered. The side that delivered more hits may push the losing unit up to 150mm in the winner's facing direction, withdraw its own unit 25mm back along that same axis, or decline. The pushed distance is selected along the 150mm pushback control. Pushback and withdrawal stop before the table edge or impassable terrain, ignore rough-ground movement penalties, and chain through contacted units so each contacted unit moves back far enough to keep at least 25mm clearance. If hits are tied, both combat units automatically push back 25mm directly away from each other.

### Morale Tests

The player of a unit needing to make a morale test rolls 2D10 and compares the result to the target number.

Target Number starts at the "A" value for the unit, and is modified as follows:

- casualties: -1 per casualty the unit has suffered
- unit is Disordered: -1
- unit has less than one full rank: -1
- unit has 25x25 bases and has at least two full ranks: +1
- unit has 25x50 bases or 50x50 bases and at least one full rank: +1
- cause of morale test was a shooting attack: +1

Note that a unit-of-one (a champion or large monster) never has any modifiers and must take a morale test whenever it suffers any H damage.

If either die meets or exceeds the target number, the unit passes the test

If it fails, it becomes "Disordered".

If a Disordered unit fails its test, it becomes "Broken" and is removed from the battlefield, counting as a kill for the enemy.

A unit that is completely destroyed is removed and does not take a morale test.

A unit never takes more than one morale test in a turn. If multiple morale triggers would apply, roll only the first test and ignore later morale tests for that unit until the next turn.

A unit becoming "Broken" causes a morale test with no modifiers to friendly units within 8" of the unit.  This can cause a cascade among units owned by the same player.

When only one player has units left on the battlefield, that player wins. If no player has active units left, the game is a draw.

### Disordered Units

- Receive the penalties above
- Have a +1 on their activation values
- when they successfully activate, they remove the disordered status, but can only take a simple action that first round they have reactivated.

# Line of Sight — Pseudo-code Version

```pseudo
function hasLineOfSight(attackingUnit, defendingUnit, desiredFacing):
    # Line of sight is always checked from the attacking unit's officer.
    officerBase = attackingUnit.officer.base

    # The line must remain inside the attacking unit's front arc.
    frontArc = attackingUnit.frontArc

    # Other figures in the officer's own unit do not block line of sight.
    ignoredBlockers = attackingUnit.figures

    if defendingUnit.figureCount == 1:
        return canSeeSingleFigure(
            officerBase,
            defendingUnit.figures[0],
            frontArc,
            ignoredBlockers
        )

    else:
        return canSeeMultiFigureUnit(
            officerBase,
            defendingUnit,
            desiredFacing,
            frontArc,
            ignoredBlockers
        )
```

```pseudo
function canSeeSingleFigure(officerBase, targetFigure, frontArc, ignoredBlockers):
    # The attacker may draw from any point on the officer's base
    # to any point on the target figure's base.

    for each pointA on officerBase:
        for each pointB on targetFigure.base:
            line = drawLine(pointA, pointB)

            if line is inside frontArc
               and line is not blocked by units or blocking terrain,
                   excluding ignoredBlockers:
                return true

    return false
```

```pseudo
function canSeeMultiFigureUnit(officerBase, defendingUnit, desiredFacing, frontArc, ignoredBlockers):
    # For a multi-figure unit, the attacker must see at least half
    # the figures in one facing of the target unit, rounded up.

    facingFigures = defendingUnit.getFiguresInFacing(desiredFacing)

    requiredVisibleFigures = ceiling(count(facingFigures) / 2)

    visibleFigures = 0

    for each figure in facingFigures:
        if canSeeFigureInFacing(
            officerBase,
            figure,
            desiredFacing,
            frontArc,
            ignoredBlockers
        ):
            visibleFigures += 1

    if visibleFigures >= requiredVisibleFigures:
        return true
    else:
        return false
```

```pseudo
function canSeeFigureInFacing(officerBase, targetFigure, desiredFacing, frontArc, ignoredBlockers):
    # A unit may only claim line of sight to a flank
    # if the officer can actually see the flank of a figure.

    visibleArea = targetFigure.getBaseAreaForFacing(desiredFacing)

    for each pointA on officerBase:
        for each pointB on visibleArea:
            line = drawLine(pointA, pointB)

            if line is inside frontArc
               and line is not blocked by units or blocking terrain,
                   excluding ignoredBlockers:
                return true

    return false
```

```pseudo
function isLineBlocked(line, attackingUnit, defendingUnit):
    for each terrainFeature crossed by line:
        # Terrain only blocks line of sight if it completely obscures
        # the relevant target figure or figures.
        if terrainFeature.completelyObscuresTarget(line, defendingUnit):
            return true

    for each unit crossed by line:
        if unit belongs to attackingUnit:
            # Figures in the officer's own unit do not block line of sight.
            continue

        if unit.blocksLineOfSightTo(defendingUnit):
            return true

    return false
```

```pseudo
function blocksLineOfSightTo(blockingUnit, targetUnit):
    # Normal units do not block line of sight to Large or Enormous units
    # unless they have the matching special ability.

    if targetUnit.hasAbility("Enormous"):
        return blockingUnit.hasAbility("Enormous")

    if targetUnit.hasAbility("Large"):
        return blockingUnit.hasAbility("Large")

    # For ordinary-sized targets, other units may block normally,
    # depending on the game's normal obstruction rules.
    return true
```

# Example

```pseudo
# Defending unit: 10 dwarf warriors
# Front rank has 5 figures
# Rear rank has 5 figures
# Left flank has 2 figures
# Right flank has 2 figures

requiredFrontVisible = ceiling(5 / 2) = 3
requiredRearVisible  = ceiling(5 / 2) = 3
requiredLeftVisible  = ceiling(2 / 2) = 1
requiredRightVisible = ceiling(2 / 2) = 1

# Therefore:
# To see the front or rear, the attacker must see at least 3 dwarves.
# To see the left or right flank, the attacker must see at least 1 dwarf.
```

# Flowchart

```mermaid
flowchart TD
    A[Start: Check line of sight] --> B[Use attacking unit's officer as the viewpoint]

    B --> C{Is the defending unit a unit-of-one?}

    C -- Yes --> D[Try to draw a line from any point on officer base to any point on target base]
    D --> E{Line stays inside attacker's front arc?}
    E -- No --> Z[No line of sight]
    E -- Yes --> F{Line crosses blocking units or blocking terrain?}
    F -- No --> Y[Line of sight exists]
    F -- Yes --> Z

    C -- No --> G[Choose the defending unit facing being checked: front, rear, left flank, or right flank]
    G --> H[Count figures in that facing]
    H --> I[Required visible figures = half of facing figures, rounded up]

    I --> J[For each figure in that facing, try to draw a valid line from officer base to that figure's base]
    J --> K{Is the desired facing a flank?}

    K -- Yes --> L[Line must reach the flank side of a figure]
    K -- No --> M[Line may reach the relevant visible base area]

    L --> N{Line stays inside attacker's front arc and is not blocked?}
    M --> N

    N -- Yes --> O[Count that figure as visible]
    N -- No --> P[Do not count that figure]

    O --> Q{Have enough figures been seen?}
    P --> Q

    Q -- Yes --> Y[Line of sight exists]
    Q -- No, more figures remain --> J
    Q -- No, no figures remain --> Z[No line of sight]

    subgraph Blocking Rules
        R[Terrain blocks only if it completely obscures the relevant target figures]
        S[Figures in the officer's own unit never block the officer's line of sight]
        T[Large units block line of sight to or from Large units only]
        U[Enormous units block line of sight to or from Enormous units only]
    end
```

## Shooting

A unit may use an action to shoot at an enemy unit, no unit without a special ability overriding this rule may shoot twice in the same activation.

Only units with a weapon on the list below may shoot, and their range is limited by the weapon they bear.

Units must have line-of-sight on the target unit, unless they have "Indirect Fire" special ability.

### Weapon Range Table

| Weapon | Range (multiples of 25mm) |
|-------|-------|
| Bow | 20 |
| Elf Bow | 22 |
| Sling | 12 |
| Light Catapult | 32 |
| Heavy Catapult | 40 |
| Ballista | 30 |
| Fire Breath | 12 |

Combat dice are determined as in a close combat role, multiplying the CD of the unit by the number of figures in the front rank.
If the enemy unit has the special ability "shielding" subtract one from the combat dice roll, to a minimum of 1.

### Shooting modifiers table

| Situation | Modifier |
|-----------|----------|
| Full ranks in unit | -1 for each after the first rank |
| This is the second action of an activation | +1 |
| Unit is Disordered | +1 |
| Target in Light Cover (bushes, trees, low walls) | +1 |
| Target in Heavy Cover (purpose built fortifications such as castle walls) | +2 |

### Cover

Cover is any kind of terrain feature that partially blocks line of sight and protects a unit.  A unit must be standing behind cover relative to the attacker to be considered in cover.

### Hits for shooting

Applied with the same modifiers as close combat, with high rolls adding hits.

### Casualties

Applied as with close combat, no retaliation.  Any casualties require a morale test as a result of the attack.

## Commanders

All characters with the special ability Command (X) are commanders. Commanders may be added to units of any type or size, subject to maximum unit size limits.  When they are added to a unit, the highest point cost commander in the unit becomes the Officer for that unit, and is subject to the same "last-to-die" and placement rules as a normal Officer.  Commanders may also act as a single-figure-unit, known as a "unit-of-one".

Commanders have these special rules:
- Whenever you make an activation roll or morale test for any friendly unit that contains a figure within 6" of the unit that contains a commander, that unit may roll one extra die (maximum 3 dice, even if the unit is within range of multiple commanders), this includes the unit the commander is a member of
- Units with commanders always use the highest commander activation number, even if the base unit has a lower activation number
- When a unit with a commander is successfully activated, you may immediately attempt to activate another unit that contains a figure within 6" of the unit with the commander that was just activated. The number in the Command (X) ability determines how many additional units the commander may activate. This ability does not cascade, the secondary-activated units do not get to also activate units even if they also contain commander units.
- A player may only use the Command ability of a character in the first unit they attempt to activate, even if they use the Command ability to activate another unit that contains a character with Command. Essentially, you cannot use multiple figures with Command to activate a string of units at the same time. Unless the other player has already activated all of their units, a player may not activate more than 3 units at the same time.

## Champions

A Champion is a unit with the special ability "Champion". Champions may only be added to units of the same race as the unit they are being added to. They take the place of the unit's Officer, and are subject to the same "last-to-die" and placement rules as a normal Officer.

When a Champion is in a unit, one of its Combat Dice is replaced with a Champion Die.  Shielding by an opposing unit never removes the Champion Die.

A Champion Die is exactly the same as a normal die, except that if it hits, it does +1 hit.  If, during hit calculation, it the roll exceeded the target number by 10, then the player may choose to apply all the Champion Die hits to the Officer, instead of to the unit. This might kill a Champion or Commander, and is an exception to the "last-to-die" rule for officers.

If a unit has its officer die, it loses one die from morale and activation tests for the remainder of the combat.
If an officer dies like this, a new figure from the unit becomes the unit's new temporary officer. This temporary officer is subject to the "last-to-die" mechanic, but does not restore the die penalty imposed by the death-of-an-officer event.

## Special Rules

Each of these is activated by the unit having the specific special ability listed in their profile, or by one of their weapons or magic items having the listed special ability.

- Aimed Fire
  - unit may fire at any enemy unit in range and line of sight, not just the closest enemy unit.
- Artillery
  - units may not move and shoot in the same activation, though they 
    may pivot or about-face and shoot.
- Brace
  - Units with Brace, when attacked by Units with Charge, cause their opponents to lose one level of Charge.
- Charge (X)
  - The unit receives -X to its Target Number for all combat in its activation (not defense).
- Courage (X)
  - +X to all morale test results for the unit
- Crew (X)
  - The crew count for an artillery unit with the special ability Artillery.
- Discorporate
  - On a successful activation, instead of the normal 2 actions, the unit may teleport up to 300mm to any other point on the table,
    facing any direction, but no closer than 50mm to any enemy.
- Enormous
  - effects LOS and CD
- Fire Breath 
  - once per activation
  - fire shooting attack with a maximum range of 300mm. Roll 5 Combat Dice, including the Champion Die if applicable.
  - Target may not use Shielding against this attack.
  - Target must make a morale test after this attack, even if they do not suffer casualties, unless immune to morale tests.
- Fire Over
  - Unit may fire over one other unit, maintaining line of sight through it, as long as the skipped unit is within 3" and the line of sight is not blocked by any Large or Enormous models.
- Flying
  - Unit may fly over all terrain without penalty, including friendly or enemy units, as long as they can complete their movement without being in contact with them. They may instead stop in contact with the unit as normal.
- Horrific
  - Enemy units that take morale tests in conflicts with this unit, do so at a 1 die penalty (minimum 1 die for the target)
- Indirect Fire
  - This unit takes a +1 penalty to its Target Number for all shooting attacks when using this ability and does not have to do so.
  - Units with this ability can shoot any (not just the closest) enemy unit in range, regardless of LOS,
    as long as any friendly unit does have LOS on the target.
- Large
  - Affects LOS and CD
- Magic Items
  - This figure may carry magic items.
- Monster
  - always units-of-one
  - cannot be affected by Command units positively or activated by a Command effect.
  - have a Champion die with the same effect as that of the Champion special ability's Champion Die.
- Nimble
  - No penalty for moving through rough ground.
- Poisonous Breath
  - Once per activation only
  - makes a 300mm ranged attack
  - target rolls 5 dice, taking 1 hit for each result lower than the attacking unit's Activation stat
  - target receives -1 F for the rest of the turn, gaining the (poisoned) tag.
  - this never triggers morale tests.
- Shielding (X)
  - During combat, a unit containing figures with Shielding may choose to sacrifice 
    one Combat Die for each level of Shielding it possesses (X), thus forcing the 
    enemy unit to discard an equal number of Combat Dice. Shielding deductions 
    are made after all other factors determining Combat Dice are considered, and 
    they may never lower a unit's Combat Dice below 1. Shielding may only be used 
    by a unit that is not currently active – in other words, the unit initiating the 
    combat cannot use Shielding. Units may not use Shielding during an attack to 
    the unit's flank or rear.
  - Additionally, if a unit containing figures with Shielding is the target of a 
    shooting attack to any facing accept its rear, it may use Shielding to reduce the 
    number of Combat Dice the attacking unit can roll against it by 1 for each level 
    of Shielding it possesses. Again, this cannot reduce the number of Combat Dice 
    below 1. Units cannot use Shielding against shooting attacks from artillery. A unit 
    never has to discard its Champion Die due to Shielding.
- Stone Gaze
  - Whenever a unit containing this figure is activated, even if it fails its activation 
    roll, choose an enemy unit within 12" and line of sight. That unit must roll one 
    die. If the result is lower than the unit's Activation stat, it takes 1 hit. This ability 
    is automatic and does not take an action to use.
- Regenerate (X)
  - Whenever this figure is activated, it gains back Health equal to its regeneration 
    level (X). This ability can never take the figure above its starting Health
- Waterwalk 
  - A unit containing a figure with this ability does not suffer any movement 
    penalties for moving through water.
- Wild Charge
  - When a unit containing this figure is active and engaged in combat, it may use 
    Wild Charge to re-roll any one Combat Die. The controlling player may make this 
    decision after rolling, and may choose which die to re-roll, including the Champion 
    Die. If a player decides to use this ability, their opponent may also choose to 
    reroll one Combat Die of their choosing.
