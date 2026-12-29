package formula

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caelyreth/untie/display"

	"github.com/nsgo-dev/nsgo-rich/formula/locales"
)

// speak says a formula's description in m's language, as Untie's English speech says it, with the words from the catalogs: its literal letters, digits and text stay as written.
func speak(m locales.Messages, d *display.AltDescription) string {
	if d == nil {
		return m.Formula()
	}
	s := speaker{m}
	out := s.node(&d.Root)
	for i := range d.Tags {
		tag := &d.Tags[i]
		if tag.Suppressed || tag.Body == nil || tag.Line != display.FormulaTagLine {
			continue
		}
		out = join2(out, m.Equation(s.node(tag.Body)))
	}
	if strings.TrimSpace(out) == "" {
		return m.Formula()
	}
	return out
}

type speaker struct{ m locales.Messages }

// join2 joins two words with a space, leaving out empty ones.
func join2(a, b string) string {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + " " + b
	}
}

// join3 joins three words with a space, leaving out empty ones.
func join3(a, b, c string) string {
	a, b, c = strings.TrimSpace(a), strings.TrimSpace(b), strings.TrimSpace(c)
	switch {
	case a == "":
		return join2(b, c)
	case b == "":
		if c == "" {
			return a
		}
		return a + " " + c
	case c == "":
		return a + " " + b
	default:
		return a + " " + b + " " + c
	}
}

// part returns n's child in role, or nil when absent.
func part(n *display.AltNode, role display.AltPartRole) *display.AltNode {
	for i := range n.Parts {
		if n.Parts[i].Role == role {
			return &n.Parts[i].Node
		}
	}
	return nil
}

// partSpeech says n's child in role, or "" without one.
func (s speaker) part(n *display.AltNode, role display.AltPartRole) string {
	if c := part(n, role); c != nil {
		return s.node(c)
	}
	return ""
}

// literal returns the text of a node that is one character or word as written, as an exponent's 2.
func literal(n *display.AltNode) string {
	for n.Kind == display.AltKindRow && len(n.Parts) == 1 {
		n = &n.Parts[0].Node
	}
	switch n.Kind {
	case display.AltKindGlyph, display.AltKindText, display.AltKindOperator:
		return strings.TrimSpace(n.Text)
	}
	return ""
}

func (s speaker) node(n *display.AltNode) string {
	m := s.m
	switch n.Kind {
	case display.AltKindRow:
		if len(n.Parts) == 0 {
			return ""
		}
		if len(n.Parts) == 1 {
			return strings.TrimSpace(s.node(&n.Parts[0].Node))
		}
		if k0 := n.Parts[0].Node.Kind; k0 == display.AltKindOperator || k0 == display.AltKindSpace {
			if name, ok := operatorNameRow(m, n); ok {
				return name
			}
		}
		if len(n.Parts) == 2 {
			if number := numberAt(n.Parts, 0); len(number) == 2 {
				return number
			}
			w0 := strings.TrimSpace(s.node(&n.Parts[0].Node))
			w1 := strings.TrimSpace(s.node(&n.Parts[1].Node))
			switch {
			case w0 == "":
				return w1
			case w1 == "":
				return w0
			default:
				return w0 + " " + w1
			}
		}
		var partsBuf [16]string
		words := partsBuf[:0]
		total := 0
		for i := 0; i < len(n.Parts); i++ {
			var w string
			if number := numberAt(n.Parts, i); number != "" {
				// A number's digits read as the number, as 16.7.
				w = number
				i += len(number) - 1
			} else {
				w = strings.TrimSpace(s.node(&n.Parts[i].Node))
			}
			if w == "" {
				continue
			}
			words = append(words, w)
			total += len(w)
		}
		switch len(words) {
		case 0:
			return ""
		case 1:
			return words[0]
		case 2:
			return words[0] + " " + words[1]
		case 3:
			return words[0] + " " + words[1] + " " + words[2]
		default:
			var b strings.Builder
			b.Grow(total + len(words) - 1)
			b.WriteString(words[0])
			for _, w := range words[1:] {
				b.WriteByte(' ')
				b.WriteString(w)
			}
			return b.String()
		}
	case display.AltKindGlyph, display.AltKindSizedDelimiter:
		if n.Text == "." && n.Kind == display.AltKindSizedDelimiter {
			return ""
		}
		return s.variant(n.Variant, s.glyph(n.Text))
	case display.AltKindText:
		return n.Text
	case display.AltKindOperator:
		if name, ok := operatorNameOp(m, n.Text); ok {
			return name
		}
		return s.glyph(n.Text)
	case display.AltKindFraction:
		var numNode, denNode *display.AltNode
		for i := range n.Parts {
			switch n.Parts[i].Role {
			case display.AltPartNumerator:
				if numNode == nil {
					numNode = &n.Parts[i].Node
				}
			case display.AltPartDenominator:
				if denNode == nil {
					denNode = &n.Parts[i].Node
				}
			}
		}
		var num, den string
		if numNode != nil {
			num = s.node(numNode)
		}
		if denNode != nil {
			den = s.node(denNode)
		}
		switch {
		case n.FractionRole == display.AltFractionBinomial:
			return m.Binomial(num, den)
		case n.FractionStyle == display.AltFractionHorizontal:
			return m.DividedBy(num, den)
		}
		return m.Fraction(num, den)
	case display.AltKindRadical:
		var radNode, idxNode *display.AltNode
		for i := range n.Parts {
			switch n.Parts[i].Role {
			case display.AltPartRadicand:
				if radNode == nil {
					radNode = &n.Parts[i].Node
				}
			case display.AltPartIndex:
				if idxNode == nil {
					idxNode = &n.Parts[i].Node
				}
			}
		}
		var radicand string
		if radNode != nil {
			radicand = s.node(radNode)
		}
		if idxNode == nil {
			return m.SquareRoot(radicand)
		}
		lit := literal(idxNode)
		switch {
		case lit == "2":
			return m.SquareRoot(radicand)
		case lit == "3":
			return m.CubeRoot(radicand)
		case lit == "4":
			return m.FourthRoot(radicand)
		}
		idxSpeech := s.node(idxNode)
		if lit == "" && idxSpeech == "" {
			return m.SquareRoot(radicand)
		}
		return m.Root(idxSpeech, radicand)
	case display.AltKindScripts:
		return s.scripts(n)
	case display.AltKindFenced:
		var openNode, contentNode, closeNode *display.AltNode
		for i := range n.Parts {
			switch n.Parts[i].Role {
			case display.AltPartOpen:
				if openNode == nil {
					openNode = &n.Parts[i].Node
				}
			case display.AltPartContent:
				if contentNode == nil {
					contentNode = &n.Parts[i].Node
				}
			case display.AltPartClose:
				if closeNode == nil {
					closeNode = &n.Parts[i].Node
				}
			}
		}
		var openS, contentS, closeS string
		if openNode != nil {
			openS = s.node(openNode)
		}
		if contentNode != nil {
			contentS = s.node(contentNode)
		}
		if closeNode != nil {
			closeS = s.node(closeNode)
		}
		return join3(openS, contentS, closeS)
	case display.AltKindAccent:
		body := s.part(n, display.AltPartBody)
		var mark string
		if accent := part(n, display.AltPartAccent); accent != nil {
			mark = literal(accent)
		}
		name := accentName(m, mark)
		if name == "" {
			name = m.AccentMark(mark)
		}
		if n.Position == display.AltPositionBelow && !underMark(mark) {
			return m.AccentBelow(body, name)
		}
		return m.Accent(body, name)
	case display.AltKindLine:
		body := s.part(n, display.AltPartBody)
		if n.Position == display.AltPositionBelow {
			return m.Underline(body)
		}
		return m.Overline(body)
	case display.AltKindCancel:
		body := s.part(n, display.AltPartBody)
		switch {
		case n.CancelRole == display.AltCancelNegation:
			return m.Negated(body)
		case n.CancelRole == display.AltCancelSlashed:
			return m.Slashed(body)
		case hasFlag(n, display.AltFlagCross):
			return m.CrossedOut(body)
		case hasFlag(n, display.AltFlagInverted):
			return m.CanceledBackslash(body)
		}
		return m.Canceled(body)
	case display.AltKindTable:
		rows := s.rows(n.Rows, true)
		switch n.TableRole {
		case display.AltTableArray:
			return m.Array(len(n.Rows), rows)
		case display.AltTableCases:
			return m.Cases(len(n.Rows), rows)
		case display.AltTableVector:
			return m.Vector(len(n.Rows), rows)
		}
		return m.Matrix(len(n.Rows), rows)
	case display.AltKindMultiline:
		return m.Multiline(s.rows(n.Rows, false))
	case display.AltKindBox:
		return m.Boxed(s.part(n, display.AltPartBody))
	case display.AltKindPhantom:
		// Nothing shows of it.
		return ""
	case display.AltKindStyle, display.AltKindOverlay, display.AltKindRaise, display.AltKindColor:
		return s.part(n, display.AltPartBody)
	case display.AltKindError:
		return m.Error(n.Text)
	case display.AltKindPlaceholder:
		return m.Missing()
	}
	// Spaces, breaks and alignment points read as nothing.
	return ""
}

// scripts says a base with scripts or limits.
func (s speaker) scripts(n *display.AltNode) string {
	m := s.m
	var baseNode, top, bottom, bottomLeft, topLeft, bottomRight, topRight *display.AltNode
	for i := range n.Parts {
		switch n.Parts[i].Role {
		case display.AltPartBase:
			if baseNode == nil {
				baseNode = &n.Parts[i].Node
			}
		case display.AltPartTop:
			if top == nil {
				top = &n.Parts[i].Node
			}
		case display.AltPartBottom:
			if bottom == nil {
				bottom = &n.Parts[i].Node
			}
		case display.AltPartBottomLeft:
			if bottomLeft == nil {
				bottomLeft = &n.Parts[i].Node
			}
		case display.AltPartTopLeft:
			if topLeft == nil {
				topLeft = &n.Parts[i].Node
			}
		case display.AltPartBottomRight:
			if bottomRight == nil {
				bottomRight = &n.Parts[i].Node
			}
		case display.AltPartTopRight:
			if topRight == nil {
				topRight = &n.Parts[i].Node
			}
		}
	}
	var base string
	if baseNode != nil {
		base = s.node(baseNode)
	}
	out := base
	switch n.ScriptRole {
	case display.AltScriptLimits:
		switch {
		case top != nil && bottom != nil:
			out = m.Limits(base, s.node(bottom), s.node(top))
		case bottom != nil:
			out = m.LowerLimit(base, s.node(bottom))
		case top != nil:
			out = m.UpperLimit(base, s.node(top))
		}
	case display.AltScriptOverlay:
		switch {
		case top != nil && bottom != nil:
			out = m.AboveAndBelow(base, s.node(top), s.node(bottom))
		case top != nil:
			out = m.Above(base, s.node(top))
		case bottom != nil:
			out = m.Below(base, s.node(bottom))
		}
	case display.AltScriptBraceLabel:
		if top != nil {
			out = m.Labeled(base, s.node(top))
		}
		if bottom != nil {
			out = m.Labeled(out, s.node(bottom))
		}
	default:
		// Scripts over and under an ordinary base are its superscript and subscript.
		if bottom != nil {
			out = m.Subscript(out, s.node(bottom))
		}
		if top != nil {
			out = s.power(out, top)
		}
	}
	if bottomLeft != nil {
		if left := s.node(bottomLeft); left != "" {
			out = m.PreSubscript(out, left)
		}
	}
	if topLeft != nil {
		if left := s.node(topLeft); left != "" {
			out = m.PreSuperscript(out, left)
		}
	}
	if bottomRight != nil {
		if sub := s.node(bottomRight); sub != "" {
			out = m.Subscript(out, sub)
		}
	}
	if topRight != nil {
		out = s.power(out, topRight)
	}
	return out
}

// power says base raised to exponent.
func (s speaker) power(base string, exponent *display.AltNode) string {
	switch literal(exponent) {
	case "2":
		return s.m.Squared(base)
	case "3":
		return s.m.Cubed(base)
	}
	return s.m.Power(base, s.node(exponent))
}

// rows says a table's or a multiline formula's rows, cells apart where cells.
func (s speaker) rows(rows []display.AltRow, cells bool) string {
	if len(rows) == 0 {
		return ""
	}
	m := s.m
	sep := " "
	if cells {
		sep = m.CellSeparator()
	}
	rowSep := m.RowSeparator()
	var rowBuf [8]string
	spokenRows := rowBuf[:0]
	totalOut := 0
	var cellBuf [8]string
	for i := range rows {
		items := rows[i].Items
		cellWords := cellBuf[:0]
		cellBytes := 0
		empty := 0
		for j := range items {
			w := s.node(&items[j])
			if w == "" && cells {
				w = m.EmptyCell()
				empty++
			}
			if w != "" {
				cellWords = append(cellWords, w)
				cellBytes += len(w)
			}
		}
		var text string
		switch {
		case len(cellWords) == 0 || cells && empty == len(items):
			text = m.EmptyRow()
		case len(cellWords) == 1:
			text = cellWords[0]
		case len(cellWords) == 2:
			text = cellWords[0] + sep + cellWords[1]
		case len(cellWords) == 3:
			text = cellWords[0] + sep + cellWords[1] + sep + cellWords[2]
		default:
			var cb strings.Builder
			cb.Grow(cellBytes + (len(cellWords)-1)*len(sep))
			cb.WriteString(cellWords[0])
			for _, w := range cellWords[1:] {
				cb.WriteString(sep)
				cb.WriteString(w)
			}
			text = cb.String()
		}
		r := m.Row(i+1, text)
		spokenRows = append(spokenRows, r)
		totalOut += len(r)
	}
	switch len(spokenRows) {
	case 1:
		return spokenRows[0]
	case 2:
		return spokenRows[0] + rowSep + spokenRows[1]
	case 3:
		return spokenRows[0] + rowSep + spokenRows[1] + rowSep + spokenRows[2]
	default:
		var out strings.Builder
		out.Grow(totalOut + (len(spokenRows)-1)*len(rowSep))
		out.WriteString(spokenRows[0])
		for _, r := range spokenRows[1:] {
			out.WriteString(rowSep)
			out.WriteString(r)
		}
		return out.String()
	}
}

// glyph says a character: by its name, as itself when it is letters and digits, else as a symbol.
func (s speaker) glyph(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	// Fast path for single ASCII characters (letters, digits, common math operators).
	if len(text) == 1 {
		b := text[0]
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') {
			return text
		}
		switch b {
		case '+':
			return s.m.SymPlus()
		case '-':
			return s.m.SymMinus()
		case '=':
			return s.m.SymEquals()
		case '(':
			return s.m.SymLeftParenthesis()
		case ')':
			return s.m.SymRightParenthesis()
		case ',':
			return s.m.SymComma()
		case '.':
			return s.m.SymPoint()
		case '*':
			return s.m.SymAsterisk()
		case '/':
			return s.m.SymSlash()
		case '<':
			return s.m.SymLessThan()
		case '>':
			return s.m.SymGreaterThan()
		case '[':
			return s.m.SymLeftBracket()
		case ']':
			return s.m.SymRightBracket()
		case '{':
			return s.m.SymLeftBrace()
		case '}':
			return s.m.SymRightBrace()
		case '|':
			return s.m.SymVerticalBar()
		case ':':
			return s.m.SymColon()
		case ';':
			return s.m.SymSemicolon()
		case '!':
			return s.m.SymFactorial()
		case '?':
			return s.m.SymQuestionMark()
		case '%':
			return s.m.SymPercent()
		}
		return s.m.Symbol(text)
	}
	// A variation selector says nothing of its own.
	if _, n1 := utf8.DecodeRuneInString(text); n1 < len(text) {
		r2, n2 := utf8.DecodeRuneInString(text[n1:])
		if n1+n2 == len(text) && r2 >= '\ufe00' && r2 <= '\ufe0f' {
			text = text[:n1]
		}
	}
	switch text {
	case "−":
		return s.m.SymMinus()
	case "∞":
		return s.m.SymInfinity()
	case "∑":
		return s.m.SymSum()
	case "∫":
		return s.m.SymIntegral()
	case "∂":
		return s.m.SymPartial()
	case "→":
		return s.m.SymRightArrow()
	case "×":
		return s.m.SymTimes()
	case "·", "⋅":
		return s.m.SymDot()
	case "≤", "≦":
		return s.m.SymLessOrEqual()
	case "≥", "≧":
		return s.m.SymGreaterOrEqual()
	case "≠":
		return s.m.SymNotEqual()
	case "±":
		return s.m.SymPlusMinus()
	case "≈":
		return s.m.SymApproximately()
	case "∈":
		return s.m.SymElementOf()
	case "∏":
		return s.m.SymProduct()
	case "∇":
		return s.m.SymNabla()
	case "√":
		return s.m.SymSquareRootSign()
	}
	if f, ok := symbolNames[text]; ok {
		return f(s.m)
	}
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return s.m.Symbol(text)
		}
	}
	return text
}

// variant says a letter in a math alphabet that tells it apart, as ℝ's double-struck R.
func (s speaker) variant(v display.AltVariant, letter string) string {
	if letter == "" {
		return ""
	}
	switch v {
	case display.AltVariantDoubleStruck:
		return s.m.DoubleStruck(letter)
	case display.AltVariantBold, display.AltVariantBoldItalic, display.AltVariantBoldSans:
		return s.m.Bold(letter)
	case display.AltVariantScript, display.AltVariantBoldScript:
		return s.m.Script(letter)
	case display.AltVariantFraktur, display.AltVariantBoldFraktur:
		return s.m.Fraktur(letter)
	}
	return letter
}

func isDigitPart(parts []display.AltPart, k int) bool {
	if k >= len(parts) {
		return false
	}
	n := &parts[k].Node
	return n.Kind == display.AltKindGlyph && len(n.Text) == 1 && n.Text[0] >= '0' && n.Text[0] <= '9' && n.Variant == ""
}

const twoDigitNumbers = "" +
	"00010203040506070809" +
	"10111213141516171819" +
	"20212223242526272829" +
	"30313233343536373839" +
	"40414243444546474849" +
	"50515253545556575859" +
	"60616263646566676869" +
	"70717273747576777879" +
	"80818283848586878889" +
	"90919293949596979899"

// numberAt returns the number whose digits, one a part, start at parts[i]: digits with at most one decimal point between them; "" when parts[i] is no digit.
func numberAt(parts []display.AltPart, i int) string {
	if !isDigitPart(parts, i) {
		return ""
	}
	// Fast path for a single-digit number (avoids strings.Builder allocation).
	if !isDigitPart(parts, i+1) && !(i+2 < len(parts) && parts[i+1].Node.Kind == display.AltKindGlyph && parts[i+1].Node.Text == "." && isDigitPart(parts, i+2)) {
		return parts[i].Node.Text
	}
	// Pre-scan exact length to allocate once (or zero-alloc for 2-digit integers).
	end := i
	point := false
	for end < len(parts) {
		if isDigitPart(parts, end) {
			end++
		} else if !point && parts[end].Node.Kind == display.AltKindGlyph && parts[end].Node.Text == "." && isDigitPart(parts, end+1) {
			point = true
			end++
		} else {
			break
		}
	}
	if !point && end-i == 2 {
		idx := (int(parts[i].Node.Text[0]-'0')*10 + int(parts[i+1].Node.Text[0]-'0')) * 2
		return twoDigitNumbers[idx : idx+2]
	}
	var b strings.Builder
	b.Grow(end - i)
	for k := i; k < end; k++ {
		b.WriteByte(parts[k].Node.Text[0])
	}
	return b.String()
}

func hasFlag(n *display.AltNode, f display.AltFlag) bool {
	return slices.Contains(n.Flags, f)
}

// underMark reports whether mark is one that is under what it marks by name, as an underbrace.
func underMark(mark string) bool {
	return strings.ContainsAny(mark, "⏟⎵⏝⏡")
}

// accentName names an accent by its mark, "" for one without a name.
func accentName(m locales.Messages, mark string) string {
	for _, r := range mark {
		switch r {
		case '̂', '^', 'ˆ', '⌃':
			return m.AccentHat()
		case '̄', '¯', '-', '−', '―':
			return m.AccentBar()
		case '̃', '~', '˜', '∼':
			return m.AccentTilde()
		case '̇', '.', '⋅':
			return m.AccentDot()
		case '̈', '¨':
			return m.AccentDoubleDot()
		case '⃗', '→':
			return m.AccentVector()
		case '́', '´':
			return m.AccentAcute()
		case '̀', '`':
			return m.AccentGrave()
		case '̆', '˘':
			return m.AccentBreve()
		case '̌', 'ˇ':
			return m.AccentCaron()
		case '̊', '∘', '○':
			return m.AccentRing()
		case '̧', '¸':
			return m.AccentCedilla()
		case '̨', '˛':
			return m.AccentOgonek()
		case '̋', '˝':
			return m.AccentDoubleAcute()
		case '⏞':
			return m.Overbrace()
		case '⏟':
			return m.Underbrace()
		case '⎴':
			return m.Overbracket()
		case '⎵':
			return m.Underbracket()
		case '⏜':
			return m.Overparen()
		case '⏝':
			return m.Underparen()
		case '⏠':
			return m.Overshell()
		case '⏡':
			return m.Undershell()
		}
	}
	return ""
}

// symbolNames name the characters a formula says by name.
var symbolNames = map[string]func(locales.Messages) string{
	"+": locales.Messages.SymPlus,
	"-": locales.Messages.SymMinus,
	"−": locales.Messages.SymMinus,
	"*": locales.Messages.SymAsterisk,
	"/": locales.Messages.SymSlash,
	"=": locales.Messages.SymEquals,
	"≠": locales.Messages.SymNotEqual,
	"<": locales.Messages.SymLessThan,
	">": locales.Messages.SymGreaterThan,
	"≤": locales.Messages.SymLessOrEqual,
	"≥": locales.Messages.SymGreaterOrEqual,
	"≦": locales.Messages.SymLessOrEqual,
	"≧": locales.Messages.SymGreaterOrEqual,
	"≈": locales.Messages.SymApproximately,
	"≉": locales.Messages.SymNotApproximately,
	"≡": locales.Messages.SymEquivalent,
	"≢": locales.Messages.SymNotEquivalent,
	"≅": locales.Messages.SymCongruent,
	"∼": locales.Messages.SymSimilar,
	"≁": locales.Messages.SymNotSimilar,
	"±": locales.Messages.SymPlusMinus,
	"∓": locales.Messages.SymMinusPlus,
	"×": locales.Messages.SymTimes,
	"·": locales.Messages.SymDot,
	"⋅": locales.Messages.SymDot,
	"÷": locales.Messages.SymDividedSign,
	"∞": locales.Messages.SymInfinity,
	"∑": locales.Messages.SymSum,
	"∏": locales.Messages.SymProduct,
	"∐": locales.Messages.SymCoproduct,
	"∫": locales.Messages.SymIntegral,
	"∬": locales.Messages.SymDoubleIntegral,
	"∭": locales.Messages.SymTripleIntegral,
	"∮": locales.Messages.SymContourIntegral,
	"∂": locales.Messages.SymPartial,
	"∇": locales.Messages.SymNabla,
	"√": locales.Messages.SymSquareRootSign,
	"∀": locales.Messages.SymForAll,
	"∃": locales.Messages.SymExists,
	"∄": locales.Messages.SymNotExists,
	"∈": locales.Messages.SymElementOf,
	"∉": locales.Messages.SymNotElementOf,
	"∋": locales.Messages.SymContains,
	"∌": locales.Messages.SymNotContains,
	"∩": locales.Messages.SymIntersection,
	"∪": locales.Messages.SymUnion,
	"∧": locales.Messages.SymAnd,
	"∨": locales.Messages.SymOr,
	"¬": locales.Messages.SymNot,
	"→": locales.Messages.SymRightArrow,
	"←": locales.Messages.SymLeftArrow,
	"↔": locales.Messages.SymLeftRightArrow,
	"⇒": locales.Messages.SymImplies,
	"⇐": locales.Messages.SymImpliedBy,
	"⇔": locales.Messages.SymIfAndOnlyIf,
	"↦": locales.Messages.SymMapsTo,
	"↑": locales.Messages.SymUpArrow,
	"↓": locales.Messages.SymDownArrow,
	"⊂": locales.Messages.SymSubset,
	"⊆": locales.Messages.SymSubsetOrEqual,
	"⊃": locales.Messages.SymSuperset,
	"⊇": locales.Messages.SymSupersetOrEqual,
	"⊄": locales.Messages.SymNotSubset,
	"⊈": locales.Messages.SymNotSubsetOrEqual,
	"⊥": locales.Messages.SymPerpendicular,
	"∥": locales.Messages.SymParallel,
	"∠": locales.Messages.SymAngle,
	"∘": locales.Messages.SymComposed,
	"′": locales.Messages.SymPrime,
	"″": locales.Messages.SymDoublePrime,
	"‴": locales.Messages.SymTriplePrime,
	"(": locales.Messages.SymLeftParenthesis,
	")": locales.Messages.SymRightParenthesis,
	"[": locales.Messages.SymLeftBracket,
	"]": locales.Messages.SymRightBracket,
	"{": locales.Messages.SymLeftBrace,
	"}": locales.Messages.SymRightBrace,
	"|": locales.Messages.SymVerticalBar,
	"‖": locales.Messages.SymDoubleVerticalBar,
	"⟨": locales.Messages.SymLeftAngle,
	"⟩": locales.Messages.SymRightAngle,
	"⌈": locales.Messages.SymLeftCeiling,
	"⌉": locales.Messages.SymRightCeiling,
	"⌊": locales.Messages.SymLeftFloor,
	"⌋": locales.Messages.SymRightFloor,
	",": locales.Messages.SymComma,
	".": locales.Messages.SymPoint,
	":": locales.Messages.SymColon,
	";": locales.Messages.SymSemicolon,
	"!": locales.Messages.SymFactorial,
	"?": locales.Messages.SymQuestionMark,
	"%": locales.Messages.SymPercent,
	"…": locales.Messages.SymEllipsis,
	"⋯": locales.Messages.SymEllipsis,
	"∅": locales.Messages.SymEmptySet,
}

// operatorNameOp says an operator node's text by name if it is a named operator.
func operatorNameOp(m locales.Messages, text string) (string, bool) {
	switch text {
	case "sin":
		return m.OpSin(), true
	case "cos":
		return m.OpCos(), true
	case "tan":
		return m.OpTan(), true
	case "log":
		return m.OpLog(), true
	case "ln":
		return m.OpLn(), true
	case "exp":
		return m.OpExp(), true
	case "lim":
		return m.OpLim(), true
	case "max":
		return m.OpMax(), true
	case "min":
		return m.OpMin(), true
	case "sup":
		return m.OpSup(), true
	case "inf":
		return m.OpInf(), true
	case "det":
		return m.OpDet(), true
	case "liminf":
		return m.OpLiminf(), true
	case "limsup":
		return m.OpLimsup(), true
	}
	if f, ok := operatorNames[text]; ok {
		return f(m), true
	}
	// Untie writes some names with a thin space, as lim inf and arg max.
	var buf [32]byte
	out := buf[:0]
	hasSpace := false
	for _, r := range text {
		if unicode.IsSpace(r) {
			hasSpace = true
			continue
		}
		out = utf8.AppendRune(out, r)
	}
	if !hasSpace {
		return "", false
	}
	if f, ok := operatorNames[string(out)]; ok {
		return f(m), true
	}
	return "", false
}

// operatorNameRow says a row of operator words (e.g. lim inf) by name.
func operatorNameRow(m locales.Messages, n *display.AltNode) (string, bool) {
	words := 0
	for i := range n.Parts {
		switch n.Parts[i].Node.Kind {
		case display.AltKindOperator:
			words++
		case display.AltKindSpace:
		default:
			return "", false
		}
	}
	if words < 2 {
		return "", false
	}
	var buf [32]byte
	out := buf[:0]
	for i := range n.Parts {
		p := &n.Parts[i].Node
		if p.Kind != display.AltKindOperator {
			continue
		}
		for _, r := range p.Text {
			if !unicode.IsSpace(r) {
				out = utf8.AppendRune(out, r)
			}
		}
	}
	if f, ok := operatorNames[string(out)]; ok {
		return f(m), true
	}
	return "", false
}

// operatorNames name the operators a formula says by name, as sin's sine, with the other spellings Untie knows of the same ones, as tg's tangent.
var operatorNames = map[string]func(locales.Messages) string{
	"sin":     locales.Messages.OpSin,
	"cos":     locales.Messages.OpCos,
	"tan":     locales.Messages.OpTan,
	"cot":     locales.Messages.OpCot,
	"sec":     locales.Messages.OpSec,
	"csc":     locales.Messages.OpCsc,
	"sinh":    locales.Messages.OpSinh,
	"cosh":    locales.Messages.OpCosh,
	"tanh":    locales.Messages.OpTanh,
	"log":     locales.Messages.OpLog,
	"ln":      locales.Messages.OpLn,
	"exp":     locales.Messages.OpExp,
	"lim":     locales.Messages.OpLim,
	"max":     locales.Messages.OpMax,
	"min":     locales.Messages.OpMin,
	"sup":     locales.Messages.OpSup,
	"inf":     locales.Messages.OpInf,
	"arg":     locales.Messages.OpArg,
	"det":     locales.Messages.OpDet,
	"gcd":     locales.Messages.OpGcd,
	"lcm":     locales.Messages.OpLcm,
	"mod":     locales.Messages.OpMod,
	"ker":     locales.Messages.OpKer,
	"dim":     locales.Messages.OpDim,
	"rank":    locales.Messages.OpRank,
	"argmax":  locales.Messages.OpArgmax,
	"argmin":  locales.Messages.OpArgmin,
	"arcsin":  locales.Messages.OpArcsin,
	"arccos":  locales.Messages.OpArccos,
	"arctan":  locales.Messages.OpArctan,
	"arccot":  locales.Messages.OpArccot,
	"coth":    locales.Messages.OpCoth,
	"sech":    locales.Messages.OpSech,
	"csch":    locales.Messages.OpCsch,
	"deg":     locales.Messages.OpDeg,
	"hom":     locales.Messages.OpHom,
	"lg":      locales.Messages.OpLg,
	"liminf":  locales.Messages.OpLiminf,
	"limsup":  locales.Messages.OpLimsup,
	"Pr":      locales.Messages.OpPr,
	"plim":    locales.Messages.OpPlim,
	"injlim":  locales.Messages.OpInjlim,
	"projlim": locales.Messages.OpProjlim,
	"sinc":    locales.Messages.OpSinc,
	"id":      locales.Messages.OpId,
	"im":      locales.Messages.OpIm,
	"tr":      locales.Messages.OpTr,
	// Other spellings, as Russian texts write them.
	"tg":     locales.Messages.OpTan,
	"ctg":    locales.Messages.OpCot,
	"cotg":   locales.Messages.OpCot,
	"cosec":  locales.Messages.OpCsc,
	"sh":     locales.Messages.OpSinh,
	"ch":     locales.Messages.OpCosh,
	"th":     locales.Messages.OpTanh,
	"cth":    locales.Messages.OpCoth,
	"arctg":  locales.Messages.OpArctan,
	"arcctg": locales.Messages.OpArccot,
}
