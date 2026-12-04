package foundation

// SpecialForm identifies expression-level semantics and can grow with future
// forms. IN and IS_NULL are supported. Zero is invalid.
// Recognition does not guarantee evaluation support for every argument list.
type SpecialForm uint8

const (
	SpecialFormIn SpecialForm = iota + 1
	SpecialFormIsNull
)

func (form SpecialForm) IsValid() bool { return form == SpecialFormIn || form == SpecialFormIsNull }

func (form SpecialForm) String() string {
	switch form {
	case SpecialFormIn:
		return "IN"
	case SpecialFormIsNull:
		return "IS_NULL"
	default:
		return "INVALID"
	}
}
