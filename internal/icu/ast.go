package icu

// NodeKind identifies the kind of an AST node.
type NodeKind string

const (
	KindLiteral NodeKind = "literal"
	KindVar     NodeKind = "var"
	KindPlural  NodeKind = "plural"
	KindSelect  NodeKind = "select"
	KindPound   NodeKind = "pound"
)

// Node is a single element of an ICU message.
type Node struct {
	Kind NodeKind
	// Literal text for KindLiteral, source form ("#") for KindPound.
	Text string
	// Variable name for KindVar, selector name for KindPlural/KindSelect.
	Name string
	// Plural/select options keyed by selector ("=1", "other", ...).
	Options []Option
	// Offset of a plural argument, e.g. offset:1.
	Offset int
	Pos    int
}

// Option is one branch of a plural or select argument.
type Option struct {
	Selector string
	Nodes    []Node
	Pos      int
}

// Error describes a syntax problem with a position in the source string.
type Error struct {
	Message string `json:"message"`
	Pos     int    `json:"pos"`
}

func (e Error) Error() string { return e.Message }
