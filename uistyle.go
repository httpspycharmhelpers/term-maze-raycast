package main

type uiBorderChars struct {
	h, v, tl, tr, bl, br rune
}

var uiStyle int

var uiStyleNames = []string{"classic", "bracket", "hash"}

var modUIStyle = -1

var modUIStyles []int

var uiBorders = []uiBorderChars{
	{h: '-', v: '|', tl: '+', tr: '+', bl: '+', br: '+'},
	{h: '-', v: '|', tl: '[', tr: ']', bl: '[', br: ']'},
	{h: '=', v: '#', tl: '#', tr: '#', bl: '#', br: '#'},
}

func activeUIStyle() int {
	if len(modUIStyles) > 0 {
		idx := uiStyle % len(modUIStyles)
		if idx < 0 {
			idx += len(modUIStyles)
		}
		return modUIStyles[idx]
	}
	if modUIStyle >= 0 && modUIStyle < len(uiBorders) {
		return modUIStyle
	}
	if uiStyle < 0 || uiStyle >= len(uiBorders) {
		return 0
	}
	return uiStyle
}

func activeUIStyleLabel() string {
	idx := activeUIStyle()
	if idx >= 0 && idx < len(uiStyleNames) {
		return uiStyleNames[idx]
	}
	return "classic"
}

func currentUIBorder() uiBorderChars {
	return uiBorders[activeUIStyle()]
}

func cycleUIStyle(dir int) {
	n := len(uiStyleNames)
	if len(modUIStyles) > 0 {
		n = len(modUIStyles)
	}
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
