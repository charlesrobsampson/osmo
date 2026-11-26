package layout

// Swap returns a tree with the panes in slots a and b exchanged, each keeping
// its size and visibility. The tree is returned as it is when either slot is
// missing.
func Swap(t Tree, a, b Slot) Tree {
	root := clone(t.Root)
	pa, pb := find(&root, a), find(&root, b)
	if pa == nil || pb == nil {
		return t
	}
	*pa, *pb = *pb, *pa
	t.Root = root
	return t
}

func clone(n Node) Node {
	if n.Children != nil {
		children := make([]Node, len(n.Children))
		for i, c := range n.Children {
			children[i] = clone(c)
		}
		n.Children = children
	}
	return n
}

func find(n *Node, s Slot) *Node {
	if len(n.Children) == 0 {
		if n.Slot == s {
			return n
		}
		return nil
	}
	for i := range n.Children {
		if p := find(&n.Children[i], s); p != nil {
			return p
		}
	}
	return nil
}
