package screen

type Cursor struct {
	Row int
	Col int
}

func (c Cursor) Equals(other Cursor) bool {
	return c.Row == other.Row && c.Col == other.Col
}
