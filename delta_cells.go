package main

// Cell codec v1 works on the exact same already-personalised runs as f/a.
// The JSON-safe alphabets are disjoint: a..p continues a hexadecimal gap,
// A..P ends it, followed by ordinary cell characters until the next letter.
func packCellRuns(buf []byte, runs [][2]any) (string, []byte) {
	buf = buf[:0]
	if len(runs) == 0 {
		return "", buf
	}
	// The legacy field contributes `"f":[` plus its closing bracket,
	// five delimiters in each [i,"value"], and the separators.
	legacy := 6 + len(runs) - 1
	end := 0
	for _, run := range runs {
		start, value := run[0].(int), run[1].(string)
		indexDigits := 1
		for i := start; i >= 10; i /= 10 {
			indexDigits++
		}
		legacy += 5 + indexDigits + len(value)
		gap := start - end
		for gap >= 16 {
			buf = append(buf, 'a'+byte(gap&15))
			gap >>= 4
		}
		buf = append(buf, 'A'+byte(gap))
		buf = append(buf, value...)
		end = start + len(value)
	}
	// "fg":"..." (or "tr":"...") adds exactly seven bytes. All symbols
	// are unescaped ASCII, so comparing these lengths needs no encoder.
	if 7+len(buf) >= legacy {
		return "", buf
	}
	return string(buf), buf
}
