package sim

// The first eight swatches preserve the pre-existing seat colours. New
// lobbies can assign any of ten. A copied slice keeps the API read-only.
var playerPalette = [...]PlayerColor{
	{"#59dfc6", "Бирюзовый"},
	{"#ff785e", "Красный"},
	{"#9a92ff", "Фиолетовый"},
	{"#e5c558", "Жёлтый"},
	{"#70bfff", "Голубой"},
	{"#f08dcc", "Розовый"},
	{"#abdb68", "Зелёный"},
	{"#ffa65d", "Оранжевый"},
	{"#f5f5ee", "Белый"},
	{"#5276da", "Синий"},
}

func PlayerPalette() []PlayerColor { return append([]PlayerColor(nil), playerPalette[:]...) }
func PlayerColorValid(hex string) bool {
	for _, c := range playerPalette {
		if c.Hex == hex {
			return true
		}
	}
	return false
}
