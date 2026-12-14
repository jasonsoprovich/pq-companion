package chatwindow

// Con colors for /con lines (Line.Con). The game colors a /con line by the
// level difference only; the faction wording doesn't change the color.
const (
	ConGreen     = "green"
	ConLightBlue = "lightblue"
	ConBlue      = "blue"
	ConWhite     = "white"
	ConYellow    = "yellow"
	ConRed       = "red"
)

// conBrackets is [highest player level in the bracket, green at a level
// difference <=, light blue at <=], as in EQMacEmu's Mob::GetLevelCon.
// Mirrors frontend/src/lib/conColor.ts.
var conBrackets = [][3]int{
	{8, -5, -4}, {12, -6, -4}, {16, -7, -5}, {20, -8, -6}, {24, -9, -7},
	{28, -10, -8}, {30, -11, -9}, {32, -12, -9}, {36, -13, -10},
	{40, -14, -11}, {44, -16, -12}, {48, -17, -13}, {52, -18, -14},
	{54, -19, -15}, {56, -20, -15}, {60, -21, -16}, {61, -19, -14},
	{62, -17, -12},
}

// LevelCon is the con color of an NPC of npcLevel to a player of
// playerLevel. Classic has no gray: green is the lowest con.
func LevelCon(playerLevel, npcLevel int) string {
	diff := npcLevel - playerLevel
	switch {
	case diff == 0:
		return ConWhite
	case diff >= 3:
		return ConRed
	case diff >= 1:
		return ConYellow
	}
	// Levels 1-7 have no light blue.
	if playerLevel <= 7 {
		if diff <= -4 {
			return ConGreen
		}
		return ConBlue
	}
	green, light := -16, -11
	for _, b := range conBrackets {
		if playerLevel <= b[0] {
			green, light = b[1], b[2]
			break
		}
	}
	switch {
	case diff <= green:
		return ConGreen
	case diff <= light:
		return ConLightBlue
	}
	return ConBlue
}
