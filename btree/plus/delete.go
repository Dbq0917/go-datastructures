/*
Copyright 2014 Workiva, LLC

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

 http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package plus

// Delete removes any matching keys from the tree and returns the keys that
// were actually removed.  Each deletion is an O(log n) operation.
func (tree *btree) Delete(keys ...Key) Keys {
	deleted := make(Keys, 0, len(keys))
	for _, key := range keys {
		if removed := tree.delete(key); removed != nil {
			deleted = append(deleted, removed)
		}
	}

	return deleted
}

func (tree *btree) delete(key Key) Key {
	if tree.root == nil {
		return nil
	}

	removed, deleted, _ := tree.deleteNode(tree.root, key)
	if !deleted {
		return nil
	}

	for {
		root, ok := tree.root.(*inode)
		if !ok || len(root.keys) != 0 {
			break
		}

		tree.root = root.nodes[0]
	}

	if tree.number > 0 {
		tree.number--
	}
	tree.version++
	return removed
}

func (tree *btree) deleteNode(n node, key Key) (Key, bool, bool) {
	switch n := n.(type) {
	case *lnode:
		return tree.deleteFromLeaf(n, key)
	case *inode:
		return tree.deleteFromInternal(n, key)
	default:
		panic("plus: unknown node type")
	}
}

func (tree *btree) deleteFromLeaf(n *lnode, key Key) (Key, bool, bool) {
	i := keySearch(n.keys, key)
	if i == len(n.keys) || n.keys[i].Compare(key) != 0 {
		return nil, false, false
	}

	removed := n.keys[i]
	copy(n.keys[i:], n.keys[i+1:])
	n.keys[len(n.keys)-1] = nil
	n.keys = n.keys[:len(n.keys)-1]

	underflow := uint64(len(n.keys)) < tree.minLeafKeys()
	return removed, true, underflow
}

func (tree *btree) deleteFromInternal(n *inode, key Key) (Key, bool, bool) {
	i := n.childIndex(key)
	removed, deleted, childUnderflow := tree.deleteNode(n.nodes[i], key)
	if !deleted {
		return nil, false, false
	}

	if childUnderflow {
		tree.rebalance(n, i)
	} else {
		childFirst := subtreeFirstKey(n.nodes[i])
		if i > 0 && !sameTreeKey(n.keys[i-1], childFirst) {
			n.keys[i-1] = childFirst
		}
	}

	underflow := uint64(len(n.keys)) < tree.minInternalKeys()
	return removed, true, underflow
}

func (tree *btree) rebalance(parent *inode, i int) {
	if len(parent.nodes) < 2 {
		return
	}

	tree.normalizeSeparators(parent, i)
	switch child := parent.nodes[i].(type) {
	case *lnode:
		tree.rebalanceLeaf(parent, i, child)
	case *inode:
		tree.rebalanceInternal(parent, i, child)
	}
}

func (tree *btree) rebalanceLeaf(parent *inode, i int, child *lnode) {
	if i > 0 {
		left := parent.nodes[i-1].(*lnode)
		if uint64(len(left.keys)) > tree.minLeafKeys() {
			last := len(left.keys) - 1
			key := left.keys[last]
			left.keys[last] = nil
			left.keys = left.keys[:last]
			child.keys.insertAt(0, key)
			tree.normalizeSeparators(parent, i)
			return
		}
	}

	if i < len(parent.nodes)-1 {
		right := parent.nodes[i+1].(*lnode)
		if uint64(len(right.keys)) > tree.minLeafKeys() {
			key := right.keys[0]
			removeTreeKeyAt(&right.keys, 0)
			child.keys = append(child.keys, key)
			tree.normalizeSeparators(parent, i)
			return
		}
	}

	if i > 0 {
		tree.mergeLeavesAt(parent, i-1)
		return
	}

	tree.mergeLeavesAt(parent, i)
}

func (tree *btree) rebalanceInternal(parent *inode, i int, child *inode) {
	if i > 0 {
		left := parent.nodes[i-1].(*inode)
		if uint64(len(left.keys)) > tree.minInternalKeys() {
			last := len(left.keys) - 1
			promoted := left.keys[last]
			child.keys.insertAt(0, parent.keys[i-1])
			child.nodes.insertAt(0, left.nodes[last+1])
			left.keys[last] = nil
			left.keys = left.keys[:last]
			left.nodes[last+1] = nil
			left.nodes = left.nodes[:last+1]
			parent.keys[i-1] = promoted
			tree.normalizeSeparators(parent, i)
			return
		}
	}

	if i < len(parent.nodes)-1 {
		right := parent.nodes[i+1].(*inode)
		if uint64(len(right.keys)) > tree.minInternalKeys() {
			promoted := right.keys[0]
			child.keys = append(child.keys, parent.keys[i])
			child.nodes = append(child.nodes, right.nodes[0])
			removeTreeKeyAt(&right.keys, 0)
			removeTreeNodeAt(&right.nodes, 0)
			parent.keys[i] = promoted
			tree.normalizeSeparators(parent, i)
			return
		}
	}

	if i > 0 {
		tree.mergeInternalsAt(parent, i-1)
		return
	}

	tree.mergeInternalsAt(parent, i)
}

func (tree *btree) mergeLeavesAt(parent *inode, i int) {
	left := parent.nodes[i].(*lnode)
	right := parent.nodes[i+1].(*lnode)
	left.keys = append(left.keys, right.keys...)
	left.pointer = right.pointer
	removeTreeKeyAt(&parent.keys, i)
	removeTreeNodeAt(&parent.nodes, i+1)
	right.keys = nil
	right.pointer = nil
}

func (tree *btree) mergeInternalsAt(parent *inode, i int) {
	left := parent.nodes[i].(*inode)
	right := parent.nodes[i+1].(*inode)
	left.keys = append(left.keys, parent.keys[i])
	left.keys = append(left.keys, right.keys...)
	left.nodes = append(left.nodes, right.nodes...)
	removeTreeKeyAt(&parent.keys, i)
	removeTreeNodeAt(&parent.nodes, i+1)
	right.keys = nil
	right.nodes = nil
}

func (tree *btree) normalizeSeparators(parent *inode, i int) {
	if i > 0 {
		parent.keys[i-1] = subtreeFirstKey(parent.nodes[i])
	}
	if i < len(parent.keys) {
		parent.keys[i] = subtreeFirstKey(parent.nodes[i+1])
	}
}

func (tree *btree) minLeafKeys() uint64 {
	return tree.nodeSize / 2
}

func (tree *btree) minInternalKeys() uint64 {
	return (tree.nodeSize - 1) / 2
}

func (n *inode) childIndex(key Key) int {
	i := n.search(key)
	if i == len(n.keys) {
		return i
	}

	if n.keys[i].Compare(key) >= 0 {
		return i + 1
	}
	return i
}

func subtreeFirstKey(n node) Key {
	switch n := n.(type) {
	case *lnode:
		if len(n.keys) == 0 {
			return nil
		}
		return n.keys[0]
	case *inode:
		if len(n.nodes) == 0 {
			return nil
		}
		return subtreeFirstKey(n.nodes[0])
	default:
		return nil
	}
}

func sameTreeKey(a, b Key) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Compare(b) == 0
}

func removeTreeKeyAt(keys *keys, i int) {
	copy((*keys)[i:], (*keys)[i+1:])
	(*keys)[len(*keys)-1] = nil
	*keys = (*keys)[:len(*keys)-1]
}

func removeTreeNodeAt(nodes *nodes, i int) {
	copy((*nodes)[i:], (*nodes)[i+1:])
	(*nodes)[len(*nodes)-1] = nil
	*nodes = (*nodes)[:len(*nodes)-1]
}
