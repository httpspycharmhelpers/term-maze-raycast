package main

type uiBorderChars struct {
	h, v, tl, tr, bl, br rune
}

var uiStyle int

var uiStyleNames = []string{"classic", "bracket", "hash"}

var modUIStyle = -1

var uiBorders = []uiBorderChars{
	{h: '-', v: '|', tl: '+', tr: '+', bl: '+', br: '+'},
	{h: '-', v: '|', tl: '[', tr: ']', bl: '[', br: ']'},
	{h: '=', v: '#', tl: '#', tr: '#', bl: '#', br: '#'},
}

func activeUIStyle() int {
	if modUIStyle >= 0 && modUIStyle < len(uiBorders) {
		return modUIStyle
	}
	if uiStyle < 0 || uiStyle >= len(uiBorders) {
		return 0
	}
	return uiStyle
}

func currentUIBorder() uiBorderChars {
	return uiBorders[activeUIStyle()]
}

func cycleUIStyle(dir int) {
	n := len(uiStyleNames)
	uiStyle = (uiStyle + dir + n) % n
}

func uiStyleByName(name string) int {
	for i, n := range uiStyleNames {
		if n == name {
			return i
		}
	}
	return -1
}
