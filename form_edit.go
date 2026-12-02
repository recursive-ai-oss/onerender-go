package onerender

// editState is one entry of a control's undo history.
type editState struct {
	value    string
	selStart int
	selEnd   int
	selBack  bool
}

// composition is the open input-method composition of a text control.
type composition struct {
	at    int // UTF-16 offset of the composition in the value
	text  string
	caret int
	end   int // length of the replaced selection, when it was not empty
}
